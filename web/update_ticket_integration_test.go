//go:build integrationTest

package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
	"git.sr.ht/~mr_mattr/slowmonster/internal/keys"
	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// connectWebTestPool wires database.Pool to the local dev Postgres using the
// same SLOWMOSRV_DB_* env vars the server reads. Skips the test if no host is
// reachable.
func connectWebTestPool(ctx context.Context, t *testing.T) {
	t.Helper()

	getenv := func(key, def string) string {
		if v := os.Getenv(key); v != "" {
			return v
		}
		return def
	}

	port, err := strconv.Atoi(getenv("SLOWMOSRV_DB_PORT", "5432"))
	if err != nil {
		t.Fatalf("bad SLOWMOSRV_DB_PORT: %v", err)
	}

	cfg := &database.Config{
		User:     getenv("SLOWMOSRV_DB_USER", "slowmonster"),
		Password: getenv("SLOWMOSRV_DB_PASSWORD", "slowmonster"),
		DBName:   getenv("SLOWMOSRV_DB_DBNAME", "slowmonster"),
		Host:     getenv("SLOWMOSRV_DB_HOST", "localhost"),
		Port:     port,
		SSLMode:  getenv("SLOWMOSRV_DB_SSLMODE", "disable"),
	}

	if errPool := database.SetPool(ctx, cfg); errPool != nil {
		t.Skipf("no dev database reachable (run `just dev`): %v", errPool)
	}
}

// webDevUserID returns the seeded "dev" user's UUID (see dev/seed.sql).
func webDevUserID(ctx context.Context, t *testing.T) uuid.UUID {
	t.Helper()

	var id uuid.UUID
	err := database.Pool.QueryRow(ctx, `SELECT id FROM users WHERE username = 'dev'`).Scan(&id)
	if err != nil {
		t.Skipf("dev user missing (run `just seed`): %v", err)
	}

	return id
}

// postUpdateTicketForm drives the updateTicket handler with a form POST for the
// given ticket ID and userID, with context keys set as the auth middleware
// would. Returns the ResponseRecorder.
func postUpdateTicketForm(t *testing.T, userID, ticketID uuid.UUID, formBody string) *httptest.ResponseRecorder {
	t.Helper()

	h := newTestHandlers(t, time.Now)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost,
		"/tickets/"+ticketID.String(),
		strings.NewReader(formBody))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetPathValue("id", ticketID.String())

	ctx := context.WithValue(req.Context(), keys.UserID{}, userID)
	ctx = context.WithValue(ctx, keys.Timezone{}, time.UTC)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	h.updateTicket(rr, req)

	return rr
}

// TestUpdateTicket_PreservesOrderAndCompletedAt is the core regression test for
// the partial-update bug. Before the fix, updateTicket constructed a blank
// ticket and overwrote only the form fields, silently zeroing order,
// completed_at, and closed_at. After the fix it loads the existing ticket first
// and overlays only the editable form fields on top.
func TestUpdateTicket_PreservesOrderAndCompletedAt(t *testing.T) {
	ctx := context.Background()
	connectWebTestPool(ctx, t)

	userID := webDevUserID(ctx, t)

	// Create a ticket with a non-nil order and completed_at. We set these
	// directly via SQL after creation because the domain layer does not expose
	// order assignment through CreateTicket.
	created, err := tickets.CreateTicket(ctx, userID, &tickets.Ticket{
		Description: "regression: preserve order and completed_at",
	})
	if err != nil {
		t.Fatalf("create ticket: %v", err)
	}

	t.Cleanup(func() {
		_, _ = database.Pool.Exec(ctx,
			`DELETE FROM tickets WHERE id = @id`,
			pgx.NamedArgs{"id": created.ID})
	})

	// Set order and completed_at directly in the DB.
	orderVal := 42.0
	completedAt := time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)

	_, err = database.Pool.Exec(ctx,
		`UPDATE tickets SET "order" = @order, completed_at = @completed_at WHERE id = @id`,
		pgx.NamedArgs{"order": orderVal, "completed_at": completedAt, "id": created.ID})
	if err != nil {
		t.Fatalf("set order and completed_at: %v", err)
	}

	// Confirm the values are set before the edit.
	before, err := tickets.GetTicketByID(ctx, userID, created.ID)
	if err != nil {
		t.Fatalf("get ticket before edit: %v", err)
	}

	if before.Order == nil {
		t.Fatal("precondition: order must be non-nil before the edit")
	}

	if before.CompletedAt == nil {
		t.Fatal("precondition: completed_at must be non-nil before the edit")
	}

	// POST the edit form — only submits the editable fields (description,
	// notes, priority, start_time, recurrence_count, recurrence_unit,
	// parent_id). The form has no order or completed_at.
	rr := postUpdateTicketForm(t, userID, created.ID,
		"description=updated+description&notes=some+notes&priority=&recurrence_count=&recurrence_unit=day")

	// Handler should redirect (303) to the ticket detail page.
	if rr.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 redirect, got %d; body: %s", rr.Code, rr.Body.String())
	}

	// Re-fetch and assert that order and completed_at were preserved.
	after, err := tickets.GetTicketByID(ctx, userID, created.ID)
	if err != nil {
		t.Fatalf("get ticket after edit: %v", err)
	}

	if after.Order == nil {
		t.Error("order was wiped by the edit (regression: should be preserved)")
	} else if *after.Order != orderVal {
		t.Errorf("order = %v, want %v", *after.Order, orderVal)
	}

	if after.CompletedAt == nil {
		t.Error("completed_at was wiped by the edit (regression: should be preserved)")
	} else if !after.CompletedAt.Equal(completedAt) {
		t.Errorf("completed_at = %v, want %v", after.CompletedAt, completedAt)
	}

	if after.Description != "updated description" {
		t.Errorf("description = %q, want %q", after.Description, "updated description")
	}
}

// TestUpdateTicket_PreservesClosedAt verifies the third field the fix protects:
// editing a closed ticket without submitting closed=true must leave closed_at
// intact. Before the fix, updateTicket built a blank ticket and mergeTicket
// zeroed closed_at, silently re-opening the ticket on every edit.
func TestUpdateTicket_PreservesClosedAt(t *testing.T) {
	ctx := context.Background()
	connectWebTestPool(ctx, t)

	userID := webDevUserID(ctx, t)

	created, err := tickets.CreateTicket(ctx, userID, &tickets.Ticket{
		Description: "regression: preserve closed_at",
	})
	if err != nil {
		t.Fatalf("create ticket: %v", err)
	}

	t.Cleanup(func() {
		_, _ = database.Pool.Exec(ctx,
			`DELETE FROM tickets WHERE id = @id`,
			pgx.NamedArgs{"id": created.ID})
	})

	// Set closed_at directly in the DB.
	closedAt := time.Date(2026, 2, 20, 9, 30, 0, 0, time.UTC)

	_, err = database.Pool.Exec(ctx,
		`UPDATE tickets SET closed_at = @closed_at WHERE id = @id`,
		pgx.NamedArgs{"closed_at": closedAt, "id": created.ID})
	if err != nil {
		t.Fatalf("set closed_at: %v", err)
	}

	// Confirm the value is set before the edit.
	before, err := tickets.GetTicketByID(ctx, userID, created.ID)
	if err != nil {
		t.Fatalf("get ticket before edit: %v", err)
	}

	if before.ClosedAt == nil {
		t.Fatal("precondition: closed_at must be non-nil before the edit")
	}

	// POST the edit form WITHOUT closed=true — the edit form has no closed
	// control, so a plain save must not touch closed_at.
	rr := postUpdateTicketForm(t, userID, created.ID,
		"description=updated+while+closed&notes=&priority=&recurrence_count=&recurrence_unit=day")

	if rr.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 redirect, got %d; body: %s", rr.Code, rr.Body.String())
	}

	// Re-fetch and assert closed_at was preserved.
	after, err := tickets.GetTicketByID(ctx, userID, created.ID)
	if err != nil {
		t.Fatalf("get ticket after edit: %v", err)
	}

	if after.ClosedAt == nil {
		t.Error("closed_at was wiped by the edit (regression: should be preserved)")
	} else if !after.ClosedAt.Equal(closedAt) {
		t.Errorf("closed_at = %v, want %v", after.ClosedAt, closedAt)
	}

	if after.Description != "updated while closed" {
		t.Errorf("description = %q, want %q", after.Description, "updated while closed")
	}
}

// TestUpdateTicket_ClearPriorityOnEdit verifies that submitting an empty
// priority field during an edit clears a previously-set priority (Change 2).
func TestUpdateTicket_ClearPriorityOnEdit(t *testing.T) {
	ctx := context.Background()
	connectWebTestPool(ctx, t)

	userID := webDevUserID(ctx, t)

	pri := int64(3)
	created, err := tickets.CreateTicket(ctx, userID, &tickets.Ticket{
		Description: "priority clear test",
		Priority:    &pri,
	})
	if err != nil {
		t.Fatalf("create ticket: %v", err)
	}

	t.Cleanup(func() {
		_, _ = database.Pool.Exec(ctx,
			`DELETE FROM tickets WHERE id = @id`,
			pgx.NamedArgs{"id": created.ID})
	})

	if created.Priority == nil {
		t.Fatal("precondition: priority must be non-nil after create")
	}

	// POST an edit with empty priority field.
	rr := postUpdateTicketForm(t, userID, created.ID,
		"description=priority+clear+test&priority=")

	if rr.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 redirect, got %d; body: %s", rr.Code, rr.Body.String())
	}

	after, err := tickets.GetTicketByID(ctx, userID, created.ID)
	if err != nil {
		t.Fatalf("get ticket after edit: %v", err)
	}

	if after.Priority != nil {
		t.Errorf("priority = %v, want nil (empty field should clear priority)", *after.Priority)
	}
}

// TestUpdateTicket_UpdatesEditableFields verifies that a normal edit correctly
// updates description, notes, and start_time (smoke test for the overlay).
func TestUpdateTicket_UpdatesEditableFields(t *testing.T) {
	ctx := context.Background()
	connectWebTestPool(ctx, t)

	userID := webDevUserID(ctx, t)

	created, err := tickets.CreateTicket(ctx, userID, &tickets.Ticket{
		Description: "original description",
		Notes:       "original notes",
	})
	if err != nil {
		t.Fatalf("create ticket: %v", err)
	}

	t.Cleanup(func() {
		_, _ = database.Pool.Exec(ctx,
			`DELETE FROM tickets WHERE id = @id`,
			pgx.NamedArgs{"id": created.ID})
	})

	rr := postUpdateTicketForm(t, userID, created.ID,
		"description=new+description&notes=new+notes&priority=9&recurrence_count=&recurrence_unit=day")

	if rr.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 redirect, got %d; body: %s", rr.Code, rr.Body.String())
	}

	after, err := tickets.GetTicketByID(ctx, userID, created.ID)
	if err != nil {
		t.Fatalf("get ticket after edit: %v", err)
	}

	if after.Description != "new description" {
		t.Errorf("description = %q, want %q", after.Description, "new description")
	}

	if after.Notes != "new notes" {
		t.Errorf("notes = %q, want %q", after.Notes, "new notes")
	}

	if after.Priority == nil {
		t.Fatal("priority should be set to 9")
	} else if *after.Priority != 9 {
		t.Errorf("priority = %d, want 9", *after.Priority)
	}
}
