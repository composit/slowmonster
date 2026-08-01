package tui

import (
	"context"
	"fmt"
	"io"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

// notesExec wraps tickets.EditNotes as a tea.ExecCommand so bubbletea
// releases the terminal while the editor runs.
type notesExec struct {
	ctx    context.Context //nolint:containedctx // tea.ExecCommand's Run has no ctx param; the exec carries the program context
	client client.TicketClient
	ui     ui.Interactor
	id     string
}

func (e notesExec) Run() error {
	if err := tickets.EditNotes(e.ctx, e.client, e.ui, e.id); err != nil {
		return fmt.Errorf("editing notes: %w", err)
	}

	return nil
}

func (e notesExec) SetStdin(r io.Reader)  { _ = r }
func (e notesExec) SetStdout(w io.Writer) { _ = w }
func (e notesExec) SetStderr(w io.Writer) { _ = w }
