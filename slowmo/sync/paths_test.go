package sync //nolint:testpackage // tests need access to package internals

import (
	"path/filepath"
	"testing"
)

func TestPrioritiesPaths(t *testing.T) {
	t.Parallel()

	base := "/tmp/data"

	if got, want := PrioritiesPath(base), filepath.Join(base, "priorities.md"); got != want {
		t.Errorf("PrioritiesPath = %q, want %q", got, want)
	}

	if got, want := PrioritiesErrorsPath(base), filepath.Join(base, "priorities.errors.md"); got != want {
		t.Errorf("PrioritiesErrorsPath = %q, want %q", got, want)
	}
}

func TestParseNewChildEntry(t *testing.T) {
	t.Parallel()

	two := int64(2)
	ninetyNine := int64(99)

	tests := []struct {
		name         string
		entry        string
		wantDesc     string
		wantPriority *int64
	}{
		{name: "no prefix", entry: "buy milk", wantDesc: "buy milk", wantPriority: nil},
		{name: "priority prefix", entry: "p2 - write the report", wantDesc: "write the report", wantPriority: &two},
		{name: "large priority", entry: "p99 - someday", wantDesc: "someday", wantPriority: &ninetyNine},
		{name: "p without number", entry: "p - not a priority", wantDesc: "p - not a priority", wantPriority: nil},
		{name: "p without separator", entry: "p2- tight", wantDesc: "p2- tight", wantPriority: nil},
		{name: "prefix only mid-string ignored", entry: "fix p2 - handling", wantDesc: "fix p2 - handling", wantPriority: nil},
		{name: "empty description after prefix", entry: "p3 - ", wantDesc: "", wantPriority: func() *int64 { n := int64(3); return &n }()},
		{name: "overflow digits", entry: "p99999999999999999999999999 - x", wantDesc: "p99999999999999999999999999 - x", wantPriority: nil},
		{name: "empty entry", entry: "", wantDesc: "", wantPriority: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			desc, priority := ParseNewChildEntry(tt.entry)

			if desc != tt.wantDesc {
				t.Errorf("desc: got %q, want %q", desc, tt.wantDesc)
			}

			assertInt64Ptr(t, priority, tt.wantPriority)
		})
	}
}

func TestChildEntryPriority(t *testing.T) {
	t.Parallel()

	one := int64(1)

	tests := []struct {
		name         string
		entry        string
		wantPriority *int64
	}{
		{name: "with priority", entry: "./1a2b3c4d/ticket.slowmo.yaml - p1 - clean up resume", wantPriority: &one},
		{name: "without priority", entry: "./1a2b3c4d/ticket.slowmo.yaml - clean up resume", wantPriority: nil},
		{name: "bare path", entry: "./1a2b3c4d/ticket.slowmo.yaml", wantPriority: nil},
		{name: "p later in description ignored", entry: "./1a2b3c4d/ticket.slowmo.yaml - fix - p3 - handling", wantPriority: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assertInt64Ptr(t, ChildEntryPriority(tt.entry), tt.wantPriority)
		})
	}
}

// assertInt64Ptr fails the test when got and want differ as nullable int64s.
func assertInt64Ptr(t *testing.T, got, want *int64) {
	t.Helper()

	switch {
	case want == nil && got != nil:
		t.Errorf("priority: got %d, want nil", *got)
	case want != nil && got == nil:
		t.Errorf("priority: got nil, want %d", *want)
	case want != nil && got != nil && *got != *want:
		t.Errorf("priority: got %d, want %d", *got, *want)
	}
}
