//go:build integrationTest

package tickets_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// mkTicket creates a ticket (optionally with a parent) and registers cleanup.
func mkTicket(ctx context.Context, t *testing.T, userID uuid.UUID, desc string, parent *uuid.UUID) *tickets.Ticket {
	t.Helper()

	tk, err := tickets.CreateTicket(ctx, userID, &tickets.Ticket{Description: desc, ParentID: parent})
	if err != nil {
		t.Fatalf("create %q: %v", desc, err)
	}

	t.Cleanup(func() {
		_, _ = database.Pool.Exec(ctx, `DELETE FROM tickets WHERE id = @id`, pgx.NamedArgs{"id": tk.ID})
	})

	return tk
}

func parentOf(ctx context.Context, t *testing.T, userID, id uuid.UUID) *uuid.UUID {
	t.Helper()

	got, err := tickets.GetTicketByID(ctx, userID, id)
	if err != nil {
		t.Fatalf("get ticket %s: %v", id, err)
	}

	return got.ParentID
}

func TestReparentTickets_UnderParent(t *testing.T) {
	ctx := context.Background()
	connectTestPool(ctx, t)
	userID := devUserID(ctx, t)

	x := mkTicket(ctx, t, userID, "target X", nil)
	a := mkTicket(ctx, t, userID, "root A", nil)
	b := mkTicket(ctx, t, userID, "root B", nil)

	moved, err := tickets.ReparentTickets(ctx, userID, []uuid.UUID{a.ID, b.ID}, &x.ID)
	if err != nil {
		t.Fatalf("ReparentTickets: %v", err)
	}

	if len(moved) != 2 {
		t.Fatalf("moved = %d, want 2", len(moved))
	}

	for _, id := range []uuid.UUID{a.ID, b.ID} {
		if p := parentOf(ctx, t, userID, id); p == nil || *p != x.ID {
			t.Errorf("ticket %s parent = %v, want %s", id, p, x.ID)
		}
	}

	for i := range moved {
		if !moved[i].UpdatedAt.After(b.UpdatedAt) {
			t.Errorf("ticket %s updated_at not bumped: %v <= %v", moved[i].ID, moved[i].UpdatedAt, b.UpdatedAt)
		}
	}
}

func TestReparentTickets_ToRoots(t *testing.T) {
	ctx := context.Background()
	connectTestPool(ctx, t)
	userID := devUserID(ctx, t)

	x := mkTicket(ctx, t, userID, "target X", nil)
	a := mkTicket(ctx, t, userID, "child A", &x.ID)
	b := mkTicket(ctx, t, userID, "child B", &x.ID)

	if _, err := tickets.ReparentTickets(ctx, userID, []uuid.UUID{a.ID, b.ID}, nil); err != nil {
		t.Fatalf("ReparentTickets to roots: %v", err)
	}

	for _, id := range []uuid.UUID{a.ID, b.ID} {
		if p := parentOf(ctx, t, userID, id); p != nil {
			t.Errorf("ticket %s parent = %v, want nil (root)", id, p)
		}
	}
}

func TestReparentTickets_CycleRejectedAndRolledBack(t *testing.T) {
	ctx := context.Background()
	connectTestPool(ctx, t)
	userID := devUserID(ctx, t)

	a := mkTicket(ctx, t, userID, "A", nil)
	b := mkTicket(ctx, t, userID, "B under A", &a.ID)

	_, err := tickets.ReparentTickets(ctx, userID, []uuid.UUID{a.ID}, &b.ID)
	if !errors.Is(err, tickets.ErrCycleDetected) {
		t.Fatalf("err = %v, want ErrCycleDetected", err)
	}

	if p := parentOf(ctx, t, userID, a.ID); p != nil {
		t.Errorf("A parent = %v after rejected reparent, want nil", p)
	}
	if p := parentOf(ctx, t, userID, b.ID); p == nil || *p != a.ID {
		t.Errorf("B parent = %v after rejected reparent, want %s", p, a.ID)
	}
}

func TestReparentTickets_SelfParent(t *testing.T) {
	ctx := context.Background()
	connectTestPool(ctx, t)
	userID := devUserID(ctx, t)

	a := mkTicket(ctx, t, userID, "A", nil)

	_, err := tickets.ReparentTickets(ctx, userID, []uuid.UUID{a.ID}, &a.ID)
	if !errors.Is(err, tickets.ErrCycleDetected) {
		t.Fatalf("self-parent err = %v, want ErrCycleDetected", err)
	}
}

func TestReparentTickets_NotOwned(t *testing.T) {
	ctx := context.Background()
	connectTestPool(ctx, t)
	userID := devUserID(ctx, t)

	a := mkTicket(ctx, t, userID, "A", nil)
	ghost := uuid.New()

	_, err := tickets.ReparentTickets(ctx, userID, []uuid.UUID{a.ID, ghost}, nil)
	if !errors.Is(err, tickets.ErrTicketNotOwned) {
		t.Fatalf("err = %v, want ErrTicketNotOwned", err)
	}
}

func TestReparentTickets_Empty(t *testing.T) {
	ctx := context.Background()
	connectTestPool(ctx, t)
	userID := devUserID(ctx, t)

	_, err := tickets.ReparentTickets(ctx, userID, nil, nil)
	if !errors.Is(err, tickets.ErrNoTickets) {
		t.Fatalf("err = %v, want ErrNoTickets", err)
	}
}

func TestReparentTickets_ClosedTicketMovable(t *testing.T) {
	ctx := context.Background()
	connectTestPool(ctx, t)
	userID := devUserID(ctx, t)

	x := mkTicket(ctx, t, userID, "target X", nil)
	a := mkTicket(ctx, t, userID, "closed A", nil)
	if _, err := database.Pool.Exec(ctx, `UPDATE tickets SET closed_at = now() WHERE id = @id`, pgx.NamedArgs{"id": a.ID}); err != nil {
		t.Fatalf("close A: %v", err)
	}

	if _, err := tickets.ReparentTickets(ctx, userID, []uuid.UUID{a.ID}, &x.ID); err != nil {
		t.Fatalf("reparent closed ticket: %v", err)
	}

	if p := parentOf(ctx, t, userID, a.ID); p == nil || *p != x.ID {
		t.Errorf("closed A parent = %v, want %s", p, x.ID)
	}
}

func TestReparentTickets_ParentNotOwned(t *testing.T) {
	ctx := context.Background()
	connectTestPool(ctx, t)
	userID := devUserID(ctx, t)

	a := mkTicket(ctx, t, userID, "A", nil)
	ghostParent := uuid.New() // not owned / does not exist

	_, err := tickets.ReparentTickets(ctx, userID, []uuid.UUID{a.ID}, &ghostParent)
	if !errors.Is(err, tickets.ErrTicketNotOwned) {
		t.Fatalf("err = %v, want ErrTicketNotOwned", err)
	}
}
