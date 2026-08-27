package api //nolint:testpackage // tests need access to unexported conversion functions

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"git.sr.ht/~mr_mattr/slowmonster/internal/keys"
	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// errMapTicketOther is a sentinel used in TestMapTicketError to
// verify that non-sentinel errors pass through mapTicketError unchanged.
var errMapTicketOther = errors.New("boom")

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
				Priority:    int64Ptr(2),
			},
			expected: &tickets.Ticket{
				ID:          uuid.MustParse("00000000-0000-0000-0000-000000000001"),
				Description: "Test ticket",
				ClosedAt:    &closedAtTime,
				Priority:    int64Ptr(2),
			},
		},
		{
			name: "ticket with nil closed time",
			input: &Ticket{
				Id:          "00000000-0000-0000-0000-000000000002",
				Description: "Open ticket",
				Priority:    int64Ptr(1),
			},
			expected: &tickets.Ticket{
				ID:          uuid.MustParse("00000000-0000-0000-0000-000000000002"),
				Description: "Open ticket",
				Priority:    int64Ptr(1),
			},
		},
		{
			name: "minimal ticket",
			input: &Ticket{
				Id:          "00000000-0000-0000-0000-000000000003",
				Description: "",
			},
			expected: &tickets.Ticket{
				ID:          uuid.MustParse("00000000-0000-0000-0000-000000000003"),
				Description: "",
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
				StartTimeAnchor: new(time.Date(2025, time.January, 30, 0, 0, 0, 0, time.UTC).UnixNano()),
				RecurrenceCount: int64Ptr(1),
				RecurrenceUnit:  new("month"),
			},
			expected: &tickets.Ticket{
				ID:              uuid.MustParse("00000000-0000-0000-0000-000000000005"),
				Description:     "Recurring ticket",
				StartTime:       new(time.Date(2025, time.January, 30, 0, 0, 0, 0, time.UTC)),
				StartTimeAnchor: new(time.Date(2025, time.January, 30, 0, 0, 0, 0, time.UTC)),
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

//nolint:gocyclo,cyclop,funlen // sequential field-by-field assertions; splitting adds no clarity
func assertTicketFieldsMatch(t *testing.T, result, expected *tickets.Ticket) {
	t.Helper()

	if result.ID != expected.ID {
		t.Errorf("ID mismatch: got %s, want %s", result.ID, expected.ID)
	}

	if result.Description != expected.Description {
		t.Errorf("Description mismatch: got %s, want %s", result.Description, expected.Description)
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
				Priority:    int64Ptr(2),
			},
			expected: &Ticket{
				Id:          "00000000-0000-0000-0000-000000000001",
				Description: "Test ticket",
				ClosedAt:    &closedTimeNanos,
				Priority:    int64Ptr(2),
			},
		},
		{
			name: "ticket with nil closed time",
			input: &tickets.Ticket{
				ID:          uuid.MustParse("00000000-0000-0000-0000-000000000002"),
				Description: "Open ticket",
				Priority:    int64Ptr(1),
			},
			expected: &Ticket{
				Id:          "00000000-0000-0000-0000-000000000002",
				Description: "Open ticket",
				Priority:    int64Ptr(1),
			},
		},
		{
			name: "minimal ticket",
			input: &tickets.Ticket{
				ID:          uuid.MustParse("00000000-0000-0000-0000-000000000003"),
				Description: "",
			},
			expected: &Ticket{
				Id:          "00000000-0000-0000-0000-000000000003",
				Description: "",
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
				StartTimeAnchor: new(time.Date(2025, 1, 30, 0, 0, 0, 0, time.UTC)),
				RecurrenceCount: int64Ptr(1),
				RecurrenceUnit:  new("month"),
			},
			expected: &Ticket{
				Id:              "00000000-0000-0000-0000-000000000007",
				Description:     "Recurring",
				StartTime:       new(time.Date(2025, 1, 30, 0, 0, 0, 0, time.UTC).UnixNano()),
				StartTimeAnchor: new(time.Date(2025, 1, 30, 0, 0, 0, 0, time.UTC).UnixNano()),
				RecurrenceCount: int64Ptr(1),
				RecurrenceUnit:  new("month"),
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

//nolint:gocyclo,cyclop,funlen // sequential field-by-field assertions; splitting adds no clarity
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

func TestAToTicketQuery(t *testing.T) {
	t.Parallel()

	after := time.Date(2026, 8, 2, 12, 0, 0, 0, time.UTC)
	before := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		input          *TicketQuery
		expectedAfter  *time.Time
		expectedBefore *time.Time
		name           string
	}{
		{
			name:  "no bounds",
			input: &TicketQuery{},
		},
		{
			name:          "closed_after only",
			input:         &TicketQuery{ClosedAfter: after.UnixNano()},
			expectedAfter: &after,
		},
		{
			name:           "closed_before only",
			input:          &TicketQuery{ClosedBefore: before.UnixNano()},
			expectedBefore: &before,
		},
		{
			name: "both bounds",
			input: &TicketQuery{
				ClosedAfter:  after.UnixNano(),
				ClosedBefore: before.UnixNano(),
			},
			expectedAfter:  &after,
			expectedBefore: &before,
		},
		{
			name:  "zero bounds stay unset",
			input: &TicketQuery{ClosedAfter: 0, ClosedBefore: 0},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := aToTicketQuery(tc.input)

			assertTimePtrEqual(t, "ClosedAfter", got.ClosedAfter, tc.expectedAfter)
			assertTimePtrEqual(t, "ClosedBefore", got.ClosedBefore, tc.expectedBefore)
		})
	}
}

func assertTimePtrEqual(t *testing.T, field string, got, want *time.Time) {
	t.Helper()

	switch {
	case got == nil && want == nil:
		return
	case got == nil:
		t.Errorf("%s = nil, want %v", field, want)
	case want == nil:
		t.Errorf("%s = %v, want nil", field, got)
	case !got.Equal(*want):
		t.Errorf("%s = %v, want %v", field, got, want)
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

func TestMapTicketError(t *testing.T) {
	t.Parallel()

	if got := mapTicketError("op", nil); got != nil {
		t.Fatalf("nil mapped to %v, want nil", got)
	}

	cases := []struct {
		err  error
		name string
		want codes.Code
	}{
		{tickets.ErrCycleDetected, "cycle", codes.InvalidArgument},
		{tickets.ErrTicketNotOwned, "not owned", codes.NotFound},
		{tickets.ErrNoTickets, "no tickets", codes.InvalidArgument},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := mapTicketError("op", fmt.Errorf("wrapped: %w", tc.err))

			st, ok := status.FromError(got)
			if !ok {
				t.Fatalf("%s: not a gRPC status: %v", tc.name, got)
			}

			if st.Code() != tc.want {
				t.Fatalf("%s: code = %v, want %v", tc.name, st.Code(), tc.want)
			}

			if errors.Is(tc.err, tickets.ErrTicketNotOwned) && st.Message() == tickets.ErrTicketNotOwned.Error() {
				t.Fatalf("%s: leaked internal message %q", tc.name, st.Message())
			}
		})
	}

	got := mapTicketError("updating ticket", errMapTicketOther)
	if !errors.Is(got, errMapTicketOther) {
		t.Fatalf("unknown error not passed through: %v", got)
	}

	if _, ok := status.FromError(got); ok {
		t.Fatal("unknown error should not produce a gRPC status")
	}
}

func int64Ptr(i int64) *int64 {
	return new(i)
}
