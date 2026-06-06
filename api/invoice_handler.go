package api

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"git.sr.ht/~mr_mattr/slowmonster/internal/invoice"
)

// GenerateInvoice computes the invoice for a parent ticket over a calendar month.
func (s *Server) GenerateInvoice(ctx context.Context, req *GenerateInvoiceRequest) (*Invoice, error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting user ID: %w", err)
	}

	ticketID, err := uuid.Parse(req.GetTicketId())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "parsing ticket id: %v", err)
	}

	inv, err := invoice.Generate(ctx, userID, ticketID, int(req.GetYear()), time.Month(req.GetMonth()))
	if err != nil {
		switch {
		case errors.Is(err, invoice.ErrInvalidYear), errors.Is(err, invoice.ErrInvalidMonth):
			return nil, status.Errorf(codes.InvalidArgument, "%v", err)
		}

		return nil, fmt.Errorf("generating invoice: %w", err)
	}

	return invoiceToProto(&inv), nil
}

func invoiceToProto(inv *invoice.Invoice) *Invoice {
	out := &Invoice{
		TicketId:          inv.TicketID.String(),
		TicketDescription: inv.TicketDescription,
		PeriodStart:       inv.PeriodStart.UnixNano(),
		PeriodEnd:         inv.PeriodEnd.UnixNano(),
		Lines:             make([]*InvoiceLine, 0, len(inv.Lines)),
	}

	for _, ln := range inv.Lines {
		out.Lines = append(out.Lines, &InvoiceLine{
			TicketId:          ln.TicketID.String(),
			TicketDescription: ln.Description,
			TimeHours:         ln.TimeHours,
			AmountTotal:       ln.AmountTotal,
		})
	}

	return out
}
