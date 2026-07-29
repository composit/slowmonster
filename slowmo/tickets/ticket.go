package tickets

import (
	"context"
	"fmt"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

// Ticket is an activity that a user can log time or amounts against
type Ticket struct {
	ParentID        *string    `json:"parent_id"`
	RecurrenceUnit  *string    `json:"recurrence_unit"`
	StartTime       *time.Time `json:"start_time"`
	DueDate         *time.Time `json:"due_date"`
	StartTimeAnchor *time.Time `json:"start_time_anchor"`
	DueDateAnchor   *time.Time `json:"due_date_anchor"`
	CompletedAt     *time.Time `json:"completed_at"`
	Order           *float64   `json:"order"`
	ClosedAt        *time.Time `json:"closed_at"`
	RecurrenceCount *int64     `json:"recurrence_count"`
	Priority        *int64     `json:"priority"`
	Description     string     `json:"description"`
	ID              string     `json:"id"`
	Notes           string     `json:"notes"`
	DaysInWeek      float32    `json:"days_in_week"`
}

// Create adds a new ticket to the user's list of tickets
func Create(ctx context.Context, c client.TicketClient, u ui.Interactor, description, parentID string) error {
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

	if _, err := c.CreateTicket(ctx, &t); err != nil {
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
func ListTickets(ctx context.Context, c client.TicketClient, u ui.Interactor) error {
	r, err := c.GetTickets(ctx)
	if err != nil {
		return fmt.Errorf("API error: %w", err)
	}

	tickets := []Ticket{}
	for _, a := range r {
		tickets = append(tickets, AToTicket(a))
	}

	for i := range tickets {
		t := &tickets[i]
		if t.ParentID != nil {
			u.Displayf("%s - %s [child of %s]\n", t.ID, t.Description, *t.ParentID)
		} else {
			u.Displayf("%s - %s\n", t.ID, t.Description)
		}
	}

	return nil
}

// AToTicket converts an API ticket into the domain Ticket type.
func AToTicket(a *api.Ticket) Ticket {
	t := Ticket{
		ID:              a.GetId(),
		Description:     a.GetDescription(),
		Notes:           a.GetNotes(),
		DaysInWeek:      float32(a.GetDaysInWeek()),
		Priority:        a.Priority,
		Order:           a.Order,
		ParentID:        a.ParentId,
		RecurrenceCount: a.RecurrenceCount,
		RecurrenceUnit:  a.RecurrenceUnit,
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

	if a.StartTimeAnchor != nil {
		sta := time.Unix(0, a.GetStartTimeAnchor())
		t.StartTimeAnchor = &sta
	}

	if a.DueDateAnchor != nil {
		dda := time.Unix(0, a.GetDueDateAnchor())
		t.DueDateAnchor = &dda
	}

	return t
}
