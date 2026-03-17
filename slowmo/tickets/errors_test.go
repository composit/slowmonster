package tickets_test

import (
	"errors"
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

var (
	errOne = errors.New("error one")
	errTwo = errors.New("error two")
	errNew = errors.New("new error")
)

func TestLineErrorsError(t *testing.T) {
	t.Parallel()

	l := tickets.LineError{
		LineErrors: []tickets.LineErr{
			{
				Line:  "line one",
				Error: errOne,
			},
			{
				Line:  "line two",
				Error: errTwo,
			},
		},
	}

	expected := `There were 2 errors processing those times

error one
line one

error two
line two

`

	if l.Error() != expected {
		t.Error()
	}
}

func TestLineErrorsAppendErr(t *testing.T) {
	t.Parallel()

	l := tickets.LineError{
		LineErrors: []tickets.LineErr{
			{
				Line:  "line one",
				Error: errOne,
			},
		},
	}

	l.AppendErr("new line", errNew)

	if len(l.LineErrors) != 2 {
		t.Error("wrong number of line errors")
	}

	if l.LineErrors[1].Error.Error() != "new error" {
		t.Error("unexpected error in LineErrors")
	}
}

func TestErrWithoutLineErrors(t *testing.T) {
	t.Parallel()

	if le := &(tickets.LineError{}); le.Err() != nil {
		t.Errorf("empty LineErr should return nil, not %s", le.Err().Error())
	}
}
