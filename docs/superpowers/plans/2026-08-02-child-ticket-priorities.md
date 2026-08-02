# Child Ticket Priorities in ticket.slowmo.yaml Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Show each child ticket's priority in the parent's `child_tickets` YAML entries, as `./<shortID>/ticket.slowmo.yaml - p<N> - <description>`.

**Architecture:** Display-only change to `formatChildPaths` in `slowmo/sync/marshal.go`. Push-side parsing (`ChildPathFromEntry`, `buildChildEntries`) cuts at the first `" - "` and discards the rest, so no parser changes are needed. Children with nil priority keep the legacy two-segment format.

**Tech Stack:** Go, `gopkg.in/yaml.v3`, `just` recipes for test/lint. Spec: `docs/superpowers/specs/2026-08-02-child-ticket-priorities-design.md`.

**Working directory:** `/home/matt/repos/slowmonster/trees/child-ticket-priorities` (all commands run from here).

---

### Task 1: Priority segment in formatChildPaths

**Files:**
- Modify: `slowmo/sync/marshal.go` (function `formatChildPaths`, ~line 209)
- Test: `slowmo/sync/marshal_test.go`

Note on test style: `marshal_test.go` is an **internal** test package (`package sync //nolint:testpackage`), every test calls `t.Parallel()`, and assertions are plain `strings.Contains` on the marshaled YAML (see `TestMarshalFileTicketParent` for the house style). The `wsl` linter requires blank lines around blocks — match the surrounding formatting exactly.

- [ ] **Step 1: Write the failing test**

Append to `slowmo/sync/marshal_test.go`:

```go
func TestMarshalFileTicketChildPriorities(t *testing.T) {
	t.Parallel()

	loc := time.UTC

	parentID := "00000000-0000-0000-0000-0000aaaaaaaa"
	parent := &api.Ticket{
		Id:          parentID,
		Description: "parent ticket",
	}

	p1 := int64(1)
	p99 := int64(99)
	children := []*api.Ticket{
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
	}

	out, err := MarshalFileTicket(parent, children, nil, nil, loc, nil)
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
```

- [ ] **Step 2: Run test to verify it fails**

Run: `just test -run TestMarshalFileTicketChildPriorities ./slowmo/sync/...`
Expected: FAIL — the two prioritized `wantLines` are missing (`expected child entry "./bbbbbbbb/ticket.slowmo.yaml - p1 - prioritized child"`). The unprioritized line and the parse/extraction checks pass.

- [ ] **Step 3: Implement the priority segment**

In `slowmo/sync/marshal.go`, replace `formatChildPaths`:

```go
func formatChildPaths(children []*api.Ticket) []string {
	if len(children) == 0 {
		return nil
	}

	var paths []string

	for _, c := range children {
		if c.ClosedAt != nil {
			continue
		}

		path := ChildPath(ShortID(c.GetId()))

		if c.Priority != nil {
			paths = append(paths, fmt.Sprintf("%s - p%d - %s", path, c.GetPriority(), c.GetDescription()))
		} else {
			paths = append(paths, fmt.Sprintf("%s - %s", path, c.GetDescription()))
		}
	}

	if len(paths) == 0 {
		return nil
	}

	return paths
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `just test ./slowmo/sync/...`
Expected: PASS, including the pre-existing `TestMarshalFileTicketParent` and closed-children behavior tests.

- [ ] **Step 5: Lint**

Run: `just lint`
Expected: no findings (nilaway included). If `golangci-lint`/`nilaway` are unavailable on the host, provision via `nix-shell` or run inside the dev container.

- [ ] **Step 6: Commit**

```bash
git add slowmo/sync/marshal.go slowmo/sync/marshal_test.go
git commit -m "feat(sync): show child ticket priorities in child_tickets entries"
```

---

### Task 2: Update documented child_tickets format

**Files:**
- Modify: `CLAUDE.md` (the `slowmo/sync/` section documenting the `ticket.slowmo.yaml` schema)

- [ ] **Step 1: Update the format description**

In `CLAUDE.md`, find the sentence:

> `child_tickets` is a list of strings of the form `./<childShortID>/ticket.slowmo.yaml - <description>` — **closed children are omitted**.

Replace with:

> `child_tickets` is a list of strings of the form `./<childShortID>/ticket.slowmo.yaml - p<priority> - <description>` (the `p<priority>` segment is omitted for children with no priority) — **closed children are omitted**.

- [ ] **Step 2: Run the full test suite**

Run: `just test`
Expected: PASS across all packages (docs-only change; this is the final full-suite gate).

- [ ] **Step 3: Commit**

```bash
git add CLAUDE.md
git commit -m "docs: document priority segment in child_tickets format"
```
