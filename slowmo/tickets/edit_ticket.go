package tickets

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/display"
)

// EditableTime is the YAML representation of a time entry for the combined edit.
type EditableTime struct {
	ID        string `yaml:"id,omitempty"`
	StartedAt string `yaml:"started_at"`
	EndedAt   string `yaml:"ended_at"`
}

// EditableAmount is the YAML representation of an amount entry for the combined edit.
type EditableAmount struct {
	ID         string  `yaml:"id,omitempty"`
	Amount     float64 `yaml:"amount"`
	AmountedAt string  `yaml:"amounted_at"`
}

var (
	// ErrTicketNotFound is returned when a ticket ID does not match any ticket.
	ErrTicketNotFound = errors.New("ticket not found")
)

func findTicket(c client.TicketClient, ticketID string) (*api.Ticket, error) {
	allTickets, err := c.GetTickets()
	if err != nil {
		return nil, fmt.Errorf("fetching tickets: %w", err)
	}

	return findTicketInList(allTickets, ticketID)
}

func findTicketInList(tickets []*api.Ticket, ticketID string) (*api.Ticket, error) {
	for _, t := range tickets {
		if t.GetId() == ticketID {
			return t, nil
		}
	}

	return nil, fmt.Errorf("%w: %s", ErrTicketNotFound, ticketID)
}

func FindChildren(tickets []*api.Ticket, parentID string) []*api.Ticket {
	var children []*api.Ticket

	for _, t := range tickets {
		if t.ParentId != nil && *t.ParentId == parentID {
			children = append(children, t)
		}
	}

	return children
}

func ConvertEditableTimes(ets []EditableTime, ticketID string, loc *time.Location) ([]Time, error) {
	times := make([]Time, 0, len(ets))

	for _, et := range ets {
		t := Time{
			ID:       et.ID,
			TicketID: ticketID,
		}

		var err error

		t.StartedAt, err = ParseOptionalTime(strings.TrimSpace(et.StartedAt), loc)
		if err != nil {
			return nil, fmt.Errorf("invalid started_at %q: %w", et.StartedAt, err)
		}

		t.EndedAt, err = ParseOptionalTime(strings.TrimSpace(et.EndedAt), loc)
		if err != nil {
			return nil, fmt.Errorf("invalid ended_at %q: %w", et.EndedAt, err)
		}

		times = append(times, t)
	}

	return times, nil
}

func ConvertEditableAmounts(eas []EditableAmount, ticketID string, loc *time.Location) ([]Amount, error) {
	amounts := make([]Amount, 0, len(eas))

	for _, ea := range eas {
		a := Amount{
			ID:       ea.ID,
			TicketID: ticketID,
			Amount:   ea.Amount,
		}

		t, err := ParseOptionalTime(strings.TrimSpace(ea.AmountedAt), loc)
		if err != nil {
			return nil, fmt.Errorf("invalid amounted_at %q: %w", ea.AmountedAt, err)
		}

		if t != nil {
			a.AmountedAt = *t
		}

		amounts = append(amounts, a)
	}

	return amounts, nil
}

func TimesToEditable(times []Time, loc *time.Location) []EditableTime {
	et := make([]EditableTime, 0, len(times))

	for _, t := range times {
		et = append(et, EditableTime{
			ID:        t.ID,
			StartedAt: display.EditTimeStr(t.StartedAt, loc),
			EndedAt:   display.EditTimeStr(t.EndedAt, loc),
		})
	}

	return et
}

func AmountsToEditable(amounts []Amount, loc *time.Location) []EditableAmount {
	ea := make([]EditableAmount, 0, len(amounts))

	for _, a := range amounts {
		ea = append(ea, EditableAmount{
			ID:         a.ID,
			Amount:     a.Amount,
			AmountedAt: display.EditTimeStr(&a.AmountedAt, loc),
		})
	}

	return ea
}

func ParseOptionalTime(s string, loc *time.Location) (*time.Time, error) {
	if s == "" {
		return nil, nil
	}

	t, err := time.ParseInLocation(display.EditFormat, s, loc)
	if err != nil {
		return nil, err
	}

	t = t.UTC()

	return &t, nil
}

func OptionalTimeStr(t *time.Time, loc *time.Location) string {
	if t == nil || t.IsZero() {
		return ""
	}

	return t.In(loc).Format(display.EditFormat)
}
