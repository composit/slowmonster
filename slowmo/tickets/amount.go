package tickets

import (
	"context"
	"fmt"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

// Amount is numerical value tied to a ticket at a specific time
type Amount struct {
	AmountedAt  time.Time `json:"amounted_at"`
	Description string    `json:"ticket_description,omitempty"`
	ID          string    `json:"id,omitempty"`
	TicketID    string    `json:"ticket_id"`
	Amount      float64   `json:"amount"`
}

// Add adds a new amount to a ticket
func Add(ctx context.Context, c client.AmountClient, u ui.Interactor, ticketID string, a float64, amountedAt time.Time) error {
	am := api.Amount{
		TicketId:   ticketID,
		Amount:     a,
		AmountedAt: amountedAt.UnixNano(),
	}

	if err := c.CreateAmount(ctx, &am); err != nil {
		return fmt.Errorf("API error: %w", err)
	}

	u.Displayf("%f added to ticket\n", a)

	return nil
}

// AToAmount converts an API amount into the domain Amount type.
func AToAmount(a *api.Amount) Amount {
	return Amount{
		ID:          a.GetId(),
		TicketID:    a.GetTicketId(),
		Description: a.GetDescription(),
		Amount:      a.GetAmount(),
		AmountedAt:  time.Unix(0, a.GetAmountedAt()),
	}
}

func amountToA(a *Amount) *api.Amount {
	return &api.Amount{
		TicketId:    a.TicketID,
		Description: a.Description,
		Amount:      a.Amount,
		AmountedAt:  a.AmountedAt.UnixNano(),
	}
}
