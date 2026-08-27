package tickets

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
)

// ErrNoTickets is returned when a reparent request contains no ticket ids.
var ErrNoTickets = errors.New("no ticket ids provided")

// ReparentTickets atomically sets the parent of every ticket in ids to parentID
// (nil clears the parent, making them roots), in a single transaction. Every id
// and the parent (when non-nil) must belong to userID. Returns ErrCycleDetected
// if the move would create a cycle; on any error the transaction rolls back and
// nothing changes. Returns the moved tickets.
func ReparentTickets(ctx context.Context, userID uuid.UUID, ids []uuid.UUID, parentID *uuid.UUID) ([]Ticket, error) {
	if len(ids) == 0 {
		return nil, ErrNoTickets
	}

	ids = dedupeUUIDs(ids)

	tx, err := database.Pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("beginning transaction: %w", err)
	}

	defer tx.Rollback(ctx) //nolint:errcheck // rollback on committed tx is a no-op

	if valErr := validateReparent(ctx, tx, userID, ids, parentID); valErr != nil {
		return nil, valErr
	}

	if applyErr := applyReparent(ctx, tx, ids, parentID); applyErr != nil {
		return nil, applyErr
	}

	moved, err := fetchTickets(ctx, tx, userID, ids)
	if err != nil {
		return nil, err
	}

	if commitErr := tx.Commit(ctx); commitErr != nil {
		return nil, fmt.Errorf("committing transaction: %w", commitErr)
	}

	return moved, nil
}

// validateReparent checks that all ids and the optional parentID are owned by
// userID, and that the new parentage would not create a cycle.
func validateReparent(ctx context.Context, tx pgx.Tx, userID uuid.UUID, ids []uuid.UUID, parentID *uuid.UUID) error {
	if ownErr := validateTicketsOwned(ctx, tx, userID, ids); ownErr != nil {
		return ownErr
	}

	if parentID == nil {
		return nil
	}

	if ownErr := validateTicketsOwned(ctx, tx, userID, []uuid.UUID{*parentID}); ownErr != nil {
		return ownErr
	}

	cyclic, cycErr := reparentWouldCycle(ctx, tx, userID, *parentID, ids)
	if cycErr != nil {
		return cycErr
	}

	if cyclic {
		return ErrCycleDetected
	}

	return nil
}

// validateTicketsOwned returns ErrTicketNotOwned unless every id belongs to
// userID. Unlike reorder's ownership check it does NOT require the ticket to be
// open, so closed tickets can be reparented (matching update_ticket).
func validateTicketsOwned(ctx context.Context, tx pgx.Tx, userID uuid.UUID, ids []uuid.UUID) error {
	var count int

	err := tx.QueryRow(
		ctx,
		"SELECT COUNT(*) FROM tickets WHERE id = ANY(@ids) AND user_id = @user_id",
		pgx.NamedArgs{"ids": ids, "user_id": userID},
	).Scan(&count)
	if err != nil {
		return fmt.Errorf("validating ticket ownership: %w", err)
	}

	if count != len(ids) {
		return fmt.Errorf("%w: expected %d owned tickets, found %d", ErrTicketNotOwned, len(ids), count)
	}

	return nil
}

// reparentWouldCycle reports whether setting the parent of every id to parentID
// would create a cycle: true iff parentID, or any of its ancestors, is itself in
// ids. Because all tickets move under the same fixed target, one walk up the
// parentID chain is sufficient.
func reparentWouldCycle(ctx context.Context, tx pgx.Tx, userID, parentID uuid.UUID, ids []uuid.UUID) (bool, error) {
	var exists bool

	err := tx.QueryRow(
		ctx,
		`WITH RECURSIVE chain AS (
			SELECT id, parent_id FROM tickets WHERE id = @parent_id AND user_id = @user_id
			UNION ALL
			SELECT t.id, t.parent_id FROM tickets t JOIN chain c ON t.id = c.parent_id
		)
		SELECT EXISTS (SELECT 1 FROM chain WHERE id = ANY(@ids))`,
		pgx.NamedArgs{"parent_id": parentID, "user_id": userID, "ids": ids},
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("checking reparent cycle: %w", err)
	}

	return exists, nil
}

// applyReparent sets parent_id (nil => SQL NULL) and bumps updated_at for all ids.
func applyReparent(ctx context.Context, tx pgx.Tx, ids []uuid.UUID, parentID *uuid.UUID) error {
	_, err := tx.Exec(
		ctx,
		`UPDATE tickets SET parent_id = @parent_id, updated_at = now() WHERE id = ANY(@ids)`,
		pgx.NamedArgs{"parent_id": parentID, "ids": ids},
	)
	if err != nil {
		return fmt.Errorf("applying reparent: %w", err)
	}

	return nil
}

// fetchTickets returns the tickets with the given ids (order unspecified),
// scoped to userID.
func fetchTickets(ctx context.Context, tx pgx.Tx, userID uuid.UUID, ids []uuid.UUID) ([]Ticket, error) {
	rows, err := tx.Query(
		ctx,
		`SELECT `+ticketColumns+` FROM tickets WHERE id = ANY(@ids) AND user_id = @user_id`,
		pgx.NamedArgs{"ids": ids, "user_id": userID},
	)
	if err != nil {
		return nil, fmt.Errorf("fetching reparented tickets: %w", err)
	}

	moved, err := pgx.CollectRows(rows, pgx.RowToStructByName[Ticket])
	if err != nil {
		return nil, fmt.Errorf("collecting reparented tickets: %w", err)
	}

	return moved, nil
}

// dedupeUUIDs returns ids with duplicates removed, preserving first-seen order.
func dedupeUUIDs(ids []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]struct{}, len(ids))
	out := make([]uuid.UUID, 0, len(ids))

	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}

		seen[id] = struct{}{}
		out = append(out, id)
	}

	return out
}
