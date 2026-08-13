# Refresh changed child files after a parent push

**Date:** 2026-08-13
**Status:** Approved

## Overview

Editing the `p<N>` priority segment of a `child_tickets` entry in a parent's
`ticket.slowmo.yaml` and saving in Vim runs `slowmo sync push --file
…/ticket.slowmo.yaml`. On push, `pushChildChanges` (`slowmo/sync/push.go`)
applies the new priority to the child **on the server**, and `refreshAfterPush`
rewrites the parent file and `priorities.md`. But the child's *own*
`ticket.slowmo.yaml` is never rewritten, so it keeps displaying the old
`priority:` until the next full `slowmo sync pull`.

This is the missing downward counterpart to `refreshParentFile`, which already
rewrites the *parent* file after a *child* push. Fix: after a parent push,
rewrite each existing child whose priority actually changed, from fresh server
state.

## Decisions

- **Trigger:** every successful `ticket.slowmo.yaml` push that changed one or
  more existing children's priorities (`doPush` → `refreshAfterPush`). The
  `priorities.md` push path (`applyPriorities`) is unchanged.
- **Which children:** only *existing* children whose desired priority differs
  from the pre-push server value — the same `priorityChanged` condition
  `tickets.ApplyOrderUpdates` uses internally. This excludes:
  - newly created children (materialized by the existing `writeNewChildFiles`);
  - children dropped by `dropStalePriorities` (their change was not applied, so
    their file must not be rewritten to a priority the server rejected);
  - children with an unchanged or order-only change (no needless rewrite, and no
    clobbering of untouched child files).
- **How much to rewrite:** the child's *whole* file, regenerated from fresh
  server state via `MarshalFileTicket`, mirroring `refreshParentFile`. This
  keeps disk == server (the sync model's invariant) and reuses existing code.
  Like `pull` and `refreshParentFile`, this overwrites any unpushed local edits
  in that specific child file — an accepted trade-off already present on the
  parent side.
- **Failure mode:** best-effort, mirroring `tryRefreshParentFile`. A failure to
  rewrite a child file is logged with `slog.WarnContext` and never fails a push
  that already succeeded server-side.
- **No full pull:** rejected for the same reason as priorities-refresh-on-push —
  refetching every ticket's times/amounts and re-running reports on each Vim
  save is too heavy.

## Component changes — `slowmo/sync/push.go`

### 1. `pushChildChanges` reports which existing children changed

Change its signature to return the changed child full IDs:

```go
func pushChildChanges(...) ([]string, error)
```

After `dropStalePriorities`, collect the full IDs where the desired priority
differs from the pre-push server value (`childByID[id].Priority`):

```go
var changed []string
for fullID, desired := range priorities {
    child, ok := childByID[fullID]
    if ok && !int64PtrEqual(desired, child.Priority) {
        changed = append(changed, fullID)
    }
}
```

`int64PtrEqual` in `tickets` is unexported, so add a small local copy to the
`sync` package.

`doPush` captures the slice and threads it into `refreshAfterPush`.

### 2. `refreshAfterPush` gains a `changedChildIDs []string` param

After the existing `writeNewChildFiles` call, invoke a new best-effort
`tryRefreshChildFiles(ctx, c, ticketDir, refreshedTicket, children,
changedChildIDs, refreshed, state, loc)`.

### 3. `refreshChildFile` — downward mirror of `refreshParentFile`

For each changed child whose directory already exists (skip otherwise — new
children are handled by `writeNewChildFiles`):

- `grandchildren := tickets.FindChildren(refreshed, child.GetId())`;
  `tickets.SortByOrder(grandchildren)`
- fetch the child's times and amounts (`GetTimes`/`GetAmounts` scoped to the
  child ID)
- `data := MarshalFileTicket(child, grandchildren, childTimes, childAmounts,
  loc, parentTicket)` where `parentTicket` is the freshly pushed ticket
  (`refreshedTicket`)
- write to the child's `ticket.slowmo.yaml`
- `state.SetTicket(ShortID(child.GetId()), child.GetId(), child.GetUpdatedAt())`

`tryRefreshChildFiles` wraps the per-child loop, logging failures with
`slog.WarnContext` and never returning an error.

## Data flow

```
user edits child_tickets p<N> in parent ticket.slowmo.yaml, saves in Vim
  └─ slowmo sync push --file …/parent/ticket.slowmo.yaml
        └─ doPush
              ├─ UpdateTicket (parent)                              (existing)
              ├─ pushChildChanges → applies child priorities on server,
              │                     returns changedChildIDs         (new return)
              └─ refreshAfterPush(…, changedChildIDs)
                    ├─ GetTickets → refreshed                       (existing)
                    ├─ rewrite parent file, new-child files, state  (existing)
                    ├─ tryRefreshParentFile (grandparent)           (existing)
                    ├─ tryWritePrioritiesPage                       (existing)
                    └─ tryRefreshChildFiles(changedChildIDs)        (new)
                          └─ per changed existing child:
                                MarshalFileTicket → overwrite
                                  …/parent/<childShort>/ticket.slowmo.yaml
```

## Testing — `slowmo/sync/push_test.go`

Using the existing `mockPushClient` fixtures, matching the package's lint gates
(`paralleltest` → `t.Parallel()` first; `testpackage` → same package via
`//nolint:testpackage`; `wsl` → blank lines between blocks) and `-race` via
`just test`:

1. **Child file refreshed:** a parent with one existing child; push the parent
   yaml whose `child_tickets` entry sets `p2` on the child; assert the child's
   own `ticket.slowmo.yaml` now contains `priority: 2`.
2. **Best-effort:** with the child's yaml path made unwritable (a directory at
   the child yaml path, or the child file otherwise unwritable), the push still
   succeeds.

## Out of scope

- Rewriting child files after a `priorities.md` push (`applyPriorities`).
- Refreshing children whose priority did **not** change on this push.
- Surgical single-field patching of the child file (rejected in favor of full
  regeneration for consistency with `refreshParentFile`).
- Any Vim-side reload of an open child buffer.
