//go:build integrationTest

package reports_test

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
	"git.sr.ht/~mr_mattr/slowmonster/internal/reports"
	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// makeTodayUser inserts a throwaway user (tickets.user_id has a foreign key
// onto users) and removes it and everything it owns on cleanup.
func makeTodayUser(ctx context.Context, t *testing.T) uuid.UUID {
	t.Helper()

	id := uuid.New()

	_, err := database.Pool.Exec(ctx,
		`INSERT INTO users (id, username, hashed_password) VALUES (@id, @username, '')`,
		pgx.NamedArgs{"id": id, "username": "today-itest-" + id.String()},
	)
	if err != nil {
		t.Fatalf("create test user: %v", err)
	}

	t.Cleanup(func() {
		cleanupCtx := context.Background()

		for _, table := range []string{"times", "amounts", "reports", "tickets"} {
			if _, delErr := database.Pool.Exec(cleanupCtx,
				"DELETE FROM "+table+" WHERE user_id = @id", pgx.NamedArgs{"id": id},
			); delErr != nil {
				t.Errorf("cleanup %s for %s: %v", table, id, delErr)
			}
		}

		if _, delErr := database.Pool.Exec(cleanupCtx,
			"DELETE FROM users WHERE id = @id", pgx.NamedArgs{"id": id},
		); delErr != nil {
			t.Errorf("cleanup user %s: %v", id, delErr)
		}
	})

	return id
}

func makeTodayTicket(ctx context.Context, t *testing.T, userID uuid.UUID, desc string, parentID *uuid.UUID) uuid.UUID {
	t.Helper()

	tk, err := tickets.CreateTicket(ctx, userID, &tickets.Ticket{Description: desc, ParentID: parentID})
	if err != nil {
		t.Fatalf("create ticket %q: %v", desc, err)
	}

	return tk.ID
}

// addTime logs a time entry; a nil end leaves the timer running.
func addTime(ctx context.Context, t *testing.T, userID, ticketID uuid.UUID, start time.Time, end *time.Time) {
	t.Helper()

	if _, err := tickets.CreateTime(ctx, userID, &tickets.Time{
		TicketID: ticketID, StartedAt: &start, EndedAt: end,
	}); err != nil {
		t.Fatalf("create time: %v", err)
	}
}

func addAmount(ctx context.Context, t *testing.T, userID, ticketID uuid.UUID, at time.Time, amount float64) {
	t.Helper()

	if _, err := tickets.CreateAmount(ctx, userID, &tickets.Amount{
		TicketID: ticketID, AmountedAt: &at, Amount: amount,
	}); err != nil {
		t.Fatalf("create amount: %v", err)
	}
}

func approxEqual(a, b float64) bool {
	return math.Abs(a-b) < 1e-6
}

func TestGetClippedTotals(t *testing.T) {
	ctx := context.Background()
	setupDB(ctx, t)

	userID := makeTodayUser(ctx, t)

	// Window is [midnight, now) on 2026-03-10 UTC, with now at 12:00.
	midnight := time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC)
	now := midnight.Add(12 * time.Hour)
	at := midnight.Add
	ptr := func(tm time.Time) *time.Time { return &tm }

	parent := makeTodayTicket(ctx, t, userID, "today parent", nil)
	child := makeTodayTicket(ctx, t, userID, "today child", &parent)
	yesterdayOnly := makeTodayTicket(ctx, t, userID, "yesterday only", nil)
	running := makeTodayTicket(ctx, t, userID, "running", nil)
	empty := makeTodayTicket(ctx, t, userID, "empty", nil)

	// 23:30 → 00:45 spans midnight: only 45m counts.
	addTime(ctx, t, userID, parent, at(-30*time.Minute), ptr(at(45*time.Minute)))
	// 09:00 → 10:00 on the child rolls up into the parent: 1h.
	addTime(ctx, t, userID, child, at(9*time.Hour), ptr(at(10*time.Hour)))
	// Starts before now but ends after it: clipped to now, 30m.
	addTime(ctx, t, userID, parent, at(11*time.Hour+30*time.Minute), ptr(at(13*time.Hour)))
	// Amounts either side of midnight, plus one at/after now.
	addAmount(ctx, t, userID, parent, at(-time.Minute), 100)
	addAmount(ctx, t, userID, parent, midnight, 3)
	addAmount(ctx, t, userID, child, at(8*time.Hour), 4.5)
	addAmount(ctx, t, userID, parent, now, 1000)

	// Entirely yesterday.
	addTime(ctx, t, userID, yesterdayOnly, at(-3*time.Hour), ptr(at(-time.Hour)))
	addAmount(ctx, t, userID, yesterdayOnly, at(-2*time.Hour), 7)

	// Running timer since 23:00 yesterday counts from midnight up to now.
	addTime(ctx, t, userID, running, at(-time.Hour), nil)

	cases := []struct {
		name       string
		ticketID   uuid.UUID
		wantTime   float64
		wantAmount float64
	}{
		{"spanning midnight clipped, child rolled up, end clipped", parent, (45*time.Minute + time.Hour + 30*time.Minute).Seconds(), 7.5},
		{"child alone", child, time.Hour.Seconds(), 4.5},
		{"entirely yesterday is zero", yesterdayOnly, 0, 0},
		{"running timer counts up to end", running, (12 * time.Hour).Seconds(), 0},
		{"no activity is zero", empty, 0, 0},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			gotTime, gotAmount, err := tickets.GetClippedTotals(ctx, userID, c.ticketID, midnight, now)
			if err != nil {
				t.Fatalf("GetClippedTotals: %v", err)
			}

			if !approxEqual(gotTime, c.wantTime) {
				t.Errorf("time: got %v want %v", gotTime, c.wantTime)
			}

			if !approxEqual(gotAmount, c.wantAmount) {
				t.Errorf("amount: got %v want %v", gotAmount, c.wantAmount)
			}
		})
	}
}

func TestRunOneTodayUsesUserTimezone(t *testing.T) {
	ctx := context.Background()
	setupDB(ctx, t)

	userID := makeTodayUser(ctx, t)

	if err := auth.UpdateUserTimezone(ctx, userID, "America/New_York"); err != nil {
		t.Fatalf("set timezone: %v", err)
	}

	// 10:00 EDT on 2026-03-10; local midnight is 04:00 UTC, UTC midnight is
	// four hours earlier.
	now := time.Date(2026, 3, 10, 14, 0, 0, 0, time.UTC)
	localMidnight := time.Date(2026, 3, 10, 4, 0, 0, 0, time.UTC)
	ptr := func(tm time.Time) *time.Time { return &tm }

	tk := makeTodayTicket(ctx, t, userID, "tz ticket", nil)

	// 03:00 → 05:00 UTC straddles local midnight: 1h today (a UTC-midnight
	// boundary would count all 2h).
	addTime(ctx, t, userID, tk, localMidnight.Add(-time.Hour), ptr(localMidnight.Add(time.Hour)))
	// 02:00 UTC is after UTC midnight but before local midnight: excluded.
	addAmount(ctx, t, userID, tk, localMidnight.Add(-2*time.Hour), 50)
	addAmount(ctx, t, userID, tk, localMidnight.Add(time.Hour), 2)

	rep, err := reports.Create(ctx, userID, "today-tz", []reports.Entry{
		{TicketID: tk, Metric: "time", Style: "average", PeriodWeeks: 1, Goal: 3600},
		{TicketID: tk, Metric: "amount", Style: "total", PeriodWeeks: 1, Goal: 10},
	})
	if err != nil {
		t.Fatalf("create report: %v", err)
	}

	ex, err := reports.RunOneAt(ctx, userID, rep, now)
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	if len(ex.Entries) != 2 {
		t.Fatalf("entries: got %d want 2", len(ex.Entries))
	}

	// Today is raw even though the time line's style is average.
	if got, want := ex.Entries[0].Today, time.Hour.Seconds(); !approxEqual(got, want) {
		t.Errorf("time today: got %v want %v", got, want)
	}

	if got, want := ex.Entries[1].Today, 2.0; !approxEqual(got, want) {
		t.Errorf("amount today: got %v want %v", got, want)
	}
}
