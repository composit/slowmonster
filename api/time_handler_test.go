package api

import (
	"context"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// Mock stream for testing GetTimes
type mockTimeStream struct {
	ctx     context.Context
	times   []*Time
	sendErr error
}

func (m *mockTimeStream) Send(t *Time) error {
	if m.sendErr != nil {
		return m.sendErr
	}
	m.times = append(m.times, t)
	return nil
}

func (m *mockTimeStream) Context() context.Context {
	return m.ctx
}

func TestAToTime(t *testing.T) {
	tests := []struct {
		name     string
		input    *Time
		expected *tickets.Time
	}{
		{
			name: "with all timestamps",
			input: &Time{
				Id:          1,
				TicketId:    2,
				Description: "Full time entry",
				StartedAt:   time.Date(2021, 1, 1, 10, 0, 0, 0, time.UTC).UnixNano(),
				BrokeAt:     time.Date(2021, 1, 1, 12, 0, 0, 0, time.UTC).UnixNano(),
				EndedAt:     time.Date(2021, 1, 1, 14, 0, 0, 0, time.UTC).UnixNano(),
			},
			expected: &tickets.Time{
				ID:          1,
				TicketID:    2,
				Description: "Full time entry",
			},
		},
		{
			name: "with only started timestamp",
			input: &Time{
				Id:          3,
				TicketId:    4,
				Description: "Started only",
				StartedAt:   time.Date(2021, 1, 1, 10, 0, 0, 0, time.UTC).UnixNano(),
				BrokeAt:     0,
				EndedAt:     0,
			},
			expected: &tickets.Time{
				ID:          3,
				TicketID:    4,
				Description: "Started only",
			},
		},
		{
			name: "with no timestamps",
			input: &Time{
				Id:          5,
				TicketId:    6,
				Description: "No times",
				StartedAt:   0,
				BrokeAt:     0,
				EndedAt:     0,
			},
			expected: &tickets.Time{
				ID:          5,
				TicketID:    6,
				Description: "No times",
				StartedAt:   nil,
				BrokeAt:     nil,
				EndedAt:     nil,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := aToTime(tt.input)
			
			if result.ID != tt.expected.ID {
				t.Errorf("ID mismatch: got %d, want %d", result.ID, tt.expected.ID)
			}
			if result.TicketID != tt.expected.TicketID {
				t.Errorf("TicketID mismatch: got %d, want %d", result.TicketID, tt.expected.TicketID)
			}
			if result.Description != tt.expected.Description {
				t.Errorf("Description mismatch: got %s, want %s", result.Description, tt.expected.Description)
			}
			
			// Check timestamp conversions
			if tt.input.StartedAt > 0 && result.StartedAt == nil {
				t.Error("Expected non-nil StartedAt")
			}
			if tt.input.StartedAt == 0 && result.StartedAt != nil {
				t.Error("Expected nil StartedAt")
			}
			
			if tt.input.BrokeAt > 0 && result.BrokeAt == nil {
				t.Error("Expected non-nil BrokeAt")
			}
			if tt.input.BrokeAt == 0 && result.BrokeAt != nil {
				t.Error("Expected nil BrokeAt")
			}
			
			if tt.input.EndedAt > 0 && result.EndedAt == nil {
				t.Error("Expected non-nil EndedAt")
			}
			if tt.input.EndedAt == 0 && result.EndedAt != nil {
				t.Error("Expected nil EndedAt")
			}
		})
	}
}

func TestTimeToA(t *testing.T) {
	startTime := time.Date(2021, 1, 1, 10, 0, 0, 0, time.UTC)
	brokeTime := time.Date(2021, 1, 1, 12, 0, 0, 0, time.UTC)
	endTime := time.Date(2021, 1, 1, 14, 0, 0, 0, time.UTC)
	
	tests := []struct {
		name     string
		input    *tickets.Time
		expected *Time
	}{
		{
			name: "with all timestamps",
			input: &tickets.Time{
				ID:          1,
				TicketID:    2,
				Description: "Full time entry",
				StartedAt:   &startTime,
				BrokeAt:     &brokeTime,
				EndedAt:     &endTime,
			},
			expected: &Time{
				Id:          1,
				TicketId:    2,
				Description: "Full time entry",
				StartedAt:   startTime.UnixNano(),
				BrokeAt:     brokeTime.UnixNano(),
				EndedAt:     endTime.UnixNano(),
			},
		},
		{
			name: "with only started timestamp",
			input: &tickets.Time{
				ID:          3,
				TicketID:    4,
				Description: "Started only",
				StartedAt:   &startTime,
				BrokeAt:     nil,
				EndedAt:     nil,
			},
			expected: &Time{
				Id:          3,
				TicketId:    4,
				Description: "Started only",
				StartedAt:   startTime.UnixNano(),
				BrokeAt:     0,
				EndedAt:     0,
			},
		},
		{
			name: "with no timestamps",
			input: &tickets.Time{
				ID:          5,
				TicketID:    6,
				Description: "No times",
				StartedAt:   nil,
				BrokeAt:     nil,
				EndedAt:     nil,
			},
			expected: &Time{
				Id:          5,
				TicketId:    6,
				Description: "No times",
				StartedAt:   0,
				BrokeAt:     0,
				EndedAt:     0,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := timeToA(tt.input)
			
			if result.Id != tt.expected.Id {
				t.Errorf("Id mismatch: got %d, want %d", result.Id, tt.expected.Id)
			}
			if result.TicketId != tt.expected.TicketId {
				t.Errorf("TicketId mismatch: got %d, want %d", result.TicketId, tt.expected.TicketId)
			}
			if result.Description != tt.expected.Description {
				t.Errorf("Description mismatch: got %s, want %s", result.Description, tt.expected.Description)
			}
			if result.StartedAt != tt.expected.StartedAt {
				t.Errorf("StartedAt mismatch: got %d, want %d", result.StartedAt, tt.expected.StartedAt)
			}
			if result.BrokeAt != tt.expected.BrokeAt {
				t.Errorf("BrokeAt mismatch: got %d, want %d", result.BrokeAt, tt.expected.BrokeAt)
			}
			if result.EndedAt != tt.expected.EndedAt {
				t.Errorf("EndedAt mismatch: got %d, want %d", result.EndedAt, tt.expected.EndedAt)
			}
		})
	}
}

func TestAToTimeQuery(t *testing.T) {
	tests := []struct {
		name     string
		input    *TimeQuery
		expected *tickets.TimeQuery
	}{
		{
			name: "with all fields",
			input: &TimeQuery{
				StartedAfter:  time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC).UnixNano(),
				StartedBefore: time.Date(2021, 12, 31, 23, 59, 59, 0, time.UTC).UnixNano(),
				OmitEnded:     true,
			},
			expected: &tickets.TimeQuery{
				OmitEnded: true,
			},
		},
		{
			name: "with only after timestamp",
			input: &TimeQuery{
				StartedAfter:  time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC).UnixNano(),
				StartedBefore: 0,
				OmitEnded:     false,
			},
			expected: &tickets.TimeQuery{
				OmitEnded: false,
			},
		},
		{
			name: "with no timestamps",
			input: &TimeQuery{
				StartedAfter:  0,
				StartedBefore: 0,
				OmitEnded:     true,
			},
			expected: &tickets.TimeQuery{
				OmitEnded: true,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := aToTimeQuery(tt.input)
			
			// Check if timestamps are properly converted
			if tt.input.StartedAfter > 0 && result.StartedAfter == nil {
				t.Error("Expected non-nil StartedAfter")
			}
			if tt.input.StartedAfter == 0 && result.StartedAfter != nil {
				t.Error("Expected nil StartedAfter")
			}
			
			if tt.input.StartedBefore > 0 && result.StartedBefore == nil {
				t.Error("Expected non-nil StartedBefore")
			}
			if tt.input.StartedBefore == 0 && result.StartedBefore != nil {
				t.Error("Expected nil StartedBefore")
			}
			
			if result.OmitEnded != tt.expected.OmitEnded {
				t.Errorf("OmitEnded mismatch: got %v, want %v", result.OmitEnded, tt.expected.OmitEnded)
			}
		})
	}
}

func TestTimeHandlerEdgeCases(t *testing.T) {
	t.Run("zero timestamp handling", func(t *testing.T) {
		// Test that zero timestamps result in nil time pointers
		zeroTime := &Time{
			Id:        1,
			TicketId:  1,
			StartedAt: 0,
			BrokeAt:   0,
			EndedAt:   0,
		}
		
		result := aToTime(zeroTime)
		if result.StartedAt != nil {
			t.Error("Expected StartedAt to be nil for zero timestamp")
		}
		if result.BrokeAt != nil {
			t.Error("Expected BrokeAt to be nil for zero timestamp")
		}
		if result.EndedAt != nil {
			t.Error("Expected EndedAt to be nil for zero timestamp")
		}
	})
	
	t.Run("very large timestamps", func(t *testing.T) {
		// Test handling of very large timestamps
		largeTime := &Time{
			Id:        1,
			TicketId:  1,
			StartedAt: 9223372036854775807, // Max int64 value
		}
		
		result := aToTime(largeTime)
		if result.StartedAt == nil {
			t.Error("Expected StartedAt to be set for large timestamp")
		}
	})
	
	t.Run("empty description", func(t *testing.T) {
		emptyDesc := &Time{
			Id:          1,
			TicketId:    1,
			Description: "",
			StartedAt:   time.Now().UnixNano(),
		}
		
		result := aToTime(emptyDesc)
		if result.Description != "" {
			t.Errorf("Expected empty description, got %s", result.Description)
		}
	})
}