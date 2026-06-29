package sync //nolint:testpackage // tests need access to package internals

import (
	"os"
	"slices"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
)

// Shared ticket UUIDs whose last 8 chars are the short IDs used in priorities tests.
const (
	fullIDA = "00000000-0000-0000-0000-0000aaaaaaaa"
	fullIDB = "00000000-0000-0000-0000-0000bbbbbbbb"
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

	fullA := fullIDA
	fullB := fullIDB

	c := &mockPushClient{tickets: []*api.Ticket{
		{Id: fullA, Description: "First"},
		{Id: fullB, Description: "Second"},
	}}

	page := "# Priority 1\n./bbbbbbbb/ticket.slowmo.yaml: Second\n./aaaaaaaa/ticket.slowmo.yaml: First\n"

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

func TestApplyPrioritiesResolvesNestedTicketPath(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	fullParent := fullIDA
	fullChild := fullIDB

	c := &mockPushClient{tickets: []*api.Ticket{
		{Id: fullParent, Description: "Parent"},
		{Id: fullChild, Description: "Child", ParentId: &fullParent},
	}}

	// The child is identified by its full on-disk path under the parent.
	page := "# Priority 1\n./aaaaaaaa/bbbbbbbb/ticket.slowmo.yaml: Child\n"

	path := PrioritiesPath(baseDir)
	if err := os.WriteFile(path, []byte(page), 0o600); err != nil {
		t.Fatalf("write page: %v", err)
	}

	if err := Push(c, path, time.UTC, baseDir); err != nil {
		t.Fatalf("Push: %v", err)
	}

	want := []client.TicketOrder{{TicketID: fullChild, Priority: 1, Order: 1}}
	if !slices.Equal(c.reorderedOrders, want) {
		t.Errorf("orders: got %+v, want %+v", c.reorderedOrders, want)
	}
}

func TestApplyPrioritiesRemapsClearIDsToFull(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	fullA := fullIDA
	fullB := fullIDB

	c := &mockPushClient{tickets: []*api.Ticket{
		{Id: fullA, Description: "First"},
		{Id: fullB, Description: "Second"},
	}}

	// Only aaaaaaaa is prioritized; bbbbbbbb is omitted so it flows into clearIDs.
	page := "# Priority 1\n./aaaaaaaa/ticket.slowmo.yaml: First\n"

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

	if !slices.Equal(c.reorderedOrders, wantOrders) {
		t.Errorf("orders: got %+v, want %+v", c.reorderedOrders, wantOrders)
	}

	// clearedIDs must hold the FULL ID, proving the short->full remap on the clear path.
	wantClear := []string{fullB}

	if !slices.Equal(c.clearedIDs, wantClear) {
		t.Errorf("clearIDs: got %+v, want %+v (full IDs, not short)", c.clearedIDs, wantClear)
	}
}

func TestApplyPrioritiesWritesErrorFileOnUnknownID(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	c := &mockPushClient{tickets: []*api.Ticket{
		{Id: fullIDA, Description: "First"},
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
	good := "# Priority 1\n./aaaaaaaa/ticket.slowmo.yaml: First\n"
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
