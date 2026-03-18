// Package tickets provides ticket, time, and amount management for the slowmo CLI.
package tickets

import (
	"bytes"
	"fmt"
)

// LineErr represents an error parsing a line in the time edit file
type LineErr struct {
	Error error
	Line  string
}

// LineError holds a collection of line parsing errors.
type LineError struct {
	LineErrors []LineErr
}

// Error implements the error interface
func (l *LineError) Error() string {
	b := bytes.NewBufferString("There")

	if e := len(l.LineErrors); e == 1 {
		b.WriteString(" was one error")
	} else {
		fmt.Fprintf(b, " were %d errors", e)
	}

	b.WriteString(" processing those times")
	b.WriteByte('\n')
	b.WriteByte('\n')

	for _, e := range l.LineErrors {
		// err is always nil
		b.WriteString(e.Error.Error())
		b.WriteByte('\n')
		b.WriteString(e.Line)
		b.WriteByte('\n')
		b.WriteByte('\n')
	}

	return b.String()
}

// AppendErr appends a LineErr to LineErrors
func (l *LineError) AppendErr(line string, err error) {
	l.LineErrors = append(l.LineErrors, LineErr{
		Line:  line,
		Error: err,
	})
}

// Err returns nil if the LineErrors does not have a LineErr,
// otherwise it returns itself
func (l *LineError) Err() error {
	if len(l.LineErrors) == 0 {
		return nil
	}

	return l
}

type editError struct {
	Errors []error
}

func (e *editError) Error() string {
	b := bytes.NewBuffer([]byte{})

	for _, e := range e.Errors {
		b.WriteString(e.Error())
		b.WriteByte('\n')
	}

	return b.String()
}
