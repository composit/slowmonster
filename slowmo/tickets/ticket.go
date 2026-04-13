package tickets

import (
	"fmt"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

// Ticket is an activity that a user can log time or amounts against
type Ticket struct {
	ClosedAt    *time.Time `json:"closed_at"`
	CompletedAt *time.Time `json:"completed_at"`
	StartTime   *time.Time `json:"start_time"`
	DueDate     *time.Time `json:"due_date"`
	ParentID    *string    `json:"parent_id"`
	Description string     `json:"description"`
	Notes       string     `json:"notes"`
	ID          string     `json:"id"`
	Priority    *int64     `json:"priority"`
	Order       *float64   `json:"order"`
	DaysInWeek  float32    `json:"days_in_week"`
}

// Create adds a new ticket to the user's list of tickets
func Create(c client.TicketClient, u ui.Interactor, description string, parentID string) error {
	if description == "" {
		var err error

		description, err = getDescription(u)
		if err != nil {
			return fmt.Errorf("failed to get description: %w", err)
		}
	}

	t := api.Ticket{
		Description: description,
	}

	if parentID != "" {
		t.ParentId = &parentID
	}

	if err := c.CreateTicket(&t); err != nil {
		return fmt.Errorf("API error: %w", err)
	}

	u.Displayf("Ticket created: %s\n", description)

	return nil
}

func getDescription(u ui.Interactor) (string, error) {
	u.Display("Description, please: ")

	result, err := u.Read()
	if err != nil {
		return "", fmt.Errorf("failed to read description: %w", err)
	}

	return result, nil
}

// ListTickets displays the tickets assigned to a user
func ListTickets(c client.TicketClient, u ui.Interactor) error {
	r, err := c.GetTickets()
	if err != nil {
		return fmt.Errorf("API error: %w", err)
	}

	tickets := []Ticket{}
	for _, a := range r {
		tickets = append(tickets, AToTicket(a))
	}

	for _, t := range tickets {
		if t.ParentID != nil {
			u.Displayf("%s - %s [child of %s]\n", t.ID, t.Description, *t.ParentID)
		} else {
			u.Displayf("%s - %s\n", t.ID, t.Description)
		}
	}

	return nil
}

func AToTicket(a *api.Ticket) Ticket {
	t := Ticket{
		ID:          a.GetId(),
		Description: a.GetDescription(),
		Notes:       a.GetNotes(),
		DaysInWeek:  float32(a.GetDaysInWeek()),
		Priority:    a.Priority,
		Order:       a.Order,
		ParentID:    a.ParentId,
	}

	if a.ClosedAt != nil {
		c := time.Unix(0, a.GetClosedAt())
		t.ClosedAt = &c
	}

	if a.CompletedAt != nil {
		c := time.Unix(0, a.GetCompletedAt())
		t.CompletedAt = &c
	}

	if a.StartTime != nil {
		st := time.Unix(0, a.GetStartTime())
		t.StartTime = &st
	}

	if a.DueDate != nil {
		dd := time.Unix(0, a.GetDueDate())
		t.DueDate = &dd
	}

	return t
}
