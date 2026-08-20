//go:build integrationTest

package tickets_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// setupClosedDB connects database.Pool to the dev DB named by
// SLOWMONSTER_TEST_DATABASE_URL, the same way setupSearchDB does.
func setupClosedDB(ctx context.Context, t *testing.T) {
	t.Helper()

	dsn := os.Getenv("SLOWMONSTER_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("SLOWMONSTER_TEST_DATABASE_URL not set; skipping DB integration test")
	}

	if err := database.SetPoolFromURL(ctx, dsn); err != nil {
		t.Fatalf("connecting to test db: %v", err)
	}
}

// makeTestUser inserts a throwaway user and returns its ID. tickets.user_id has
// a foreign key onto users, and these tests need a user of their own so their
// exact-count assertions cannot be perturbed by seed data or a sibling test
// sharing the 'dev' user.
func makeTestUser(ctx context.Context, t *testing.T) uuid.UUID {
	t.Helper()

	id := uuid.New()

	_, err := database.Pool.Exec(ctx,
		`INSERT INTO users (id, username, hashed_password) VALUES (@id, @username, '')`,
		pgx.NamedArgs{"id": id, "username": "closed-itest-" + id.String()},
	)
	if err != nil {
		t.Fatalf("create test user: %v", err)
	}

	t.Cleanup(func() {
		cleanupCtx := context.Background()

		if _, delErr := database.Pool.Exec(cleanupCtx,
			"DELETE FROM tickets WHERE user_id = @id", pgx.NamedArgs{"id": id},
		); delErr != nil {
			t.Errorf("cleanup tickets for %s: %v", id, delErr)
		}

		if _, delErr := database.Pool.Exec(cleanupCtx,
			"DELETE FROM users WHERE id = @id", pgx.NamedArgs{"id": id},
		); delErr != nil {
			t.Errorf("cleanup user %s: %v", id, delErr)
		}
	})

	return id
}

// makeClosedTicket creates a ticket and stamps its closed_at, since there is no
// CloseTicket helper that takes an explicit timestamp.
func makeClosedTicket(ctx context.Context, t *testing.T, userID uuid.UUID, desc string, closedAt *time.Time) uuid.UUID {
	t.Helper()

	created, err := tickets.CreateTicket(ctx, userID, &tickets.Ticket{Description: desc})
	if err != nil {
		t.Fatalf("create ticket %q: %v", desc, err)
	}

	if closedAt == nil {
		return created.ID
	}

	_, err = database.Pool.Exec(ctx,
		"UPDATE tickets SET closed_at = @closed_at WHERE id = @id AND user_id = @user_id",
		pgx.NamedArgs{"closed_at": *closedAt, "id": created.ID, "user_id": userID},
	)
	if err != nil {
		t.Fatalf("stamp closed_at on %q: %v", desc, err)
	}

	return created.ID
}

func TestGetClosedTicketsByUserIDRangeAndOrder(t *testing.T) {
	ctx := context.Background()
	setupClosedDB(ctx, t)

	userID := makeTestUser(ctx, t)

	// Anchor the window at a fixed instant so bound checks are exact.
	until := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)
	since := until.Add(-24 * time.Hour)

	// onSince is exactly on the inclusive lower bound; onUntil is exactly on
	// the exclusive upper bound.
	onSince := since
	inRangeEarly := since.Add(time.Hour)
	inRangeLate := until.Add(-time.Hour)
	onUntil := until
	tooOld := since.Add(-time.Hour)

	onSinceID := makeClosedTicket(ctx, t, userID, "on since bound", &onSince)
	earlyID := makeClosedTicket(ctx, t, userID, "early in range", &inRangeEarly)
	lateID := makeClosedTicket(ctx, t, userID, "late in range", &inRangeLate)
	onUntilID := makeClosedTicket(ctx, t, userID, "on until bound", &onUntil)
	tooOldID := makeClosedTicket(ctx, t, userID, "too old", &tooOld)
	openID := makeClosedTicket(ctx, t, userID, "still open", nil)

	got, err := tickets.GetClosedTicketsByUserID(ctx, userID, &tickets.TicketQuery{
		ClosedAfter:  &since,
		ClosedBefore: &until,
	})
	if err != nil {
		t.Fatalf("GetClosedTicketsByUserID: %v", err)
	}

	present := map[uuid.UUID]bool{}
	for i := range got {
		present[got[i].ID] = true
	}

	// closed_after is inclusive, closed_before is exclusive.
	if !present[onSinceID] {
		t.Errorf("ticket on the since bound (%s) should be included", onSinceID)
	}

	if !present[earlyID] || !present[lateID] {
		t.Errorf("in-range tickets missing: early=%v late=%v", present[earlyID], present[lateID])
	}

	if present[onUntilID] {
		t.Errorf("ticket on the until bound (%s) must be excluded", onUntilID)
	}

	if present[tooOldID] {
		t.Errorf("ticket closed before the range (%s) must be excluded", tooOldID)
	}

	if present[openID] {
		t.Errorf("open ticket (%s) must be excluded", openID)
	}

	if len(got) != 3 {
		t.Fatalf("got %d tickets, want 3", len(got))
	}

	// Newest first.
	wantOrder := []uuid.UUID{lateID, earlyID, onSinceID}
	for i, want := range wantOrder {
		if got[i].ID != want {
			t.Errorf("position %d = %s, want %s (results not closed_at DESC)", i, got[i].ID, want)
		}
	}
}

func TestGetClosedTicketsByUserIDOpenBounds(t *testing.T) {
	ctx := context.Background()
	setupClosedDB(ctx, t)

	userID := makeTestUser(ctx, t)

	old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	recent := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)

	oldID := makeClosedTicket(ctx, t, userID, "old closed", &old)
	recentID := makeClosedTicket(ctx, t, userID, "recent closed", &recent)
	openID := makeClosedTicket(ctx, t, userID, "still open", nil)

	// No bounds at all: every closed ticket, newest first, open ones excluded.
	all, err := tickets.GetClosedTicketsByUserID(ctx, userID, &tickets.TicketQuery{})
	if err != nil {
		t.Fatalf("GetClosedTicketsByUserID (no bounds): %v", err)
	}

	if len(all) != 2 {
		t.Fatalf("no-bounds query returned %d tickets, want 2", len(all))
	}

	if all[0].ID != recentID || all[1].ID != oldID {
		t.Errorf("no-bounds order = [%s %s], want [%s %s]", all[0].ID, all[1].ID, recentID, oldID)
	}

	for i := range all {
		if all[i].ID == openID {
			t.Errorf("open ticket %s must be excluded", openID)
		}
	}

	// Upper bound only.
	cutoff := time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)

	beforeOnly, err := tickets.GetClosedTicketsByUserID(ctx, userID, &tickets.TicketQuery{ClosedBefore: &cutoff})
	if err != nil {
		t.Fatalf("GetClosedTicketsByUserID (before only): %v", err)
	}

	if len(beforeOnly) != 1 || beforeOnly[0].ID != oldID {
		t.Errorf("before-only query = %v, want just %s", beforeOnly, oldID)
	}

	// Lower bound only.
	afterOnly, err := tickets.GetClosedTicketsByUserID(ctx, userID, &tickets.TicketQuery{ClosedAfter: &cutoff})
	if err != nil {
		t.Fatalf("GetClosedTicketsByUserID (after only): %v", err)
	}

	if len(afterOnly) != 1 || afterOnly[0].ID != recentID {
		t.Errorf("after-only query = %v, want just %s", afterOnly, recentID)
	}
}
