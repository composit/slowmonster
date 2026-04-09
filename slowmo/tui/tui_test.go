package tui_test

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tui"
)

func TestTopLevelTickets(t *testing.T) {
	t.Parallel()

	parentID := "parent-1"
	tickets := []*api.Ticket{
		{Id: "parent-1", Description: "Top level"},
		{Id: "child-1", Description: "Child", ParentId: &parentID},
	}

	m := tui.NewModel(tickets, nil, nil)
	visible := m.VisibleTickets()

	if len(visible) != 1 {
		t.Fatalf("expected 1 top-level ticket, got %d", len(visible))
	}

	if visible[0].GetId() != "parent-1" {
		t.Errorf("expected parent-1, got %s", visible[0].GetId())
	}
}

func TestDrillIntoChildren(t *testing.T) {
	t.Parallel()

	parentID := "parent-1"
	tickets := []*api.Ticket{
		{Id: "parent-1", Description: "Top level"},
		{Id: "child-1", Description: "Child one", ParentId: &parentID},
		{Id: "child-2", Description: "Child two", ParentId: &parentID},
	}

	m := tui.NewModel(tickets, nil, nil)

	// Press enter to drill into children of parent-1
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(tui.Model)

	visible := m.VisibleTickets()
	if len(visible) != 2 {
		t.Fatalf("expected 2 children, got %d", len(visible))
	}

	if visible[0].GetId() != "child-1" {
		t.Errorf("expected child-1, got %s", visible[0].GetId())
	}
}

func TestGoBack(t *testing.T) {
	t.Parallel()

	parentID := "parent-1"
	tickets := []*api.Ticket{
		{Id: "parent-1", Description: "Top level"},
		{Id: "child-1", Description: "Child", ParentId: &parentID},
	}

	m := tui.NewModel(tickets, nil, nil)

	// Drill in
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(tui.Model)

	// Go back
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlO})
	m = updated.(tui.Model)

	visible := m.VisibleTickets()
	if len(visible) != 1 {
		t.Fatalf("expected 1 top-level after back, got %d", len(visible))
	}
}

func TestVisibleTicketsSortedByOrder(t *testing.T) {
	t.Parallel()

	o1, o2, o3 := 3.0, 1.0, 2.0
	tickets := []*api.Ticket{
		{Id: "t-c", Description: "Third", Order: &o1},
		{Id: "t-a", Description: "First", Order: &o2},
		{Id: "t-b", Description: "Second", Order: &o3},
	}

	m := tui.NewModel(tickets, nil, nil)
	visible := m.VisibleTickets()

	want := []string{"t-a", "t-b", "t-c"}
	for i, id := range want {
		if visible[i].GetId() != id {
			t.Errorf("position %d: expected %s, got %s", i, id, visible[i].GetId())
		}
	}
}

func TestVisibleTicketsNilOrderSortLast(t *testing.T) {
	t.Parallel()

	o1 := 1.0
	tickets := []*api.Ticket{
		{Id: "t-b", Description: "No order"},
		{Id: "t-a", Description: "Has order", Order: &o1},
	}

	m := tui.NewModel(tickets, nil, nil)
	visible := m.VisibleTickets()

	if visible[0].GetId() != "t-a" {
		t.Errorf("expected ordered ticket first, got %s", visible[0].GetId())
	}

	if visible[1].GetId() != "t-b" {
		t.Errorf("expected unordered ticket last, got %s", visible[1].GetId())
	}
}

func TestCursorBounds(t *testing.T) {
	t.Parallel()

	tickets := []*api.Ticket{
		{Id: "t-1", Description: "First"},
		{Id: "t-2", Description: "Second"},
	}

	m := tui.NewModel(tickets, nil, nil)

	// Move up at top should stay at 0
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyUp})
	m = updated.(tui.Model)

	if vis := m.VisibleTickets(); vis[0].GetId() != "t-1" {
		t.Error("cursor should stay at first item")
	}

	// Move down
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = updated.(tui.Model)

	// Move down again at bottom should stay
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = updated.(tui.Model)

	view := m.View()
	if !strings.Contains(view, "> Second") {
		t.Errorf("cursor should be on Second, view:\n%s", view)
	}
}
