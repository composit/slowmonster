// Package ui provides user interaction interfaces for the slowmo CLI.
package ui

import (
	"errors"
	"time"
)

// ErrSelectionCanceled is returned when the user cancels an interactive selection.
var ErrSelectionCanceled = errors.New("selection canceled")

// Interactor is the interface that allows input/output from/to the user
type Interactor interface {
	Wait() error
	Edit(content []byte, ext string) ([]byte, error)
	Select(items []string) (string, error)
	Display(args ...any)
	Displayf(format string, args ...any)
	Displayln(args ...any)
	Read() (string, error)
	ReadPassword() (string, error)
	SetLocation(loc *time.Location)
	Location() *time.Location
}
