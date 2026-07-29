// Package tui provides an interactive terminal interface for slowmo.
package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

// Client combines the client interfaces needed by the TUI.
type Client interface {
	client.TicketClient
	client.TimeClient
	client.AmountClient
}

// Model is the bubbletea model for the TUI.
type Model struct {
	ctx      context.Context //nolint:containedctx // bubbletea's Update loop has no ctx param; the model carries the program context
	client   Client
	ui       ui.Interactor
	parentID *string
	status   string
	tickets  []*api.Ticket
	stack    []stackEntry
	cursor   int
	quitting bool
}

type stackEntry struct {
	parentID *string
	cursor   int
}

type ticketsRefreshedMsg struct {
	err     error
	tickets []*api.Ticket
}

type timeStartedMsg struct {
	err        error
	ticketDesc string
}

// NewModel creates a new TUI model with the given tickets.
// client and ui can be nil for testing display logic only.
func NewModel(ctx context.Context, ts []*api.Ticket, c Client, u ui.Interactor) Model {
	return Model{
		ctx:     ctx,
		tickets: ts,
		client:  c,
		ui:      u,
	}
}

// VisibleTickets returns the tickets that should be displayed in the current view.
//
//nolint:gocritic // Model is passed by value to satisfy tea.Model and the exported NewModel API
func (m Model) VisibleTickets() []*api.Ticket {
	var visible []*api.Ticket

	for _, t := range m.tickets {
		if m.parentID == nil {
			if t.ParentId == nil {
				visible = append(visible, t)
			}
		} else {
			if t.ParentId != nil && t.GetParentId() == *m.parentID {
				visible = append(visible, t)
			}
		}
	}

	tickets.SortByOrder(visible)

	return visible
}

// Init implements tea.Model.
//
//nolint:gocritic // Model is passed by value to satisfy tea.Model and the exported NewModel API
func (m Model) Init() tea.Cmd {
	return nil
}

// Update implements tea.Model.
//
//nolint:gocritic,ireturn // value receiver and tea.Model return type are required by tea.Model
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
			m = m.clampCursor()
		}

		return m, nil
	case timeStartedMsg:
		if msg.err != nil {
			m.status = fmt.Sprintf("Error: %s", msg.err)
		} else {
			m.status = "Started: " + msg.ticketDesc
		}

		return m, nil
	}

	return m, nil
}

// View implements tea.Model.
//
//nolint:gocritic // Model is passed by value to satisfy tea.Model and the exported NewModel API
func (m Model) View() string {
	if m.quitting {
		return ""
	}

	cursorStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12"))
	headerStyle := lipgloss.NewStyle().Bold(true).Padding(0, 0, 1, 0)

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

//nolint:gocritic // Model is passed by value to satisfy tea.Model and the exported NewModel API
func (m Model) handleKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "q":
		return m.handleQuit()
	case "up", "k":
		return m.moveCursor(-1), nil
	case "down", "j":
		return m.moveCursor(1), nil
	case "enter":
		return m.drillIn(), nil
	case "ctrl+o", "esc":
		if m.parentID != nil {
			return m.goBack(), nil
		}
	case "n", "s":
		if t := m.selectedTicket(); t != nil {
			return m, m.actionCmd(msg.String(), t)
		}
	}

	return m, nil
}

//nolint:gocritic // Model is passed by value to satisfy tea.Model and the exported NewModel API
func (m Model) handleQuit() (Model, tea.Cmd) {
	if m.parentID != nil {
		return m.goBack(), nil
	}

	m.quitting = true

	return m, tea.Quit
}

// moveCursor moves the cursor by delta within the bounds of the visible tickets.
//
//nolint:gocritic // Model is passed by value to satisfy tea.Model and the exported NewModel API
func (m Model) moveCursor(delta int) Model {
	visible := m.VisibleTickets()

	next := m.cursor + delta
	if next >= 0 && next < len(visible) {
		m.cursor = next
	}

	return m
}

// drillIn descends into the children of the selected ticket, remembering the
// current position on the stack.
//
//nolint:gocritic // Model is passed by value to satisfy tea.Model and the exported NewModel API
func (m Model) drillIn() Model {
	t := m.selectedTicket()
	if t == nil {
		return m
	}

	m.stack = append(m.stack, stackEntry{parentID: m.parentID, cursor: m.cursor})
	id := t.GetId()
	m.parentID = &id
	m.cursor = 0

	return m
}

// actionCmd returns the command to run for the "n" (notes) or "s" (start) keys.
//
//nolint:gocritic // Model is passed by value to satisfy tea.Model and the exported NewModel API
func (m Model) actionCmd(key string, t *api.Ticket) tea.Cmd {
	if key == "n" {
		return m.editNotes(t.GetId())
	}

	return m.startTime(t)
}

//nolint:gocritic // Model is passed by value to satisfy tea.Model and the exported NewModel API
func (m Model) selectedTicket() *api.Ticket {
	visible := m.VisibleTickets()
	if len(visible) == 0 {
		return nil
	}

	return visible[m.cursor]
}

//nolint:gocritic // Model is passed by value to satisfy tea.Model and the exported NewModel API
func (m Model) goBack() Model {
	if len(m.stack) > 0 {
		last := m.stack[len(m.stack)-1]
		m.stack = m.stack[:len(m.stack)-1]
		m.parentID = last.parentID
		m.cursor = last.cursor
	}

	return m
}

//nolint:gocritic // Model is passed by value to satisfy tea.Model and the exported NewModel API
func (m Model) clampCursor() Model {
	visible := m.VisibleTickets()
	if m.cursor >= len(visible) {
		m.cursor = max(0, len(visible)-1)
	}

	return m
}

//nolint:gocritic // Model is passed by value to satisfy tea.Model and the exported NewModel API
func (m Model) editNotes(ticketID string) tea.Cmd {
	return tea.Exec(
		notesExec{ctx: m.ctx, client: m.client, ui: m.ui, id: ticketID},
		func(err error) tea.Msg {
			if err != nil {
				return ticketsRefreshedMsg{err: err}
			}

			refreshed, fetchErr := m.client.GetTickets(m.ctx)

			return ticketsRefreshedMsg{tickets: refreshed, err: fetchErr}
		},
	)
}

//nolint:gocritic // Model is passed by value to satisfy tea.Model and the exported NewModel API
func (m Model) startTime(t *api.Ticket) tea.Cmd {
	return func() tea.Msg {
		now := time.Now().UTC()
		tm := api.Time{
			TicketId:  t.GetId(),
			StartedAt: now.UnixNano(),
		}

		err := m.client.CreateTime(m.ctx, &tm)

		return timeStartedMsg{ticketDesc: t.GetDescription(), err: err}
	}
}

//nolint:gocritic // Model is passed by value to satisfy tea.Model and the exported NewModel API
func (m Model) headerText() string {
	if m.parentID == nil {
		return "Tickets"
	}

	for _, t := range m.tickets {
		if t.GetId() == *m.parentID {
			return "Children of: " + t.GetDescription()
		}
	}

	return "Children"
}

//nolint:gocritic // Model is passed by value to satisfy tea.Model and the exported NewModel API
func (m Model) helpText() string {
	if m.parentID != nil {
		return "j/k: move  enter: children  e: edit  n: notes  s: start  ctrl-o: back  q: back"
	}

	return "j/k: move  enter: children  e: edit  n: notes  s: start  q: quit"
}
