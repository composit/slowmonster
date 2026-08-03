# Notes preview in ticket.slowmo.yaml

Date: 2026-08-03
Status: approved

## Goal

When a ticket has non-empty notes, the marshaled `ticket.slowmo.yaml` shows a
preview of the notes — the first 4 non-empty lines — as YAML comment lines
directly under the `notes:` field. Tickets with empty notes produce unchanged
output.

Example output:

```yaml
notes: ./notes.slowmo.md
#   Call the vendor about renewal
#   - asked for updated quote
#   - waiting on reply since Tue
#   Next: escalate if no answer
last_synced: 2026-08-03 10:12
```

## Behavior

- The preview takes the first 4 lines of the ticket's notes whose content is
  non-empty after `strings.TrimSpace` — blank lines are skipped, not counted.
- Each preview line is emitted as a full-line YAML comment: `#   ` followed by
  the line's original text (a trailing `\r` is stripped so CRLF notes don't
  leave stray carriage returns in the yaml).
- Notes with fewer than 4 non-empty lines emit fewer comment lines; empty (or
  all-blank) notes emit none. No truncation marker is added — the `notes:`
  path already points at the full file.
- The preview is display-only. `ParseFileTicket` strips all full-line comments
  via the existing `stripCommentLines`, and push reads notes content from
  `notes.slowmo.md`, never from the yaml, so the preview cannot affect parsing
  or pushes.

## Design

### `slowmo/sync/marshal.go`

- New unexported helper `notesPreviewLines(notes string) []string`: splits on
  `\n`, skips blank lines, returns up to 4 lines prefixed with `#   `.
- `MarshalFileTicket` already receives the `*api.Ticket` (which carries
  `GetNotes()`). After YAML encoding, it splices the preview lines into the
  output immediately after the line beginning with `notes:`. No `FileTicket`
  schema change and no signature change.

### `slowmo/sync/push.go` — `writeSyncErrors`

`writeSyncErrors` re-parses and re-encodes the yaml after a failed push, which
would drop the preview. Since `notes.slowmo.md` sits next to the yaml, it
best-effort reads that file and re-inserts the preview with the same helper,
keeping the file stable across failed pushes. Consistent with the function's
existing best-effort contract, a read failure simply omits the preview.

All other writers of `ticket.slowmo.yaml` (`pull.go` `writeTicketTree`,
`push.go` refresh/parent/child paths) already go through `MarshalFileTicket`
and need no changes.

## Testing

Table-driven unit tests in `slowmo/sync/marshal_test.go`:

- notes with ≤4 lines, >4 lines, and leading/interior blank lines
- empty notes → no comment lines
- marshal → `ParseFileTicket` round-trip remains valid with the preview present

Plus a `writeSyncErrors` test in `push_test.go` asserting the preview survives
a sync-error writeback.

Existing lint gates apply (`just lint`); tests follow paralleltest/testpackage
conventions.
