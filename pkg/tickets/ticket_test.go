package tickets_test

import (
	"strings"
	"testing"

	"github.com/composit/slowmo/pkg/auth"
	"github.com/composit/slowmo/pkg/tickets"
)

func TestCreateTicket(t *testing.T) {
	api := SMStub()
	s := auth.NewSession(api.URL, "/dev/null")

	if err := tickets.Create(s, "good ole ticket"); err != nil {
		t.Error(err)
	}
}

func TestCreateBadTicket(t *testing.T) {
	api := SMStub()
	s := auth.NewSession(api.URL, "/dev/null")

	err := tickets.Create(s, "")
	if err == nil {
		t.Error("should have failed to create bad ticket")
	}

	if !strings.Contains(err.Error(), "there was an error creating the ticket") {
		t.Errorf("bad error message: %s", err)
	}
}
