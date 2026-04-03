package tickets_test

import (
	"errors"
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/testhelper"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

func int64Ptr(i int64) *int64 {
	return &i
}

func TestReorderHappyPath(t *testing.T) {
	t.Parallel()

	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: "aaa", Description: "First", Priority: int64Ptr(1)},
			{Id: "bbb", Description: "Second", Priority: int64Ptr(2)},
			{Id: "ccc", Description: "Third", Priority: int64Ptr(3)},
		},
	}
	u := testhelper.NewReturner()

	// Reverse the order
	u.SetEditQueue([]byte("ccc: Third\nbbb: Second\naaa: First\n"))

	if err := tickets.ReorderTickets(c, u); err != nil {
		t.Fatalf("ReorderTickets failed: %v", err)
	}

	if len(c.ReorderedIDs) != 3 {
		t.Fatalf("expected 3 reordered IDs, got %d", len(c.ReorderedIDs))
	}

	expected := []string{"ccc", "bbb", "aaa"}
	for i, id := range c.ReorderedIDs {
		if id != expected[i] {
			t.Errorf("position %d: got %s, want %s", i, id, expected[i])
		}
	}

	if len(c.ClearedIDs) != 0 {
		t.Errorf("expected 0 cleared IDs, got %d", len(c.ClearedIDs))
	}
}

func TestReorderRemoveTicketClearsPriority(t *testing.T) {
	t.Parallel()

	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: "aaa", Description: "First", Priority: int64Ptr(1)},
			{Id: "bbb", Description: "Second", Priority: int64Ptr(2)},
			{Id: "ccc", Description: "Third", Priority: int64Ptr(3)},
		},
	}
	u := testhelper.NewReturner()

	// Remove bbb from the list
	u.SetEditQueue([]byte("aaa: First\nccc: Third\n"))

	if err := tickets.ReorderTickets(c, u); err != nil {
		t.Fatalf("ReorderTickets failed: %v", err)
	}

	if len(c.ReorderedIDs) != 2 {
		t.Fatalf("expected 2 reordered IDs, got %d", len(c.ReorderedIDs))
	}

	if c.ReorderedIDs[0] != "aaa" || c.ReorderedIDs[1] != "ccc" {
		t.Errorf("unexpected order: %v", c.ReorderedIDs)
	}

	if len(c.ClearedIDs) != 1 || c.ClearedIDs[0] != "bbb" {
		t.Errorf("expected bbb to be cleared, got %v", c.ClearedIDs)
	}
}

func TestReorderNoChanges(t *testing.T) {
	t.Parallel()

	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: "aaa", Description: "First", Priority: int64Ptr(1)},
			{Id: "bbb", Description: "Second", Priority: int64Ptr(2)},
		},
	}
	u := testhelper.NewReturner()

	// Return identical content — sorted by priority, then ID
	u.SetEditQueue([]byte("aaa: First\nbbb: Second\n"))

	if err := tickets.ReorderTickets(c, u); err != nil {
		t.Fatalf("ReorderTickets failed: %v", err)
	}

	// No RPC should be called
	if c.ReorderedIDs != nil {
		t.Errorf("expected no reorder call, got %v", c.ReorderedIDs)
	}
}

func TestReorderEmptyEditorClearsAll(t *testing.T) {
	t.Parallel()

	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: "aaa", Description: "First", Priority: int64Ptr(1)},
			{Id: "bbb", Description: "Second", Priority: int64Ptr(2)},
		},
	}
	u := testhelper.NewReturner()

	// Return empty content
	u.SetEditQueue([]byte(""))

	if err := tickets.ReorderTickets(c, u); err != nil {
		t.Fatalf("ReorderTickets failed: %v", err)
	}

	if len(c.ReorderedIDs) != 0 {
		t.Errorf("expected 0 reordered IDs, got %d", len(c.ReorderedIDs))
	}

	if len(c.ClearedIDs) != 2 {
		t.Errorf("expected 2 cleared IDs, got %d", len(c.ClearedIDs))
	}
}

func TestReorderUnknownIDRejected(t *testing.T) {
	t.Parallel()

	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: "aaa", Description: "First", Priority: int64Ptr(1)},
		},
	}
	u := testhelper.NewReturner()

	// Add an ID that doesn't exist
	u.SetEditQueue([]byte("aaa: First\nzzz: Unknown\n"))

	err := tickets.ReorderTickets(c, u)
	if err == nil {
		t.Fatal("expected error for unknown ticket ID")
	}

	if !errors.Is(err, tickets.ErrUnknownTicketID) {
		t.Errorf("expected ErrUnknownTicketID, got: %v", err)
	}

	// No RPC should be called
	if c.ReorderedIDs != nil {
		t.Errorf("expected no reorder call, got %v", c.ReorderedIDs)
	}
}

func TestReorderSortsCorrectly(t *testing.T) {
	t.Parallel()

	// Prioritized first (ascending), then unprioritized, ID as tiebreaker
	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: "ccc", Description: "Unprioritized C"},
			{Id: "aaa", Description: "Priority 2", Priority: int64Ptr(2)},
			{Id: "bbb", Description: "Priority 1", Priority: int64Ptr(1)},
			{Id: "ddd", Description: "Unprioritized D"},
		},
	}
	u := testhelper.NewReturner()

	// Expected order: bbb(1), aaa(2), ccc(nil), ddd(nil)
	expectedContent := "bbb: Priority 1\naaa: Priority 2\nccc: Unprioritized C\nddd: Unprioritized D\n"
	u.SetEdits([]byte(expectedContent), []byte(expectedContent))

	if err := tickets.ReorderTickets(c, u); err != nil {
		t.Fatalf("ReorderTickets failed: %v", err)
	}
}

func TestReorderClosedTicketsExcluded(t *testing.T) {
	t.Parallel()

	closedAt := int64(1743400000000000000)
	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: "aaa", Description: "Open", Priority: int64Ptr(1)},
			{Id: "bbb", Description: "Closed", ClosedAt: &closedAt},
		},
	}
	u := testhelper.NewReturner()

	// Only aaa should be shown
	u.SetEdits([]byte("aaa: Open\n"), []byte("aaa: Open\n"))

	if err := tickets.ReorderTickets(c, u); err != nil {
		t.Fatalf("ReorderTickets failed: %v", err)
	}
}

func TestReorderNoOpenTickets(t *testing.T) {
	t.Parallel()

	closedAt := int64(1743400000000000000)
	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: "aaa", Description: "Closed", ClosedAt: &closedAt},
		},
	}
	u := testhelper.NewReturner()

	if err := tickets.ReorderTickets(c, u); err != nil {
		t.Fatalf("ReorderTickets failed: %v", err)
	}
}
