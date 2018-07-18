package api

import (
	"log"
)

//GetTickets lists a user's tickets
func (s *Server) GetTickets(q *TicketQuery, stream TicketServ_GetTicketsServer) error {
	log.Printf("###### received user_id: %d", q.UserId)

	stream.Send(&Ticket{Id: 1})
	stream.Send(&Ticket{Id: 2})

	return nil
}
