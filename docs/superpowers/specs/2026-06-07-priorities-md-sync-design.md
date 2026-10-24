# priorities.md sync + reorder-on-save

**Date:** 2026-06-07
**Status:** Approved

## Overview

`slowmo sync pull` will additionally generate a file named **`priorities.md`** at the
sync data-dir root (default `~/.local/share/slowmo/tickets/priorities.md`). Its
contents are exactly the grouped, sectioned priority page that `slowmo reorder`
builds today, with one difference: tickets are identified by their **8-character
short ID** (matching the rest of the sync tree) instead of by full UUID.

Saving the file in Vim runs `slowmo sync push --file …/priorities.md`. The push
command detects the priorities file by name and applies the **same** parse →
`client.ReorderTickets` step that the `slowmo reorder` editor flow uses, then
runs a full pull (as `slowmo reorder`'s auto-sync does) so local files and state
match the server.

This gives the user a persistent, editable priorities page alongside their other
synced files, reordered simply by saving in Vim — no separate `slowmo reorder`
invocation needed.

## Decisions

- **Vim trigger:** extend `slowmo sync push` (no new subcommand). It dispatches on
  the filename.
- **File location:** sync data-dir root, alongside the per-ticket directories and
  the `reports/` folder.
- **Ticket identifiers in the file:** 8-char short IDs, consistent with the sync
  tree. The apply step maps them back to full UUIDs from the live open-ticket set.
- **Errors:** written to a sibling `priorities.errors.md` (best-effort), not into
  `priorities.md` itself, so the page stays clean and re-parses cleanly on the next
  save.

## Components

### 1. Shared reorder logic — `slowmo/tickets`

Today `tickets/reorder.go` contains unexported `groupTickets`,
`formatGroupedTickets`, and `parseSectionedContent`, all keyed on full IDs. Factor
the build/parse so both the editor flow and the sync flow share them, parameterized
by an ID renderer:

- `BuildReorderPage(tickets []*api.Ticket, now time.Time, renderID func(*api.Ticket) string) string`
  — wraps the existing `groupTickets` + formatter, emitting `renderID(t): description`
  lines under the existing `# Priority N` / `# Unprioritized` section headers.
- `ParseReorderPage(content string, validIDs map[string]bool) ([]client.TicketOrder, []string, error)`
  — the renamed/exported `parseSectionedContent`; generic over whatever ID strings
  appear in the content.

The existing `reorderTickets` (editor flow) is refactored to call these with
`renderID = func(t) string { return t.GetId() }` (full UUID). Behavior of
`slowmo reorder` is unchanged.

### 2. Pull writes the page — `slowmo/sync/pull.go` + `paths.go`

Add to `paths.go`:

- `const PrioritiesFileName = "priorities.md"`
- `func PrioritiesPath(baseDir string) string` → `filepath.Join(baseDir, PrioritiesFileName)`

In `pull.go`, after tickets are fetched, build and write the page:

```go
content := tickets.BuildReorderPage(filterOpenTickets(allTickets), now,
    func(t *api.Ticket) string { return ShortID(t.GetId()) })
os.WriteFile(PrioritiesPath(baseDir), []byte(content), filePerm)
```

- `now` is the same `time.Now()` already used for display sorting in the pull path.
- Open-ticket filtering mirrors `reorder` (a ticket is open when `ClosedAt == nil`).
  `tickets.filterOpen` is unexported; either export a small helper from `tickets`
  or filter inline in `sync` — implementation detail for the plan.
- Pull already returns early when there are zero tickets, so no file is written in
  that case (acceptable).
- No `.state.json` tracking and no trashing logic is needed: `priorities.md` is a
  single fixed filename that is regenerated on every pull.

### 3. Push detects & applies the page — `slowmo/sync/push.go`

`sync.Push` branches at the top:

```go
if filepath.Base(path) == PrioritiesFileName {
    return applyPriorities(c, path, dataDirOverride)
}
// ... existing ticket-push flow ...
```

`applyPriorities(c PushClient, path, dataDirOverride string) error`:

1. Read the file.
2. `c.GetTickets()` → filter open → build a `shortID → fullID` map and a short-ID
   `validIDs` set from the **live** open-ticket set. (Using the live set, not
   `.state.json`, mirrors `reorder`'s semantics and makes clear-on-removal behave
   correctly.)
3. `tickets.ParseReorderPage(content, validIDs)` → `orders`, `clearIDs` (keyed by
   short ID).
4. Remap short IDs → full IDs via the map, then `c.ReorderTickets(orders, clearIDs)`.

`PushClient` already embeds `client.TicketClient`, which provides both `GetTickets`
and `ReorderTickets`. (It later gained `client.ReportClient` so it also satisfies
`PullClient` for the post-reorder pull.)

Apply needs no `now`/grouping: the section headers in the saved file dictate
priorities.

### 4. Error handling

The existing ticket-push path records failures into the YAML's `sync_errors` field
via `writeSyncErrors`. For `priorities.md` (plain markdown, re-parsed each save),
write apply errors to a sibling `priorities.errors.md` instead:

- On `applyPriorities` failure, best-effort write the error text to
  `priorities.errors.md` next to `priorities.md`.
- On a successful apply, remove `priorities.errors.md` if present.
- If the apply succeeds but the follow-up pull fails, write
  "priorities applied, but refreshing local files failed (run 'slowmo sync pull')"
  plus the cause, so the user knows the reorder itself landed.

This surfaces failures (e.g. `ErrUnknownTicketID` from an edited line referencing an
unknown or now-closed short ID) to the Vim user, who runs the push silently.

### 5. Vim plugin — `vim/plugin/slowmo.vim`

Add an autocmd in the existing `slowmo` augroup:

```vim
" Priorities page: apply reorder on save, then reload.
autocmd BufWritePost priorities.md call s:SlowmoPushAndReload() | checktime
```

The push re-pulls after the reorder, which rewrites `priorities.md` (normalized
to the server's ordering) and every open ticket file, so the buffer is reloaded
and `checktime` lets other open ticket buffers pick up the new `priority:` and
`child_tickets` values. `gf` navigation from short IDs into ticket directories
is out of scope (YAGNI).

**Why the pull (added later):** the server's reorder runs an `UPDATE` on every
open ticket, and the `set_updated_at` trigger bumps each row's `updated_at`. An
apply-only save left `.state.json` and every ticket file's `priority:` stale, so
the next ticket push failed with `ErrTicketConflict`. Refreshing only
`.state.json` would have silenced the conflict but let the stale `priority:`
undo the reorder, so files and state are refreshed together via `Pull`.

## Data flow

```
slowmo sync pull
  └─ GetTickets → filter open → tickets.BuildReorderPage(..., shortID renderer)
        └─ write ~/.local/share/slowmo/tickets/priorities.md

user edits priorities.md in Vim, saves
  └─ BufWritePost → slowmo sync push --file …/priorities.md
        └─ sync.Push detects PrioritiesFileName → applyPriorities
              ├─ read file
              ├─ GetTickets → filter open → shortID→fullID map + validIDs
              ├─ tickets.ParseReorderPage(content, validIDs) → orders, clearIDs
              ├─ remap short→full
              └─ client.ReorderTickets(orders, clearIDs)
        └─ on success: sync.Pull (rewrites ticket files, state, priorities.md)
        └─ apply or pull error: write priorities.errors.md; otherwise remove it
```

## Testing

- **`slowmo/tickets`**: unit-test `BuildReorderPage` with a short-ID renderer
  (sections, ordering, `shortID: description` line format). Existing parse tests
  cover `ParseReorderPage` (renamed from `parseSectionedContent`); update references.
- **`slowmo/sync`**:
  - pull writes `priorities.md` containing short IDs and the expected sections.
  - `applyPriorities` parses short IDs, maps them to full IDs, and calls
    `ReorderTickets` with the correct orders/clearIDs (fake client).
  - unknown short ID → error written to `priorities.errors.md`; subsequent
    successful apply removes it.

## Conventions

- All new functions take `ctx context.Context` as the first parameter where the
  surrounding code does; the sync/tickets client wrappers currently use
  context-free convenience methods (`GetTickets`, `ReorderTickets`) — match the
  existing pattern in those packages.
- Check every returned error; wrap with `fmt.Errorf("...: %w", err)` and the
  package's sentinel errors where applicable.
- `slog` for any logging, with context where the surrounding code passes it.

## Out of scope

- `gf` navigation from short IDs in `priorities.md` into ticket directories.
- Tracking `priorities.md` in `.state.json` or trashing it.
- Generating the page when there are zero tickets.
