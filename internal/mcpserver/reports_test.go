package mcpserver_test

import (
	"context"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/internal/mcpserver"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
)

// TestRegisterReportTools_SchemaGen ensures the report tools register without
// the go-sdk panicking during input/output schema generation.
func TestRegisterReportTools_SchemaGen(t *testing.T) {
	t.Parallel()

	s := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "v0"}, nil)
	getSession := func(context.Context) (*client.Session, error) { return &client.Session{}, nil }
	mcpserver.RegisterReportTools(s, getSession) // panics if a schema fails to generate
}

func TestReportToDTO(t *testing.T) {
	t.Parallel()

	r := &api.Report{
		Id:   "rep-1",
		Name: "exercise",
		Entries: []*api.ReportEntry{
			{Id: "e1", TicketId: "tk1", Metric: "time", Style: "total", PeriodWeeks: 1, Goal: 5},
			{Id: "e2", TicketId: "tk2", Metric: "amount", Style: "average", PeriodWeeks: 4, Goal: 10},
		},
	}

	dto := mcpserver.ReportToDTO(r)

	if dto.Name != "exercise" || dto.ID != "rep-1" {
		t.Fatalf("unexpected header: %+v", dto)
	}

	if len(dto.Lines) != 2 {
		t.Fatalf("lines: got %d want 2", len(dto.Lines))
	}

	if dto.Lines[1].TicketID != "tk2" || dto.Lines[1].Metric != "amount" || dto.Lines[1].PeriodWeeks != 4 {
		t.Errorf("second line mismatch: %+v", dto.Lines[1])
	}
}

func TestExecutedToDTO(t *testing.T) {
	t.Parallel()

	const generatedAt int64 = 1_718_000_000_000_000_000 // arbitrary UnixNano

	e := &api.ExecutedReport{
		Name:        "exercise",
		GeneratedAt: generatedAt,
		Entries: []*api.ExecutedEntry{
			{
				TicketId:          "tk1",
				TicketDescription: "running",
				Metric:            "time",
				Style:             "total",
				PeriodWeeks:       1,
				Goal:              5,
				Value:             3.5,
				Today:             1.5,
			},
		},
	}

	dto := mcpserver.ExecutedToDTO(e)

	if dto.Name != "exercise" {
		t.Errorf("name: got %q want %q", dto.Name, "exercise")
	}

	if want := mcpserver.FormatUnixNano(generatedAt); dto.GeneratedAt != want {
		t.Errorf("generated_at: got %q want %q", dto.GeneratedAt, want)
	}

	if len(dto.Lines) != 1 {
		t.Fatalf("lines: got %d want 1", len(dto.Lines))
	}

	l := dto.Lines[0]
	if l.TicketDescription != "running" || l.Metric != "time" || l.Value != 3.5 || l.Today != 1.5 || l.Goal != 5 {
		t.Errorf("line mismatch: %+v", l)
	}
}

func TestFormatRunReports(t *testing.T) {
	t.Parallel()

	if got := mcpserver.FormatRunReports(nil); got != "ran 0 reports" {
		t.Errorf("empty: got %q want %q", got, "ran 0 reports")
	}

	reports := []mcpserver.ExecutedReportDTO{
		{
			Name:        "exercise",
			GeneratedAt: "2026-06-26T12:00:00Z",
			Lines: []mcpserver.ExecutedLineDTO{
				{TicketDescription: "running", Metric: "time", Style: "total", PeriodWeeks: 1, Value: 5400, Today: 2700, Goal: 7200},
				{TicketDescription: "pushups", Metric: "amount", Style: "total", PeriodWeeks: 1, Value: 40, Today: 12, Goal: 100},
			},
		},
	}

	got := mcpserver.FormatRunReports(reports)
	for _, want := range []string{
		"ran 1 reports", "exercise (generated 2026-06-26T12:00:00Z)",
		"running", "value 1:30\ttoday 0:45\tgoal 2:00",
		"pushups", "value 40.00\ttoday 12.00\tgoal 100.00",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q:\n%s", want, got)
		}
	}
}
