package api //nolint:testpackage // tests need access to unexported conversion functions

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/keys"
	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

func TestAToTicket(t *testing.T) { //nolint:funlen // table-driven test
	t.Parallel()

	closedAtNanos := time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC).UnixNano()
	closedAtTime := time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		input    *Ticket
		expected *tickets.Ticket
		name     string
	}{
		{
			name: "complete ticket",
			input: &Ticket{
				Id:          "00000000-0000-0000-0000-000000000001",
				Description: "Test ticket",
				ClosedAt:    &closedAtNanos,
				DaysInWeek:  5.5,
				Priority:    int64Ptr(2),
			},
			expected: &tickets.Ticket{
				ID:          uuid.MustParse("00000000-0000-0000-0000-000000000001"),
				Description: "Test ticket",
				ClosedAt:    &closedAtTime,
				DaysInWeek:  5.5,
				Priority:    int64Ptr(2),
			},
		},
		{
			name: "ticket with nil closed time",
			input: &Ticket{
				Id:          "00000000-0000-0000-0000-000000000002",
				Description: "Open ticket",
				DaysInWeek:  7,
				Priority:    int64Ptr(1),
			},
			expected: &tickets.Ticket{
				ID:          uuid.MustParse("00000000-0000-0000-0000-000000000002"),
				Description: "Open ticket",
				DaysInWeek:  7,
				Priority:    int64Ptr(1),
			},
		},
		{
			name: "minimal ticket",
			input: &Ticket{
				Id:          "00000000-0000-0000-0000-000000000003",
				Description: "",
				DaysInWeek:  0,
			},
			expected: &tickets.Ticket{
				ID:          uuid.MustParse("00000000-0000-0000-0000-000000000003"),
				Description: "",
				DaysInWeek:  0,
			},
		},
		{
			name: "ticket with parent",
			input: &Ticket{
				Id:          "00000000-0000-0000-0000-000000000004",
				Description: "Child ticket",
				ParentId:    new("00000000-0000-0000-0000-00000000000a"),
			},
			expected: &tickets.Ticket{
				ID:          uuid.MustParse("00000000-0000-0000-0000-000000000004"),
				Description: "Child ticket",
				ParentID:    new(uuid.MustParse("00000000-0000-0000-0000-00000000000a")),
			},
		},
		{
			name: "ticket with recurrence and anchors",
			input: &Ticket{
				Id:              "00000000-0000-0000-0000-000000000005",
				Description:     "Recurring ticket",
				StartTime:       new(time.Date(2025, time.January, 30, 0, 0, 0, 0, time.UTC).UnixNano()),
				DueDate:         new(time.Date(2025, time.February, 5, 0, 0, 0, 0, time.UTC).UnixNano()),
				StartTimeAnchor: new(time.Date(2025, time.January, 30, 0, 0, 0, 0, time.UTC).UnixNano()),
				DueDateAnchor:   new(time.Date(2025, time.February, 5, 0, 0, 0, 0, time.UTC).UnixNano()),
				RecurrenceCount: int64Ptr(1),
				RecurrenceUnit:  new("month"),
			},
			expected: &tickets.Ticket{
				ID:              uuid.MustParse("00000000-0000-0000-0000-000000000005"),
				Description:     "Recurring ticket",
				StartTime:       new(time.Date(2025, time.January, 30, 0, 0, 0, 0, time.UTC)),
				DueDate:         new(time.Date(2025, time.February, 5, 0, 0, 0, 0, time.UTC)),
				StartTimeAnchor: new(time.Date(2025, time.January, 30, 0, 0, 0, 0, time.UTC)),
				DueDateAnchor:   new(time.Date(2025, time.February, 5, 0, 0, 0, 0, time.UTC)),
				RecurrenceCount: int64Ptr(1),
				RecurrenceUnit:  new("month"),
			},
		},
		{
			name: "ticket without parent",
			input: &Ticket{
				Id:          "00000000-0000-0000-0000-000000000005",
				Description: "Root ticket",
			},
			expected: &tickets.Ticket{
				ID:          uuid.MustParse("00000000-0000-0000-0000-000000000005"),
				Description: "Root ticket",
			},
		},
		{
			name: "ticket with order",
			input: &Ticket{
				Id:          "00000000-0000-0000-0000-000000000006",
				Description: "Ordered ticket",
				Order:       new(3.5),
			},
			expected: &tickets.Ticket{
				ID:          uuid.MustParse("00000000-0000-0000-0000-000000000006"),
				Description: "Ordered ticket",
				Order:       new(3.5),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			result, err := aToTicket(tt.input)
			if err != nil {
				t.Fatalf("aToTicket returned error: %v", err)
			}

			assertTicketFieldsMatch(t, result, tt.expected)
		})
	}
}

func assertTicketFieldsMatch(t *testing.T, result, expected *tickets.Ticket) {
	t.Helper()

	if result.ID != expected.ID {
		t.Errorf("ID mismatch: got %s, want %s", result.ID, expected.ID)
	}

	if result.Description != expected.Description {
		t.Errorf("Description mismatch: got %s, want %s", result.Description, expected.Description)
	}

	if result.DaysInWeek != expected.DaysInWeek {
		t.Errorf("DaysInWeek mismatch: got %f, want %f", result.DaysInWeek, expected.DaysInWeek)
	}

	switch {
	case result.Priority == nil && expected.Priority == nil:
		// both nil, ok
	case result.Priority == nil || expected.Priority == nil:
		t.Errorf("Priority mismatch: got %v, want %v", result.Priority, expected.Priority)
	case *result.Priority != *expected.Priority:
		t.Errorf("Priority mismatch: got %d, want %d", *result.Priority, *expected.Priority)
	}

	switch {
	case result.ClosedAt == nil && expected.ClosedAt == nil:
		// both nil, ok
	case result.ClosedAt == nil || expected.ClosedAt == nil:
		t.Errorf("ClosedAt mismatch: got %v, want %v", result.ClosedAt, expected.ClosedAt)
	case !result.ClosedAt.Equal(*expected.ClosedAt):
		t.Errorf("ClosedAt mismatch: got %v, want %v", *result.ClosedAt, *expected.ClosedAt)
	}

	switch {
	case result.ParentID == nil && expected.ParentID == nil:
		// both nil, ok
	case result.ParentID == nil || expected.ParentID == nil:
		t.Errorf("ParentID mismatch: got %v, want %v", result.ParentID, expected.ParentID)
	case *result.ParentID != *expected.ParentID:
		t.Errorf("ParentID mismatch: got %s, want %s", *result.ParentID, *expected.ParentID)
	}

	switch {
	case result.Order == nil && expected.Order == nil:
		// both nil, ok
	case result.Order == nil || expected.Order == nil:
		t.Errorf("Order mismatch: got %v, want %v", result.Order, expected.Order)
	case *result.Order != *expected.Order:
		t.Errorf("Order mismatch: got %f, want %f", *result.Order, *expected.Order)
	}

	switch {
	case result.StartTime == nil && expected.StartTime == nil:
	case result.StartTime == nil || expected.StartTime == nil:
		t.Errorf("StartTime mismatch: got %v, want %v", result.StartTime, expected.StartTime)
	case !result.StartTime.Equal(*expected.StartTime):
		t.Errorf("StartTime mismatch: got %v, want %v", *result.StartTime, *expected.StartTime)
	}

	switch {
	case result.DueDate == nil && expected.DueDate == nil:
	case result.DueDate == nil || expected.DueDate == nil:
		t.Errorf("DueDate mismatch: got %v, want %v", result.DueDate, expected.DueDate)
	case !result.DueDate.Equal(*expected.DueDate):
		t.Errorf("DueDate mismatch: got %v, want %v", *result.DueDate, *expected.DueDate)
	}

	switch {
	case result.CompletedAt == nil && expected.CompletedAt == nil:
	case result.CompletedAt == nil || expected.CompletedAt == nil:
		t.Errorf("CompletedAt mismatch: got %v, want %v", result.CompletedAt, expected.CompletedAt)
	case !result.CompletedAt.Equal(*expected.CompletedAt):
		t.Errorf("CompletedAt mismatch: got %v, want %v", *result.CompletedAt, *expected.CompletedAt)
	}

	switch {
	case result.StartTimeAnchor == nil && expected.StartTimeAnchor == nil:
	case result.StartTimeAnchor == nil || expected.StartTimeAnchor == nil:
		t.Errorf("StartTimeAnchor mismatch: got %v, want %v", result.StartTimeAnchor, expected.StartTimeAnchor)
	case !result.StartTimeAnchor.Equal(*expected.StartTimeAnchor):
		t.Errorf("StartTimeAnchor mismatch: got %v, want %v", *result.StartTimeAnchor, *expected.StartTimeAnchor)
	}

	switch {
	case result.DueDateAnchor == nil && expected.DueDateAnchor == nil:
	case result.DueDateAnchor == nil || expected.DueDateAnchor == nil:
		t.Errorf("DueDateAnchor mismatch: got %v, want %v", result.DueDateAnchor, expected.DueDateAnchor)
	case !result.DueDateAnchor.Equal(*expected.DueDateAnchor):
		t.Errorf("DueDateAnchor mismatch: got %v, want %v", *result.DueDateAnchor, *expected.DueDateAnchor)
	}

	switch {
	case result.RecurrenceCount == nil && expected.RecurrenceCount == nil:
	case result.RecurrenceCount == nil || expected.RecurrenceCount == nil:
		t.Errorf("RecurrenceCount mismatch: got %v, want %v", result.RecurrenceCount, expected.RecurrenceCount)
	case *result.RecurrenceCount != *expected.RecurrenceCount:
		t.Errorf("RecurrenceCount mismatch: got %d, want %d", *result.RecurrenceCount, *expected.RecurrenceCount)
	}

	switch {
	case result.RecurrenceUnit == nil && expected.RecurrenceUnit == nil:
	case result.RecurrenceUnit == nil || expected.RecurrenceUnit == nil:
		t.Errorf("RecurrenceUnit mismatch: got %v, want %v", result.RecurrenceUnit, expected.RecurrenceUnit)
	case *result.RecurrenceUnit != *expected.RecurrenceUnit:
		t.Errorf("RecurrenceUnit mismatch: got %s, want %s", *result.RecurrenceUnit, *expected.RecurrenceUnit)
	}
}

func TestTicketToA(t *testing.T) { //nolint:funlen // table-driven test
	t.Parallel()

	closedTime := time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)
	closedTimeNanos := closedTime.UnixNano()

	tests := []struct {
		input    *tickets.Ticket
		expected *Ticket
		name     string
	}{
		{
			name: "complete ticket",
			input: &tickets.Ticket{
				ID:          uuid.MustParse("00000000-0000-0000-0000-000000000001"),
				Description: "Test ticket",
				ClosedAt:    &closedTime,
				DaysInWeek:  5.5,
				Priority:    int64Ptr(2),
			},
			expected: &Ticket{
				Id:          "00000000-0000-0000-0000-000000000001",
				Description: "Test ticket",
				ClosedAt:    &closedTimeNanos,
				DaysInWeek:  5.5,
				Priority:    int64Ptr(2),
			},
		},
		{
			name: "ticket with nil closed time",
			input: &tickets.Ticket{
				ID:          uuid.MustParse("00000000-0000-0000-0000-000000000002"),
				Description: "Open ticket",
				DaysInWeek:  7,
				Priority:    int64Ptr(1),
			},
			expected: &Ticket{
				Id:          "00000000-0000-0000-0000-000000000002",
				Description: "Open ticket",
				DaysInWeek:  7,
				Priority:    int64Ptr(1),
			},
		},
		{
			name: "minimal ticket",
			input: &tickets.Ticket{
				ID:          uuid.MustParse("00000000-0000-0000-0000-000000000003"),
				Description: "",
				DaysInWeek:  0,
			},
			expected: &Ticket{
				Id:          "00000000-0000-0000-0000-000000000003",
				Description: "",
				DaysInWeek:  0,
			},
		},
		{
			name: "ticket with parent",
			input: &tickets.Ticket{
				ID:          uuid.MustParse("00000000-0000-0000-0000-000000000004"),
				Description: "Child ticket",
				ParentID:    new(uuid.MustParse("00000000-0000-0000-0000-00000000000a")),
			},
			expected: &Ticket{
				Id:          "00000000-0000-0000-0000-000000000004",
				Description: "Child ticket",
				ParentId:    new("00000000-0000-0000-0000-00000000000a"),
			},
		},
		{
			name: "ticket without parent",
			input: &tickets.Ticket{
				ID:          uuid.MustParse("00000000-0000-0000-0000-000000000005"),
				Description: "Root ticket",
			},
			expected: &Ticket{
				Id:          "00000000-0000-0000-0000-000000000005",
				Description: "Root ticket",
			},
		},
		{
			name: "ticket with order",
			input: &tickets.Ticket{
				ID:          uuid.MustParse("00000000-0000-0000-0000-000000000006"),
				Description: "Ordered ticket",
				Order:       new(3.5),
			},
			expected: &Ticket{
				Id:          "00000000-0000-0000-0000-000000000006",
				Description: "Ordered ticket",
				Order:       new(3.5),
			},
		},
		{
			name: "ticket with recurrence and anchors",
			input: &tickets.Ticket{
				ID:              uuid.MustParse("00000000-0000-0000-0000-000000000007"),
				Description:     "Recurring",
				StartTime:       new(time.Date(2025, 1, 30, 0, 0, 0, 0, time.UTC)),
				DueDate:         new(time.Date(2025, 2, 5, 0, 0, 0, 0, time.UTC)),
				StartTimeAnchor: new(time.Date(2025, 1, 30, 0, 0, 0, 0, time.UTC)),
				DueDateAnchor:   new(time.Date(2025, 2, 5, 0, 0, 0, 0, time.UTC)),
				RecurrenceCount: int64Ptr(1),
				RecurrenceUnit:  new("month"),
				DaysInWeek:      0,
			},
			expected: &Ticket{
				Id:              "00000000-0000-0000-0000-000000000007",
				Description:     "Recurring",
				StartTime:       new(time.Date(2025, 1, 30, 0, 0, 0, 0, time.UTC).UnixNano()),
				DueDate:         new(time.Date(2025, 2, 5, 0, 0, 0, 0, time.UTC).UnixNano()),
				StartTimeAnchor: new(time.Date(2025, 1, 30, 0, 0, 0, 0, time.UTC).UnixNano()),
				DueDateAnchor:   new(time.Date(2025, 2, 5, 0, 0, 0, 0, time.UTC).UnixNano()),
				RecurrenceCount: int64Ptr(1),
				RecurrenceUnit:  new("month"),
				DaysInWeek:      0,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			result := ticketToA(tt.input)
			assertTicketToAFieldsMatch(t, result, tt.expected)
		})
	}
}

func assertTicketToAFieldsMatch(t *testing.T, result, expected *Ticket) {
	t.Helper()

	if result.GetId() != expected.GetId() {
		t.Errorf("Id mismatch: got %s, want %s", result.GetId(), expected.GetId())
	}

	if result.GetDescription() != expected.GetDescription() {
		t.Errorf("Description mismatch: got %s, want %s", result.GetDescription(), expected.GetDescription())
	}

	switch {
	case result.ClosedAt == nil && expected.ClosedAt == nil:
		// both nil, ok
	case result.ClosedAt == nil || expected.ClosedAt == nil:
		t.Errorf("ClosedAt mismatch: got %v, want %v", result.ClosedAt, expected.ClosedAt)
	case result.GetClosedAt() != expected.GetClosedAt():
		t.Errorf("ClosedAt mismatch: got %d, want %d", result.GetClosedAt(), expected.GetClosedAt())
	}

	if result.GetDaysInWeek() != expected.GetDaysInWeek() {
		t.Errorf("DaysInWeek mismatch: got %f, want %f", result.GetDaysInWeek(), expected.GetDaysInWeek())
	}

	if result.GetPriority() != expected.GetPriority() {
		t.Errorf("Priority mismatch: got %d, want %d", result.GetPriority(), expected.GetPriority())
	}

	switch {
	case result.Order == nil && expected.Order == nil:
		// both nil, ok
	case result.Order == nil || expected.Order == nil:
		t.Errorf("Order mismatch: got %v, want %v", result.Order, expected.Order)
	case result.GetOrder() != expected.GetOrder():
		t.Errorf("Order mismatch: got %f, want %f", result.GetOrder(), expected.GetOrder())
	}

	assertParentIDMatch(t, result, expected)

	switch {
	case result.StartTime == nil && expected.StartTime == nil:
	case result.StartTime == nil || expected.StartTime == nil:
		t.Errorf("StartTime mismatch: got %v, want %v", result.StartTime, expected.StartTime)
	case result.GetStartTime() != expected.GetStartTime():
		t.Errorf("StartTime mismatch: got %d, want %d", result.GetStartTime(), expected.GetStartTime())
	}

	switch {
	case result.DueDate == nil && expected.DueDate == nil:
	case result.DueDate == nil || expected.DueDate == nil:
		t.Errorf("DueDate mismatch: got %v, want %v", result.DueDate, expected.DueDate)
	case result.GetDueDate() != expected.GetDueDate():
		t.Errorf("DueDate mismatch: got %d, want %d", result.GetDueDate(), expected.GetDueDate())
	}

	switch {
	case result.CompletedAt == nil && expected.CompletedAt == nil:
	case result.CompletedAt == nil || expected.CompletedAt == nil:
		t.Errorf("CompletedAt mismatch: got %v, want %v", result.CompletedAt, expected.CompletedAt)
	case result.GetCompletedAt() != expected.GetCompletedAt():
		t.Errorf("CompletedAt mismatch: got %d, want %d", result.GetCompletedAt(), expected.GetCompletedAt())
	}

	switch {
	case result.StartTimeAnchor == nil && expected.StartTimeAnchor == nil:
	case result.StartTimeAnchor == nil || expected.StartTimeAnchor == nil:
		t.Errorf("StartTimeAnchor mismatch: got %v, want %v", result.StartTimeAnchor, expected.StartTimeAnchor)
	case result.GetStartTimeAnchor() != expected.GetStartTimeAnchor():
		t.Errorf("StartTimeAnchor mismatch: got %d, want %d", result.GetStartTimeAnchor(), expected.GetStartTimeAnchor())
	}

	switch {
	case result.DueDateAnchor == nil && expected.DueDateAnchor == nil:
	case result.DueDateAnchor == nil || expected.DueDateAnchor == nil:
		t.Errorf("DueDateAnchor mismatch: got %v, want %v", result.DueDateAnchor, expected.DueDateAnchor)
	case result.GetDueDateAnchor() != expected.GetDueDateAnchor():
		t.Errorf("DueDateAnchor mismatch: got %d, want %d", result.GetDueDateAnchor(), expected.GetDueDateAnchor())
	}

	switch {
	case result.RecurrenceCount == nil && expected.RecurrenceCount == nil:
	case result.RecurrenceCount == nil || expected.RecurrenceCount == nil:
		t.Errorf("RecurrenceCount mismatch: got %v, want %v", result.RecurrenceCount, expected.RecurrenceCount)
	case result.GetRecurrenceCount() != expected.GetRecurrenceCount():
		t.Errorf("RecurrenceCount mismatch: got %d, want %d", result.GetRecurrenceCount(), expected.GetRecurrenceCount())
	}

	switch {
	case result.RecurrenceUnit == nil && expected.RecurrenceUnit == nil:
	case result.RecurrenceUnit == nil || expected.RecurrenceUnit == nil:
		t.Errorf("RecurrenceUnit mismatch: got %v, want %v", result.RecurrenceUnit, expected.RecurrenceUnit)
	case result.GetRecurrenceUnit() != expected.GetRecurrenceUnit():
		t.Errorf("RecurrenceUnit mismatch: got %s, want %s", result.GetRecurrenceUnit(), expected.GetRecurrenceUnit())
	}
}

func assertParentIDMatch(t *testing.T, result, expected *Ticket) {
	t.Helper()

	resultHas := result.GetParentId() != ""
	expectedHas := expected.GetParentId() != ""

	if resultHas != expectedHas {
		t.Errorf("ParentId presence mismatch: got %s, want %s", result.GetParentId(), expected.GetParentId())
	}

	if result.GetParentId() != expected.GetParentId() {
		t.Errorf("ParentId mismatch: got %s, want %s", result.GetParentId(), expected.GetParentId())
	}
}

func TestGetUserIDFromContext(t *testing.T) {
	t.Parallel()

	testUUID := uuid.MustParse("00000000-0000-0000-0000-000000000001")

	tests := []struct {
		setupContext  func() context.Context
		name          string
		expectedID    uuid.UUID
		expectedError bool
	}{
		{
			name: "valid user ID",
			setupContext: func() context.Context {
				return context.WithValue(context.Background(), keys.UserID{}, testUUID)
			},
			expectedID:    testUUID,
			expectedError: false,
		},
		{
			name:          "missing user ID",
			setupContext:  context.Background,
			expectedError: true,
		},
		{
			name: "wrong type for user ID",
			setupContext: func() context.Context {
				return context.WithValue(context.Background(), keys.UserID{}, "not-a-uuid")
			},
			expectedError: true,
		},
		{
			name: "nil user ID",
			setupContext: func() context.Context {
				return context.WithValue(context.Background(), keys.UserID{}, uuid.Nil)
			},
			expectedID:    uuid.Nil,
			expectedError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := tt.setupContext()
			id, err := getUserIDFromContext(ctx)

			if tt.expectedError && err == nil {
				t.Error("Expected error but got none")
			}

			if !tt.expectedError && err != nil {
				t.Errorf("Unexpected error: %v", err)
			}

			if !tt.expectedError && id != tt.expectedID {
				t.Errorf("ID mismatch: got %s, want %s", id, tt.expectedID)
			}
		})
	}
}

func TestTicketHandlerEdgeCases(t *testing.T) {
	t.Parallel()

	t.Run("float32 to float64 conversion", func(t *testing.T) {
		t.Parallel()

		// Test precision handling in DaysInWeek conversion
		ticket := &Ticket{
			Id:         "00000000-0000-0000-0000-000000000001",
			DaysInWeek: 5.123456789, // High precision
		}

		result, err := aToTicket(ticket)
		if err != nil {
			t.Fatalf("aToTicket returned error: %v", err)
		}
		// float32 will lose some precision
		if result.DaysInWeek != float32(ticket.GetDaysInWeek()) {
			t.Errorf("DaysInWeek conversion mismatch: got %f, want %f",
				result.DaysInWeek, float32(ticket.GetDaysInWeek()))
		}
	})

	t.Run("negative priority", func(t *testing.T) {
		t.Parallel()

		ticket := &Ticket{
			Id:       "00000000-0000-0000-0000-000000000001",
			Priority: int64Ptr(-1),
		}

		result, err := aToTicket(ticket)
		if err != nil {
			t.Fatalf("aToTicket returned error: %v", err)
		}

		if result.Priority == nil || *result.Priority != -1 {
			t.Errorf("Expected negative priority to be preserved, got %v", result.Priority)
		}
	})

	t.Run("very long description", func(t *testing.T) {
		t.Parallel()

		longDesc := make([]byte, 10000)
		for i := range longDesc {
			longDesc[i] = 'a'
		}

		ticket := &Ticket{
			Id:          "00000000-0000-0000-0000-000000000001",
			Description: string(longDesc),
		}

		result, err := aToTicket(ticket)
		if err != nil {
			t.Fatalf("aToTicket returned error: %v", err)
		}

		if len(result.Description) != len(ticket.GetDescription()) {
			t.Errorf("Description length mismatch: got %d, want %d",
				len(result.Description), len(ticket.GetDescription()))
		}
	})
}

//go:fix inline
func strPtr(s string) *string {
	return new(s)
}

//go:fix inline
func timePtr(t time.Time) *time.Time { return new(t) }

//go:fix inline
func uuidPtr(u uuid.UUID) *uuid.UUID {
	return new(u)
}

//go:fix inline
func int64Ptr(i int64) *int64 {
	return new(i)
}

//go:fix inline
func float64Ptr(f float64) *float64 {
	return new(f)
}
