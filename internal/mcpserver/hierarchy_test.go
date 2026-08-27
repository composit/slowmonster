package mcpserver_test

import (
	"errors"
	"testing"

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
