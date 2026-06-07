package sync //nolint:testpackage // tests need access to package internals

import (
	"os"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
)

type mockPushClient struct {
	created []*api.Ticket
	updated []*api.Ticket
	tickets []*api.Ticket

	reorderedOrders []client.TicketOrder
	clearedIDs      []string
}

func (m *mockPushClient) GetTickets() ([]*api.Ticket, error) { return m.tickets, nil }
func (m *mockPushClient) CreateTicket(t *api.Ticket) error {
	m.created = append(m.created, t)

	return nil
}

func (m *mockPushClient) UpdateTicket(t *api.Ticket) error {
	m.updated = append(m.updated, t)

	return nil
}
func (m *mockPushClient) DeleteTicket(*api.Ticket) error { return nil }
func (m *mockPushClient) ReorderTickets(orders []client.TicketOrder, clearIDs []string) error {
	m.reorderedOrders = orders
	m.clearedIDs = clearIDs

	return nil
}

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

func TestApplyPrioritiesMapsShortToFull(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	fullA := "00000000-0000-0000-0000-0000aaaaaaaa"
	fullB := "00000000-0000-0000-0000-0000bbbbbbbb"

	c := &mockPushClient{tickets: []*api.Ticket{
		{Id: fullA, Description: "First"},
		{Id: fullB, Description: "Second"},
	}}

	page := "# Priority 1\nbbbbbbbb: Second\naaaaaaaa: First\n"

	path := PrioritiesPath(baseDir)
	if err := os.WriteFile(path, []byte(page), 0o600); err != nil {
		t.Fatalf("write page: %v", err)
	}

	if err := Push(c, path, time.UTC, baseDir); err != nil {
		t.Fatalf("Push: %v", err)
	}

	want := []client.TicketOrder{
		{TicketID: fullB, Priority: 1, Order: 1},
		{TicketID: fullA, Priority: 1, Order: 2},
	}

	if len(c.reorderedOrders) != len(want) {
		t.Fatalf("got %d orders, want %d", len(c.reorderedOrders), len(want))
	}

	for i, o := range c.reorderedOrders {
		if o != want[i] {
			t.Errorf("order %d: got %+v, want %+v", i, o, want[i])
		}
	}
}

func TestApplyPrioritiesRemapsClearIDsToFull(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	fullA := "00000000-0000-0000-0000-0000aaaaaaaa"
	fullB := "00000000-0000-0000-0000-0000bbbbbbbb"

	c := &mockPushClient{tickets: []*api.Ticket{
		{Id: fullA, Description: "First"},
		{Id: fullB, Description: "Second"},
	}}

	// Only aaaaaaaa is prioritized; bbbbbbbb is omitted so it flows into clearIDs.
	page := "# Priority 1\naaaaaaaa: First\n"

	path := PrioritiesPath(baseDir)
	if err := os.WriteFile(path, []byte(page), 0o600); err != nil {
		t.Fatalf("write page: %v", err)
	}

	if err := Push(c, path, time.UTC, baseDir); err != nil {
		t.Fatalf("Push: %v", err)
	}

	wantOrders := []client.TicketOrder{
		{TicketID: fullA, Priority: 1, Order: 1},
	}

	if len(c.reorderedOrders) != len(wantOrders) {
		t.Fatalf("got %d orders, want %d: %+v", len(c.reorderedOrders), len(wantOrders), c.reorderedOrders)
	}

	for i, o := range c.reorderedOrders {
		if o != wantOrders[i] {
			t.Errorf("order %d: got %+v, want %+v", i, o, wantOrders[i])
		}
	}

	wantClear := []string{fullB}

	if len(c.clearedIDs) != len(wantClear) {
		t.Fatalf("got %d clearIDs, want %d: %+v", len(c.clearedIDs), len(wantClear), c.clearedIDs)
	}

	for i, id := range c.clearedIDs {
		if id != wantClear[i] {
			t.Errorf("clearID %d: got %q, want %q (full ID, not short)", i, id, wantClear[i])
		}
	}
}

func TestApplyPrioritiesWritesErrorFileOnUnknownID(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	c := &mockPushClient{tickets: []*api.Ticket{
		{Id: "00000000-0000-0000-0000-0000aaaaaaaa", Description: "First"},
	}}

	page := "# Priority 1\nzzzzzzzz: Bogus\n"

	path := PrioritiesPath(baseDir)
	if err := os.WriteFile(path, []byte(page), 0o600); err != nil {
		t.Fatalf("write page: %v", err)
	}

	err := Push(c, path, time.UTC, baseDir)
	if err == nil {
		t.Fatal("expected error for unknown short ID")
	}

	if _, statErr := os.Stat(PrioritiesErrorsPath(baseDir)); statErr != nil {
		t.Errorf("expected priorities.errors.md to be written: %v", statErr)
	}

	// A subsequent successful apply must remove the error file.
	good := "# Priority 1\naaaaaaaa: First\n"
	if writeErr := os.WriteFile(path, []byte(good), 0o600); writeErr != nil {
		t.Fatalf("rewrite page: %v", writeErr)
	}

	if pushErr := Push(c, path, time.UTC, baseDir); pushErr != nil {
		t.Fatalf("Push (good): %v", pushErr)
	}

	if _, statErr := os.Stat(PrioritiesErrorsPath(baseDir)); !os.IsNotExist(statErr) {
		t.Errorf("expected priorities.errors.md removed; stat err=%v", statErr)
	}
}
