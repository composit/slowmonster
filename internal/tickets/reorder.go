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

// TicketReorderItem holds the priority and order to assign to a single ticket.
type TicketReorderItem struct {
	ID       uuid.UUID
	Priority int64
	Order    int64
}

// ReorderTickets atomically sets priorities and orders for the given items
// and clears priorities and orders for clearIDs, within a single transaction.
// All IDs must belong to userID and have closed_at IS NULL.
func ReorderTickets(ctx context.Context, userID uuid.UUID, items []TicketReorderItem, clearIDs []uuid.UUID) error {
	tx, err := database.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}

	defer tx.Rollback(ctx) //nolint:errcheck // rollback on committed tx is a no-op

	allIDs := make([]uuid.UUID, 0, len(items)+len(clearIDs))
	for _, item := range items {
		allIDs = append(allIDs, item.ID)
	}

	allIDs = append(allIDs, clearIDs...)

	if len(allIDs) > 0 {
		if err := validateTicketOwnership(ctx, tx, userID, allIDs); err != nil {
			return err
		}
	}

	if len(items) > 0 {
		if err := setPrioritiesAndOrders(ctx, tx, items); err != nil {
			return err
		}
	}

	if len(clearIDs) > 0 {
		if err := clearPrioritiesAndOrders(ctx, tx, clearIDs); err != nil {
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

	err := tx.QueryRow(
		ctx,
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

func setPrioritiesAndOrders(ctx context.Context, tx pgx.Tx, items []TicketReorderItem) error {
	ids := make([]uuid.UUID, len(items))
	priorities := make([]int64, len(items))
	orders := make([]int64, len(items))

	for i, item := range items {
		ids[i] = item.ID
		priorities[i] = item.Priority
		orders[i] = item.Order
	}

	_, err := tx.Exec(
		ctx,
		`UPDATE tickets SET priority = vals.priority, "order" = vals.ticket_order
		 FROM (SELECT unnest(@ids::uuid[]) AS id, unnest(@priorities::bigint[]) AS priority, unnest(@orders::bigint[]) AS ticket_order) AS vals
		 WHERE tickets.id = vals.id`,
		pgx.NamedArgs{"ids": ids, "priorities": priorities, "orders": orders},
	)
	if err != nil {
		return fmt.Errorf("setting priorities and orders: %w", err)
	}

	return nil
}

// SetTicketOrders assigns sequential order values to the given tickets,
// preserving their priorities. The position of each ID in the slice
// determines its order value (1-based).
func SetTicketOrders(ctx context.Context, userID uuid.UUID, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}

	tx, err := database.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}

	defer tx.Rollback(ctx) //nolint:errcheck // rollback on committed tx is a no-op

	if ownErr := validateTicketOwnership(ctx, tx, userID, ids); ownErr != nil {
		return ownErr
	}

	orders := make([]int64, len(ids))
	for i := range ids {
		orders[i] = int64(i + 1)
	}

	_, err = tx.Exec(
		ctx,
		`UPDATE tickets SET "order" = vals.ticket_order
		 FROM (SELECT unnest(@ids::uuid[]) AS id, unnest(@orders::bigint[]) AS ticket_order) AS vals
		 WHERE tickets.id = vals.id`,
		pgx.NamedArgs{"ids": ids, "orders": orders},
	)
	if err != nil {
		return fmt.Errorf("setting orders: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("committing transaction: %w", err)
	}

	return nil
}

func clearPrioritiesAndOrders(ctx context.Context, tx pgx.Tx, clearIDs []uuid.UUID) error {
	_, err := tx.Exec(
		ctx,
		`UPDATE tickets SET priority = NULL, "order" = NULL WHERE id = ANY(@ids)`,
		pgx.NamedArgs{"ids": clearIDs},
	)
	if err != nil {
		return fmt.Errorf("clearing priorities and orders: %w", err)
	}

	return nil
}
