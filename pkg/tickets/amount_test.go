package tickets_test

import (
	"strings"
	"testing"
	"time"

	"github.com/composit/slowmo/pkg/auth"
	"github.com/composit/slowmo/pkg/tickets"
)

func TestAddAmount(t *testing.T) {
	api := SMStub()
	s := auth.NewSession(api.URL, "/dev/null")

	if err := tickets.Add(s, 123, 456.7, time.Now().UTC()); err != nil {
		t.Error(err)
	}
}

func TestAddBadAmount(t *testing.T) {
	api := SMStub()
	s := auth.NewSession(api.URL, "/dev/null")

	// a ticket id that the user does not have access to
	err := tickets.Add(s, 456, 456.7, time.Now().UTC())
	if err == nil {
		t.Error("should have failed to add to the ticket")
	}

	if !strings.Contains(err.Error(), "there was an error adding to the ticket") {
		t.Errorf("bad error message: %s", err)
	}
}
