package tickets

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
)

// ErrTicketNotOwned is returned when a ticket does not belong to the user or is not open.
var ErrTicketNotOwned = errors.New("ticket not owned by user or not open")

// ReorderTickets atomically sets priorities for orderedIDs (1-based by position)
// and clears priorities (NULL) for clearIDs, within a single transaction.
// All IDs must belong to userID and have closed_at IS NULL.
func ReorderTickets(ctx context.Context, userID uuid.UUID, orderedIDs, clearIDs []uuid.UUID) error {
	tx, err := database.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}

	defer tx.Rollback(ctx) //nolint:errcheck // rollback on committed tx is a no-op

	allIDs := make([]uuid.UUID, 0, len(orderedIDs)+len(clearIDs))
	allIDs = append(allIDs, orderedIDs...)
	allIDs = append(allIDs, clearIDs...)

	if len(allIDs) > 0 {
		if err := validateTicketOwnership(ctx, tx, userID, allIDs); err != nil {
			return err
		}
	}

	if len(orderedIDs) > 0 {
		if err := setPriorities(ctx, tx, orderedIDs); err != nil {
			return err
		}
	}

	if len(clearIDs) > 0 {
		if err := clearPriorities(ctx, tx, clearIDs); err != nil {
			return err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("committing transaction: %w", err)
	}

	return nil
}

func validateTicketOwnership(ctx context.Context, tx pgx.Tx, userID uuid.UUID, ids []uuid.UUID) error {
	var validCount int

	err := tx.QueryRow(ctx,
		"SELECT COUNT(*) FROM tickets WHERE id = ANY(@ids) AND user_id = @user_id AND closed_at IS NULL",
		pgx.NamedArgs{"ids": ids, "user_id": userID},
	).Scan(&validCount)
	if err != nil {
		return fmt.Errorf("validating ticket ownership: %w", err)
	}

	if validCount != len(ids) {
		return fmt.Errorf("%w: expected %d valid tickets, found %d", ErrTicketNotOwned, len(ids), validCount)
	}

	return nil
}

func setPriorities(ctx context.Context, tx pgx.Tx, orderedIDs []uuid.UUID) error {
	_, err := tx.Exec(ctx,
		`UPDATE tickets SET priority = new_priorities.priority
		 FROM (SELECT unnest(@ids::uuid[]) AS id, generate_series(1, @count) AS priority) AS new_priorities
		 WHERE tickets.id = new_priorities.id`,
		pgx.NamedArgs{"ids": orderedIDs, "count": len(orderedIDs)},
	)
	if err != nil {
		return fmt.Errorf("setting priorities: %w", err)
	}

	return nil
}

func clearPriorities(ctx context.Context, tx pgx.Tx, clearIDs []uuid.UUID) error {
	_, err := tx.Exec(ctx,
		"UPDATE tickets SET priority = NULL WHERE id = ANY(@ids)",
		pgx.NamedArgs{"ids": clearIDs},
	)
	if err != nil {
		return fmt.Errorf("clearing priorities: %w", err)
	}

	return nil
}
