package tickets_test

import (
	"errors"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/testhelper"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

const idAAA = "aaa"

func int64Ptr(i int64) *int64 {
	return new(i)
}

func TestBuildReorderPageShortIDs(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 6, 7, 12, 0, 0, 0, time.UTC)

	openTickets := []*api.Ticket{
		{Id: "00000000-0000-0000-0000-0000aaaaaaaa", Description: "First", Priority: int64Ptr(1)},
		{Id: "00000000-0000-0000-0000-0000bbbbbbbb", Description: "Second", Priority: int64Ptr(2)},
	}

	renderShort := func(t *api.Ticket) string {
		id := t.GetId()

		return id[len(id)-8:]
	}

	got := tickets.BuildReorderPage(openTickets, now, renderShort)

	want := "# Priority 1\naaaaaaaa: First\n\n# Priority 2\nbbbbbbbb: Second\n"
	if got != want {
		t.Errorf("BuildReorderPage:\n got: %q\nwant: %q", got, want)
	}
}

func TestReorderHappyPath(t *testing.T) {
	t.Parallel()

	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: idAAA, Description: "First", Priority: int64Ptr(1)},
			{Id: "bbb", Description: "Second", Priority: int64Ptr(2)},
			{Id: "ccc", Description: "Third", Priority: int64Ptr(3)},
		},
	}
	u := testhelper.NewReturner()

	// Reverse the order within sections, move all to Priority 1
	u.SetEditQueue([]byte("# Priority 1\nccc: Third\nbbb: Second\naaa: First\n"))

	if err := tickets.ReorderTickets(t.Context(), c, u); err != nil {
		t.Fatalf("ReorderTickets failed: %v", err)
	}

	if len(c.ReorderedOrders) != 3 {
		t.Fatalf("expected 3 reordered orders, got %d", len(c.ReorderedOrders))
	}

	expected := []client.TicketOrder{
		{TicketID: "ccc", Priority: 1, Order: 1},
		{TicketID: "bbb", Priority: 1, Order: 2},
		{TicketID: idAAA, Priority: 1, Order: 3},
	}
	for i, o := range c.ReorderedOrders {
		if o != expected[i] {
			t.Errorf("position %d: got %+v, want %+v", i, o, expected[i])
		}
	}

	if len(c.ClearedIDs) != 0 {
		t.Errorf("expected 0 cleared IDs, got %d", len(c.ClearedIDs))
	}
}

func TestReorderPreservesSections(t *testing.T) {
	t.Parallel()

	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: idAAA, Description: "First", Priority: int64Ptr(1)},
			{Id: "bbb", Description: "Second", Priority: int64Ptr(2)},
			{Id: "ccc", Description: "Third", Priority: int64Ptr(3)},
		},
	}
	u := testhelper.NewReturner()

	// Keep sections but reorder within Priority 1
	u.SetEditQueue([]byte("# Priority 1\naaa: First\n\n# Priority 2\nbbb: Second\n\n# Priority 3\nccc: Third\nadd-extra: line\n"))

	err := tickets.ReorderTickets(t.Context(), c, u)

	// "add-extra" is an unknown ID, should be rejected
	if err == nil {
		t.Fatal("expected error for unknown ticket ID")
	}

	if !errors.Is(err, tickets.ErrUnknownTicketID) {
		t.Errorf("expected ErrUnknownTicketID, got: %v", err)
	}
}

func TestReorderMovesBetweenSections(t *testing.T) {
	t.Parallel()

	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: idAAA, Description: "First", Priority: int64Ptr(1)},
			{Id: "bbb", Description: "Second", Priority: int64Ptr(2)},
			{Id: "ccc", Description: "Third", Priority: int64Ptr(3)},
		},
	}
	u := testhelper.NewReturner()

	// Move ccc up to Priority 1, leave bbb in Priority 2, move aaa to Priority 3
	u.SetEditQueue([]byte("# Priority 1\nccc: Third\n\n# Priority 2\nbbb: Second\n\n# Priority 3\naaa: First\n"))

	if err := tickets.ReorderTickets(t.Context(), c, u); err != nil {
		t.Fatalf("ReorderTickets failed: %v", err)
	}

	if len(c.ReorderedOrders) != 3 {
		t.Fatalf("expected 3 orders, got %d", len(c.ReorderedOrders))
	}

	expected := []client.TicketOrder{
		{TicketID: "ccc", Priority: 1, Order: 1},
		{TicketID: "bbb", Priority: 2, Order: 2},
		{TicketID: idAAA, Priority: 3, Order: 3},
	}
	for i, o := range c.ReorderedOrders {
		if o != expected[i] {
			t.Errorf("position %d: got %+v, want %+v", i, o, expected[i])
		}
	}
}

func TestReorderRemoveTicketClearsPriority(t *testing.T) {
	t.Parallel()

	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: idAAA, Description: "First", Priority: int64Ptr(1)},
			{Id: "bbb", Description: "Second", Priority: int64Ptr(2)},
			{Id: "ccc", Description: "Third", Priority: int64Ptr(3)},
		},
	}
	u := testhelper.NewReturner()

	// Remove bbb from the list entirely
	u.SetEditQueue([]byte("# Priority 1\naaa: First\n\n# Priority 3\nccc: Third\n"))

	if err := tickets.ReorderTickets(t.Context(), c, u); err != nil {
		t.Fatalf("ReorderTickets failed: %v", err)
	}

	if len(c.ReorderedOrders) != 2 {
		t.Fatalf("expected 2 reordered orders, got %d", len(c.ReorderedOrders))
	}

	if c.ReorderedOrders[0].TicketID != idAAA || c.ReorderedOrders[1].TicketID != "ccc" {
		t.Errorf("unexpected order: %+v", c.ReorderedOrders)
	}

	if len(c.ClearedIDs) != 1 {
		t.Fatalf("expected 1 cleared ID, got %d: %v", len(c.ClearedIDs), c.ClearedIDs)
	}

	if c.ClearedIDs[0] != "bbb" {
		t.Errorf("expected bbb to be cleared, got %v", c.ClearedIDs)
	}
}

func TestReorderNoChanges(t *testing.T) {
	t.Parallel()

	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: idAAA, Description: "First", Priority: int64Ptr(1)},
			{Id: "bbb", Description: "Second", Priority: int64Ptr(2)},
		},
	}
	u := testhelper.NewReturner()

	// Return identical content (matches what groupTickets produces)
	u.SetEditQueue([]byte("# Priority 1\naaa: First\n\n# Priority 2\nbbb: Second\n"))

	if err := tickets.ReorderTickets(t.Context(), c, u); err != nil {
		t.Fatalf("ReorderTickets failed: %v", err)
	}

	// No RPC should be called
	if c.ReorderedOrders != nil {
		t.Errorf("expected no reorder call, got %v", c.ReorderedOrders)
	}
}

func TestReorderEmptyEditorClearsAll(t *testing.T) {
	t.Parallel()

	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: idAAA, Description: "First", Priority: int64Ptr(1)},
			{Id: "bbb", Description: "Second", Priority: int64Ptr(2)},
		},
	}
	u := testhelper.NewReturner()

	// Return empty content
	u.SetEditQueue([]byte(""))

	if err := tickets.ReorderTickets(t.Context(), c, u); err != nil {
		t.Fatalf("ReorderTickets failed: %v", err)
	}

	if len(c.ReorderedOrders) != 0 {
		t.Errorf("expected 0 reordered orders, got %d", len(c.ReorderedOrders))
	}

	if len(c.ClearedIDs) != 2 {
		t.Errorf("expected 2 cleared IDs, got %d", len(c.ClearedIDs))
	}
}

func TestReorderUnknownIDRejected(t *testing.T) {
	t.Parallel()

	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: idAAA, Description: "First", Priority: int64Ptr(1)},
		},
	}
	u := testhelper.NewReturner()

	u.SetEditQueue([]byte("# Priority 1\naaa: First\nzzz: Unknown\n"))

	err := tickets.ReorderTickets(t.Context(), c, u)
	if err == nil {
		t.Fatal("expected error for unknown ticket ID")
	}

	if !errors.Is(err, tickets.ErrUnknownTicketID) {
		t.Errorf("expected ErrUnknownTicketID, got: %v", err)
	}

	if c.ReorderedOrders != nil {
		t.Errorf("expected no reorder call, got %v", c.ReorderedOrders)
	}
}

func TestReorderClosedTicketsExcluded(t *testing.T) {
	t.Parallel()

	closedAt := int64(1743400000000000000)
	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: idAAA, Description: "Open", Priority: int64Ptr(1)},
			{Id: "bbb", Description: "Closed", ClosedAt: &closedAt},
		},
	}
	u := testhelper.NewReturner()

	// Only aaa should be shown
	u.SetEdits([]byte("# Priority 1\naaa: Open\n"), []byte("# Priority 1\naaa: Open\n"))

	if err := tickets.ReorderTickets(t.Context(), c, u); err != nil {
		t.Fatalf("ReorderTickets failed: %v", err)
	}
}

func TestReorderNoOpenTickets(t *testing.T) {
	t.Parallel()

	closedAt := int64(1743400000000000000)
	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: idAAA, Description: "Closed", ClosedAt: &closedAt},
		},
	}
	u := testhelper.NewReturner()

	if err := tickets.ReorderTickets(t.Context(), c, u); err != nil {
		t.Fatalf("ReorderTickets failed: %v", err)
	}
}

func TestReorderDueDateWithinWeekGoesToPriority1(t *testing.T) {
	t.Parallel()

	now := time.Now()
	threeDays := now.Add(3 * 24 * time.Hour).UnixNano()

	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: idAAA, Description: "No priority but due soon", DueDate: &threeDays},
			{Id: "bbb", Description: "Priority 3 ticket", Priority: int64Ptr(3)},
		},
	}
	u := testhelper.NewReturner()

	// Verify grouping: input should have aaa in P1, bbb in P3
	// Return without blank line between sections to trigger change detection
	u.SetEditQueue([]byte("# Priority 1\naaa: No priority but due soon\n# Priority 3\nbbb: Priority 3 ticket\n"))

	if err := tickets.ReorderTickets(t.Context(), c, u); err != nil {
		t.Fatalf("ReorderTickets failed: %v", err)
	}

	if len(c.ReorderedOrders) != 2 {
		t.Fatalf("expected 2 orders, got %d", len(c.ReorderedOrders))
	}

	if c.ReorderedOrders[0].Priority != 1 {
		t.Errorf("expected first ticket priority=1, got %d", c.ReorderedOrders[0].Priority)
	}

	if c.ReorderedOrders[0].TicketID != idAAA {
		t.Errorf("expected first ticket to be aaa, got %s", c.ReorderedOrders[0].TicketID)
	}

	if c.ReorderedOrders[1].Priority != 3 {
		t.Errorf("expected second ticket priority=3, got %d", c.ReorderedOrders[1].Priority)
	}
}

func TestReorderStartTimeBeforeNowGoesToPriority2(t *testing.T) {
	t.Parallel()

	now := time.Now()
	yesterday := now.Add(-24 * time.Hour).UnixNano()

	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: idAAA, Description: "Already started", StartTime: &yesterday},
			{Id: "bbb", Description: "Priority 3 ticket", Priority: int64Ptr(3)},
		},
	}
	u := testhelper.NewReturner()

	// Return without blank line between sections to trigger change detection
	u.SetEditQueue([]byte("# Priority 2\naaa: Already started\n# Priority 3\nbbb: Priority 3 ticket\n"))

	if err := tickets.ReorderTickets(t.Context(), c, u); err != nil {
		t.Fatalf("ReorderTickets failed: %v", err)
	}

	if len(c.ReorderedOrders) != 2 {
		t.Fatalf("expected 2 orders, got %d", len(c.ReorderedOrders))
	}

	if c.ReorderedOrders[0].Priority != 2 {
		t.Errorf("expected first ticket priority=2, got %d", c.ReorderedOrders[0].Priority)
	}

	if c.ReorderedOrders[0].TicketID != idAAA {
		t.Errorf("expected first ticket to be aaa, got %s", c.ReorderedOrders[0].TicketID)
	}
}

func TestReorderDueDateOverridesHigherPriority(t *testing.T) {
	t.Parallel()

	now := time.Now()
	threeDays := now.Add(3 * 24 * time.Hour).UnixNano()

	// Ticket has priority=5 but is due within a week — should go to Priority 1
	// Verify via SetEdits: input should be "# Priority 1\naaa: ...\n" (confirms grouping),
	// then user moves it to Priority 2 to trigger change detection
	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: idAAA, Description: "Due soon with priority 5", Priority: int64Ptr(5), DueDate: &threeDays},
		},
	}
	u := testhelper.NewReturner()

	u.SetEdits(
		[]byte("# Priority 1\naaa: Due soon with priority 5\n"),
		[]byte("# Priority 2\naaa: Due soon with priority 5\n"),
	)

	if err := tickets.ReorderTickets(t.Context(), c, u); err != nil {
		t.Fatalf("ReorderTickets failed: %v", err)
	}

	if len(c.ReorderedOrders) != 1 {
		t.Fatalf("expected 1 order, got %d", len(c.ReorderedOrders))
	}

	// User moved it to Priority 2 in the editor
	if c.ReorderedOrders[0].Priority != 2 {
		t.Errorf("expected priority=2, got %d", c.ReorderedOrders[0].Priority)
	}
}

func TestReorderUnprioritizedSection(t *testing.T) {
	t.Parallel()

	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: idAAA, Description: "Has priority", Priority: int64Ptr(1)},
			{Id: "bbb", Description: "No priority"},
		},
	}
	u := testhelper.NewReturner()

	// Move aaa to Unprioritized, keep bbb there
	u.SetEditQueue([]byte("# Unprioritized\naaa: Has priority\nbbb: No priority\n"))

	if err := tickets.ReorderTickets(t.Context(), c, u); err != nil {
		t.Fatalf("ReorderTickets failed: %v", err)
	}

	// Tickets in Unprioritized section should be cleared
	if len(c.ReorderedOrders) != 0 {
		t.Errorf("expected 0 reordered orders, got %d", len(c.ReorderedOrders))
	}

	if len(c.ClearedIDs) != 2 {
		t.Errorf("expected 2 cleared IDs, got %d", len(c.ClearedIDs))
	}
}

func TestReorderOrderIsGlobalAcrossSections(t *testing.T) {
	t.Parallel()

	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: idAAA, Description: "First", Priority: int64Ptr(1)},
			{Id: "bbb", Description: "Second", Priority: int64Ptr(1)},
			{Id: "ccc", Description: "Third", Priority: int64Ptr(2)},
			{Id: "ddd", Description: "Fourth", Priority: int64Ptr(2)},
		},
	}
	u := testhelper.NewReturner()

	// Swap bbb and ccc across sections to trigger change detection
	u.SetEditQueue([]byte("# Priority 1\naaa: First\nccc: Third\n\n# Priority 2\nbbb: Second\nddd: Fourth\n"))

	if err := tickets.ReorderTickets(t.Context(), c, u); err != nil {
		t.Fatalf("ReorderTickets failed: %v", err)
	}

	if len(c.ReorderedOrders) != 4 {
		t.Fatalf("expected 4 orders, got %d", len(c.ReorderedOrders))
	}

	// Order should be global: 1, 2, 3, 4
	for i, o := range c.ReorderedOrders {
		expectedOrder := int64(i + 1)
		if o.Order != expectedOrder {
			t.Errorf("position %d: expected order=%d, got %d", i, expectedOrder, o.Order)
		}
	}

	// Priorities should match sections (after swap)
	if c.ReorderedOrders[0].Priority != 1 || c.ReorderedOrders[1].Priority != 1 {
		t.Errorf("expected first two priorities=1, got %d,%d", c.ReorderedOrders[0].Priority, c.ReorderedOrders[1].Priority)
	}

	if c.ReorderedOrders[2].Priority != 2 || c.ReorderedOrders[3].Priority != 2 {
		t.Errorf("expected last two priorities=2, got %d,%d", c.ReorderedOrders[2].Priority, c.ReorderedOrders[3].Priority)
	}
}

func TestReorderGroupingWithMixedConditions(t *testing.T) {
	t.Parallel()

	now := time.Now()
	threeDays := now.Add(3 * 24 * time.Hour).UnixNano()
	yesterday := now.Add(-24 * time.Hour).UnixNano()
	twoWeeks := now.Add(14 * 24 * time.Hour).UnixNano()

	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: idAAA, Description: "Priority 1", Priority: int64Ptr(1)},
			{Id: "bbb", Description: "Due soon", DueDate: &threeDays},
			{Id: "ccc", Description: "Priority 2", Priority: int64Ptr(2)},
			{Id: "ddd", Description: "Started", StartTime: &yesterday},
			{Id: "eee", Description: "Priority 3", Priority: int64Ptr(3)},
			{Id: "fff", Description: "No conditions"},
			{Id: "ggg", Description: "Due far", DueDate: &twoWeeks},
		},
	}
	u := testhelper.NewReturner()

	// Expected groups:
	// Priority 1: aaa (priority=1), bbb (due within week)
	// Priority 2: ccc (priority=2), ddd (started)
	// Priority 3: eee (priority=3)
	// Unprioritized: fff, ggg
	expectedContent := "# Priority 1\naaa: Priority 1\nbbb: Due soon\n\n# Priority 2\nccc: Priority 2\nddd: Started\n\n# Priority 3\neee: Priority 3\n\n# Unprioritized\nfff: No conditions\nggg: Due far\n"
	u.SetEdits([]byte(expectedContent), []byte(expectedContent))

	if err := tickets.ReorderTickets(t.Context(), c, u); err != nil {
		t.Fatalf("ReorderTickets failed: %v", err)
	}

	// No changes, so no RPC call
	if c.ReorderedOrders != nil {
		t.Errorf("expected no reorder call for unchanged content, got %v", c.ReorderedOrders)
	}
}

func TestReorderPriority1TicketWithDueDateNotDuplicated(t *testing.T) {
	t.Parallel()

	now := time.Now()
	threeDays := now.Add(3 * 24 * time.Hour).UnixNano()

	// Ticket has both priority=1 AND due within week — should appear once in Priority 1
	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: idAAA, Description: "P1 and due soon", Priority: int64Ptr(1), DueDate: &threeDays},
		},
	}
	u := testhelper.NewReturner()

	u.SetEdits([]byte("# Priority 1\naaa: P1 and due soon\n"), []byte("# Priority 1\naaa: P1 and due soon\n"))

	if err := tickets.ReorderTickets(t.Context(), c, u); err != nil {
		t.Fatalf("ReorderTickets failed: %v", err)
	}
}
