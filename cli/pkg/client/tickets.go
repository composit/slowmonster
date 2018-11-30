package client

import (
	"context"
	"io"
	"io/ioutil"

	"github.com/composit/slowmo/api"
	"github.com/pkg/errors"
	"google.golang.org/grpc/metadata"
)

//TicketClient is the interface to the tickets api
type TicketClient interface {
	GetTickets() ([]api.Ticket, error)
	CreateTicket(api.Ticket) error
	UpdateTicket(api.Ticket) error
	DeleteTicket(api.Ticket) error
}

//GetTickets calls the API to get tickets for the current user
func (s *Session) GetTickets() ([]api.Ticket, error) {
	c := api.NewTicketServClient(s.Conn)

	token, err := ioutil.ReadFile(s.TokenFile)
	if err != nil {
		return []api.Ticket{}, errors.Wrap(err, "failed to read token file")
	}

	md := metadata.Pairs("token", string(token))

	ctx := metadata.NewOutgoingContext(context.Background(), md)

	stream, err := c.GetTickets(ctx, &api.TicketQuery{})
	if err != nil {
		return []api.Ticket{}, errors.Wrap(err, "there was an error connecting to the tickets API")
	}

	tickets := []api.Ticket{}
	for {
		t, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			return tickets, errors.Wrap(err, "there was an error receiving tickets from the API")
		}

		tickets = append(tickets, *t)
	}

	return tickets, nil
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
