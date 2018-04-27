package reports_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/composit/slowmo/cli/pkg/reports"
	"github.com/composit/slowmo/cli/testhelper"
)

var reportHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	fmt.Printf("###### %#v\n", r)
	fmt.Printf("###### %s - %s\n", r.Method, r.RequestURI)
	if r.Method == "GET" && strings.HasPrefix(r.RequestURI, "/api/reports") {
		q := r.URL.Query()
		if q["ticket_ids"][0] != "1,2" {
			w.WriteHeader(404)
			return
		}

		if q["type"][0] != "total" {
			w.WriteHeader(404)
			return
		}

		trs := struct {
			Tickets []reports.TicketReport `json:"tickets"`
		}{

			Tickets: []reports.TicketReport{
				reports.TicketReport{
					TicketID:    1,
					Description: "good ticket",
					Totals: []reports.Total{
						reports.Total{
							StartTime: time.Now().UTC(),
							EndTime:   time.Now().UTC(),
							Total:     123,
						},
					},
				},
				reports.TicketReport{
					TicketID:    1,
					Description: "bad ticket",
					Totals: []reports.Total{
						reports.Total{
							StartTime: time.Now().UTC(),
							EndTime:   time.Now().UTC(),
							Total:     456,
						},
					},
				},
			},
		}

		trb, err := json.Marshal(trs)
		if err != nil {
			panic(err)
		}

		w.Write([]byte(trb))
		return
	}

	w.WriteHeader(400)
	return
})

func TestReport(t *testing.T) {
	s := testhelper.NewTestSession(reportHandler)

	if err := reports.TicketTotals(s, []int{1, 2}, time.Now().UTC(), time.Now().UTC(), "total"); err != nil {
		t.Error(err)
	}
}
