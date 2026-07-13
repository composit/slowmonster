//go:build integrationTest

package reports_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
	"git.sr.ht/~mr_mattr/slowmonster/internal/reports"
	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// setupDB connects database.Pool to the dev DB named by
// SLOWMONSTER_TEST_DATABASE_URL. The DB must already have migrations applied
// (just dev runs them).
func setupDB(ctx context.Context, t *testing.T) {
	t.Helper()

	dsn := os.Getenv("SLOWMONSTER_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("SLOWMONSTER_TEST_DATABASE_URL not set; skipping DB integration test")
	}

	if err := database.SetPoolFromURL(ctx, dsn); err != nil {
		t.Fatalf("connecting to test db: %v", err)
	}
}

// makeReport creates a ticket and a one-entry report owned by a fresh user,
// returning the userID, the ticketID, and the report.
func makeReport(ctx context.Context, t *testing.T, name string) (uuid.UUID, uuid.UUID, *reports.Report) {
	t.Helper()

	userID := uuid.New()

	tk, err := tickets.CreateTicket(ctx, userID, &tickets.Ticket{Description: "rep ticket"})
	if err != nil {
		t.Fatalf("create ticket: %v", err)
	}

	rep, err := reports.Create(ctx, userID, name, []reports.Entry{{
		TicketID: tk.ID, Metric: "time", Style: "total", PeriodWeeks: 1, Goal: 5,
	}})
	if err != nil {
		t.Fatalf("create report: %v", err)
	}

	return userID, tk.ID, rep
}

func TestRename(t *testing.T) {
	ctx := context.Background()
	setupDB(ctx, t)

	userID, _, _ := makeReport(ctx, t, "rename-src")

	got, err := reports.Rename(ctx, userID, "rename-src", "rename-dst")
	if err != nil {
		t.Fatalf("rename: %v", err)
	}

	if got.Name != "rename-dst" {
		t.Errorf("name: got %q want %q", got.Name, "rename-dst")
	}

	if len(got.Entries) != 1 {
		t.Errorf("entries: got %d want 1", len(got.Entries))
	}

	if _, err := reports.GetByName(ctx, userID, "rename-src"); !errors.Is(err, reports.ErrNotFound) {
		t.Errorf("old name still resolves: %v", err)
	}
}

func TestRenameNotFound(t *testing.T) {
	ctx := context.Background()
	setupDB(ctx, t)

	if _, err := reports.Rename(ctx, uuid.New(), "nope", "also-nope"); !errors.Is(err, reports.ErrNotFound) {
		t.Errorf("got %v want ErrNotFound", err)
	}
}

func TestRenameDuplicate(t *testing.T) {
	ctx := context.Background()
	setupDB(ctx, t)

	userID, tk, _ := makeReport(ctx, t, "rename-dup-a")

	if _, err := reports.Create(ctx, userID, "rename-dup-b", []reports.Entry{{
		TicketID: tk, Metric: "time", Style: "total", PeriodWeeks: 1, Goal: 5,
	}}); err != nil {
		t.Fatalf("create second report: %v", err)
	}

	if _, err := reports.Rename(ctx, userID, "rename-dup-a", "rename-dup-b"); !errors.Is(err, reports.ErrDuplicateName) {
		t.Errorf("got %v want ErrDuplicateName", err)
	}
}

func TestRenameInvalidName(t *testing.T) {
	ctx := context.Background()
	setupDB(ctx, t)

	userID, _, _ := makeReport(ctx, t, "rename-bad-src")

	if _, err := reports.Rename(ctx, userID, "rename-bad-src", "Bad Name"); !errors.Is(err, reports.ErrInvalidName) {
		t.Errorf("got %v want ErrInvalidName", err)
	}
}

func TestAddEntry(t *testing.T) {
	ctx := context.Background()
	setupDB(ctx, t)

	userID, _, _ := makeReport(ctx, t, "add-entry")

	tk2, err := tickets.CreateTicket(ctx, userID, &tickets.Ticket{Description: "second ticket"})
	if err != nil {
		t.Fatalf("create ticket: %v", err)
	}

	got, err := reports.AddEntry(ctx, userID, "add-entry", &reports.Entry{
		TicketID: tk2.ID, Metric: "amount", Style: "average", PeriodWeeks: 4, Goal: 10,
	})
	if err != nil {
		t.Fatalf("add entry: %v", err)
	}

	if got.ID == (uuid.UUID{}) {
		t.Error("expected server-assigned entry id")
	}

	// New line appends after the existing one (order strictly greater).
	rep, err := reports.GetByName(ctx, userID, "add-entry")
	if err != nil {
		t.Fatalf("get report: %v", err)
	}

	if len(rep.Entries) != 2 {
		t.Fatalf("entries: got %d want 2", len(rep.Entries))
	}

	if rep.Entries[1].Order <= rep.Entries[0].Order {
		t.Errorf("new entry order %v not greater than %v", rep.Entries[1].Order, rep.Entries[0].Order)
	}
}

func TestAddEntryReportNotFound(t *testing.T) {
	ctx := context.Background()
	setupDB(ctx, t)

	userID, tk, _ := makeReport(ctx, t, "add-entry-missing-anchor")

	if _, err := reports.AddEntry(ctx, userID, "no-such-report", &reports.Entry{
		TicketID: tk, Metric: "time", Style: "total", PeriodWeeks: 1, Goal: 1,
	}); !errors.Is(err, reports.ErrNotFound) {
		t.Errorf("got %v want ErrNotFound", err)
	}
}

func TestAddEntryTicketNotOwned(t *testing.T) {
	ctx := context.Background()
	setupDB(ctx, t)

	userID, _, _ := makeReport(ctx, t, "add-entry-bad-ticket")

	if _, err := reports.AddEntry(ctx, userID, "add-entry-bad-ticket", &reports.Entry{
		TicketID: uuid.New(), Metric: "time", Style: "total", PeriodWeeks: 1, Goal: 1,
	}); !errors.Is(err, reports.ErrTicketNotOwned) {
		t.Errorf("got %v want ErrTicketNotOwned", err)
	}
}

func TestUpdateEntry(t *testing.T) {
	ctx := context.Background()
	setupDB(ctx, t)

	userID, _, rep := makeReport(ctx, t, "update-entry")
	entryID := rep.Entries[0].ID

	newGoal := 42.0
	newStyle := "average"

	got, err := reports.UpdateEntry(ctx, userID, entryID, reports.EntryPatch{
		Goal:  &newGoal,
		Style: &newStyle,
	})
	if err != nil {
		t.Fatalf("update entry: %v", err)
	}

	if got.Goal != newGoal {
		t.Errorf("goal: got %v want %v", got.Goal, newGoal)
	}

	if got.Style != newStyle {
		t.Errorf("style: got %q want %q", got.Style, newStyle)
	}

	// Unspecified fields are unchanged.
	if got.Metric != "time" {
		t.Errorf("metric changed unexpectedly: %q", got.Metric)
	}
}

func TestUpdateEntryNotOwned(t *testing.T) {
	ctx := context.Background()
	setupDB(ctx, t)

	_, _, rep := makeReport(ctx, t, "update-entry-not-owned")
	goal := 1.0

	if _, err := reports.UpdateEntry(ctx, uuid.New(), rep.Entries[0].ID, reports.EntryPatch{Goal: &goal}); !errors.Is(err, reports.ErrNotFound) {
		t.Errorf("got %v want ErrNotFound", err)
	}
}

func TestUpdateEntryInvalidMetric(t *testing.T) {
	ctx := context.Background()
	setupDB(ctx, t)

	userID, _, rep := makeReport(ctx, t, "update-entry-bad-metric")
	bad := "bogus"

	if _, err := reports.UpdateEntry(ctx, userID, rep.Entries[0].ID, reports.EntryPatch{Metric: &bad}); !errors.Is(err, reports.ErrInvalidMetric) {
		t.Errorf("got %v want ErrInvalidMetric", err)
	}
}

func TestUpdateEntryTicketNotOwned(t *testing.T) {
	ctx := context.Background()
	setupDB(ctx, t)

	userID, _, rep := makeReport(ctx, t, "update-entry-bad-ticket")
	other := uuid.New()

	if _, err := reports.UpdateEntry(ctx, userID, rep.Entries[0].ID, reports.EntryPatch{TicketID: &other}); !errors.Is(err, reports.ErrTicketNotOwned) {
		t.Errorf("got %v want ErrTicketNotOwned", err)
	}
}

func TestDeleteEntry(t *testing.T) {
	ctx := context.Background()
	setupDB(ctx, t)

	userID, _, rep := makeReport(ctx, t, "delete-entry")

	if err := reports.DeleteEntry(ctx, userID, rep.Entries[0].ID); err != nil {
		t.Fatalf("delete entry: %v", err)
	}

	// Deleting the last line is allowed; the report remains, now empty.
	got, err := reports.GetByName(ctx, userID, "delete-entry")
	if err != nil {
		t.Fatalf("get report: %v", err)
	}

	if len(got.Entries) != 0 {
		t.Errorf("entries: got %d want 0", len(got.Entries))
	}
}

func TestDeleteEntryNotOwned(t *testing.T) {
	ctx := context.Background()
	setupDB(ctx, t)

	_, _, rep := makeReport(ctx, t, "delete-entry-not-owned")

	if err := reports.DeleteEntry(ctx, uuid.New(), rep.Entries[0].ID); !errors.Is(err, reports.ErrNotFound) {
		t.Errorf("got %v want ErrNotFound", err)
	}
}
