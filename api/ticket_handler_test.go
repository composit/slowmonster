package api

import (
	"context"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/keys"
	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// Mock stream for testing GetTickets
type mockTicketStream struct {
	ctx     context.Context
	tickets []*Ticket
	sendErr error
}

func (m *mockTicketStream) Send(t *Ticket) error {
	if m.sendErr != nil {
		return m.sendErr
	}
	m.tickets = append(m.tickets, t)
	return nil
}

func (m *mockTicketStream) Context() context.Context {
	return m.ctx
}

func TestAToTicket(t *testing.T) {
	tests := []struct {
		name     string
		input    *Ticket
		expected *tickets.Ticket
	}{
		{
			name: "complete ticket",
			input: &Ticket{
				Id:          1,
				Description: "Test ticket",
				ClosedAt:    time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC).Unix(),
				DaysInWeek:  5.5,
				Priority:    2,
			},
			expected: &tickets.Ticket{
				ID:          1,
				Description: "Test ticket",
				DaysInWeek:  5.5,
				Priority:    2,
			},
		},
		{
			name: "ticket with zero closed time",
			input: &Ticket{
				Id:          2,
				Description: "Open ticket",
				ClosedAt:    0,
				DaysInWeek:  7,
				Priority:    1,
			},
			expected: &tickets.Ticket{
				ID:          2,
				Description: "Open ticket",
				DaysInWeek:  7,
				Priority:    1,
			},
		},
		{
			name: "minimal ticket",
			input: &Ticket{
				Id:          3,
				Description: "",
				ClosedAt:    0,
				DaysInWeek:  0,
				Priority:    0,
			},
			expected: &tickets.Ticket{
				ID:          3,
				Description: "",
				DaysInWeek:  0,
				Priority:    0,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := aToTicket(tt.input)
			
			if result.ID != tt.expected.ID {
				t.Errorf("ID mismatch: got %d, want %d", result.ID, tt.expected.ID)
			}
			if result.Description != tt.expected.Description {
				t.Errorf("Description mismatch: got %s, want %s", result.Description, tt.expected.Description)
			}
			if result.DaysInWeek != tt.expected.DaysInWeek {
				t.Errorf("DaysInWeek mismatch: got %f, want %f", result.DaysInWeek, tt.expected.DaysInWeek)
			}
			if result.Priority != tt.expected.Priority {
				t.Errorf("Priority mismatch: got %d, want %d", result.Priority, tt.expected.Priority)
			}
			
			// Check ClosedAt is always set (even if to Unix epoch)
			if result.ClosedAt == nil {
				t.Error("Expected ClosedAt to be non-nil")
			}
		})
	}
}

func TestTicketToA(t *testing.T) {
	closedTime := time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)
	epochTime := time.Unix(0, 0)
	
	tests := []struct {
		name     string
		input    *tickets.Ticket
		expected *Ticket
	}{
		{
			name: "complete ticket",
			input: &tickets.Ticket{
				ID:          1,
				Description: "Test ticket",
				ClosedAt:    &closedTime,
				DaysInWeek:  5.5,
				Priority:    2,
			},
			expected: &Ticket{
				Id:          1,
				Description: "Test ticket",
				ClosedAt:    closedTime.Unix(),
				DaysInWeek:  5.5,
				Priority:    2,
			},
		},
		{
			name: "ticket with epoch time",
			input: &tickets.Ticket{
				ID:          2,
				Description: "Open ticket",
				ClosedAt:    &epochTime,
				DaysInWeek:  7,
				Priority:    1,
			},
			expected: &Ticket{
				Id:          2,
				Description: "Open ticket",
				ClosedAt:    0,
				DaysInWeek:  7,
				Priority:    1,
			},
		},
		{
			name: "minimal ticket",
			input: &tickets.Ticket{
				ID:          3,
				Description: "",
				ClosedAt:    &epochTime,
				DaysInWeek:  0,
				Priority:    0,
			},
			expected: &Ticket{
				Id:          3,
				Description: "",
				ClosedAt:    0,
				DaysInWeek:  0,
				Priority:    0,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ticketToA(tt.input)
			
			if result.Id != tt.expected.Id {
				t.Errorf("Id mismatch: got %d, want %d", result.Id, tt.expected.Id)
			}
			if result.Description != tt.expected.Description {
				t.Errorf("Description mismatch: got %s, want %s", result.Description, tt.expected.Description)
			}
			if result.ClosedAt != tt.expected.ClosedAt {
				t.Errorf("ClosedAt mismatch: got %d, want %d", result.ClosedAt, tt.expected.ClosedAt)
			}
			if result.DaysInWeek != tt.expected.DaysInWeek {
				t.Errorf("DaysInWeek mismatch: got %f, want %f", result.DaysInWeek, tt.expected.DaysInWeek)
			}
			if result.Priority != tt.expected.Priority {
				t.Errorf("Priority mismatch: got %d, want %d", result.Priority, tt.expected.Priority)
			}
		})
	}
}

func TestGetUserIDFromContext(t *testing.T) {
	tests := []struct {
		name          string
		setupContext  func() context.Context
		expectedID    int64
		expectedError bool
	}{
		{
			name: "valid user ID",
			setupContext: func() context.Context {
				return context.WithValue(context.Background(), keys.UserID{}, int64(123))
			},
			expectedID:    123,
			expectedError: false,
		},
		{
			name: "missing user ID",
			setupContext: func() context.Context {
				return context.Background()
			},
			expectedError: true,
		},
		{
			name: "wrong type for user ID",
			setupContext: func() context.Context {
				return context.WithValue(context.Background(), keys.UserID{}, "not-an-int64")
			},
			expectedError: true,
		},
		{
			name: "zero user ID",
			setupContext: func() context.Context {
				return context.WithValue(context.Background(), keys.UserID{}, int64(0))
			},
			expectedID:    0,
			expectedError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := tt.setupContext()
			id, err := getUserIDFromContext(ctx)
			
			if tt.expectedError && err == nil {
				t.Error("Expected error but got none")
			}
			if !tt.expectedError && err != nil {
				t.Errorf("Unexpected error: %v", err)
			}
			if !tt.expectedError && id != tt.expectedID {
				t.Errorf("ID mismatch: got %d, want %d", id, tt.expectedID)
			}
		})
	}
}

func TestTicketHandlerEdgeCases(t *testing.T) {
	t.Run("float32 to float64 conversion", func(t *testing.T) {
		// Test precision handling in DaysInWeek conversion
		ticket := &Ticket{
			Id:         1,
			DaysInWeek: 5.123456789, // High precision
		}
		
		result := aToTicket(ticket)
		// float32 will lose some precision
		if result.DaysInWeek != float32(ticket.DaysInWeek) {
			t.Errorf("DaysInWeek conversion mismatch: got %f, want %f", 
				result.DaysInWeek, float32(ticket.DaysInWeek))
		}
	})
	
	t.Run("negative priority", func(t *testing.T) {
		ticket := &Ticket{
			Id:       1,
			Priority: -1,
		}
		
		result := aToTicket(ticket)
		if result.Priority != -1 {
			t.Errorf("Expected negative priority to be preserved, got %d", result.Priority)
		}
	})
	
	t.Run("very long description", func(t *testing.T) {
		longDesc := make([]byte, 10000)
		for i := range longDesc {
			longDesc[i] = 'a'
		}
		
		ticket := &Ticket{
			Id:          1,
			Description: string(longDesc),
		}
		
		result := aToTicket(ticket)
		if len(result.Description) != len(ticket.Description) {
			t.Errorf("Description length mismatch: got %d, want %d", 
				len(result.Description), len(ticket.Description))
		}
	})
}