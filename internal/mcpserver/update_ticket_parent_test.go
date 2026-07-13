package mcpserver_test

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/internal/mcpserver"
)

const testParentUUID = "11111111-1111-1111-1111-111111111111"

// TestMergeTicketUpdate_ParentTriState verifies the omitted / null / value
// tri-state handling of parent_id on update.
func TestMergeTicketUpdate_ParentTriState(t *testing.T) {
	t.Parallel()

	origParent := "22222222-2222-2222-2222-222222222222"

	tests := []struct {
		// want is checked against existing.ParentId after the merge.
		want *string
		name string
		body string
	}{
		{
			name: "absent leaves parent unchanged",
			body: `{"id":"t"}`,
			want: &origParent,
		},
		{
			name: "null clears parent",
			body: `{"id":"t","parent_id":null}`,
			want: nil,
		},
		{
			name: "value sets parent",
			body: `{"id":"t","parent_id":"` + testParentUUID + `"}`,
			want: new(testParentUUID),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var in mcpserver.UpdateTicketInput
			if err := json.Unmarshal([]byte(tc.body), &in); err != nil {
				t.Fatalf("unmarshal input: %v", err)
			}

			startParent := origParent
			existing := &api.Ticket{Id: "t", ParentId: &startParent}

			if err := mcpserver.MergeTicketUpdate(existing, &in); err != nil {
				t.Fatalf("MergeTicketUpdate: %v", err)
			}

			switch {
			case tc.want == nil && existing.ParentId != nil:
				t.Fatalf("ParentId = %q, want nil", existing.GetParentId())
			case tc.want != nil && existing.ParentId == nil:
				t.Fatalf("ParentId = nil, want %q", *tc.want)
			case tc.want != nil && existing.GetParentId() != *tc.want:
				t.Fatalf("ParentId = %q, want %q", existing.GetParentId(), *tc.want)
			}
		})
	}
}

// TestUpdateTicketInputSchema_ParentNull verifies the preset schema advertises
// parent_id as string-or-null and keeps it out of the required list.
func TestUpdateTicketInputSchema_ParentNull(t *testing.T) {
	t.Parallel()

	schema := mcpserver.UpdateTicketInputSchema()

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

	if !slices.Contains(schema.Required, "id") {
		t.Fatalf("id must be required; required = %v", schema.Required)
	}
}
