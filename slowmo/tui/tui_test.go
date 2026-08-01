package tui_test

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tui"
)

const parentOneID = "parent-1"

// asModel asserts that m is a tui.Model and returns it, failing the test otherwise.
func asModel(t *testing.T, m tea.Model) tui.Model {
	t.Helper()

	model, ok := m.(tui.Model)
	if !ok {
		t.Fatalf("expected tui.Model, got %T", m)
	}

	return model
}

func TestTopLevelTickets(t *testing.T) {
	t.Parallel()

	parentID := parentOneID
	tickets := []*api.Ticket{
		{Id: parentOneID, Description: "Top level"},
		{Id: "child-1", Description: "Child", ParentId: &parentID},
	}

	m := tui.NewModel(t.Context(), tickets, nil, nil)
	visible := m.VisibleTickets()

	if len(visible) != 1 {
		t.Fatalf("expected 1 top-level ticket, got %d", len(visible))
	}

	if visible[0].GetId() != parentOneID {
		t.Errorf("expected parent-1, got %s", visible[0].GetId())
	}
}

func TestDrillIntoChildren(t *testing.T) {
	t.Parallel()

	parentID := parentOneID
	tickets := []*api.Ticket{
		{Id: parentOneID, Description: "Top level"},
		{Id: "child-1", Description: "Child one", ParentId: &parentID},
		{Id: "child-2", Description: "Child two", ParentId: &parentID},
	}

	m := tui.NewModel(t.Context(), tickets, nil, nil)

	// Press enter to drill into children of parent-1
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = asModel(t, updated)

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

	parentID := parentOneID
	tickets := []*api.Ticket{
		{Id: parentOneID, Description: "Top level"},
		{Id: "child-1", Description: "Child", ParentId: &parentID},
	}

	m := tui.NewModel(t.Context(), tickets, nil, nil)

	// Drill in
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = asModel(t, updated)

	// Go back
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlO})
	m = asModel(t, updated)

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

	m := tui.NewModel(t.Context(), tickets, nil, nil)
	visible := m.VisibleTickets()

	want := []string{"t-a", "t-b", "t-c"}
	if len(visible) != len(want) {
		t.Fatalf("expected %d visible tickets, got %d", len(want), len(visible))
	}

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

	m := tui.NewModel(t.Context(), tickets, nil, nil)

	visible := m.VisibleTickets()
	if len(visible) < 2 {
		t.Fatalf("expected 2 visible tickets, got %d", len(visible))
	}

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

	m := tui.NewModel(t.Context(), tickets, nil, nil)

	// Move up at top should stay at 0
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyUp})
	m = asModel(t, updated)

	vis := m.VisibleTickets()
	if len(vis) == 0 {
		t.Fatal("expected at least one visible ticket")
	}

	if vis[0].GetId() != "t-1" {
		t.Error("cursor should stay at first item")
	}

	// Move down
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = asModel(t, updated)

	// Move down again at bottom should stay
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = asModel(t, updated)

	view := m.View()
	if !strings.Contains(view, "> Second") {
		t.Errorf("cursor should be on Second, view:\n%s", view)
	}
}
