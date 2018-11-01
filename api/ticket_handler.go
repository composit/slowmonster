package api

import (
	"log"

	"github.com/composit/slowmo/server/tickets"
)

//GetTickets lists a user's tickets
func (s *Server) GetTickets(q *TicketQuery, stream TicketServ_GetTicketsServer) error {
	log.Printf("###### received user_id: %d", q.UserId)

	t, err := tickets.GetTicketsByUserID(q.UserId)
	if err != nil {
		return err
	}

	for _, n := range t {
		stream.Send(ticketToA(n))
	}

	return nil
}

func ticketToA(t tickets.Ticket) *Ticket {
	return &Ticket{
		Id:          t.ID,
		Description: t.Description,
		ClosedAt:    t.ClosedAt.Unix(),
		DaysInWeek:  float64(t.DaysInWeek),
		Priority:    t.Priority,
	}
}
