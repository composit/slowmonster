package api

import (
	"log"

	context "golang.org/x/net/context"
)

//GetTickets lists a user's tickets
func (s *Server) GetTickets(ctx context.Context, q *TicketQuery) (*Ticket, error) {
	log.Printf("###### received user_id: %d", q.UserId)
	//TODO
	return &Ticket{}, nil
}
