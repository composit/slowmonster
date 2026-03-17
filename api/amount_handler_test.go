package api

import (
	"context"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// Mock stream for testing GetAmounts
type mockAmountStream struct {
	ctx     context.Context
	amounts []*Amount
	sendErr error
}

func (m *mockAmountStream) Send(a *Amount) error {
	if m.sendErr != nil {
		return m.sendErr
	}
	m.amounts = append(m.amounts, a)
	return nil
}

func (m *mockAmountStream) Context() context.Context {
	return m.ctx
}

func TestAToAmount(t *testing.T) {
	tests := []struct {
		name     string
		input    *Amount
		expected *tickets.Amount
	}{
		{
			name: "with timestamp",
			input: &Amount{
				Id:          1,
				TicketId:    2,
				Description: "Test amount",
				Amount:      100.50,
				AmountedAt:  time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC).UnixNano(),
			},
			expected: &tickets.Amount{
				ID:          1,
				TicketID:    2,
				Description: "Test amount",
				Amount:      100.50,
			},
		},
		{
			name: "without timestamp",
			input: &Amount{
				Id:          3,
				TicketId:    4,
				Description: "No time",
				Amount:      50.25,
				AmountedAt:  0,
			},
			expected: &tickets.Amount{
				ID:          3,
				TicketID:    4,
				Description: "No time",
				Amount:      50.25,
				AmountedAt:  nil,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := aToAmount(tt.input)

			if result.ID != tt.expected.ID {
				t.Errorf("ID mismatch: got %d, want %d", result.ID, tt.expected.ID)
			}
			if result.TicketID != tt.expected.TicketID {
				t.Errorf("TicketID mismatch: got %d, want %d", result.TicketID, tt.expected.TicketID)
			}
			if result.Description != tt.expected.Description {
				t.Errorf("Description mismatch: got %s, want %s", result.Description, tt.expected.Description)
			}
			if result.Amount != tt.expected.Amount {
				t.Errorf("Amount mismatch: got %f, want %f", result.Amount, tt.expected.Amount)
			}

			// Check timestamp conversion
			if tt.input.AmountedAt > 0 && result.AmountedAt == nil {
				t.Error("Expected non-nil AmountedAt")
			}
			if tt.input.AmountedAt == 0 && result.AmountedAt != nil {
				t.Error("Expected nil AmountedAt")
			}
		})
	}
}

func TestAmountToA(t *testing.T) {
	now := time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name     string
		input    *tickets.Amount
		expected *Amount
	}{
		{
			name: "with timestamp",
			input: &tickets.Amount{
				ID:          1,
				TicketID:    2,
				Description: "Test amount",
				Amount:      100.50,
				AmountedAt:  &now,
			},
			expected: &Amount{
				Id:          1,
				TicketId:    2,
				Description: "Test amount",
				Amount:      100.50,
				AmountedAt:  now.UnixNano(),
			},
		},
		{
			name: "without timestamp",
			input: &tickets.Amount{
				ID:          3,
				TicketID:    4,
				Description: "No time",
				Amount:      50.25,
				AmountedAt:  nil,
			},
			expected: &Amount{
				Id:          3,
				TicketId:    4,
				Description: "No time",
				Amount:      50.25,
				AmountedAt:  0,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := amountToA(tt.input)

			if result.Id != tt.expected.Id {
				t.Errorf("Id mismatch: got %d, want %d", result.Id, tt.expected.Id)
			}
			if result.TicketId != tt.expected.TicketId {
				t.Errorf("TicketId mismatch: got %d, want %d", result.TicketId, tt.expected.TicketId)
			}
			if result.Description != tt.expected.Description {
				t.Errorf("Description mismatch: got %s, want %s", result.Description, tt.expected.Description)
			}
			if result.Amount != tt.expected.Amount {
				t.Errorf("Amount mismatch: got %f, want %f", result.Amount, tt.expected.Amount)
			}
			if result.AmountedAt != tt.expected.AmountedAt {
				t.Errorf("AmountedAt mismatch: got %d, want %d", result.AmountedAt, tt.expected.AmountedAt)
			}
		})
	}
}

func TestAToAmountQuery(t *testing.T) {
	tests := []struct {
		name     string
		input    *AmountQuery
		expected *tickets.AmountQuery
	}{
		{
			name: "with both timestamps",
			input: &AmountQuery{
				AmountedAfter:  time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC).UnixNano(),
				AmountedBefore: time.Date(2021, 12, 31, 23, 59, 59, 0, time.UTC).UnixNano(),
			},
			expected: &tickets.AmountQuery{},
		},
		{
			name: "with only after timestamp",
			input: &AmountQuery{
				AmountedAfter:  time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC).UnixNano(),
				AmountedBefore: 0,
			},
			expected: &tickets.AmountQuery{},
		},
		{
			name: "with no timestamps",
			input: &AmountQuery{
				AmountedAfter:  0,
				AmountedBefore: 0,
			},
			expected: &tickets.AmountQuery{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := aToAmountQuery(tt.input)

			// Check if timestamps are properly converted
			if tt.input.AmountedAfter > 0 && result.AmountedAfter == nil {
				t.Error("Expected non-nil AmountedAfter")
			}
			if tt.input.AmountedAfter == 0 && result.AmountedAfter != nil {
				t.Error("Expected nil AmountedAfter")
			}

			if tt.input.AmountedBefore > 0 && result.AmountedBefore == nil {
				t.Error("Expected non-nil AmountedBefore")
			}
			if tt.input.AmountedBefore == 0 && result.AmountedBefore != nil {
				t.Error("Expected nil AmountedBefore")
			}
		})
	}
}
