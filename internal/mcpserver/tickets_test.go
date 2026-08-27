package mcpserver_test

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/internal/mcpserver"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
)

func i64(v int64) *int64 { return new(v) }

// TestRegisterTicketTools_SchemaGen ensures the ticket tools (whose output
// types changed to TicketListItem) still register without the go-sdk panicking
// during output-schema generation.
func TestRegisterTicketTools_SchemaGen(t *testing.T) {
	t.Parallel()

	s := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "v0"}, nil)
	getSession := func(context.Context) (*client.Session, error) { return &client.Session{}, nil }
	mcpserver.RegisterTicketTools(s, getSession) // panics if a schema fails to generate
}

// sampleTickets returns a small fixture spanning priorities and visibility
// states. ticket "p1a"/"p1b" are priority 1; "closed" is closed; "done" is
// completed.
func sampleTickets() []*api.Ticket {
	return []*api.Ticket{
		{Id: "p1a", Description: "first p1", Priority: i64(1), Notes: "secret note A", CreatedAt: 1, UpdatedAt: 1},
		{Id: "p2", Description: "a p2", Priority: i64(2), Notes: "note B", CreatedAt: 1, UpdatedAt: 1},
		{Id: "p1b", Description: "second p1", Priority: i64(1), Notes: "secret note C", CreatedAt: 1, UpdatedAt: 1},
		{Id: "noprio", Description: "no priority", Notes: "note D", CreatedAt: 1, UpdatedAt: 1},
		{Id: "closed", Description: "closed one", Priority: i64(1), ClosedAt: i64(99), CreatedAt: 1, UpdatedAt: 1},
		{Id: "done", Description: "done one", Priority: i64(1), CompletedAt: i64(99), CreatedAt: 1, UpdatedAt: 1},
	}
}

func TestFilterTickets_PriorityFilter(t *testing.T) {
	t.Parallel()

	got := mcpserver.FilterTickets(sampleTickets(), false, false, i64(1))
	// Only open+uncompleted p1 tickets: p1a, p1b. closed/done excluded by default.
	if len(got) != 2 {
		t.Fatalf("want 2 priority-1 tickets, got %d: %+v", len(got), got)
	}

	for _, it := range got {
		if it.Priority == nil || *it.Priority != 1 {
			t.Errorf("ticket %s leaked through priority filter: %+v", it.ID, it)
		}
	}
}

func TestFilterTickets_NoPriorityFilterReturnsAllVisible(t *testing.T) {
	t.Parallel()

	got := mcpserver.FilterTickets(sampleTickets(), false, false, nil)
	// p1a, p2, p1b, noprio (closed + done excluded).
	if len(got) != 4 {
		t.Fatalf("want 4 visible tickets, got %d", len(got))
	}
}

func TestFilterTickets_VisibilityRules(t *testing.T) {
	t.Parallel()

	withClosed := mcpserver.FilterTickets(sampleTickets(), false, true, nil)
	if len(withClosed) != 5 {
		t.Errorf("include_closed: want 5, got %d", len(withClosed))
	}

	withDone := mcpserver.FilterTickets(sampleTickets(), true, false, nil)
	if len(withDone) != 5 {
		t.Errorf("include_completed: want 5, got %d", len(withDone))
	}
}

func TestListItem_OmitsNotes(t *testing.T) {
	t.Parallel()

	items := mcpserver.FilterTickets(sampleTickets(), false, false, i64(1))

	b, err := json.Marshal(items[0])
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	if strings.Contains(string(b), "notes") || strings.Contains(string(b), "secret note") {
		t.Errorf("list item must not carry notes; got %s", b)
	}
}

// TestFormatTicketList is the regression test for the reported bug: the Content
// block must carry per-ticket data (ids, priorities, descriptions), not a bare
// count — so MCP clients that surface only Content (e.g. Claude.ai) see it.
func TestFormatTicketList(t *testing.T) {
	t.Parallel()

	items := mcpserver.FilterTickets(sampleTickets(), false, false, nil)

	out := mcpserver.FormatTicketList(items)
	for _, want := range []string{"p1a", "first p1", "P1", "p2", "a p2", "P2", "no priority", "P-"} {
		if !strings.Contains(out, want) {
			t.Errorf("formatted list missing %q\n---\n%s", want, out)
		}
	}
	// Must NOT leak notes into the compact content block.
	if strings.Contains(out, "secret note") {
		t.Errorf("formatted list leaked notes:\n%s", out)
	}
}

func TestFormatTicketList_Empty(t *testing.T) {
	t.Parallel()

	if got := mcpserver.FormatTicketList(nil); !strings.Contains(got, "0") {
		t.Errorf("empty list should report 0, got %q", got)
	}
}

// TestFormatTicketDetail verifies get_ticket's Content carries the full ticket
// including notes (the one place notes are still surfaced).
func TestFormatTicketDetail(t *testing.T) {
	t.Parallel()

	d := mcpserver.TicketToDTO(&api.Ticket{Id: "abc", Description: "a thing", Priority: i64(3), Notes: "the full body", CreatedAt: 1, UpdatedAt: 1})

	out := mcpserver.FormatTicketDetail(&d)
	for _, want := range []string{"abc", "a thing", "the full body"} {
		if !strings.Contains(out, want) {
			t.Errorf("detail missing %q\n---\n%s", want, out)
		}
	}
}

// TestFindTicketsHandler_EmptyQueryReturnsError verifies that the empty-query
// guard fires before any gRPC call, so a blank or whitespace-only query is
// rejected with an invalid_input error rather than silently returning zero rows.
func TestFindTicketsHandler_EmptyQueryReturnsError(t *testing.T) {
	t.Parallel()

	getSession := func(context.Context) (*client.Session, error) { return &client.Session{}, nil }
	handler := mcpserver.FindTicketsHandler(getSession)
	ctx := mcpserver.ContextWithClaims(context.Background(), "slowmo.read")

	for _, q := range []string{"", "  ", "\t"} {
		_, _, err := handler(ctx, nil, mcpserver.FindTicketsInput{Query: q})
		if err == nil {
			t.Errorf("query %q: expected error for blank query, got nil", q)
		}
	}
}

func TestFormatTicketList_ParentToken(t *testing.T) {
	t.Parallel()

	items := []mcpserver.TicketListItem{
		{ID: "root-id", Description: "root", Priority: i64(1)},
		{ID: "child-id", Description: "child", Priority: i64(2), ParentID: "root-id"},
	}

	out := mcpserver.FormatTicketList(items)

	// Root line carries the 3-field form and NO parent token.
	if !strings.Contains(out, "P1\troot-id\troot") {
		t.Errorf("root line missing:\n%s", out)
	}

	if strings.Contains(out, "root-id\tparent=") {
		t.Errorf("root line must not carry a parent token:\n%s", out)
	}
	// Child line ends with parent=<full parent id>, joinable to the root row.
	if !strings.Contains(out, "P2\tchild-id\tchild\tparent=root-id") {
		t.Errorf("child line missing parent token:\n%s", out)
	}
}

// TestFindTicketsSchemaDescribesNonClosed asserts that the Query field's
// jsonschema tag mentions "non-closed", documenting the behavior change from
// the previous substring-scan (which included closed tickets) to the new
// server-side full-text search (which excludes them).
func TestFindTicketsSchemaDescribesNonClosed(t *testing.T) {
	t.Parallel()

	field, ok := reflect.TypeFor[mcpserver.FindTicketsInput]().FieldByName("Query")
	if !ok {
		t.Fatal("FindTicketsInput.Query field missing")
	}

	if tag := field.Tag.Get("jsonschema"); !strings.Contains(tag, "non-closed") {
		t.Errorf("Query jsonschema tag %q does not mention non-closed", tag)
	}
}
