// Package tickets provides ticket, time, and amount management.
package tickets

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
)

// Amount represents an amount logged against a ticket.
type Amount struct {
	AmountedAt  *time.Time `db:"amounted_at" json:"amounted_at"`
	Description string     `db:"description" json:"description"`
	Amount      float64    `db:"amount" json:"amount"`
	ID          int64      `db:"id" json:"id"`
	UserID      int64      `db:"user_id" json:"user_id"`
	TicketID    int64      `db:"ticket_id" json:"ticket_id"`
}

// AmountQuery defines the parameters for listing amounts.
type AmountQuery struct {
	AmountedAfter  *time.Time
	AmountedBefore *time.Time
	UserID         int64
}

// GetAmountsByUserID returns all amounts in the database associated with a user id.
func GetAmountsByUserID(ctx context.Context, userID int64, query *AmountQuery) ([]Amount, error) {
	queryStr := "SELECT amounts.id, amounts.user_id, ticket_id, description, amount, amounted_at FROM amounts LEFT OUTER JOIN tickets ON amounts.ticket_id = tickets.id WHERE amounts.user_id = @user_id"

	args := pgx.NamedArgs{"user_id": userID}

	if query.AmountedAfter != nil {
		queryStr += " AND amounted_at >= @amounted_after"
		args["amounted_after"] = query.AmountedAfter
	}

	if query.AmountedBefore != nil {
		queryStr += " AND amounted_at < @amounted_before"
		args["amounted_before"] = query.AmountedBefore
	}

	rows, err := database.Pool.Query(ctx, queryStr, args)
	if err != nil {
		return []Amount{}, fmt.Errorf("error fetching amounts by user id: %w", err)
	}

	amounts, err := pgx.CollectRows(rows, pgx.RowToStructByName[Amount])
	if err != nil {
		return []Amount{}, fmt.Errorf("error collecting amount rows: %w", err)
	}

	return amounts, nil
}

// CreateAmount adds a new amount record to the database.
func CreateAmount(ctx context.Context, userID int64, amount *Amount) (*Amount, error) {
	amount.UserID = userID

	err := database.Pool.QueryRow(ctx,
		"INSERT INTO amounts (user_id, ticket_id, amount, amounted_at) VALUES (@user_id, @ticket_id, @amount, @amounted_at) RETURNING id",
		pgx.NamedArgs{
			"user_id":     amount.UserID,
			"ticket_id":   amount.TicketID,
			"amount":      amount.Amount,
			"amounted_at": amount.AmountedAt,
		},
	).Scan(&amount.ID)
	if err != nil {
		return &Amount{}, fmt.Errorf("failed to insert new amount record: %w", err)
	}

	return amount, nil
}

// UpdateAmount updates an amount record in the database.
//
//nolint:dupl // UpdateAmount and UpdateTime share a pattern but operate on different types and queries
func UpdateAmount(ctx context.Context, userID int64, amount *Amount) (*Amount, error) {
	// ensures users can only find and return values from their own amounts
	amount.UserID = userID

	rows, err := database.Pool.Query(ctx,
		"SELECT id, user_id, ticket_id, amount, amounted_at FROM amounts WHERE id = @id AND user_id = @user_id",
		pgx.NamedArgs{
			"id":      amount.ID,
			"user_id": amount.UserID,
		})
	if err != nil {
		return &Amount{}, fmt.Errorf("failed to find amount record to update: %w", err)
	}

	oldAmount, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[Amount])
	if err != nil {
		return &Amount{}, fmt.Errorf("failed to find amount record to update: %w", err)
	}

	// it would be more efficient to update the amount in one query by building up the
	// sql query string, but this seems more straightforward, returning the full updated
	// amount object
	newAmount := mergeAmount(&oldAmount, amount)

	// ensures users can only update their own amounts
	newAmount.UserID = userID

	res, err := database.Pool.Exec(ctx,
		"UPDATE amounts SET amount = @amount, amounted_at = @amounted_at WHERE user_id = @user_id AND id = @id",
		pgx.NamedArgs{
			"amount":      newAmount.Amount,
			"amounted_at": newAmount.AmountedAt,
			"user_id":     newAmount.UserID,
			"id":          newAmount.ID,
		})
	if err != nil {
		return &Amount{}, fmt.Errorf("failed to update amount record: %w", err)
	}

	slog.DebugContext(ctx, "amount update result", "result", res.String())

	return newAmount, nil
}

func mergeAmount(old, updated *Amount) *Amount {
	if updated.AmountedAt != nil {
		old.AmountedAt = updated.AmountedAt
	}

	old.Amount = updated.Amount

	return old
}
