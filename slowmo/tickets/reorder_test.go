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

const (
	idAAA = "aaa"
	idBBB = "bbb"
)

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

	want := "# Priority 1\n\naaaaaaaa: First\n\n# Priority 2\n\nbbbbbbbb: Second\n"
	if got != want {
		t.Errorf("BuildReorderPage:\n got: %q\nwant: %q", got, want)
	}
}

func TestReorderHappyPath(t *testing.T) {
	t.Parallel()

	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: idAAA, Description: "First", Priority: int64Ptr(1)},
			{Id: idBBB, Description: "Second", Priority: int64Ptr(2)},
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
		{TicketID: idBBB, Priority: 1, Order: 2},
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
			{Id: idBBB, Description: "Second", Priority: int64Ptr(2)},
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
			{Id: idBBB, Description: "Second", Priority: int64Ptr(2)},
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
		{TicketID: idBBB, Priority: 2, Order: 2},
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
			{Id: idBBB, Description: "Second", Priority: int64Ptr(2)},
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

	if c.ClearedIDs[0] != idBBB {
		t.Errorf("expected bbb to be cleared, got %v", c.ClearedIDs)
	}
}

func TestReorderNoChanges(t *testing.T) {
	t.Parallel()

	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: idAAA, Description: "First", Priority: int64Ptr(1)},
			{Id: idBBB, Description: "Second", Priority: int64Ptr(2)},
		},
	}
	u := testhelper.NewReturner()

	// Return identical content (matches what groupTickets produces)
	u.SetEditQueue([]byte("# Priority 1\n\naaa: First\n\n# Priority 2\n\nbbb: Second\n"))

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
			{Id: idBBB, Description: "Second", Priority: int64Ptr(2)},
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
			{Id: idBBB, Description: "Closed", ClosedAt: &closedAt},
		},
	}
	u := testhelper.NewReturner()

	// Only aaa should be shown
	u.SetEdits([]byte("# Priority 1\n\naaa: Open\n"), []byte("# Priority 1\n\naaa: Open\n"))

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

func TestReorderStartedTicketIsUnprioritized(t *testing.T) {
	t.Parallel()

	now := time.Now()
	yesterday := now.Add(-24 * time.Hour).UnixNano()

	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: idAAA, Description: "Already started", StartTime: &yesterday},
			{Id: idBBB, Description: "Priority 3 ticket", Priority: int64Ptr(3)},
		},
	}
	u := testhelper.NewReturner()

	// The started ticket has no explicit priority, so it renders under
	// Unprioritized; the user promotes it to Priority 1 by moving the line.
	u.SetEdits(
		[]byte("# Priority 3\n\nbbb: Priority 3 ticket\n\n# Unprioritized\n\naaa: Already started\n"),
		[]byte("# Priority 1\naaa: Already started\n\n# Priority 3\nbbb: Priority 3 ticket\n"),
	)

	if err := tickets.ReorderTickets(t.Context(), c, u); err != nil {
		t.Fatalf("ReorderTickets failed: %v", err)
	}

	if len(c.ReorderedOrders) != 2 {
		t.Fatalf("expected 2 orders, got %d", len(c.ReorderedOrders))
	}

	if c.ReorderedOrders[0].TicketID != idAAA || c.ReorderedOrders[0].Priority != 1 {
		t.Errorf("expected aaa promoted to priority 1, got %+v", c.ReorderedOrders[0])
	}
}

func TestReorderUnprioritizedSection(t *testing.T) {
	t.Parallel()

	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: idAAA, Description: "Has priority", Priority: int64Ptr(1)},
			{Id: idBBB, Description: "No priority"},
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
			{Id: idBBB, Description: "Second", Priority: int64Ptr(1)},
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
	yesterday := now.Add(-24 * time.Hour).UnixNano()

	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: idAAA, Description: "Priority 1", Priority: int64Ptr(1)},
			{Id: "ccc", Description: "Priority 2", Priority: int64Ptr(2)},
			{Id: "ddd", Description: "Started", StartTime: &yesterday},
			{Id: "eee", Description: "Priority 3", Priority: int64Ptr(3)},
			{Id: "fff", Description: "No conditions"},
		},
	}
	u := testhelper.NewReturner()

	// Expected groups:
	// Priority 1: aaa (priority=1)
	// Priority 2: ccc (priority=2)
	// Priority 3: eee (priority=3)
	// Unprioritized: ddd (started, no priority), fff (no conditions)
	expectedContent := "# Priority 1\n\naaa: Priority 1\n\n# Priority 2\n\nccc: Priority 2\n\n# Priority 3\n\neee: Priority 3\n\n# Unprioritized\n\nddd: Started\nfff: No conditions\n"
	u.SetEdits([]byte(expectedContent), []byte(expectedContent))

	if err := tickets.ReorderTickets(t.Context(), c, u); err != nil {
		t.Fatalf("ReorderTickets failed: %v", err)
	}

	// No changes, so no RPC call
	if c.ReorderedOrders != nil {
		t.Errorf("expected no reorder call for unchanged content, got %v", c.ReorderedOrders)
	}
}

func TestReorderPriority1StartedTicketNotDuplicated(t *testing.T) {
	t.Parallel()

	now := time.Now()
	yesterday := now.Add(-24 * time.Hour).UnixNano()

	// Ticket has both priority=1 AND a past start time — should appear exactly
	// once, in Priority 1, not again in Priority 2 alongside the started ticket.
	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: idAAA, Description: "P1 and started", Priority: int64Ptr(1), StartTime: &yesterday},
			{Id: idBBB, Description: "Started", StartTime: &yesterday},
		},
	}
	u := testhelper.NewReturner()

	// aaa is started, so its explicit priority 1 applies; bbb has no
	// priority and renders under Unprioritized.
	expectedContent := "# Priority 1\n\naaa: P1 and started\n\n# Unprioritized\n\nbbb: Started\n"
	u.SetEdits([]byte(expectedContent), []byte(expectedContent))

	if err := tickets.ReorderTickets(t.Context(), c, u); err != nil {
		t.Fatalf("ReorderTickets failed: %v", err)
	}
}

func TestBuildReorderPageUnstartedSection(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)
	soon := now.Add(1 * time.Hour).UnixNano()
	later := now.Add(2 * time.Hour).UnixNano()

	openTickets := []*api.Ticket{
		{Id: "ccc", Description: "Later", StartTime: &later},
		{Id: idBBB, Description: "Soon but prioritized", StartTime: &soon, Priority: int64Ptr(4)},
		{Id: idAAA, Description: "Priority 1", Priority: int64Ptr(1)},
	}

	got := tickets.BuildReorderPage(openTickets, now, func(t *api.Ticket) string { return t.GetId() })

	// Unstarted renders last, sorted by start time ascending — including the
	// ticket that carries an explicit priority.
	want := "# Priority 1\n\naaa: Priority 1\n\n# Unstarted\n\nbbb: Soon but prioritized\nccc: Later\n"
	if got != want {
		t.Errorf("BuildReorderPage:\n got: %q\nwant: %q", got, want)
	}
}

func TestParseReorderPageUnstartedSectionIsUntouched(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)
	soon := now.Add(1 * time.Hour).UnixNano()

	// An unstarted ticket carrying priority 4: an unedited round trip must
	// neither reorder nor clear it.
	openTickets := []*api.Ticket{
		{Id: idAAA, Description: "Priority 1", Priority: int64Ptr(1)},
		{Id: idBBB, Description: "Unstarted P4", StartTime: &soon, Priority: int64Ptr(4)},
	}

	page := tickets.BuildReorderPage(openTickets, now, func(t *api.Ticket) string { return t.GetId() })

	orders, clearIDs, err := tickets.ParseReorderPage(page, map[string]bool{idAAA: true, idBBB: true})
	if err != nil {
		t.Fatalf("ParseReorderPage failed: %v", err)
	}

	if len(orders) != 1 || orders[0].TicketID != idAAA {
		t.Errorf("expected only aaa in orders, got %+v", orders)
	}

	if len(clearIDs) != 0 {
		t.Errorf("expected no cleared IDs, got %v", clearIDs)
	}
}

func TestParseReorderPageUnstartedOnlyRoundTripIsNoOp(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)
	soon := now.Add(1 * time.Hour).UnixNano()
	later := now.Add(2 * time.Hour).UnixNano()

	// A page consisting solely of an # Unstarted section parses to nothing:
	// no orders, no clears.
	openTickets := []*api.Ticket{
		{Id: idAAA, Description: "Soon P2", StartTime: &soon, Priority: int64Ptr(2)},
		{Id: idBBB, Description: "Later", StartTime: &later},
	}

	page := tickets.BuildReorderPage(openTickets, now, func(t *api.Ticket) string { return t.GetId() })

	orders, clearIDs, err := tickets.ParseReorderPage(page, map[string]bool{idAAA: true, idBBB: true})
	if err != nil {
		t.Fatalf("ParseReorderPage failed: %v", err)
	}

	if len(orders) != 0 {
		t.Errorf("expected no orders, got %+v", orders)
	}

	if len(clearIDs) != 0 {
		t.Errorf("expected no cleared IDs, got %v", clearIDs)
	}
}

func TestParseReorderPageMoveOutOfUnstartedAssignsPriority(t *testing.T) {
	t.Parallel()

	content := "# Priority 1\nbbb: Unstarted P4\n\n# Unstarted\n"

	orders, clearIDs, err := tickets.ParseReorderPage(content, map[string]bool{idBBB: true})
	if err != nil {
		t.Fatalf("ParseReorderPage failed: %v", err)
	}

	if len(orders) != 1 || orders[0].TicketID != idBBB || orders[0].Priority != 1 {
		t.Errorf("expected bbb assigned priority 1, got %+v", orders)
	}

	if len(clearIDs) != 0 {
		t.Errorf("expected no cleared IDs, got %v", clearIDs)
	}
}

func TestParseReorderPageMoveIntoUnstartedLeavesTicketAlone(t *testing.T) {
	t.Parallel()

	// A started P1 ticket moved under # Unstarted: the section carries no
	// assignment, so the ticket is neither reordered nor cleared.
	content := "# Unstarted\naaa: Was P1\n"

	orders, clearIDs, err := tickets.ParseReorderPage(content, map[string]bool{idAAA: true})
	if err != nil {
		t.Fatalf("ParseReorderPage failed: %v", err)
	}

	if len(orders) != 0 {
		t.Errorf("expected no orders, got %+v", orders)
	}

	if len(clearIDs) != 0 {
		t.Errorf("expected no cleared IDs, got %v", clearIDs)
	}
}

func TestParseReorderPageDeletedUnstartedLineStillClears(t *testing.T) {
	t.Parallel()

	// Deleting a line entirely keeps the existing removal semantics: the
	// ticket's priority is cleared, unstarted or not.
	content := "# Priority 1\naaa: Priority 1\n"

	orders, clearIDs, err := tickets.ParseReorderPage(content, map[string]bool{idAAA: true, idBBB: true})
	if err != nil {
		t.Fatalf("ParseReorderPage failed: %v", err)
	}

	if len(orders) != 1 {
		t.Errorf("expected 1 order, got %+v", orders)
	}

	if len(clearIDs) != 1 || clearIDs[0] != idBBB {
		t.Errorf("expected bbb cleared, got %v", clearIDs)
	}
}

func TestParseReorderPageOrderedWinsOverUnstarted(t *testing.T) {
	t.Parallel()

	// The same ID under both a numbered section and # Unstarted: the
	// numbered assignment wins and nothing is cleared.
	content := "# Priority 1\naaa: X\n\n# Unstarted\naaa: X\n"

	orders, clearIDs, err := tickets.ParseReorderPage(content, map[string]bool{idAAA: true})
	if err != nil {
		t.Fatalf("ParseReorderPage failed: %v", err)
	}

	if len(orders) != 1 || orders[0].TicketID != idAAA || orders[0].Priority != 1 {
		t.Errorf("expected one P1 order for aaa, got %+v", orders)
	}

	if len(clearIDs) != 0 {
		t.Errorf("expected no cleared IDs, got %v", clearIDs)
	}
}

func TestParseReorderPageUntouchedWinsOverClear(t *testing.T) {
	t.Parallel()

	// The same ID under both # Unstarted and # Unprioritized: untouched
	// beats clear — the ticket is neither ordered nor cleared.
	content := "# Unstarted\naaa: X\n\n# Unprioritized\naaa: X\n"

	orders, clearIDs, err := tickets.ParseReorderPage(content, map[string]bool{idAAA: true})
	if err != nil {
		t.Fatalf("ParseReorderPage failed: %v", err)
	}

	if len(orders) != 0 {
		t.Errorf("expected no orders, got %+v", orders)
	}

	if len(clearIDs) != 0 {
		t.Errorf("expected no cleared IDs, got %v", clearIDs)
	}
}
