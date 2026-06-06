package api //nolint:testpackage // tests need access to unexported conversion functions

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

func TestAToAmount(t *testing.T) { //nolint:funlen // exhaustive table-driven test
	t.Parallel()

	tests := []struct {
		input    *Amount
		expected *tickets.Amount
		name     string
	}{
		{
			name: "with timestamp",
			input: &Amount{
				Id:          "00000000-0000-0000-0000-000000000001",
				TicketId:    "00000000-0000-0000-0000-000000000002",
				Description: "Test amount",
				Amount:      100.50,
				AmountedAt:  time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC).UnixNano(),
			},
			expected: &tickets.Amount{
				ID:          uuid.MustParse("00000000-0000-0000-0000-000000000001"),
				TicketID:    uuid.MustParse("00000000-0000-0000-0000-000000000002"),
				Description: "Test amount",
				Amount:      100.50,
			},
		},
		{
			name: "without timestamp",
			input: &Amount{
				Id:          "00000000-0000-0000-0000-000000000003",
				TicketId:    "00000000-0000-0000-0000-000000000004",
				Description: "No time",
				Amount:      50.25,
				AmountedAt:  0,
			},
			expected: &tickets.Amount{
				ID:          uuid.MustParse("00000000-0000-0000-0000-000000000003"),
				TicketID:    uuid.MustParse("00000000-0000-0000-0000-000000000004"),
				Description: "No time",
				Amount:      50.25,
				AmountedAt:  nil,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			result, err := aToAmount(tt.input)
			if err != nil {
				t.Fatalf("aToAmount returned error: %v", err)
			}

			assertAmountFieldsMatch(t, result, tt.expected)

			// Check timestamp conversion
			if tt.input.GetAmountedAt() > 0 && result.AmountedAt == nil {
				t.Error("Expected non-nil AmountedAt")
			}

			if tt.input.GetAmountedAt() == 0 && result.AmountedAt != nil {
				t.Error("Expected nil AmountedAt")
			}
		})
	}
}

func assertAmountFieldsMatch(t *testing.T, result, expected *tickets.Amount) {
	t.Helper()

	if result.ID != expected.ID {
		t.Errorf("ID mismatch: got %s, want %s", result.ID, expected.ID)
	}

	if result.TicketID != expected.TicketID {
		t.Errorf("TicketID mismatch: got %s, want %s", result.TicketID, expected.TicketID)
	}

	if result.Description != expected.Description {
		t.Errorf("Description mismatch: got %s, want %s", result.Description, expected.Description)
	}

	if result.Amount != expected.Amount {
		t.Errorf("Amount mismatch: got %f, want %f", result.Amount, expected.Amount)
	}
}

func TestAmountToA(t *testing.T) {
	t.Parallel()

	now := time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		input    *tickets.Amount
		expected *Amount
		name     string
	}{
		{
			name: "with timestamp",
			input: &tickets.Amount{
				ID:          uuid.MustParse("00000000-0000-0000-0000-000000000001"),
				TicketID:    uuid.MustParse("00000000-0000-0000-0000-000000000002"),
				Description: "Test amount",
				Amount:      100.50,
				AmountedAt:  &now,
			},
			expected: &Amount{
				Id:          "00000000-0000-0000-0000-000000000001",
				TicketId:    "00000000-0000-0000-0000-000000000002",
				Description: "Test amount",
				Amount:      100.50,
				AmountedAt:  now.UnixNano(),
			},
		},
		{
			name: "without timestamp",
			input: &tickets.Amount{
				ID:          uuid.MustParse("00000000-0000-0000-0000-000000000003"),
				TicketID:    uuid.MustParse("00000000-0000-0000-0000-000000000004"),
				Description: "No time",
				Amount:      50.25,
				AmountedAt:  nil,
			},
			expected: &Amount{
				Id:          "00000000-0000-0000-0000-000000000003",
				TicketId:    "00000000-0000-0000-0000-000000000004",
				Description: "No time",
				Amount:      50.25,
				AmountedAt:  0,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			result := amountToA(tt.input)
			assertAmountToAFieldsMatch(t, result, tt.expected)
		})
	}
}

func assertAmountToAFieldsMatch(t *testing.T, result, expected *Amount) {
	t.Helper()

	if result.GetId() != expected.GetId() {
		t.Errorf("Id mismatch: got %s, want %s", result.GetId(), expected.GetId())
	}

	if result.GetTicketId() != expected.GetTicketId() {
		t.Errorf("TicketId mismatch: got %s, want %s", result.GetTicketId(), expected.GetTicketId())
	}

	if result.GetDescription() != expected.GetDescription() {
		t.Errorf("Description mismatch: got %s, want %s", result.GetDescription(), expected.GetDescription())
	}

	if result.GetAmount() != expected.GetAmount() {
		t.Errorf("Amount mismatch: got %f, want %f", result.GetAmount(), expected.GetAmount())
	}

	if result.GetAmountedAt() != expected.GetAmountedAt() {
		t.Errorf("AmountedAt mismatch: got %d, want %d", result.GetAmountedAt(), expected.GetAmountedAt())
	}
}

func TestAToAmountQuery(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input    *AmountQuery
		expected *tickets.AmountQuery
		name     string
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
			t.Parallel()

			result := aToAmountQuery(tt.input)
			assertAmountQueryTimestamps(t, tt.input, result)
		})
	}
}

func assertAmountQueryTimestamps(t *testing.T, input *AmountQuery, result *tickets.AmountQuery) {
	t.Helper()

	if input.GetAmountedAfter() > 0 && result.AmountedAfter == nil {
		t.Error("Expected non-nil AmountedAfter")
	}

	if input.GetAmountedAfter() == 0 && result.AmountedAfter != nil {
		t.Error("Expected nil AmountedAfter")
	}

	if input.GetAmountedBefore() > 0 && result.AmountedBefore == nil {
		t.Error("Expected non-nil AmountedBefore")
	}

	if input.GetAmountedBefore() == 0 && result.AmountedBefore != nil {
		t.Error("Expected nil AmountedBefore")
	}
}
