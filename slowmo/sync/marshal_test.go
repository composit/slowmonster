package sync //nolint:testpackage // tests need access to package internals

import (
	"strings"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/display"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

func TestResolveNowFields(t *testing.T) {
	t.Parallel()

	loc := time.UTC
	before := time.Now().In(loc)

	ft := FileTicket{
		Description: "test",
		StartTime:   "NOW",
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
	t.Parallel()

	loc := time.UTC

	yaml := `
description: test ticket
start_time: NOW
closed_at: ""
completed_at: ""
`

	ft, err := ParseFileTicket([]byte(yaml), loc)
	if err != nil {
		t.Fatalf("ParseFileTicket failed: %v", err)
	}

	if strings.EqualFold(ft.StartTime, "NOW") {
		t.Errorf("start_time was not resolved: %q", ft.StartTime)
	}

	if _, err := time.ParseInLocation(display.EditFormat, ft.StartTime, loc); err != nil {
		t.Errorf("start_time is not a valid timestamp: %q", ft.StartTime)
	}
}

func TestMarshalFileTicketParent(t *testing.T) {
	t.Parallel()

	loc := time.UTC

	parentID := "00000000-0000-0000-0000-0000aaaaaaaa"
	parent := &api.Ticket{
		Id:          parentID,
		Description: "parent ticket",
	}
	child := &api.Ticket{
		Id:          "00000000-0000-0000-0000-0000bbbbbbbb",
		Description: "child ticket",
		ParentId:    &parentID,
	}

	// A child ticket records its parent's relative path and description.
	out, err := MarshalFileTicket(child, nil, nil, nil, loc, parent)
	if err != nil {
		t.Fatalf("MarshalFileTicket child: %v", err)
	}

	want := "parent: ../ticket.slowmo.yaml - parent ticket"
	if !strings.Contains(string(out), want) {
		t.Errorf("expected parent line %q in YAML output:\n%s", want, out)
	}

	// A root ticket (no parent) must not emit a parent key.
	rootOut, err := MarshalFileTicket(parent, nil, nil, nil, loc, nil)
	if err != nil {
		t.Fatalf("MarshalFileTicket root: %v", err)
	}

	if strings.Contains(string(rootOut), "parent:") {
		t.Errorf("root ticket must not emit parent key:\n%s", rootOut)
	}
}

func assertNoAnchorKeys(t *testing.T, out []byte) {
	t.Helper()

	for _, key := range []string{"start_time_anchor"} {
		if strings.Contains(string(out), key) {
			t.Errorf("anchor key %q leaked into YAML output:\n%s", key, string(out))
		}
	}
}

func TestFileTicketRecurrenceRoundTrip(t *testing.T) {
	t.Parallel()

	loc := time.UTC

	count := int64(2)
	t1 := time.Date(2025, time.January, 30, 9, 0, 0, 0, loc).UnixNano()

	apiT := &api.Ticket{
		Id:              "00000000-0000-0000-0000-000000000077",
		Description:     "rent",
		StartTime:       &t1,
		RecurrenceCount: &count,
		RecurrenceUnit:  new(recurrenceMonth),
		StartTimeAnchor: &t1,
	}

	ft := apiToFileTicket(apiT, loc)

	if ft.RecurrenceCount == nil || *ft.RecurrenceCount != 2 {
		t.Errorf("RecurrenceCount: got %v, want 2", ft.RecurrenceCount)
	}

	if ft.RecurrenceUnit != recurrenceMonth {
		t.Errorf("RecurrenceUnit: got %q, want %q", ft.RecurrenceUnit, recurrenceMonth)
	}

	// Anchors must NOT be marshaled into FileTicket — server-owned.
	out, err := MarshalFileTicket(apiT, nil, nil, nil, loc, nil)
	if err != nil {
		t.Fatalf("MarshalFileTicket: %v", err)
	}

	assertNoAnchorKeys(t, out)

	// Round-trip back into an api.Ticket.
	roundTrip := FileTicketToAPI(&ft, apiT.GetId(), nil, loc)

	if roundTrip.RecurrenceCount == nil || roundTrip.GetRecurrenceCount() != 2 {
		t.Errorf("round-trip RecurrenceCount: got %v, want 2", roundTrip.RecurrenceCount)
	}

	if roundTrip.RecurrenceUnit == nil || roundTrip.GetRecurrenceUnit() != recurrenceMonth {
		t.Errorf("round-trip RecurrenceUnit: got %v, want \"month\"", roundTrip.RecurrenceUnit)
	}
}

type recurrenceCase struct {
	name    string
	ft      FileTicket
	wantErr bool
}

func recurrenceValidationCases() []recurrenceCase {
	return append(recurrenceInvalidCases(), recurrenceValidCases()...)
}

func recurrenceInvalidCases() []recurrenceCase {
	count := int64(1)
	zero := int64(0)
	t1 := time.Date(2025, time.January, 1, 0, 0, 0, 0, time.UTC).Format(display.EditFormat)

	return []recurrenceCase{
		{
			name: "recurrence count without unit fails",
			ft: FileTicket{
				Description:     "x",
				RecurrenceCount: &count,
				StartTime:       t1,
			},
			wantErr: true,
		},
		{
			name: "recurrence unit without count fails",
			ft: FileTicket{
				Description:    "x",
				RecurrenceUnit: "week",
				StartTime:      t1,
			},
			wantErr: true,
		},
		{
			name: "recurrence count zero fails",
			ft: FileTicket{
				Description:     "x",
				RecurrenceCount: &zero,
				RecurrenceUnit:  "day",
				StartTime:       t1,
			},
			wantErr: true,
		},
		{
			name: "bad unit fails",
			ft: FileTicket{
				Description:     "x",
				RecurrenceCount: &count,
				RecurrenceUnit:  "fortnight",
				StartTime:       t1,
			},
			wantErr: true,
		},
		{
			name: "no anchor fails",
			ft: FileTicket{
				Description:     "x",
				RecurrenceCount: &count,
				RecurrenceUnit:  "day",
			},
			wantErr: true,
		},
	}
}

func recurrenceValidCases() []recurrenceCase {
	count := int64(1)
	t1 := time.Date(2025, time.January, 1, 0, 0, 0, 0, time.UTC).Format(display.EditFormat)

	return []recurrenceCase{
		{
			name:    "no recurrence is fine",
			ft:      FileTicket{Description: "ok"},
			wantErr: false,
		},
		{
			name: "valid recurrence with start_time passes",
			ft: FileTicket{
				Description:     "x",
				RecurrenceCount: &count,
				RecurrenceUnit:  "day",
				StartTime:       t1,
			},
			wantErr: false,
		},
	}
}

func TestValidateFileRecurrence(t *testing.T) {
	t.Parallel()

	loc := time.UTC

	for _, tc := range recurrenceValidationCases() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := validateFileTicket(&tc.ft, loc)
			if (err != nil) != tc.wantErr {
				t.Errorf("got err=%v, wantErr=%v", err, tc.wantErr)
			}
		})
	}
}

type childPriorityFixture struct {
	parent   *api.Ticket
	children []*api.Ticket
}

func newChildPriorityFixture() childPriorityFixture {
	parentID := "00000000-0000-0000-0000-0000aaaaaaaa"
	p1 := int64(1)
	p2 := int64(2)
	p99 := int64(99)
	closedAt := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).UnixNano()

	return childPriorityFixture{
		parent: &api.Ticket{Id: parentID, Description: "parent ticket"},
		children: []*api.Ticket{
			{
				Id:          "00000000-0000-0000-0000-0000bbbbbbbb",
				Description: "prioritized child",
				Priority:    &p1,
				ParentId:    &parentID,
			},
			{
				Id:          "00000000-0000-0000-0000-0000cccccccc",
				Description: "someday - learn sailing",
				Priority:    &p99,
				ParentId:    &parentID,
			},
			{
				Id:          "00000000-0000-0000-0000-0000dddddddd",
				Description: "unprioritized child",
				ParentId:    &parentID,
			},
			{
				Id:          "00000000-0000-0000-0000-0000eeeeeeee",
				Description: "closed prioritized child",
				Priority:    &p2,
				ClosedAt:    &closedAt,
				ParentId:    &parentID,
			},
		},
	}
}

func TestMarshalFileTicketChildPriorities(t *testing.T) {
	t.Parallel()

	loc := time.UTC
	fix := newChildPriorityFixture()

	out, err := MarshalFileTicket(fix.parent, fix.children, nil, nil, loc, nil)
	if err != nil {
		t.Fatalf("MarshalFileTicket: %v", err)
	}

	wantLines := []string{
		"./bbbbbbbb/ticket.slowmo.yaml - p1 - prioritized child",
		"./cccccccc/ticket.slowmo.yaml - p99 - someday - learn sailing",
		"./dddddddd/ticket.slowmo.yaml - unprioritized child",
	}

	for _, want := range wantLines {
		if !strings.Contains(string(out), want) {
			t.Errorf("expected child entry %q in YAML output:\n%s", want, out)
		}
	}

	if strings.Contains(string(out), "eeeeeeee") {
		t.Errorf("closed child must be omitted from child_tickets:\n%s", out)
	}

	// The marshaled output must still parse, and path extraction must be
	// unaffected by the priority segment.
	ft, err := ParseFileTicket(out, loc)
	if err != nil {
		t.Fatalf("ParseFileTicket: %v", err)
	}

	if len(ft.ChildTickets) != 3 {
		t.Fatalf("expected 3 child entries, got %d: %v", len(ft.ChildTickets), ft.ChildTickets)
	}

	wantShortIDs := []string{"bbbbbbbb", "cccccccc", "dddddddd"}

	for i, entry := range ft.ChildTickets {
		path := ChildPathFromEntry(entry)

		if !IsChildPath(path) {
			t.Errorf("entry %q: extracted path %q is not a valid child path", entry, path)
		}

		if got := ShortIDFromChildPath(path); got != wantShortIDs[i] {
			t.Errorf("entry %q: short ID = %q, want %q", entry, got, wantShortIDs[i])
		}
	}
}

func TestMarshalFileTicketNotesPreview(t *testing.T) { //nolint:funlen // exhaustive table-driven test
	t.Parallel()

	loc := time.UTC

	tests := []struct {
		name       string
		notes      string
		want       string
		wantAbsent []string
	}{
		{
			name:  "short notes shown in full",
			notes: "line one\nline two",
			want:  "notes: ./notes.slowmo.md\n#   line one\n#   line two\n",
		},
		{
			name:       "more than four lines truncated to four",
			notes:      "one\ntwo\nthree\nfour\nfive",
			want:       "notes: ./notes.slowmo.md\n#   one\n#   two\n#   three\n#   four\n",
			wantAbsent: []string{"#   five"},
		},
		{
			name:  "blank lines skipped not counted",
			notes: "title\n\nbody one\nbody two\n\nbody three",
			want:  "notes: ./notes.slowmo.md\n#   title\n#   body one\n#   body two\n#   body three\n",
		},
		{
			name:       "empty notes emit no preview",
			notes:      "",
			wantAbsent: []string{"#   "},
		},
		{
			name:       "all-blank notes emit no preview",
			notes:      "\n   \n\t\n",
			wantAbsent: []string{"#   "},
		},
		{
			name:  "crlf line endings trimmed",
			notes: "one\r\ntwo\r\n",
			want:  "notes: ./notes.slowmo.md\n#   one\n#   two\n",
		},
		{
			name:  "notes line starting with hash stays a comment",
			notes: "# heading\nbody",
			want:  "notes: ./notes.slowmo.md\n#   # heading\n#   body\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ticket := &api.Ticket{
				Id:          "00000000-0000-0000-0000-0000cccccccc",
				Description: "notes ticket",
				Notes:       tc.notes,
			}

			out, err := MarshalFileTicket(ticket, nil, nil, nil, loc, nil)
			if err != nil {
				t.Fatalf("MarshalFileTicket: %v", err)
			}

			if tc.want != "" && !strings.Contains(string(out), tc.want) {
				t.Errorf("expected block %q in output:\n%s", tc.want, out)
			}

			for _, absent := range tc.wantAbsent {
				if strings.Contains(string(out), absent) {
					t.Errorf("unexpected content %q in output:\n%s", absent, out)
				}
			}
		})
	}
}

func TestMarshalNotesPreviewRoundTrip(t *testing.T) {
	t.Parallel()

	loc := time.UTC
	ticket := &api.Ticket{
		Id:          "00000000-0000-0000-0000-0000dddddddd",
		Description: "round trip",
		Notes:       "one\ntwo\nthree\nfour\nfive",
	}

	out, err := MarshalFileTicket(ticket, nil, nil, nil, loc, nil)
	if err != nil {
		t.Fatalf("MarshalFileTicket: %v", err)
	}

	ft, err := ParseFileTicket(out, loc)
	if err != nil {
		t.Fatalf("ParseFileTicket: %v", err)
	}

	if ft.Description != "round trip" {
		t.Errorf("description = %q, want %q", ft.Description, "round trip")
	}

	if ft.Notes != "./notes.slowmo.md" {
		t.Errorf("notes = %q, want %q", ft.Notes, "./notes.slowmo.md")
	}
}
