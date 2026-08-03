# Notes Preview in ticket.slowmo.yaml Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** When a ticket has non-empty notes, emit the first 4 non-empty lines of the notes as YAML comment lines directly under the `notes:` field in `ticket.slowmo.yaml`.

**Architecture:** Two small helpers in `slowmo/sync/marshal.go` — `notesPreviewLines` (select and format up to 4 non-empty lines) and `insertNotesPreview` (splice them after the top-level `notes:` line in encoded YAML). `MarshalFileTicket` applies them after encoding; `writeSyncErrors` in `push.go` re-applies them (reading `notes.slowmo.md` best-effort) so the preview survives a failed-push writeback. The preview is display-only: `ParseFileTicket` already strips full-line comments, and push reads notes from `notes.slowmo.md`, never from the yaml.

**Tech Stack:** Go, `gopkg.in/yaml.v3`, stdlib testing. Spec: `docs/superpowers/specs/2026-08-03-notes-preview-design.md`. Worktree: `/home/matt/repos/slowmonster/trees/notes-preview` (all commands run from there).

**Conventions that matter here:**
- Tests live in `package sync` (same package, file header `//nolint:testpackage // tests need access to package internals` is already present in existing test files).
- Every test calls `t.Parallel()` at the top (including subtests) — the `paralleltest` linter enforces this.
- The `wsl` linter requires a blank line before an `if` unless the `if` uses the variable assigned on the immediately preceding line. The code below is already formatted to satisfy it — keep the blank lines exactly as shown.
- `just test ./slowmo/sync/...` runs unit tests; `just lint` runs golangci-lint + nilaway.

---

### Task 1: Preview helpers + MarshalFileTicket wiring

**Files:**
- Modify: `slowmo/sync/marshal.go` (helpers + one line in `MarshalFileTicket` around line 85)
- Test: `slowmo/sync/marshal_test.go` (append new test functions)

- [ ] **Step 1: Write the failing tests**

Append to `slowmo/sync/marshal_test.go` (imports `strings`, `time`, `api` are already present in the file):

```go
func TestMarshalFileTicketNotesPreview(t *testing.T) {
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
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `just test -run 'TestMarshalFileTicketNotesPreview|TestMarshalNotesPreviewRoundTrip' ./slowmo/sync/...`
Expected: FAIL — the preview subtests report missing `#   ` comment blocks (round-trip may already pass; that's fine, it's a regression guard).

- [ ] **Step 3: Implement the helpers and wire into MarshalFileTicket**

In `slowmo/sync/marshal.go`, add to the `const` block at the top (after `yamlIndent`):

```go
	// notesPreviewMaxLines caps how many non-empty notes lines are echoed as
	// a comment preview under the notes: field.
	notesPreviewMaxLines = 4
```

Add these two functions (e.g. after `apiToFileTicket`):

```go
// notesPreviewLines returns up to notesPreviewMaxLines non-empty lines of
// notes, each formatted as a full-line YAML comment. Blank lines are skipped,
// not counted. Returns nil when notes have no content.
func notesPreviewLines(notes string) []string {
	var preview []string

	for _, line := range strings.Split(notes, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}

		preview = append(preview, "#   "+line)
		if len(preview) == notesPreviewMaxLines {
			break
		}
	}

	return preview
}

// insertNotesPreview splices preview comment lines into encoded YAML
// immediately after the top-level notes: line. Nested keys are indented, so
// matching the "notes:" prefix at column 0 is unambiguous. ParseFileTicket
// strips full-line comments, so the preview is invisible to parsing.
func insertNotesPreview(encoded []byte, preview []string) []byte {
	if len(preview) == 0 {
		return encoded
	}

	lines := strings.Split(string(encoded), "\n")
	out := make([]string, 0, len(lines)+len(preview))

	for _, line := range lines {
		out = append(out, line)

		if strings.HasPrefix(line, "notes:") {
			out = append(out, preview...)
		}
	}

	return []byte(strings.Join(out, "\n"))
}
```

In `MarshalFileTicket`, change the final return (currently `return buf.Bytes(), nil` at the end of the function) to:

```go
	return insertNotesPreview(buf.Bytes(), notesPreviewLines(t.GetNotes())), nil
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `just test -run 'TestMarshalFileTicketNotesPreview|TestMarshalNotesPreviewRoundTrip' ./slowmo/sync/...`
Expected: PASS

- [ ] **Step 5: Run the full sync package tests**

Run: `just test ./slowmo/sync/...`
Expected: PASS (existing marshal/pull/push tests must not break; several assert on exact YAML output).

- [ ] **Step 6: Commit**

```bash
git add slowmo/sync/marshal.go slowmo/sync/marshal_test.go
git commit -m "feat(sync): preview first 4 notes lines as comments in ticket yaml"
```

---

### Task 2: Preserve the preview in writeSyncErrors

**Files:**
- Modify: `slowmo/sync/push.go:665-693` (`writeSyncErrors`)
- Test: `slowmo/sync/push_test.go` (append new test function)

- [ ] **Step 1: Write the failing test**

Append to `slowmo/sync/push_test.go`. Check the file's import block first: it needs `errors`, `os`, `strings`, `time`, and `git.sr.ht/~mr_mattr/slowmonster/api` — add any that are missing.

```go
func TestWriteSyncErrorsPreservesNotesPreview(t *testing.T) {
	t.Parallel()

	loc := time.UTC
	dir := t.TempDir()

	ticket := &api.Ticket{
		Id:          "00000000-0000-0000-0000-0000eeeeeeee",
		Description: "sync error ticket",
		Notes:       "first line\nsecond line",
	}

	data, err := MarshalFileTicket(ticket, nil, nil, nil, loc, nil)
	if err != nil {
		t.Fatalf("MarshalFileTicket: %v", err)
	}

	yamlPath := TicketYAMLPath(dir)
	if err := os.WriteFile(yamlPath, data, filePerm); err != nil {
		t.Fatalf("writing yaml: %v", err)
	}

	if err := os.WriteFile(NotesPath(dir), []byte(ticket.GetNotes()), filePerm); err != nil {
		t.Fatalf("writing notes: %v", err)
	}

	writeSyncErrors(yamlPath, errors.New("boom"), loc)

	out, err := os.ReadFile(yamlPath)
	if err != nil {
		t.Fatalf("reading yaml: %v", err)
	}

	if !strings.Contains(string(out), "- boom") {
		t.Errorf("expected sync error in output:\n%s", out)
	}

	want := "notes: ./notes.slowmo.md\n#   first line\n#   second line\n"
	if !strings.Contains(string(out), want) {
		t.Errorf("expected notes preview %q preserved in output:\n%s", want, out)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `just test -run TestWriteSyncErrorsPreservesNotesPreview ./slowmo/sync/...`
Expected: FAIL — the `- boom` assertion passes but the preview block is missing (writeSyncErrors re-encodes without comments).

- [ ] **Step 3: Implement preview preservation**

In `slowmo/sync/push.go`, `writeSyncErrors`, replace the final write line:

```go
	_ = os.WriteFile(yamlPath, buf.Bytes(), filePerm) //nolint:errcheck // best-effort: recording sync errors is non-critical
```

with:

```go
	notesData, notesErr := os.ReadFile(NotesPath(filepath.Dir(yamlPath))) //nolint:gosec // path derived from the user's local sync tree
	if notesErr != nil {
		notesData = nil // best-effort: unreadable notes just omit the preview
	}

	refreshed := insertNotesPreview(buf.Bytes(), notesPreviewLines(string(notesData)))

	_ = os.WriteFile(yamlPath, refreshed, filePerm) //nolint:errcheck // best-effort: recording sync errors is non-critical
```

`path/filepath` is already imported in `push.go`. Do not reuse the names `data`/`err` — they are taken earlier in the function.

- [ ] **Step 4: Run test to verify it passes**

Run: `just test -run TestWriteSyncErrorsPreservesNotesPreview ./slowmo/sync/...`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add slowmo/sync/push.go slowmo/sync/push_test.go
git commit -m "feat(sync): keep notes preview when writing sync_errors back"
```

---

### Task 3: Full verification

**Files:** none new — verification only.

- [ ] **Step 1: Format**

Run: `just format`
Expected: no diff beyond the files already touched (re-stage and amend if gofumpt/goimports adjusts anything).

- [ ] **Step 2: Full test suite**

Run: `just test`
Expected: all packages PASS.

- [ ] **Step 3: Lint**

Run: `just lint`
Expected: clean. Likely nits if code deviates from the shown formatting: `wsl` (blank line before non-cuddled `if`), `paralleltest` (missing `t.Parallel()` in a subtest). Fix and re-run.

- [ ] **Step 4: Commit any fixups**

```bash
git add -u
git commit -m "chore(sync): lint/format fixups for notes preview"
```

Only commit if Steps 1–3 produced changes; otherwise nothing to do.
