package api

import (
	"log"

	context "golang.org/x/net/context"
)

// List lists a user's tickets
func (s *Server) List(ctx context.Context, q *TicketQuery) (*Ticket, error) {
	log.Printf("###### received user_id: %d", q.UserId)
	//TODO
	return &Ticket{}, nil
}
