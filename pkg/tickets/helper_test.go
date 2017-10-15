package tickets_test

import (
	"encoding/json"
	"io/ioutil"
	"net/http"
	"net/http/httptest"

	"github.com/composit/slowmo/pkg/tickets"
)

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
					return
				}

				w.WriteHeader(201)

			case "/api/times":
				defer r.Body.Close()
				rBody, err := ioutil.ReadAll(r.Body)
				if err != nil {
					panic(err)
				}

				t := struct {
					Time tickets.Time `json:"time"`
				}{}

				if err := json.Unmarshal(rBody, &t); err != nil {
					panic(err)
				}

				if t.Time.TicketID == 123 {
					w.WriteHeader(201)
					return
				}

				w.WriteHeader(400)
			}
		}
	}))
}
