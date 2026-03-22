package tickets

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
)

// Ticket is an activity that a user can log time or amounts against.
type Ticket struct {
	ClosedAt    *time.Time `db:"closed_at" json:"closed_at"`
	Description string     `db:"description" json:"description"`
	ID          int64      `db:"id" json:"id"`
	UserID      int64      `db:"user_id" json:"user_id"`
	Priority    int64      `db:"priority" json:"priority"`
	DaysInWeek  float32    `db:"days_in_week" json:"days_in_week"`
}

// GetTicketsByUserID returns all tickets in the database associated with a user id.
func GetTicketsByUserID(ctx context.Context, id int64) ([]Ticket, error) {
	rows, err := database.Pool.Query(ctx,
		"SELECT id, user_id, description, closed_at, days_in_week, priority FROM tickets WHERE user_id = @user_id",
		pgx.NamedArgs{"user_id": id})
	if err != nil {
		return []Ticket{}, fmt.Errorf("error fetching tickets by user id: %w", err)
	}

	tickets, err := pgx.CollectRows(rows, pgx.RowToStructByName[Ticket])
	if err != nil {
		return []Ticket{}, fmt.Errorf("error collecting ticket rows: %w", err)
	}

	return tickets, nil
}

// CreateTicket adds a ticket record to the database.
func CreateTicket(ctx context.Context, userID int64, ticket *Ticket) (*Ticket, error) {
	ticket.UserID = userID

	err := database.Pool.QueryRow(ctx,
		"INSERT INTO tickets (user_id, description, closed_at, days_in_week, priority) VALUES (@user_id, @description, @closed_at, @days_in_week, @priority) RETURNING id",
		pgx.NamedArgs{
			"user_id":      ticket.UserID,
			"description":  ticket.Description,
			"closed_at":    ticket.ClosedAt,
			"days_in_week": ticket.DaysInWeek,
			"priority":     ticket.Priority,
		},
	).Scan(&ticket.ID)
	if err != nil {
		return &Ticket{}, fmt.Errorf("failed to insert new ticket record: %w", err)
	}

	return ticket, nil
}
