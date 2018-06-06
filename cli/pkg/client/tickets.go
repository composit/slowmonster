package client

import "github.com/composit/slowmo/api"

//TicketClient is the interface to the tickets api
type TicketClient interface {
	GetTickets() ([]api.Ticket, error)
	CreateTicket(api.Ticket) error
	UpdateTicket(api.Ticket) error
	DeleteTicket(api.Ticket) error
}

//GetTickets calls the API to get tickets for the current user
func (s *Session) GetTickets() ([]api.Ticket, error) {
	//TODO
	return []api.Ticket{}, nil
}

//CreateTicket calls the API to create an amount
func (s *Session) CreateTicket(api.Ticket) error {
	//TODO
	return nil
}

//UpdateTicket calls the API to update an amount
func (s *Session) UpdateTicket(api.Ticket) error {
	//TODO
	return nil
}

//DeleteTicket calls the API to delete an amount
func (s *Session) DeleteTicket(api.Ticket) error {
	//TODO
	return nil
}
