package sync //nolint:testpackage // tests need access to package internals

import (
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
)

type mockPushClient struct {
	created []*api.Ticket
	updated []*api.Ticket
}

func (m *mockPushClient) GetTickets() ([]*api.Ticket, error) { return nil, nil }
func (m *mockPushClient) CreateTicket(t *api.Ticket) error {
	m.created = append(m.created, t)

	return nil
}

func (m *mockPushClient) UpdateTicket(t *api.Ticket) error {
	m.updated = append(m.updated, t)

	return nil
}
func (m *mockPushClient) DeleteTicket(*api.Ticket) error                      { return nil }
func (m *mockPushClient) ReorderTickets([]client.TicketOrder, []string) error { return nil }

func (m *mockPushClient) GetTimes(*api.TimeQuery) ([]*api.Time, error) { return nil, nil }
func (m *mockPushClient) CreateTime(*api.Time) error                   { return nil }
func (m *mockPushClient) UpdateTime(*api.Time) error                   { return nil }
func (m *mockPushClient) DeleteTime(*api.Time) error                   { return nil }

func (m *mockPushClient) GetAmounts(*api.AmountQuery) ([]*api.Amount, error) { return nil, nil }
func (m *mockPushClient) CreateAmount(*api.Amount) error                     { return nil }
func (m *mockPushClient) UpdateAmount(*api.Amount) error                     { return nil }
func (m *mockPushClient) DeleteAmount(*api.Amount) error                     { return nil }

// TestPushChildChangesClosedChildNotResurrected reproduces the ghost-ticket bug:
// when a parent's child_tickets references a child that has been closed on the
// server since the last pull, pushing the parent must not create a brand-new
// ticket whose description is the closed child's short ID.
func TestPushChildChangesClosedChildNotResurrected(t *testing.T) {
	t.Parallel()

	parentID := "019632ab-0000-7000-8000-000000000001"
	closedID := "019632ab-0000-7000-8000-00005a232911" // short ID 5a232911
	openID := "019632ab-0000-7000-8000-000022316514"   // short ID 22316514

	closedAt := int64(1000)
	openOrder := float64(1)

	allTickets := []*api.Ticket{
		{Id: parentID, Description: "parent"},
		{
			Id:          closedID,
			Description: "closed child real description",
			ParentId:    &parentID,
			ClosedAt:    &closedAt,
		},
		{
			Id:          openID,
			Description: "open child",
			ParentId:    &parentID,
			Order:       &openOrder,
		},
	}

	state := &State{Tickets: map[string]TicketState{
		"5a232911": {FullID: closedID},
		"22316514": {FullID: openID},
	}}

	ft := &FileTicket{
		ChildTickets: []string{
			"./5a232911/ticket.slowmo.yaml - closed child real description",
			"./22316514/ticket.slowmo.yaml - open child",
		},
	}

	c := &mockPushClient{}

	if err := pushChildChanges(c, ft, parentID, allTickets, state, time.UTC); err != nil {
		t.Fatalf("pushChildChanges returned error: %v", err)
	}

	if len(c.created) != 0 {
		t.Errorf("expected no tickets to be created, got %d: %+v", len(c.created), c.created)
	}
}
