package client

import (
	"context"
	"fmt"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

// InvoiceClient is the interface to the invoices API.
type InvoiceClient interface {
	GenerateInvoice(ticketID string, year, month int32) (*api.Invoice, error)
}

// GenerateInvoice asks the server to compute an invoice for ticketID and the
// given calendar (year, month).
func (s *Session) GenerateInvoice(ticketID string, year, month int32) (*api.Invoice, error) {
	inv, err := s.invoices.GenerateInvoice(context.Background(), &api.GenerateInvoiceRequest{
		TicketId: ticketID,
		Year:     year,
		Month:    month,
	})
	if err != nil {
		return nil, fmt.Errorf("calling GenerateInvoice: %w", err)
	}

	return inv, nil
}
