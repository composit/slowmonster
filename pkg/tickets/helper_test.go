package tickets_test

import (
	"encoding/json"
	"io"
	"io/ioutil"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/composit/slowmo/pkg/auth"
	"github.com/composit/slowmo/pkg/tickets"
)

func newTestSession() *auth.Session {
	api := SMStub()
	return auth.NewSession(api.URL, "/dev/null", time.Local)
}

func SMStub() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "GET":
			switch r.RequestURI {
			case "/api/tickets":
				w.Write([]byte(`{"data":
					[{"id":123,
					"description":"pretty good ticket",
					"closed_at":"2017-01-01T00:01:02.000000Z",
					"priority":456}]}`))
				return
			case "/api/times":
				w.Write([]byte(`{"data":
					[{"id":123,
					"ticket_id":456,
					"started_at":"2017-01-01T00:01:02.000000Z",
					"broke_at":"2017-01-01T00:01:02.000000Z",
					"ended_at":"2017-01-01T00:01:02.000000Z"}]}`))
				return
			}
		case "POST":
			switch r.RequestURI {
			case "/api/amounts":
				a := struct {
					Amount tickets.Amount `json:"amount"`
				}{}

				if err := unmarshalBody(r.Body, &a); err != nil {
					panic(err)
				}

				if a.Amount.TicketID == 123 {
					w.WriteHeader(201)
					return
				}

			case "/api/tickets":
				t := struct {
					Ticket tickets.Ticket `json:"ticket"`
				}{}

				if err := unmarshalBody(r.Body, &t); err != nil {
					panic(err)
				}

				if t.Ticket.Description == "" {
					w.WriteHeader(400)
					return
				}

				w.WriteHeader(201)
				return

			case "/api/times":
				t := struct {
					Time tickets.Time `json:"time"`
				}{}

				if err := unmarshalBody(r.Body, &t); err != nil {
					panic(err)
				}

				if t.Time.TicketID == 123 {
					w.WriteHeader(201)
					return
				}
			}
		case "PATCH":
			switch r.RequestURI {
			case "/api/times/789":
				t := struct {
					Time tickets.Time `json:"time"`
				}{}

				if err := unmarshalBody(r.Body, &t); err != nil {
					panic(err)
				}

				if !t.Time.EndedAt.IsZero() {
					w.WriteHeader(200)
					return
				}
			case "/api/times/234":
				t := struct {
					Time tickets.Time `json:"time"`
				}{}

				if err := unmarshalBody(r.Body, &t); err != nil {
					panic(err)
				}

				if !t.Time.BrokeAt.IsZero() {
					w.WriteHeader(200)
					return
				}
			}
		}

		w.WriteHeader(400)
		return
	}))
}

func unmarshalBody(body io.ReadCloser, a interface{}) error {
	defer body.Close()
	rBody, err := ioutil.ReadAll(body)
	if err != nil {
		return err
	}

	if err := json.Unmarshal(rBody, &a); err != nil {
		return err
	}

	return nil
}
