package tickets_test

import (
	"encoding/json"
	"io/ioutil"
	"net/http"
	"net/http/httptest"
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

func SMStub() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			switch r.RequestURI {
			case "/api/tickets":
				defer r.Body.Close()
				rBody, err := ioutil.ReadAll(r.Body)
				if err != nil {
					panic(err)
				}

				t := struct {
					Ticket tickets.Ticket `json:"ticket"`
				}{}

				if err := json.Unmarshal(rBody, &t); err != nil {
					panic(err)
				}

				if t.Ticket.Description == "" {
					w.WriteHeader(400)
				}

				w.WriteHeader(201)
			}

		}
	}))
}
