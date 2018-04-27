package tickets_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/composit/slowmo/cli/pkg/tickets"
	"github.com/composit/slowmo/cli/testhelper"
)

var timeHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		if r.RequestURI == "/api/times" {
			w.Write([]byte(`{"data":
					[{"id":123,
					"ticket_id":456,
					"started_at":"2017-01-01T00:01:02.000000Z",
					"broke_at":"2017-01-01T00:01:02.000000Z",
					"ended_at":"2017-01-01T00:01:02.000000Z"}]}`))
			return
		}
	case "POST":
		if r.RequestURI == "/api/times" {
			t := struct {
				Time tickets.Time `json:"time"`
			}{}

			if err := testhelper.UnmarshalBody(r.Body, &t); err != nil {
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

			if err := testhelper.UnmarshalBody(r.Body, &t); err != nil {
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

			if err := testhelper.UnmarshalBody(r.Body, &t); err != nil {
				panic(err)
			}

			if !t.Time.BrokeAt.IsZero() {
				w.WriteHeader(200)
				return
			}
		}
	}

	w.WriteHeader(400)
})

func TestStartTime(t *testing.T) {
	s := testhelper.NewTestSession(timeHandler)

	tm := time.Now().UTC()
	if err := tickets.Start(s, 123, &tm); err != nil {
		t.Error(err)
	}
}

func TestStartBadTime(t *testing.T) {
	s := testhelper.NewTestSession(timeHandler)

	tm := time.Now().UTC()
	// a ticket id that the user does not have access to
	err := tickets.Start(s, 456, &tm)
	if err == nil {
		t.Error("should have failed to start the ticket")
	}

	if !strings.Contains(err.Error(), "there was an error starting the ticket") {
		t.Errorf("bad error message: %s", err)
	}
}

func TestStopTime(t *testing.T) {
	s := testhelper.NewTestSession(timeHandler)

	tm := time.Now().UTC()
	if err := tickets.Stop(s, 789, &tm); err != nil {
		t.Error(err)
	}
}

func TestBreakTime(t *testing.T) {
	s := testhelper.NewTestSession(timeHandler)

	tm := time.Now().UTC()
	if err := tickets.Break(s, 234, &tm); err != nil {
		t.Error(err)
	}
}

// make sure the json doesn't include time "zero values"
func TestTimeValuesAreNullInJSON(t *testing.T) {
	tm := tickets.Time{}
	tj, err := json.Marshal(tm)
	if err != nil {
		t.Error(err)
	}

	if strings.Contains(string(tj), "ticket_id") {
		t.Errorf("should not include ticket_id: %s", tj)
	}

	if strings.Contains(string(tj), "description") {
		t.Errorf("should not include description: %s", tj)
	}

	if strings.Contains(string(tj), "started_at") {
		t.Errorf("should not include started_at: %s", tj)
	}

	if strings.Contains(string(tj), "broke_at") {
		t.Errorf("should not contain broke_at: %s", tj)
	}

	if strings.Contains(string(tj), "ended_at") {
		t.Errorf("should not contain ended_at: %s", tj)
	}
}

func TestListTimes(t *testing.T) {
	s := testhelper.NewTestSession(timeHandler)

	if err := tickets.ListTimes(s); err != nil {
		t.Error(err)
	}
}
