package tui

import (
	"io"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

// editExec wraps tickets.EditTicket as a tea.ExecCommand so bubbletea
// releases the terminal while the editor runs.
type editExec struct {
	client tickets.EditClient
	ui     ui.Interactor
	id     string
}

func (e editExec) Run() error {
	return tickets.EditTicket(e.client, e.ui, e.id)
}

func (e editExec) SetStdin(r io.Reader)  { _ = r }
func (e editExec) SetStdout(w io.Writer) { _ = w }
func (e editExec) SetStderr(w io.Writer) { _ = w }

// notesExec wraps tickets.EditNotes as a tea.ExecCommand so bubbletea
// releases the terminal while the editor runs.
type notesExec struct {
	client client.TicketClient
	ui     ui.Interactor
	id     string
}

func (e notesExec) Run() error {
	return tickets.EditNotes(e.client, e.ui, e.id)
}

func (e notesExec) SetStdin(r io.Reader)  { _ = r }
func (e notesExec) SetStdout(w io.Writer) { _ = w }
func (e notesExec) SetStderr(w io.Writer) { _ = w }
