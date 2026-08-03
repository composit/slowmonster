package tickets

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/display"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

// Time is a block of time assigned to a ticket.
type Time struct {
	StartedAt   *time.Time `json:"started_at,omitempty"`
	EndedAt     *time.Time `json:"ended_at,omitempty"`
	Description string     `json:"ticket_description,omitempty"`
	ID          string     `json:"id,omitempty"`
	TicketID    string     `json:"ticket_id,omitempty"`
}

// Start creates a new time with a StartedAt value of the current time.
func Start(ctx context.Context, c client.TimeClient, u ui.Interactor, ticketID string, t *time.Time) error {
	tm := api.Time{
		TicketId:  ticketID,
		StartedAt: t.UnixNano(),
	}

	if err := c.CreateTime(ctx, &tm); err != nil {
		return fmt.Errorf("API error: %w", err)
	}

	u.Displayf("Ticket started at %s\n", display.TimeStr(t, u.Location()))

	return nil
}

// Stop sets a time's EndedAt value to the current time.
func Stop(ctx context.Context, c client.TimeClient, u ui.Interactor, timeID string, t *time.Time) error {
	tm := api.Time{
		Id:      timeID,
		EndedAt: t.UnixNano(),
	}

	if err := c.UpdateTime(ctx, &tm); err != nil {
		return fmt.Errorf("failed updating time: %w", err)
	}

	u.Displayf("Time stopped at %s\n", display.TimeStr(t, u.Location()))

	return nil
}

// ListTimes lists the open times (without end time) associated with a user.
func ListTimes(ctx context.Context, c client.TimeClient, u ui.Interactor) error {
	//nolint:godox // known improvement
	// TODO indicate if you are querying for times with _any_ end time or _no_ end time
	q := api.TimeQuery{
		OmitEnded: true,
	}

	r, err := c.GetTimes(ctx, &q)
	if err != nil {
		return fmt.Errorf("API error: %w", err)
	}

	times := []Time{}
	for _, a := range r {
		times = append(times, AToTime(a))
	}

	for _, t := range times {
		u.Displayf("%s - %s - %s\n", t.ID, t.TicketID, t.Description)

		if t.StartedAt != nil {
			u.Displayf("Started: %s\n", display.TimeStr(t.StartedAt, u.Location()))
		}

		if t.EndedAt != nil {
			u.Displayf("Ended: %s\n", display.TimeStr(t.EndedAt, u.Location()))
		}
	}

	return nil
}

// ListTimesRange lists times started within [since, until), newest first.
// A nil bound leaves that side of the range open.
func ListTimesRange(ctx context.Context, c client.TimeClient, u ui.Interactor, since, until *time.Time) error {
	q := api.TimeQuery{}

	if since != nil {
		q.StartedAfter = since.UnixNano()
	}

	if until != nil {
		q.StartedBefore = until.UnixNano()
	}

	r, err := c.GetTimes(ctx, &q)
	if err != nil {
		return fmt.Errorf("API error: %w", err)
	}

	times := make([]Time, 0, len(r))
	for _, a := range r {
		times = append(times, AToTime(a))
	}

	slices.SortFunc(times, func(a, b Time) int {
		return cmp.Compare(startedNano(b), startedNano(a))
	})

	for _, t := range times {
		renderTimeEntry(u, t)
	}

	return nil
}

// startedNano orders times by start; entries with no start sort last (descending).
func startedNano(t Time) int64 {
	if t.StartedAt == nil {
		return math.MinInt64
	}

	return t.StartedAt.UnixNano()
}

func renderTimeEntry(u ui.Interactor, t Time) {
	u.Displayf("%s\n", t.Description)

	if t.StartedAt != nil {
		u.Displayf("Started: %s\n", display.TimeStr(t.StartedAt, u.Location()))
	}

	switch {
	case t.EndedAt != nil && t.StartedAt != nil:
		u.Displayf("Ended: %s (%s)\n", display.TimeStr(t.EndedAt, u.Location()), t.EndedAt.Sub(*t.StartedAt).Round(time.Second))
	case t.EndedAt != nil:
		u.Displayf("Ended: %s\n", display.TimeStr(t.EndedAt, u.Location()))
	default:
		u.Displayln("(running)")
	}

	u.Displayln()
}

// AToTime converts an API time into the domain Time type.
func AToTime(a *api.Time) Time {
	t := Time{
		ID:          a.GetId(),
		TicketID:    a.GetTicketId(),
		Description: a.GetDescription(),
	}

	if a.GetStartedAt() > 0 {
		s := time.Unix(0, a.GetStartedAt())
		t.StartedAt = &s
	}

	if a.GetEndedAt() > 0 {
		e := time.Unix(0, a.GetEndedAt())
		t.EndedAt = &e
	}

	return t
}

func timeToA(t Time) *api.Time {
	a := &api.Time{
		Id:          t.ID,
		TicketId:    t.TicketID,
		Description: t.Description,
		StartedAt:   0,
		EndedAt:     0,
	}

	if t.StartedAt != nil {
		a.StartedAt = t.StartedAt.UnixNano()
	}

	if t.EndedAt != nil {
		a.EndedAt = t.EndedAt.UnixNano()
	}

	return a
}
