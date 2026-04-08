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

	// Press 't' to drill into children of parent-1
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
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
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	m = updated.(tui.Model)

	// Go back
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'b'}})
	m = updated.(tui.Model)

	visible := m.VisibleTickets()
	if len(visible) != 1 {
		t.Fatalf("expected 1 top-level after back, got %d", len(visible))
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
