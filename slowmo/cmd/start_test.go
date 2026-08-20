package cmd //nolint:testpackage // tests need access to unexported helpers

import (
	"context"
	"strings"
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/testhelper"
)

type fakePickTicketClient struct {
	err     error
	tickets []*api.Ticket
}

func (f *fakePickTicketClient) GetTickets(_ context.Context) ([]*api.Ticket, error) {
	return f.tickets, f.err
}

func (f *fakePickTicketClient) CreateTicket(_ context.Context, t *api.Ticket) (*api.Ticket, error) {
	return t, nil
}

func (f *fakePickTicketClient) UpdateTicket(_ context.Context, t *api.Ticket) (*api.Ticket, error) {
	return t, nil
}

func (f *fakePickTicketClient) DeleteTicket(context.Context, *api.Ticket) error { return nil }

func (f *fakePickTicketClient) ReorderTickets(context.Context, []client.TicketOrder, []string) error {
	return nil
}

// TestPickTicketExcludesClosed verifies that only non-closed tickets are
// offered for selection.
func TestPickTicketExcludesClosed(t *testing.T) {
	t.Parallel()

	closedAt := int64(1743400000000000000)
	openA := &api.Ticket{Id: "00000000-0000-0000-0000-00000000000a", Description: "Open A"}
	openB := &api.Ticket{Id: "00000000-0000-0000-0000-00000000000b", Description: "Open B"}
	closedC := &api.Ticket{
		Id:          "00000000-0000-0000-0000-00000000000c",
		Description: "Closed C",
		ClosedAt:    &closedAt,
	}

	tc := &fakePickTicketClient{tickets: []*api.Ticket{openA, closedC, openB}}

	u := testhelper.NewReturner()
	u.SetSelect(openA.GetId()+" - Open A", nil)

	got, err := pickTicket(t.Context(), tc, u)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got != openA.GetId() {
		t.Errorf("selected id: got %q want %q", got, openA.GetId())
	}

	shown := u.SelectShown()
	if len(shown) != 1 {
		t.Fatalf("expected Select called once, got %d calls", len(shown))
	}

	if len(shown[0]) != 2 {
		t.Errorf("expected 2 open tickets offered, got %d: %v", len(shown[0]), shown[0])
	}

	for _, label := range shown[0] {
		if strings.Contains(label, "Closed C") || strings.Contains(label, closedC.GetId()) {
			t.Errorf("closed ticket offered for selection: %q", label)
		}
	}
}

// TestPickTicketAutoSelectsSoleOpen verifies that when exactly one open ticket
// remains after filtering out closed ones, it is auto-selected without a prompt.
func TestPickTicketAutoSelectsSoleOpen(t *testing.T) {
	t.Parallel()

	closedAt := int64(1743400000000000000)
	open := &api.Ticket{Id: "00000000-0000-0000-0000-00000000000a", Description: "The only open"}
	closed := &api.Ticket{
		Id:          "00000000-0000-0000-0000-00000000000c",
		Description: "Closed",
		ClosedAt:    &closedAt,
	}

	tc := &fakePickTicketClient{tickets: []*api.Ticket{open, closed}}

	u := testhelper.NewReturner()

	got, err := pickTicket(t.Context(), tc, u)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got != open.GetId() {
		t.Errorf("selected id: got %q want %q", got, open.GetId())
	}

	if len(u.SelectShown()) != 0 {
		t.Errorf("expected auto-select without a Select prompt, got %d prompts", len(u.SelectShown()))
	}
}
