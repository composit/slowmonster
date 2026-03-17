// Package tickets provides ticket, time, and amount management.
package tickets

import (
	"log/slog"
	"strings"
	"time"

	"github.com/pkg/errors"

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

// AmountQuery defines the parameters for listing times.
type AmountQuery struct {
	AmountedAfter  *time.Time `db:"amounted_after"`
	AmountedBefore *time.Time `db:"amounted_before"`
	UserID         int64      `db:"user_id"`
}

// GetAmountsByUserID returns all amounts in the database associated with a user id.
func GetAmountsByUserID(userID int64, query *AmountQuery) ([]Amount, error) {
	query.UserID = userID

	queryParts := []string{"SELECT amounts.id, amounts.user_id, ticket_id, description, amount, amounted_at FROM amounts LEFT OUTER JOIN tickets ON amounts.ticket_id = tickets.id where amounts.user_id = :user_id"}

	if query.AmountedAfter != nil {
		queryParts = append(queryParts, "amounted_at >= :amounted_after")
	}

	if query.AmountedBefore != nil {
		queryParts = append(queryParts, "amounted_at < :amounted_before")
	}

	queryStr := strings.Join(queryParts, " AND ")

	stmt, err := database.DB.PrepareNamed(queryStr)
	if err != nil {
		return []Amount{}, errors.Wrap(err, "failed to create the amount lister named statement")
	}

	amounts := []Amount{}

	if selectErr := stmt.Select(&amounts, query); selectErr != nil {
		return []Amount{}, errors.Wrap(selectErr, "error fetching amounts by user id")
	}

	return amounts, nil
}

// CreateAmount adds a new amount record to the database.
func CreateAmount(userID int64, amount *Amount) (*Amount, error) {
	amount.UserID = userID

	if err := amountInserter.Get(&amount.ID, amount); err != nil {
		return &Amount{}, errors.Wrap(err, "failed to insert new amount record")
	}

	return amount, nil
}

// UpdateAmount updates a amount record in the database.
func UpdateAmount(userID int64, amount *Amount) (*Amount, error) {
	// ensures users can only find and return values from their own amounts
	amount.UserID = userID

	var oldAmount Amount
	if err := amountFinder.Get(&oldAmount, amount); err != nil {
		return &Amount{}, errors.Wrap(err, "failed to find amount record to update")
	}

	// it would be more efficient to update the amount in one query by building up the
	// sql query string, but this seems more straightforward, returning the full updated
	// amount object
	newAmount := mergeAmount(&oldAmount, amount)

	// ensures users can only update their own amounts
	newAmount.UserID = userID

	res, err := amountUpdater.Exec(newAmount)
	if err != nil {
		return &Amount{}, errors.Wrap(err, "failed to update amount record")
	}

	slog.Debug("amount update result", "result", res)

	return newAmount, nil
}

func mergeAmount(old, updated *Amount) *Amount {
	if updated.AmountedAt != nil {
		old.AmountedAt = updated.AmountedAt
	}

	old.Amount = updated.Amount

	return old
}
