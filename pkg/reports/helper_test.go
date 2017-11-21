package reports_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/composit/slowmo/pkg/auth"
	"github.com/composit/slowmo/pkg/reports"
)

func newTestSession() *auth.Session {
	api := APIStub()
	return auth.NewSession(api.URL, "/dev/null", time.Local)
}

func APIStub() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "GET":
			switch r.URL.Path {
			case "/api/reports":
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
		}
		w.WriteHeader(400)
		return
	}))
}
