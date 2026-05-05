# Block Closing a Ticket With Un-Closed Descendants — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Reject any update to `internal/tickets.UpdateTicket` that transitions a ticket from open to closed while one or more of its descendants (any depth) is still open.

**Architecture:** Mirror the existing `isAncestor` cycle-detection pattern. Add a sentinel error and a sibling probe `hasUnclosedDescendant` (recursive CTE walking `parent_id` downward, scoped to user). Hook the probe into `UpdateTicket` so it fires only on the open→closed transition.

**Tech Stack:** Go 1.x, `github.com/google/uuid`, `github.com/jackc/pgx/v5`, project-internal `database` package, PostgreSQL (recursive CTE).

**Spec:** `docs/superpowers/specs/2026-05-05-block-close-with-open-descendants-design.md`

**Testing posture:** Per the spec, this change matches the existing cycle-detection precedent: no dedicated DB-touching tests in `internal/tickets`. Verification is via `go build`, `go tool golangci-lint`, and `go tool nilaway`. The user explicitly approved this posture.

---

## File Structure

Only one file is modified.

- **Modify:** `internal/tickets/ticket.go`
  - Add sentinel error `ErrUnclosedDescendants` near `ErrCycleDetected`.
  - Add helper `hasUnclosedDescendant` near `isAncestor`.
  - Add a transition guard in `UpdateTicket` after `applyAnchorLifecycle` and before `validateTicket`.

No other files change.

---

## Task 1: Add sentinel error and descendant probe

**Files:**
- Modify: `internal/tickets/ticket.go`

This task adds two self-contained pieces of code: a sentinel error and a helper function that runs a recursive CTE. Both compile and pass lints with no callers — Go is fine with an unused exported error and an unused unexported function in the same package as long as a future call site is in the same compilation unit. (We add the call site in Task 2; if the engineer prefers to satisfy unused-helper lints first, they can do Tasks 1 and 2 back-to-back without an interim commit. The plan keeps them split for clarity and because the changes are logically distinct.)

- [ ] **Step 1: Read the file to find insertion points**

Run: `Read internal/tickets/ticket.go`

Locate:
- Line 17: `var ErrCycleDetected = errors.New(...)` — insert the new error directly below this.
- The `isAncestor` function near line 277 — insert `hasUnclosedDescendant` directly below it.

- [ ] **Step 2: Add the sentinel error**

Use the Edit tool. The exact existing block (line 16-17):

```go
// ErrCycleDetected is returned when setting a parent would create a cycle in the ticket hierarchy.
var ErrCycleDetected = errors.New("setting this parent would create a cycle")
```

Replace with:

```go
// ErrCycleDetected is returned when setting a parent would create a cycle in the ticket hierarchy.
var ErrCycleDetected = errors.New("setting this parent would create a cycle")

// ErrUnclosedDescendants is returned when an update would close a ticket
// that still has un-closed descendants.
var ErrUnclosedDescendants = errors.New("ticket has un-closed descendants")
```

- [ ] **Step 3: Add the descendant probe**

Append the following function to the end of `internal/tickets/ticket.go` (after `isAncestor`):

```go
// hasUnclosedDescendant reports whether ticketID has any descendant
// (at any depth) whose closed_at is NULL. Scoped to userID to match
// the rest of the package's user isolation; cross-user parent_id rows
// (which should not exist) cannot participate in the walk.
func hasUnclosedDescendant(ctx context.Context, userID, ticketID uuid.UUID) (bool, error) {
	var exists bool

	err := database.Pool.QueryRow(ctx,
		`WITH RECURSIVE descendants AS (
			SELECT id, closed_at FROM tickets
			WHERE parent_id = @ticket_id AND user_id = @user_id
			UNION ALL
			SELECT t.id, t.closed_at FROM tickets t
			JOIN descendants d ON t.parent_id = d.id
			WHERE t.user_id = @user_id
		)
		SELECT EXISTS (SELECT 1 FROM descendants WHERE closed_at IS NULL)`,
		pgx.NamedArgs{
			"ticket_id": ticketID,
			"user_id":   userID,
		},
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("checking descendants: %w", err)
	}

	return exists, nil
}
```

- [ ] **Step 4: Build to verify the package compiles**

Run: `go build ./internal/tickets/...`

Expected: succeeds with no output.

If it fails with "declared and not used" or similar, do not work around it — proceed straight to Task 2 which adds the call site, then re-run the build.

- [ ] **Step 5: Commit**

```bash
git add internal/tickets/ticket.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "$(cat <<'EOF'
feat(tickets): add ErrUnclosedDescendants and descendant probe

Adds the sentinel error and the hasUnclosedDescendant helper. The probe
is wired into UpdateTicket in a follow-up commit.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude Code <noreply@anthropic.com>
EOF
)"
```

---

## Task 2: Wire the descendant check into `UpdateTicket`

**Files:**
- Modify: `internal/tickets/ticket.go` (function `UpdateTicket`, around lines 217-225)

The check fires only on the **open → closed transition**: `originalOld.ClosedAt == nil && newTicket.ClosedAt != nil`. Re-saves of an already-closed ticket, un-closing, and edits that don't touch `closed_at` all skip the check.

Placement: after `applyAnchorLifecycle(&originalOld, newTicket)` and after the recurrence trigger, but before `validateTicket(newTicket)`. This keeps in-memory invariants together and isolates the one DB-touching guard, mirroring how the cycle check sits before validation today.

- [ ] **Step 1: Locate the insertion point**

Run: `Read internal/tickets/ticket.go` (offset 215, limit 15)

You should see this block (around lines 217-225):

```go
	applyAnchorLifecycle(&originalOld, newTicket)

	if originalOld.CompletedAt == nil && newTicket.CompletedAt != nil && newTicket.RecurrenceCount != nil {
		applyRecurrence(newTicket, time.Now())
	}

	if err := validateTicket(newTicket); err != nil {
		return &Ticket{}, fmt.Errorf("invalid ticket: %w", err)
	}
```

- [ ] **Step 2: Insert the transition guard**

Use the Edit tool. The exact existing block:

```go
	applyAnchorLifecycle(&originalOld, newTicket)

	if originalOld.CompletedAt == nil && newTicket.CompletedAt != nil && newTicket.RecurrenceCount != nil {
		applyRecurrence(newTicket, time.Now())
	}

	if err := validateTicket(newTicket); err != nil {
		return &Ticket{}, fmt.Errorf("invalid ticket: %w", err)
	}
```

Replace with:

```go
	applyAnchorLifecycle(&originalOld, newTicket)

	if originalOld.CompletedAt == nil && newTicket.CompletedAt != nil && newTicket.RecurrenceCount != nil {
		applyRecurrence(newTicket, time.Now())
	}

	if originalOld.ClosedAt == nil && newTicket.ClosedAt != nil {
		hasOpen, descErr := hasUnclosedDescendant(ctx, userID, newTicket.ID)
		if descErr != nil {
			return &Ticket{}, fmt.Errorf("checking descendants on close: %w", descErr)
		}

		if hasOpen {
			return &Ticket{}, ErrUnclosedDescendants
		}
	}

	if err := validateTicket(newTicket); err != nil {
		return &Ticket{}, fmt.Errorf("invalid ticket: %w", err)
	}
```

Notes:
- Variable name `descErr` avoids shadowing the outer `err` already in scope.
- Returning `&Ticket{}` (rather than `nil`) matches the function's existing error-return idiom.
- The error wrap uses `fmt.Errorf` with `%w`, matching the style used by the cycle check above.

- [ ] **Step 3: Build the package**

Run: `go build ./...`

Expected: succeeds with no output.

- [ ] **Step 4: Run the existing unit tests in the package**

Run: `go test ./internal/tickets/...`

Expected: PASS. The existing tests in this package are pure-unit (`validate_test.go`, `recurrence_test.go`) and do not exercise `UpdateTicket`, so this change cannot regress them. The run is a sanity check that the package still compiles cleanly under `go test`.

- [ ] **Step 5: Lint**

Run: `just lint`

Expected: clean. The two tools that run are:
- `go tool golangci-lint run --config ~/.config/golangci-lint/golangci-lint.yml --timeout 5m`
- `go tool nilaway ./...`

If `nilaway` complains about a nil deref through `originalOld.ClosedAt` or `newTicket.ClosedAt`, double-check that the comparison reads `originalOld.ClosedAt == nil && newTicket.ClosedAt != nil` (we are comparing pointer values, not dereferencing them — this should be fine).

- [ ] **Step 6: Commit**

```bash
git add internal/tickets/ticket.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "$(cat <<'EOF'
feat(tickets): block closing a ticket with un-closed descendants

UpdateTicket now rejects the open->closed transition with
ErrUnclosedDescendants when any descendant (at any depth) of the
ticket is still open. Re-saves of already-closed tickets, un-closing,
and edits that don't touch closed_at are unaffected.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude Code <noreply@anthropic.com>
EOF
)"
```

---

## Task 3: End-to-end smoke test (manual, optional)

This task is **optional** and is offered for engineers who want to confirm the rule end-to-end against a live database before the change leaves the worktree. Skip it if dev-environment setup is not desired.

**Files:** none (manual verification)

- [ ] **Step 1: Bring up the dev environment**

Run: `just dev`

This brings up Postgres, runs migrations, and starts the server.

- [ ] **Step 2: Seed a parent + open child**

In a second terminal, connect to the dev DB:

```bash
podman compose --file dev/docker-compose.yml exec db psql -U slowmonster -d slowmonster
```

Pick a real `user_id` from the `users` table (or seed one), then:

```sql
INSERT INTO tickets (id, user_id, description, days_in_week)
  VALUES ('00000000-0000-0000-0000-00000000a001', '<user-id>', 'parent', 5);

INSERT INTO tickets (id, user_id, description, days_in_week, parent_id)
  VALUES ('00000000-0000-0000-0000-00000000a002', '<user-id>', 'open child', 5,
          '00000000-0000-0000-0000-00000000a001');
```

- [ ] **Step 3: Try to close the parent via the web UI**

Browse to the parent ticket and click the "Closed" checkbox. Expected: the request fails (currently a 500 because the error bubbles up — that matches the spec's chosen UX behavior). Server logs should show `ticket has un-closed descendants` in the wrapped error chain.

- [ ] **Step 4: Close the child, then close the parent**

In the SQL prompt:

```sql
UPDATE tickets SET closed_at = now()
WHERE id = '00000000-0000-0000-0000-00000000a002';
```

Browse back to the parent and click "Closed" again. Expected: succeeds, parent's `closed_at` is set.

- [ ] **Step 5: Clean up**

```sql
DELETE FROM tickets WHERE id IN (
  '00000000-0000-0000-0000-00000000a001',
  '00000000-0000-0000-0000-00000000a002'
);
```

No commit for this task — it is verification only.

---

## Self-Review

Spec coverage:
- Sentinel error → Task 1 step 2.
- `hasUnclosedDescendant` recursive CTE, user-scoped → Task 1 step 3.
- Trigger only on open→closed transition → Task 2 step 2 (the `if originalOld.ClosedAt == nil && newTicket.ClosedAt != nil` guard).
- Placement after `applyAnchorLifecycle` and before `validateTicket` → Task 2 step 2.
- No API/web changes → no task touches those layers.
- No new tests beyond build/lint precedent → matches Task 2 steps 3-5.
- Behavior matrix (close fires, re-save doesn't, un-close doesn't, no-touch doesn't) → enforced by the single `nil → non-nil` guard.

Placeholder scan: none.

Type/name consistency:
- `ErrUnclosedDescendants` — used in Task 1 and Task 2.
- `hasUnclosedDescendant` (singular) — defined Task 1, called Task 2.
- `originalOld`, `newTicket`, `userID`, `ctx` — all already in scope inside `UpdateTicket`; verified against the existing function body.
- `database.Pool`, `pgx.NamedArgs` — already imported in `ticket.go`.
