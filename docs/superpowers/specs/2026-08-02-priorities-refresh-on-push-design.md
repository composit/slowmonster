# Regenerate priorities.md after every yaml push

**Date:** 2026-08-02
**Status:** Approved

## Overview

Editing `priority:` in a `ticket.slowmo.yaml` and saving in Vim runs
`slowmo sync push --file …/ticket.slowmo.yaml`, which updates the server and
rewrites the ticket file (and its parent file) — but never touches
`priorities.md`. The page stays stale until the next full `slowmo sync pull`.

Fix: regenerate `priorities.md` at the end of **every successful yaml push**.
No new pull and no extra API calls are needed — `refreshAfterPush`
(`slowmo/sync/push.go`) already refetches the full ticket list from the server
(`refreshed`), which is exactly the input `writePrioritiesPage`
(`slowmo/sync/pull.go`) takes. The cost is one local file write.

Regenerating unconditionally (rather than only when `priority` changed) also
fixes the page going stale when a push closes or completes a ticket, or creates
new children — and is simpler than diffing for priority changes.

## Decisions

- **Trigger:** every successful `ticket.slowmo.yaml` push (`doPush` →
  `refreshAfterPush`). The `priorities.md` push path (`applyPriorities`) is
  unchanged — the saved file already dictates the order.
- **Source of truth:** the `refreshed` ticket list already fetched in
  `refreshAfterPush`. No additional server calls.
- **Failure mode:** best-effort, mirroring `tryRefreshParentFile`. A failure to
  rewrite the page is logged with `slog.WarnContext` and never fails a push
  that already succeeded server-side. (Pull keeps its existing hard-error
  behavior for the same write.)
- **No full pull:** a `sync pull` after each push would refetch every ticket's
  times and amounts and re-run server reports on every Vim save — rejected as
  too heavy.

## Component changes — `slowmo/sync/push.go`

Add a small best-effort wrapper alongside `tryRefreshParentFile`:

```go
// tryWritePrioritiesPage regenerates the priorities page from the freshly
// fetched ticket list. Best-effort: a stale page is only the pre-existing
// behavior, so a write failure never fails the push.
func tryWritePrioritiesPage(ctx context.Context, baseDir string, refreshed []*api.Ticket) {
    if err := writePrioritiesPage(baseDir, refreshed, time.Now()); err != nil {
        slog.WarnContext(ctx, "failed to refresh priorities page after push", "error", err)
    }
}
```

Call it in `refreshAfterPush` after `state.Save`, immediately before the final
`return nil`:

```go
tryWritePrioritiesPage(ctx, baseDir, refreshed)

return nil
```

`writePrioritiesPage` is unexported but lives in the same `sync` package
(pull.go), so it is directly callable. No signature changes anywhere.

## Data flow

```
user edits priority: in ticket.slowmo.yaml, saves in Vim
  └─ BufWritePost → slowmo sync push --file …/ticket.slowmo.yaml
        └─ doPush → UpdateTicket → refreshAfterPush
              ├─ GetTickets → refreshed          (existing)
              ├─ rewrite ticket file, children, parent, state  (existing)
              └─ tryWritePrioritiesPage(baseDir, refreshed)    (new)
                    └─ writePrioritiesPage → overwrite <dataDir>/priorities.md
```

## Testing — `slowmo/sync/push_test.go`

Using the existing fake `PushClient` fixtures:

1. **Page regenerated:** after a successful push where the fake server's
   refreshed tickets carry a changed priority, `priorities.md` at the base dir
   exists and its sections reflect the refreshed priorities.
2. **Best-effort:** with a directory named `priorities.md` at the base dir
   (making the write fail), the push still succeeds.

Follow the repo's lint gates (paralleltest, testpackage, wsl) as in the
existing sync tests.

## Out of scope

- Rewriting `priorities.md` after a successful `priorities.md` push
  (`applyPriorities`) — the saved file already dictates the order.
- Detecting whether the priority actually changed before rewriting.
- Triggering any pull, report run, or Vim-side reload of an open
  `priorities.md` buffer.
