package mcpserver_test

import (
	"context"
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
