package tickets_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/testhelper"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

var errClosedBoom = errors.New("boom")

// closedTicketClient is a test double for client.ClosedTicketClient that
// records the bounds it was handed.
type closedTicketClient struct {
	err     error
	since   *time.Time
	until   *time.Time
	tickets []*api.Ticket
	called  bool
}

func (c *closedTicketClient) GetClosedTickets(_ context.Context, since, until *time.Time) ([]*api.Ticket, error) {
	c.called = true
	c.since = since
	c.until = until

	return c.tickets, c.err
}

func TestListClosedTicketsForwardsBounds(t *testing.T) {
	t.Parallel()

	c := &closedTicketClient{}
	u := testhelper.NewReturner()
	since := time.Date(2026, 8, 2, 12, 0, 0, 0, time.UTC)
	until := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)

	if err := tickets.ListClosedTickets(t.Context(), c, u, &since, &until); err != nil {
		t.Fatalf("ListClosedTickets() error = %v", err)
	}

	if !c.called {
		t.Fatal("GetClosedTickets was not called")
	}

	if c.since == nil || !c.since.Equal(since) {
		t.Errorf("since = %v, want %v", c.since, since)
	}

	if c.until == nil || !c.until.Equal(until) {
		t.Errorf("until = %v, want %v", c.until, until)
	}
}

func TestListClosedTicketsNilUntil(t *testing.T) {
	t.Parallel()

	c := &closedTicketClient{}
	u := testhelper.NewReturner()
	since := time.Date(2026, 8, 2, 12, 0, 0, 0, time.UTC)

	if err := tickets.ListClosedTickets(t.Context(), c, u, &since, nil); err != nil {
		t.Fatalf("ListClosedTickets() error = %v", err)
	}

	if c.until != nil {
		t.Errorf("until = %v, want nil", c.until)
	}
}

// TestListClosedTicketsPreservesServerOrder checks that the display does not
// re-sort: the server already returns closed_at DESC.
func TestListClosedTicketsPreservesServerOrder(t *testing.T) {
	t.Parallel()

	base := time.Date(2026, 8, 3, 9, 0, 0, 0, time.UTC)
	newest := base.UnixNano()
	middle := base.Add(-time.Hour).UnixNano()
	oldest := base.Add(-2 * time.Hour).UnixNano()

	c := &closedTicketClient{tickets: []*api.Ticket{
		{Id: "1", Description: "newest", ClosedAt: &newest},
		{Id: "2", Description: "middle", ClosedAt: &middle},
		{Id: "3", Description: "oldest", ClosedAt: &oldest},
	}}
	u := testhelper.NewReturner()
	since := base.Add(-24 * time.Hour)

	if err := tickets.ListClosedTickets(t.Context(), c, u, &since, nil); err != nil {
		t.Fatalf("ListClosedTickets() error = %v", err)
	}

	out := u.Output()

	nPos, mPos, oPos := strings.Index(out, "newest"), strings.Index(out, "middle"), strings.Index(out, "oldest")
	if nPos == -1 || mPos == -1 || oPos == -1 {
		t.Fatalf("output missing entries; got %q", out)
	}

	if nPos >= mPos || mPos >= oPos {
		t.Errorf("output not in server order; got %q", out)
	}
}

func TestListClosedTicketsRendersClosedAt(t *testing.T) {
	t.Parallel()

	closedAt := time.Date(2026, 8, 3, 9, 30, 0, 0, time.UTC).UnixNano()
	c := &closedTicketClient{tickets: []*api.Ticket{
		{Id: "abc", Description: "finish the thing", ClosedAt: &closedAt},
	}}
	u := testhelper.NewReturner()
	since := time.Date(2026, 8, 2, 9, 0, 0, 0, time.UTC)

	if err := tickets.ListClosedTickets(t.Context(), c, u, &since, nil); err != nil {
		t.Fatalf("ListClosedTickets() error = %v", err)
	}

	out := u.Output()

	if !strings.Contains(out, "abc - finish the thing") {
		t.Errorf("output missing id and description; got %q", out)
	}

	// DateTimeStr always includes the date, unlike TimeStr.
	if !strings.Contains(out, "Closed: Mon, Aug 3, 2026, at 09:30:00 AM") {
		t.Errorf("output missing formatted closed_at; got %q", out)
	}
}

func TestListClosedTicketsRendersChildOf(t *testing.T) {
	t.Parallel()

	closedAt := time.Date(2026, 8, 3, 9, 30, 0, 0, time.UTC).UnixNano()
	parentID := "parent-id"
	c := &closedTicketClient{tickets: []*api.Ticket{
		{Id: "kid", Description: "subtask", ClosedAt: &closedAt, ParentId: &parentID},
	}}
	u := testhelper.NewReturner()
	since := time.Date(2026, 8, 2, 9, 0, 0, 0, time.UTC)

	if err := tickets.ListClosedTickets(t.Context(), c, u, &since, nil); err != nil {
		t.Fatalf("ListClosedTickets() error = %v", err)
	}

	if out := u.Output(); !strings.Contains(out, "[child of parent-id]") {
		t.Errorf("output missing parent marker; got %q", out)
	}
}

func TestListClosedTicketsEmpty(t *testing.T) {
	t.Parallel()

	c := &closedTicketClient{}
	u := testhelper.NewReturner()
	since := time.Date(2026, 8, 2, 12, 0, 0, 0, time.UTC)

	if err := tickets.ListClosedTickets(t.Context(), c, u, &since, nil); err != nil {
		t.Fatalf("ListClosedTickets() error = %v", err)
	}

	if out := u.Output(); !strings.Contains(out, "No tickets closed in that range.") {
		t.Errorf("output missing empty-range message; got %q", out)
	}
}

func TestListClosedTicketsAPIError(t *testing.T) {
	t.Parallel()

	c := &closedTicketClient{err: errClosedBoom}
	u := testhelper.NewReturner()
	since := time.Date(2026, 8, 2, 12, 0, 0, 0, time.UTC)

	err := tickets.ListClosedTickets(t.Context(), c, u, &since, nil)
	if err == nil {
		t.Fatal("ListClosedTickets() error = nil, want error")
	}

	if !errors.Is(err, errClosedBoom) {
		t.Errorf("error %v does not wrap %v", err, errClosedBoom)
	}
}
