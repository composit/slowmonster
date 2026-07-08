# Refresh parent ticket file after a child push

**Date:** 2026-07-08
**Status:** Approved

## Overview

When a child ticket is closed by editing its `ticket.slowmo.yaml` (setting
`closed_at`) and saving in Vim, the plugin runs `slowmo sync push --file
<child>/ticket.slowmo.yaml`. Today that closes the child server-side and
rewrites the **child's** file from fresh server state, but never touches the
**parent's** file. The parent's `child_tickets:` list therefore keeps showing
the now-closed child until the next full `slowmo sync pull` — closed children
are omitted only when the parent file is regenerated (`formatChildPaths`,
`marshal.go`).

This change makes `slowmo sync push` also regenerate the parent's
`ticket.slowmo.yaml` from fresh server state whenever the pushed ticket has a
parent (i.e. a non-root push). The closed child then disappears from the
parent's `child_tickets` list immediately, and a renamed sibling's label is
refreshed too.

The fix lives entirely in the CLI. **The Vim plugin is unchanged** — its
existing save→push autocmd now propagates to the parent for free.

## Decisions

- **Location:** the CLI `slowmo sync push`, not the Vim plugin. No fragile YAML
  sniffing in vimscript, and the behavior works from any caller (editor,
  scripts, auto-sync).
- **Trigger:** on **any non-root push**, not only on close. This also fixes the
  stale-label case where renaming a child leaves the parent's
  `child_tickets: ./<id>/ticket.slowmo.yaml - <old description>` entry stale.
  The condition is exactly "the pushed ticket has a parent".
- **Error handling:** best-effort. If regenerating the parent fails (e.g. a
  fetch error), log a warning via `slog` and continue — do **not** fail the
  child's push. Failing it would write a misleading `sync_errors` into the
  child file even though the child push succeeded, and a stale parent is only
  the pre-existing behavior. The error is still checked (logged), per repo
  convention.
- **`ctx` convention:** the `slowmo/sync` package and its client interfaces
  (`c.GetTickets()`, `c.GetTimes(...)`, etc.) do not thread `context.Context`.
  The new helper matches that surrounding style rather than introducing a lone
  `ctx` parameter. (Noted as a deliberate deviation from the global
  "every function takes `ctx`" preference, for consistency with the package.)

## Components

### `refreshAfterPush` — `slowmo/sync/push.go`

`refreshAfterPush` already:

- re-fetches all tickets into `refreshed`,
- locates the pushed ticket and its children (`splitRefreshedTickets`),
- resolves the pushed ticket's own `parent *api.Ticket` (nil for roots),
- rewrites the pushed ticket's file and saves `.state.json`.

Add a call, immediately after the pushed file is rewritten and guarded by
`parent != nil`, to a new helper `refreshParentFile(...)`. The existing
`state.Save(baseDir)` at the end of `refreshAfterPush` persists any state
updates the helper makes, so no second save is introduced.

### New helper — `refreshParentFile`

Signature (matching package style, no `ctx`):

```go
func refreshParentFile(
    c PushClient,
    ticketDir, baseDir string,
    parent *api.Ticket,
    refreshed []*api.Ticket,
    state *State,
    loc *time.Location,
) error
```

Steps:

1. `parentDir := filepath.Dir(ticketDir)`; `parentYAML := TicketYAMLPath(parentDir)`.
   If `parentYAML` does not exist on disk, return `nil` (defensive — a nested
   ticket should always have a parent dir, but never create files here).
2. Collect the parent's children from `refreshed` (all tickets whose
   `ParentId == parent.Id`) and `tickets.SortByOrder` them. The just-closed
   child is included in this slice; `formatChildPaths` (via `MarshalFileTicket`)
   drops closed children, so it is omitted from `child_tickets`.
3. Fetch the parent's times and amounts:
   `c.GetTimes(&api.TimeQuery{TicketIds: []string{parent.GetId()}})` and the
   `GetAmounts` equivalent.
4. Resolve the grandparent for the parent file's own `parent:` field: if
   `parent.ParentId != nil`, look it up in `indexByID(refreshed)`, else nil.
5. `data, err := MarshalFileTicket(parent, siblings, ptimes, pamounts, loc, grandparent)`;
   `os.WriteFile(parentYAML, data, filePerm)`.
6. `state.SetTicket(parentShortID, parent.GetId(), parent.GetUpdatedAt())` where
   `parentShortID` is the parent dir's base name (equivalently `ShortID(parent.GetId())`).

The call site wraps a returned error in a `slog.Warn` (best-effort) rather than
propagating it out of `refreshAfterPush`.

## Data flow (closing a child in Vim)

1. User sets `closed_at: NOW` in `<parent>/<child>/ticket.slowmo.yaml`, saves.
2. Autocmd → `slowmo sync push --file <parent>/<child>/ticket.slowmo.yaml`.
3. `doPush` closes the child server-side, then `refreshAfterPush`:
   - rewrites the child's own file (now shows `closed_at`),
   - `parent != nil` → `refreshParentFile` rewrites
     `<parent>/ticket.slowmo.yaml`, whose `child_tickets` no longer lists the
     closed child,
   - saves `.state.json`.
4. Vim reloads the child buffer (existing `SlowmoPushAndReload`). The parent
   file on disk is now correct; if the parent buffer happens to be open, it
   reflects the update on its next reload.

## Notes / edge cases

- **Overwrites the parent file on disk.** If the parent buffer had unpushed
  edits, this rewrites the on-disk file to server state — identical to what a
  `pull`/auto-sync already does. In the close-a-child flow the user is not
  editing the parent, so this is benign.
- **Parent `updated_at`:** closing a child does not change the parent ticket's
  `updated_at`, but re-recording the freshly-fetched value in `.state.json` is
  correct and keeps conflict detection accurate for a later parent push.
- **Root pushes** (`parent == nil`) are unaffected — no extra fetch, no
  behavior change.

## Testing

TDD, extending `slowmo/sync/push_test.go` with the existing `mockPushClient`
(its `GetTimes`/`GetAmounts` return nil, which is fine here):

1. **Closed child removed from parent.** Build a temp data dir with a parent dir
   + child subdir, `.state.json`, and both `ticket.slowmo.yaml` files (parent's
   `child_tickets` lists the child). Mock client returns parent + child. Push
   the child with `closed_at` set. Assert the parent's `ticket.slowmo.yaml` no
   longer contains the child's path entry, and the child's file shows the close.
2. **Renamed child relabels parent.** Same setup; change the child's
   `description` and push. Assert the parent's `child_tickets` entry shows the
   new description.
3. **Root push unchanged.** Pushing a root ticket touches no parent file (no
   panic, no stray writes).

Verification: `just test` and `just lint` (golangci-lint + nilaway) in the
worktree.

## Workflow

Feature branch `close-sync-parent`, worktree at `trees/close-sync-parent`
(created from `repo.git`). Subagent-driven execution.
