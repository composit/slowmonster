package tickets

import (
	"time"

	"github.com/pkg/errors"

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
func GetTicketsByUserID(id int64) ([]Ticket, error) {
	tickets := []Ticket{}

	if err := database.DB.Select(&tickets, "SELECT id, user_id, description, closed_at, days_in_week, priority FROM tickets where user_id = $1", id); err != nil {
		return []Ticket{}, errors.Wrap(err, "error fetching tickets by user id")
	}

	return tickets, nil
}

// CreateTicket adds a ticket record to the database.
func CreateTicket(userID int64, ticket *Ticket) (*Ticket, error) {
	ticket.UserID = userID

	if err := ticketInserter.Get(&ticket.ID, ticket); err != nil {
		return &Ticket{}, errors.Wrap(err, "failed to insert new ticket record")
	}

	return ticket, nil
}
