package api //nolint:testpackage // tests need access to unexported conversion functions

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

func TestAToTime(t *testing.T) { //nolint:funlen // exhaustive table-driven test
	t.Parallel()

	tests := []struct {
		input    *Time
		expected *tickets.Time
		name     string
	}{
		{
			name: "with all timestamps",
			input: &Time{
				Id:        "00000000-0000-0000-0000-000000000001",
				TicketId:  "00000000-0000-0000-0000-000000000002",
				StartedAt: time.Date(2021, 1, 1, 10, 0, 0, 0, time.UTC).UnixNano(),
				EndedAt:   time.Date(2021, 1, 1, 14, 0, 0, 0, time.UTC).UnixNano(),
			},
			expected: &tickets.Time{
				ID:       uuid.MustParse("00000000-0000-0000-0000-000000000001"),
				TicketID: uuid.MustParse("00000000-0000-0000-0000-000000000002"),
			},
		},
		{
			name: "with only started timestamp",
			input: &Time{
				Id:        "00000000-0000-0000-0000-000000000003",
				TicketId:  "00000000-0000-0000-0000-000000000004",
				StartedAt: time.Date(2021, 1, 1, 10, 0, 0, 0, time.UTC).UnixNano(),
				EndedAt:   0,
			},
			expected: &tickets.Time{
				ID:       uuid.MustParse("00000000-0000-0000-0000-000000000003"),
				TicketID: uuid.MustParse("00000000-0000-0000-0000-000000000004"),
			},
		},
		{
			name: "with no timestamps",
			input: &Time{
				Id:        "00000000-0000-0000-0000-000000000005",
				TicketId:  "00000000-0000-0000-0000-000000000006",
				StartedAt: 0,
				EndedAt:   0,
			},
			expected: &tickets.Time{
				ID:        uuid.MustParse("00000000-0000-0000-0000-000000000005"),
				TicketID:  uuid.MustParse("00000000-0000-0000-0000-000000000006"),
				StartedAt: nil,
				EndedAt:   nil,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			result, err := aToTime(tt.input)
			if err != nil {
				t.Fatalf("aToTime returned error: %v", err)
			}

			assertTimeFieldsMatch(t, result, tt.expected)
			assertTimeTimestampConversions(t, tt.input, result)
		})
	}
}

func assertTimeFieldsMatch(t *testing.T, result, expected *tickets.Time) {
	t.Helper()

	if result.ID != expected.ID {
		t.Errorf("ID mismatch: got %s, want %s", result.ID, expected.ID)
	}

	if result.TicketID != expected.TicketID {
		t.Errorf("TicketID mismatch: got %s, want %s", result.TicketID, expected.TicketID)
	}
}

func assertTimeTimestampConversions(t *testing.T, input *Time, result *tickets.Time) {
	t.Helper()

	assertTimestampNilness(t, "StartedAt", input.GetStartedAt(), result.StartedAt)
	assertTimestampNilness(t, "EndedAt", input.GetEndedAt(), result.EndedAt)
}

func assertTimestampNilness(t *testing.T, name string, inputVal int64, resultPtr *time.Time) {
	t.Helper()

	if inputVal > 0 && resultPtr == nil {
		t.Errorf("Expected non-nil %s", name)
	}

	if inputVal == 0 && resultPtr != nil {
		t.Errorf("Expected nil %s", name)
	}
}

func TestTimeToA(t *testing.T) { //nolint:funlen // table-driven test
	t.Parallel()

	startTime := time.Date(2021, 1, 1, 10, 0, 0, 0, time.UTC)
	endTime := time.Date(2021, 1, 1, 14, 0, 0, 0, time.UTC)

	tests := []struct {
		input    *tickets.Time
		expected *Time
		name     string
	}{
		{
			name: "with all timestamps",
			input: &tickets.Time{
				ID:        uuid.MustParse("00000000-0000-0000-0000-000000000001"),
				TicketID:  uuid.MustParse("00000000-0000-0000-0000-000000000002"),
				StartedAt: &startTime,
				EndedAt:   &endTime,
			},
			expected: &Time{
				Id:        "00000000-0000-0000-0000-000000000001",
				TicketId:  "00000000-0000-0000-0000-000000000002",
				StartedAt: startTime.UnixNano(),
				EndedAt:   endTime.UnixNano(),
			},
		},
		{
			name: "with only started timestamp",
			input: &tickets.Time{
				ID:        uuid.MustParse("00000000-0000-0000-0000-000000000003"),
				TicketID:  uuid.MustParse("00000000-0000-0000-0000-000000000004"),
				StartedAt: &startTime,
				EndedAt:   nil,
			},
			expected: &Time{
				Id:        "00000000-0000-0000-0000-000000000003",
				TicketId:  "00000000-0000-0000-0000-000000000004",
				StartedAt: startTime.UnixNano(),
				EndedAt:   0,
			},
		},
		{
			name: "with no timestamps",
			input: &tickets.Time{
				ID:        uuid.MustParse("00000000-0000-0000-0000-000000000005"),
				TicketID:  uuid.MustParse("00000000-0000-0000-0000-000000000006"),
				StartedAt: nil,
				EndedAt:   nil,
			},
			expected: &Time{
				Id:        "00000000-0000-0000-0000-000000000005",
				TicketId:  "00000000-0000-0000-0000-000000000006",
				StartedAt: 0,
				EndedAt:   0,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			result := timeToA(tt.input)
			assertTimeToAFieldsMatch(t, result, tt.expected)
		})
	}
}

func assertTimeToAFieldsMatch(t *testing.T, result, expected *Time) {
	t.Helper()

	if result.GetId() != expected.GetId() {
		t.Errorf("Id mismatch: got %s, want %s", result.GetId(), expected.GetId())
	}

	if result.GetTicketId() != expected.GetTicketId() {
		t.Errorf("TicketId mismatch: got %s, want %s", result.GetTicketId(), expected.GetTicketId())
	}

	if result.GetStartedAt() != expected.GetStartedAt() {
		t.Errorf("StartedAt mismatch: got %d, want %d", result.GetStartedAt(), expected.GetStartedAt())
	}

	if result.GetEndedAt() != expected.GetEndedAt() {
		t.Errorf("EndedAt mismatch: got %d, want %d", result.GetEndedAt(), expected.GetEndedAt())
	}
}

func TestAToTimeQuery(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input    *TimeQuery
		expected *tickets.TimeQuery
		name     string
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
			t.Parallel()

			result := aToTimeQuery(tt.input)
			assertTimeQueryTimestamps(t, tt.input, result)

			if result.OmitEnded != tt.expected.OmitEnded {
				t.Errorf("OmitEnded mismatch: got %v, want %v", result.OmitEnded, tt.expected.OmitEnded)
			}
		})
	}
}

func assertTimeQueryTimestamps(t *testing.T, input *TimeQuery, result *tickets.TimeQuery) {
	t.Helper()

	if input.GetStartedAfter() > 0 && result.StartedAfter == nil {
		t.Error("Expected non-nil StartedAfter")
	}

	if input.GetStartedAfter() == 0 && result.StartedAfter != nil {
		t.Error("Expected nil StartedAfter")
	}

	if input.GetStartedBefore() > 0 && result.StartedBefore == nil {
		t.Error("Expected non-nil StartedBefore")
	}

	if input.GetStartedBefore() == 0 && result.StartedBefore != nil {
		t.Error("Expected nil StartedBefore")
	}
}

func TestTimeHandlerEdgeCases(t *testing.T) {
	t.Parallel()

	t.Run("zero timestamp handling", func(t *testing.T) {
		t.Parallel()

		// Test that zero timestamps result in nil time pointers
		zeroTime := &Time{
			Id:        "00000000-0000-0000-0000-000000000001",
			TicketId:  "00000000-0000-0000-0000-000000000001",
			StartedAt: 0,
			EndedAt:   0,
		}

		result, err := aToTime(zeroTime)
		if err != nil {
			t.Fatalf("aToTime returned error: %v", err)
		}

		if result.StartedAt != nil {
			t.Error("Expected StartedAt to be nil for zero timestamp")
		}

		if result.EndedAt != nil {
			t.Error("Expected EndedAt to be nil for zero timestamp")
		}
	})

	t.Run("very large timestamps", func(t *testing.T) {
		t.Parallel()

		// Test handling of very large timestamps
		largeTime := &Time{
			Id:        "00000000-0000-0000-0000-000000000001",
			TicketId:  "00000000-0000-0000-0000-000000000001",
			StartedAt: 9223372036854775807, // Max int64 value
		}

		result, err := aToTime(largeTime)
		if err != nil {
			t.Fatalf("aToTime returned error: %v", err)
		}

		if result.StartedAt == nil {
			t.Error("Expected StartedAt to be set for large timestamp")
		}
	})
}
