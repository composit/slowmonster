package tickets

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
)

// ErrCycleDetected is returned when setting a parent would create a cycle in the ticket hierarchy.
var ErrCycleDetected = errors.New("setting this parent would create a cycle")

// Ticket is an activity that a user can log time or amounts against.
type Ticket struct {
	ClosedAt    *time.Time `db:"closed_at" json:"closed_at"`
	StartTime   *time.Time `db:"start_time" json:"start_time"`
	DueDate     *time.Time `db:"due_date" json:"due_date"`
	ParentID    *int64     `db:"parent_id" json:"parent_id"`
	Description string     `db:"description" json:"description"`
	ID          int64      `db:"id" json:"id"`
	UserID      int64      `db:"user_id" json:"user_id"`
	Priority    int64      `db:"priority" json:"priority"`
	DaysInWeek  float32    `db:"days_in_week" json:"days_in_week"`
}

// GetTicketsByUserID returns all tickets in the database associated with a user id.
func GetTicketsByUserID(ctx context.Context, id int64) ([]Ticket, error) {
	rows, err := database.Pool.Query(ctx,
		"SELECT id, user_id, description, closed_at, days_in_week, priority, parent_id, start_time, due_date FROM tickets WHERE user_id = @user_id",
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

	if ticket.ParentID != nil && ticket.ID != 0 {
		isCycle, err := isAncestor(ctx, ticket.ID, *ticket.ParentID)
		if err != nil {
			return &Ticket{}, fmt.Errorf("checking for cycles: %w", err)
		}

		if isCycle {
			return &Ticket{}, ErrCycleDetected
		}
	}

	err := database.Pool.QueryRow(ctx,
		"INSERT INTO tickets (user_id, description, closed_at, days_in_week, priority, parent_id, start_time, due_date) VALUES (@user_id, @description, @closed_at, @days_in_week, @priority, @parent_id, @start_time, @due_date) RETURNING id",
		pgx.NamedArgs{
			"user_id":      ticket.UserID,
			"description":  ticket.Description,
			"closed_at":    ticket.ClosedAt,
			"days_in_week": ticket.DaysInWeek,
			"priority":     ticket.Priority,
			"parent_id":    ticket.ParentID,
			"start_time":   ticket.StartTime,
			"due_date":     ticket.DueDate,
		},
	).Scan(&ticket.ID)
	if err != nil {
		return &Ticket{}, fmt.Errorf("failed to insert new ticket record: %w", err)
	}

	return ticket, nil
}

// isAncestor checks whether ticketID appears in the ancestor chain starting from startID.
// Returns true if setting startID as a parent of ticketID would create a cycle.
func isAncestor(ctx context.Context, ticketID, startID int64) (bool, error) {
	var exists bool

	err := database.Pool.QueryRow(ctx,
		`WITH RECURSIVE ancestors AS (
			SELECT id, parent_id FROM tickets WHERE id = @start_id
			UNION ALL
			SELECT t.id, t.parent_id FROM tickets t JOIN ancestors a ON t.id = a.parent_id
		)
		SELECT EXISTS (SELECT 1 FROM ancestors WHERE id = @ticket_id)`,
		pgx.NamedArgs{
			"start_id":  startID,
			"ticket_id": ticketID,
		},
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("checking ancestor chain: %w", err)
	}

	return exists, nil
}
