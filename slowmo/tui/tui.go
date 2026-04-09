// Package tui provides an interactive terminal interface for slowmo.
package tui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

var (
	cursorStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12"))
	headerStyle = lipgloss.NewStyle().Bold(true).Padding(0, 0, 1, 0)
)

// TUIClient combines the client interfaces needed by the TUI.
type TUIClient interface {
	client.TicketClient
	client.TimeClient
	client.AmountClient
}

// Model is the bubbletea model for the TUI.
type Model struct {
	tickets  []*api.Ticket
	cursor   int
	parentID *string // nil = top-level view
	stack    []stackEntry
	client   TUIClient
	ui       ui.Interactor
	status   string
	quitting bool
}

type stackEntry struct {
	parentID *string
	cursor   int
}

// NewModel creates a new TUI model with the given tickets.
// client and ui can be nil for testing display logic only.
func NewModel(tickets []*api.Ticket, c TUIClient, u ui.Interactor) Model {
	return Model{
		tickets: tickets,
		client:  c,
		ui:      u,
	}
}

// VisibleTickets returns the tickets that should be displayed in the current view.
func (m Model) VisibleTickets() []*api.Ticket {
	var visible []*api.Ticket

	for _, t := range m.tickets {
		if m.parentID == nil {
			if t.ParentId == nil {
				visible = append(visible, t)
			}
		} else {
			if t.ParentId != nil && *t.ParentId == *m.parentID {
				visible = append(visible, t)
			}
		}
	}

	sort.Slice(visible, func(i, j int) bool {
		oi, oj := visible[i].Order, visible[j].Order

		switch {
		case oi != nil && oj != nil:
			return *oi < *oj
		case oi != nil:
			return true
		case oj != nil:
			return false
		default:
			return visible[i].GetId() < visible[j].GetId()
		}
	})

	return visible
}

func (m Model) selectedTicket() *api.Ticket {
	visible := m.VisibleTickets()
	if len(visible) == 0 {
		return nil
	}

	return visible[m.cursor]
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	return nil
}

type ticketsRefreshedMsg struct {
	tickets []*api.Ticket
	err     error
}

type timeStartedMsg struct {
	ticketDesc string
	err        error
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		return m.handleKey(msg)
	case ticketsRefreshedMsg:
		if msg.err != nil {
			m.status = fmt.Sprintf("Error: %s", msg.err)
		} else {
			m.tickets = msg.tickets
			m.status = ""
			m.clampCursor()
		}

		return m, nil
	case timeStartedMsg:
		if msg.err != nil {
			m.status = fmt.Sprintf("Error: %s", msg.err)
		} else {
			m.status = fmt.Sprintf("Started: %s", msg.ticketDesc)
		}

		return m, nil
	}

	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	visible := m.VisibleTickets()

	switch msg.String() {
	case "q":
		if m.parentID != nil {
			return m.goBack(), nil
		}

		m.quitting = true

		return m, tea.Quit
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < len(visible)-1 {
			m.cursor++
		}
	case "enter":
		if t := m.selectedTicket(); t != nil {
			m.stack = append(m.stack, stackEntry{parentID: m.parentID, cursor: m.cursor})
			id := t.GetId()
			m.parentID = &id
			m.cursor = 0
		}
	case "ctrl+o", "esc":
		if m.parentID != nil {
			return m.goBack(), nil
		}
	case "e":
		if t := m.selectedTicket(); t != nil {
			return m, m.editTicket(t.GetId())
		}
	case "n":
		if t := m.selectedTicket(); t != nil {
			return m, m.editNotes(t.GetId())
		}
	case "s":
		if t := m.selectedTicket(); t != nil {
			return m, m.startTime(t)
		}
	}

	return m, nil
}

func (m Model) goBack() Model {
	if len(m.stack) > 0 {
		last := m.stack[len(m.stack)-1]
		m.stack = m.stack[:len(m.stack)-1]
		m.parentID = last.parentID
		m.cursor = last.cursor
	}

	return m
}

func (m *Model) clampCursor() {
	visible := m.VisibleTickets()
	if m.cursor >= len(visible) {
		m.cursor = max(0, len(visible)-1)
	}
}

func (m Model) editTicket(ticketID string) tea.Cmd {
	return tea.Exec(
		editExec{client: m.client.(tickets.EditClient), ui: m.ui, id: ticketID},
		func(err error) tea.Msg {
			if err != nil {
				return ticketsRefreshedMsg{err: err}
			}

			refreshed, fetchErr := m.client.GetTickets()

			return ticketsRefreshedMsg{tickets: refreshed, err: fetchErr}
		},
	)
}

func (m Model) editNotes(ticketID string) tea.Cmd {
	return tea.Exec(
		notesExec{client: m.client, ui: m.ui, id: ticketID},
		func(err error) tea.Msg {
			if err != nil {
				return ticketsRefreshedMsg{err: err}
			}

			refreshed, fetchErr := m.client.GetTickets()

			return ticketsRefreshedMsg{tickets: refreshed, err: fetchErr}
		},
	)
}

func (m Model) startTime(t *api.Ticket) tea.Cmd {
	return func() tea.Msg {
		now := time.Now().UTC()
		tm := api.Time{
			TicketId:  t.GetId(),
			StartedAt: now.UnixNano(),
		}

		err := m.client.CreateTime(&tm)

		return timeStartedMsg{ticketDesc: t.GetDescription(), err: err}
	}
}

// View implements tea.Model.
func (m Model) View() string {
	if m.quitting {
		return ""
	}

	var b strings.Builder

	b.WriteString(headerStyle.Render(m.headerText()))
	b.WriteString("\n")

	visible := m.VisibleTickets()
	if len(visible) == 0 {
		b.WriteString("  (no tickets)\n")
	}

	for i, t := range visible {
		line := t.GetDescription()
		if i == m.cursor {
			b.WriteString(cursorStyle.Render("> "+line) + "\n")
		} else {
			b.WriteString("  " + line + "\n")
		}
	}

	b.WriteString("\n")

	if m.status != "" {
		b.WriteString(m.status + "\n")
	}

	b.WriteString(m.helpText())

	return b.String()
}

func (m Model) headerText() string {
	if m.parentID == nil {
		return "Tickets"
	}

	for _, t := range m.tickets {
		if t.GetId() == *m.parentID {
			return fmt.Sprintf("Children of: %s", t.GetDescription())
		}
	}

	return "Children"
}

func (m Model) helpText() string {
	if m.parentID != nil {
		return "j/k: move  enter: children  e: edit  n: notes  s: start  ctrl-o: back  q: back"
	}

	return "j/k: move  enter: children  e: edit  n: notes  s: start  q: quit"
}
