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
