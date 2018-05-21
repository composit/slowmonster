package client

import "github.com/composit/slowmo/api"

//TicketTotals calls the API and returns a slice of tickets
func (s *Session) TicketTotals(q api.TotalsQuery) ([]api.TotalReport, error) {
	//TODO
	return []api.TotalReport{}, nil
}
