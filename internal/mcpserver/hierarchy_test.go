package mcpserver_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/internal/mcpserver"
)

// forest returns a small hierarchy:
//
//	root1 (no parent)
//	  child1a -> root1
//	    grand1a1 -> child1a
//	  child1b -> root1
//	root2 (no parent)
func forest() []*api.Ticket {
	return []*api.Ticket{
		{Id: "root1", Description: "root one", CreatedAt: 1, UpdatedAt: 1},
		{Id: "child1a", Description: "child a", ParentId: new("root1"), CreatedAt: 1, UpdatedAt: 1},
		{Id: "grand1a1", Description: "grandchild", ParentId: new("child1a"), CreatedAt: 1, UpdatedAt: 1},
		{Id: "child1b", Description: "child b", ParentId: new("root1"), CreatedAt: 1, UpdatedAt: 1},
		{Id: "root2", Description: "root two", CreatedAt: 1, UpdatedAt: 1},
	}
}

func ids(ts []*api.Ticket) map[string]bool {
	m := make(map[string]bool, len(ts))

	for _, t := range ts {
		m[t.GetId()] = true
	}

	return m
}

//nolint:cyclop,funlen // table of parallel sub-tests
func TestStructuralSubset(t *testing.T) {
	t.Parallel()

	all := forest()

	t.Run("no filter returns all", func(t *testing.T) {
		t.Parallel()

		got, err := mcpserver.StructuralSubset(all, "", false, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if len(got) != len(all) {
			t.Fatalf("want %d, got %d", len(all), len(got))
		}
	})

	t.Run("roots_only", func(t *testing.T) {
		t.Parallel()

		got, err := mcpserver.StructuralSubset(all, "", true, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if m := ids(got); len(m) != 2 || !m["root1"] || !m["root2"] {
			t.Fatalf("roots = %v, want root1+root2", m)
		}
	})

	t.Run("direct children", func(t *testing.T) {
		t.Parallel()

		got, err := mcpserver.StructuralSubset(all, "root1", false, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if m := ids(got); len(m) != 2 || !m["child1a"] || !m["child1b"] {
			t.Fatalf("children = %v, want child1a+child1b (not grand1a1)", m)
		}
	})

	t.Run("descendants subtree excludes the parent", func(t *testing.T) {
		t.Parallel()

		got, err := mcpserver.StructuralSubset(all, "root1", false, true)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		m := ids(got)
		if len(m) != 3 || !m["child1a"] || !m["child1b"] || !m["grand1a1"] {
			t.Fatalf("subtree = %v, want child1a+child1b+grand1a1", m)
		}

		if m["root1"] {
			t.Fatalf("subtree must not include the parent itself")
		}
	})

	t.Run("unknown parent_id -> not_found", func(t *testing.T) {
		t.Parallel()

		_, err := mcpserver.StructuralSubset(all, "nope", false, false)
		assertMCPError(t, err, "not_found")
	})

	t.Run("parent_id + roots_only -> invalid_input", func(t *testing.T) {
		t.Parallel()

		_, err := mcpserver.StructuralSubset(all, "root1", true, false)
		assertMCPError(t, err, "invalid_input")
	})

	t.Run("descendants without parent_id -> invalid_input", func(t *testing.T) {
		t.Parallel()

		_, err := mcpserver.StructuralSubset(all, "", false, true)
		assertMCPError(t, err, "invalid_input")
	})

	t.Run("roots_only + descendants -> invalid_input", func(t *testing.T) {
		t.Parallel()

		_, err := mcpserver.StructuralSubset(all, "", true, true)
		assertMCPError(t, err, "invalid_input")
	})
}

// grandchildID is the id of the deepest ticket in forest(); several
// sub-tests close it to exercise the visibility filter.
const grandchildID = "grand1a1"

//nolint:cyclop,funlen,gocognit // table of parallel sub-tests
func TestBuildListResult(t *testing.T) {
	t.Parallel()

	all := forest()

	t.Run("descendants respect include_closed default (open only)", func(t *testing.T) {
		t.Parallel()

		// Close grand1a1 so the default visibility filter drops it.
		tickets := forest()

		for _, tk := range tickets {
			if tk.GetId() == grandchildID {
				tk.ClosedAt = i64(99)
			}
		}

		in := mcpserver.ListTicketsInput{ParentID: "root1", Descendants: true}

		_, out, err := mcpserver.BuildListResult(tickets, in)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		got := map[string]bool{}

		for _, it := range out.Tickets {
			got[it.ID] = true
		}

		if len(got) != 2 || !got["child1a"] || !got["child1b"] {
			t.Fatalf("subtree (open-only) = %v, want child1a+child1b", got)
		}
	})

	t.Run("descendants with include_closed keeps closed", func(t *testing.T) {
		t.Parallel()

		tickets := forest()

		for _, tk := range tickets {
			if tk.GetId() == grandchildID {
				tk.ClosedAt = i64(99)
			}
		}

		in := mcpserver.ListTicketsInput{ParentID: "root1", Descendants: true, IncludeClosed: true}

		_, out, err := mcpserver.BuildListResult(tickets, in)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if len(out.Tickets) != 3 {
			t.Fatalf("want 3 with include_closed, got %d", len(out.Tickets))
		}
	})

	t.Run("direct children path composes through filter", func(t *testing.T) {
		t.Parallel()

		tickets := forest()

		for _, tk := range tickets {
			if tk.GetId() == grandchildID {
				tk.ClosedAt = i64(99)
			}
		}

		// ParentID set, Descendants false -> only direct children of root1.
		_, out, err := mcpserver.BuildListResult(tickets, mcpserver.ListTicketsInput{ParentID: "root1"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		got := map[string]bool{}

		for _, it := range out.Tickets {
			got[it.ID] = true
		}

		if len(got) != 2 || !got["child1a"] || !got["child1b"] {
			t.Fatalf("direct children = %v, want child1a+child1b", got)
		}
	})

	t.Run("roots_only path composes through filter", func(t *testing.T) {
		t.Parallel()

		_, out, err := mcpserver.BuildListResult(forest(), mcpserver.ListTicketsInput{RootsOnly: true})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		got := map[string]bool{}

		for _, it := range out.Tickets {
			got[it.ID] = true
		}

		if len(got) != 2 || !got["root1"] || !got["root2"] {
			t.Fatalf("roots = %v, want root1+root2", got)
		}
	})

	t.Run("validation error propagates", func(t *testing.T) {
		t.Parallel()

		_, _, err := mcpserver.BuildListResult(all, mcpserver.ListTicketsInput{ParentID: "root1", RootsOnly: true})
		assertMCPError(t, err, "invalid_input")
	})
}

//nolint:cyclop // sequential status-marker assertions, not branching logic
func TestDirectChildren(t *testing.T) {
	t.Parallel()

	all := forest()
	// Mark child1b done so its status marker is exercised.
	for _, tk := range all {
		if tk.GetId() == "child1b" {
			tk.CompletedAt = i64(99)
		}
	}

	got := mcpserver.DirectChildren(all, "root1")
	if len(got) != 2 {
		t.Fatalf("want 2 direct children, got %d: %+v", len(got), got)
	}

	byID := map[string]mcpserver.TicketRef{}
	for _, r := range got {
		byID[r.ID] = r
	}

	if byID["child1a"].Status != "" {
		t.Errorf("child1a status = %q, want open (empty)", byID["child1a"].Status)
	}

	if byID["child1b"].Status != "done" {
		t.Errorf("child1b status = %q, want done", byID["child1b"].Status)
	}

	// The "closed" status marker and closed-wins-over-done priority.
	closedFixture := forest()
	for _, tk := range closedFixture {
		if tk.GetId() == "grand1a1" {
			tk.ClosedAt = i64(99)
			tk.CompletedAt = i64(99) // both set: closed must win
		}
	}

	kids := mcpserver.DirectChildren(closedFixture, "child1a")
	if len(kids) != 1 {
		t.Fatalf("want 1 child of child1a, got %d", len(kids))
	}

	if kids[0].ID != "grand1a1" || kids[0].Status != "closed" {
		t.Errorf("grand1a1 ref = %+v, want id=grand1a1 status=closed (closed beats done)", kids[0])
	}

	// Unknown parent id yields no children.
	if got := mcpserver.DirectChildren(forest(), "nonexistent"); len(got) != 0 {
		t.Errorf("DirectChildren(unknown) = %+v, want empty", got)
	}
}

func TestAncestorChain(t *testing.T) {
	t.Parallel()

	all := forest()

	// grand1a1's chain is root1 -> child1a (root first, parent last).
	got := mcpserver.AncestorChain(all, "grand1a1")
	if len(got) != 2 {
		t.Fatalf("want 2 ancestors, got %d: %+v", len(got), got)
	}

	if got[0].ID != "root1" || got[0].Description != "root one" ||
		got[1].ID != "child1a" || got[1].Description != "child a" {
		t.Fatalf("ancestor chain = %+v, want [root1/root one, child1a/child a]", got)
	}

	// A root has no ancestors.
	if got := mcpserver.AncestorChain(all, "root1"); len(got) != 0 {
		t.Fatalf("root ancestors = %v, want empty", got)
	}
}

//nolint:cyclop,funlen // table of parallel sub-tests
func TestBuildGetResult(t *testing.T) {
	t.Parallel()

	all := forest()

	t.Run("mid-tree ticket carries children and ancestors", func(t *testing.T) {
		t.Parallel()

		fixture := forest()
		for _, tk := range fixture {
			if tk.GetId() == grandchildID {
				tk.CompletedAt = i64(99)
			}
		}

		res, out, err := mcpserver.BuildGetResult(fixture, "child1a")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if out.Ticket.ID != "child1a" {
			t.Fatalf("ticket id = %q, want child1a", out.Ticket.ID)
		}

		if len(out.Children) != 1 || out.Children[0].ID != grandchildID {
			t.Fatalf("children = %+v, want [grand1a1]", out.Children)
		}

		if len(out.Ancestors) != 1 || out.Ancestors[0].ID != "root1" {
			t.Fatalf("ancestors = %+v, want [root1]", out.Ancestors)
		}

		tc, ok := res.Content[0].(*mcp.TextContent)
		if !ok {
			t.Fatalf("content[0] is not *mcp.TextContent")
		}

		if !strings.Contains(tc.Text, "ancestors:") || !strings.Contains(tc.Text, "children:") {
			t.Fatalf("text missing hierarchy sections:\n%s", tc.Text)
		}

		if !strings.Contains(tc.Text, "[done]") {
			t.Fatalf("rendered child line missing [done] status marker:\n%s", tc.Text)
		}
	})

	t.Run("root ticket has empty ancestors", func(t *testing.T) {
		t.Parallel()

		_, out, err := mcpserver.BuildGetResult(all, "root1")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if len(out.Ancestors) != 0 {
			t.Fatalf("root ancestors = %+v, want empty", out.Ancestors)
		}

		if len(out.Children) != 2 {
			t.Fatalf("root children = %d, want 2", len(out.Children))
		}
	})

	t.Run("unknown id -> not_found", func(t *testing.T) {
		t.Parallel()

		_, _, err := mcpserver.BuildGetResult(all, "nope")
		assertMCPError(t, err, "not_found")
	})
}

// assertMCPError fails unless err is a *mcpserver.Error with the given Code.
func assertMCPError(t *testing.T, err error, wantCode string) {
	t.Helper()

	if err == nil {
		t.Fatalf("want error code %q, got nil", wantCode)
	}

	var mcpErr *mcpserver.Error
	if !errors.As(err, &mcpErr) {
		t.Fatalf("error %v is not *mcpserver.Error", err)
	}

	if mcpErr.Code != wantCode {
		t.Fatalf("error code = %q, want %q", mcpErr.Code, wantCode)
	}
}
