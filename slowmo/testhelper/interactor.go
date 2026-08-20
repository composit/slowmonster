// Package testhelper provides test doubles for the slowmo UI interfaces.
package testhelper

import (
	"bytes"
	"errors"
	"fmt"
	"time"
)

// ErrEditMismatch is returned when the edit input does not match the expected value.
var ErrEditMismatch = errors.New("edit mismatch")

// Returner implements interactor and allows a test to determine the inputs and outputs of an edit.
type Returner struct {
	readStr     string
	readPwd     string
	selectStr   string
	selectErr   error
	printOut    *bytes.Buffer
	loc         *time.Location
	editIn      []byte
	editOut     []byte
	editQueue   [][]byte
	readQueue   []string
	selectQueue []selectStep
	selectShown [][]string
}

type selectStep struct {
	err   error
	value string
}

// NewReturner returns an instance of Returner with input and output.
func NewReturner() *Returner {
	return &Returner{
		printOut: bytes.NewBuffer([]byte{}),
		loc:      time.UTC,
	}
}

// SetEdits sets the editIn and editOut values on the returner.
func (r *Returner) SetEdits(i, o []byte) {
	r.editIn = i
	r.editOut = o
}

// SetEditQueue sets a queue of outputs for sequential Edit calls.
// Each call to Edit returns the next item in the queue, ignoring input matching.
func (r *Returner) SetEditQueue(outputs ...[]byte) {
	r.editQueue = outputs
}

// SetReadQueue sets a queue of strings returned in order by successive Read calls.
// Once exhausted, falls back to the value set by SetReads.
func (r *Returner) SetReadQueue(values ...string) {
	r.readQueue = append([]string(nil), values...)
}

// SetSelectQueue sets a queue of values returned in order by successive Select calls.
// Once exhausted, falls back to the values set by SetSelect.
func (r *Returner) SetSelectQueue(values ...string) {
	steps := make([]selectStep, len(values))
	for i, v := range values {
		steps[i] = selectStep{value: v}
	}

	r.selectQueue = steps
}

// SetReads sets the readStr and readPwd values on the returner.
func (r *Returner) SetReads(s, p string) {
	r.readStr = s
	r.readPwd = p
}

// SetSelect sets the selectStr and selectErr values on the returner.
func (r *Returner) SetSelect(s string, err error) {
	r.selectStr = s
	r.selectErr = err
}

// SetLoc sets the loc value on the returner.
func (r *Returner) SetLoc(l *time.Location) {
	r.loc = l
}

// Wait implements interactor, but does nothing.
func (r *Returner) Wait() error {
	return nil
}

// Select returns the stored selectStr and selectErr. It records the items it
// was presented so tests can assert what was offered for selection.
func (r *Returner) Select(items []string) (string, error) {
	r.selectShown = append(r.selectShown, append([]string(nil), items...))

	if len(r.selectQueue) > 0 {
		s := r.selectQueue[0]
		r.selectQueue = r.selectQueue[1:]

		return s.value, s.err
	}

	return r.selectStr, r.selectErr
}

// Edit checks that input matches expected and returns output.
// If an edit queue is set, it returns the next item from the queue instead.
func (r *Returner) Edit(og []byte, _ string) ([]byte, error) {
	if len(r.editQueue) > 0 {
		out := r.editQueue[0]
		r.editQueue = r.editQueue[1:]

		return out, nil
	}

	if !bytes.Equal(og, r.editIn) {
		return []byte{}, fmt.Errorf("unexpected input\ngot:      '%s'\nexpected: '%s': %w", og, r.editIn, ErrEditMismatch)
	}

	return r.editOut, nil
}

// Display adds a string to the printOut buffer.
func (r *Returner) Display(a ...any) {
	if _, err := fmt.Fprint(r.printOut, a...); err != nil {
		panic(err)
	}
}

// Displayf adds a formatted string to the printOut buffer.
func (r *Returner) Displayf(c string, a ...any) {
	if _, err := fmt.Fprintf(r.printOut, c, a...); err != nil {
		panic(err)
	}
}

// Displayln adds a string plus newline to the printOut buffer.
func (r *Returner) Displayln(a ...any) {
	if _, err := fmt.Fprintln(r.printOut, a...); err != nil {
		panic(err)
	}
}

// Read returns the stored readStr.
func (r *Returner) Read() (string, error) {
	if len(r.readQueue) > 0 {
		v := r.readQueue[0]
		r.readQueue = r.readQueue[1:]

		return v, nil
	}

	return r.readStr, nil
}

// ReadPassword returns the stored readPwd.
func (r *Returner) ReadPassword() (string, error) {
	return r.readPwd, nil
}

// SetLocation sets the location.
func (r *Returner) SetLocation(l *time.Location) {
	r.loc = l
}

// Location returns the stored loc.
func (r *Returner) Location() *time.Location {
	return r.loc
}

// Output returns the captured output as a string.
func (r *Returner) Output() string {
	return r.printOut.String()
}

// SelectShown returns the items presented to each Select call, in order.
func (r *Returner) SelectShown() [][]string {
	return r.selectShown
}
