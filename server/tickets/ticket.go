package tickets

import (
	"time"

	"github.com/composit/slowmo/server/database"
	"github.com/pkg/errors"
)

//Ticket is an activity that a user can log time or amounts against
type Ticket struct {
	ID          int64      `json:"id"`
	Description string     `json:"description"`
	ClosedAt    *time.Time `json:"closed_at"`
	DaysInWeek  float32    `json:"days_in_week"`
	Priority    int64      `json:"priority"`
}

//GetTicketsByUserID returns all tickets in the database associated with a user id
func GetTicketsByUserID(id int64) ([]Ticket, error) {
	t := []Ticket{}
	if err := database.DB.Select(&t, "SELECT * FROM tickets where user_id = ?", id); err != nil {
		return []Ticket{}, errors.Wrap(err, "error fetching tickets by user id")
	}

	return t, nil
}
