package mcpserver_test

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/internal/mcpserver"
)

// TestReparentTicketsInputSchema_ParentNull verifies parent_id is advertised as
// string-or-null and is not required (only ids is).
func TestReparentTicketsInputSchema_ParentNull(t *testing.T) {
	t.Parallel()

	schema := mcpserver.ReparentTicketsInputSchema()

	prop, ok := schema.Properties["parent_id"]
	if !ok || prop == nil {
		t.Fatalf("schema has no parent_id property; properties: %v", schema.Properties)
	}

	if want := []string{"null", "string"}; !reflect.DeepEqual(prop.Types, want) {
		t.Fatalf("parent_id Types = %v, want %v", prop.Types, want)
	}

	if slices.Contains(schema.Required, "parent_id") {
		t.Fatalf("parent_id must not be required; required = %v", schema.Required)
	}

	if !slices.Contains(schema.Required, "ids") {
		t.Fatalf("ids must be required; required = %v", schema.Required)
	}
}

// TestReparentTicketsInput_ParentTriState verifies absent / null / value all
// unmarshal into the Nullable[string] tri-state correctly.
func TestReparentTicketsInput_ParentTriState(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		body        string
		wantPresent bool
		wantNil     bool
	}{
		{"absent", `{"ids":["a"]}`, false, false},
		{"null", `{"ids":["a"],"parent_id":null}`, true, true},
		{"value", `{"ids":["a"],"parent_id":"p"}`, true, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var in mcpserver.ReparentTicketsInput
			if err := json.Unmarshal([]byte(tc.body), &in); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}

			if in.ParentID.Present != tc.wantPresent {
				t.Fatalf("Present = %v, want %v", in.ParentID.Present, tc.wantPresent)
			}

			if tc.wantPresent && (in.ParentID.Value == nil) != tc.wantNil {
				t.Fatalf("Value nil = %v, want %v", in.ParentID.Value == nil, tc.wantNil)
			}
		})
	}
}

// TestReparentResult projects the moved tickets to list items and renders the
// parent token in the text block.
func TestReparentResult(t *testing.T) {
	t.Parallel()

	moved := []*api.Ticket{
		{Id: "child-id", Description: "child", ParentId: new("root-id"), CreatedAt: 1, UpdatedAt: 1},
	}

	res, out := mcpserver.ReparentResult(moved)

	if len(out.Tickets) != 1 || out.Tickets[0].ID != "child-id" || out.Tickets[0].ParentID != "root-id" {
		t.Fatalf("output tickets = %+v, want one child-id with parent root-id", out.Tickets)
	}

	tc, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("content[0] is not *mcp.TextContent: %T", res.Content[0])
	}

	if !strings.Contains(tc.Text, "child-id\tchild\tparent=root-id") {
		t.Fatalf("text missing reparented child line:\n%s", tc.Text)
	}
}
