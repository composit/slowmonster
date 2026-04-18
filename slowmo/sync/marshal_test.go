package sync

import (
	"strings"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/display"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

func TestResolveNowFields(t *testing.T) {
	loc := time.UTC
	before := time.Now().In(loc)

	ft := FileTicket{
		Description: "test",
		StartTime:   "NOW",
		DueDate:     "now",
		ClosedAt:    "  Now  ",
		CompletedAt: "2025-01-01 12:00:00",
		Times: []tickets.EditableTime{
			{StartedAt: "NOW", EndedAt: "NOW"},
		},
		Amounts: []tickets.EditableAmount{
			{Amount: 100, AmountedAt: "NOW"},
		},
	}

	resolveNowFields(&ft, loc)

	after := time.Now().In(loc)

	// All NOW fields should be resolved to a parseable timestamp.
	for _, tc := range []struct {
		name  string
		value string
	}{
		{"StartTime", ft.StartTime},
		{"DueDate", ft.DueDate},
		{"ClosedAt", ft.ClosedAt},
		{"Times[0].StartedAt", ft.Times[0].StartedAt},
		{"Times[0].EndedAt", ft.Times[0].EndedAt},
		{"Amounts[0].AmountedAt", ft.Amounts[0].AmountedAt},
	} {
		parsed, err := time.ParseInLocation(display.EditFormat, tc.value, loc)
		if err != nil {
			t.Errorf("%s: expected valid timestamp, got %q: %v", tc.name, tc.value, err)
			continue
		}

		if parsed.Before(before.Truncate(time.Second)) || parsed.After(after) {
			t.Errorf("%s: resolved time %v outside expected range [%v, %v]", tc.name, parsed, before, after)
		}
	}

	// Non-NOW value should be unchanged.
	if ft.CompletedAt != "2025-01-01 12:00:00" {
		t.Errorf("CompletedAt: expected unchanged value, got %q", ft.CompletedAt)
	}
}

func TestParseFileTicketResolvesNow(t *testing.T) {
	loc := time.UTC

	yaml := `
description: test ticket
start_time: NOW
due_date: ""
closed_at: ""
completed_at: ""
days_in_week: 5
`

	ft, err := ParseFileTicket([]byte(yaml), loc)
	if err != nil {
		t.Fatalf("ParseFileTicket failed: %v", err)
	}

	if strings.ToUpper(ft.StartTime) == "NOW" {
		t.Errorf("start_time was not resolved: %q", ft.StartTime)
	}

	if _, err := time.ParseInLocation(display.EditFormat, ft.StartTime, loc); err != nil {
		t.Errorf("start_time is not a valid timestamp: %q", ft.StartTime)
	}
}
