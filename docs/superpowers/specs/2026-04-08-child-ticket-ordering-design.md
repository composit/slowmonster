# Child Ticket Ordering via Edit Session

## Summary

Add an `order` column to tickets that controls the display order of child tickets under a parent. Expose ordering through the YAML edit session by making existing children reorderable entries in the `child_tickets` list. Use decimal/float order values so reordering only updates moved items, not all siblings.

## Database

### New column

Add `order` column to the `tickets` table:

- Type: `DECIMAL` (PostgreSQL `NUMERIC`), nullable
- `NULL` means unordered (sorts after ordered tickets)
- Allows fractional values (3.5, 1.25, etc.) for insertion without renumbering

### Migration (13)

```sql
ALTER TABLE tickets ADD COLUMN "order" DECIMAL;
```

Down migration:

```sql
ALTER TABLE tickets DROP COLUMN "order";
```

### Query changes

`GetTicketsByParent` sort clause changes from:

```sql
ORDER BY CASE WHEN priority IS NOT NULL THEN 0 ELSE 1 END, priority, id
```

To:

```sql
ORDER BY
  CASE WHEN "order" IS NOT NULL THEN 0 ELSE 1 END,
  "order",
  CASE WHEN priority IS NOT NULL THEN 0 ELSE 1 END,
  priority,
  id
```

Ordered tickets sort first by `order`, then by `priority` as a tiebreaker, then by `id`.

## Go Model

Add `Order` field to the `Ticket` struct:

```go
Order *float64 `db:"order" json:"order"`
```

Update all SQL queries that enumerate ticket columns to include `"order"` (quoted since `order` is a SQL reserved word). Update `CreateTicket`, `UpdateTicket`, `mergeTicket`, and all `SELECT` statements.

## Protobuf

Add to the `Ticket` message:

```protobuf
optional double order = 12;
```

Update the API handler's `ticketToAPI`/`apiToTicket` conversion functions to include `order`.

## Editor YAML Changes

### `editableTicket` struct

The `ChildTickets []string` field changes meaning:

- **Before**: only new child descriptions to create
- **After**: all children (existing + new) in display order

### YAML format

```yaml
child_tickets:
  - "a1b2c3d4: Fix the login bug"
  - "e5f6g7h8: Add caching layer"
  - "Write documentation"
```

- Existing children: `"<8-char-id-prefix>: <description>"` — the prefix is the first 8 characters of the UUID
- New children: bare description strings (no prefix)
- Existing children whose descriptions were edited: the description change is ignored, only position matters
- Existing children removed from the list: validation error (use `parent_id` to reparent)

### Marshaling (`marshalWithChildren`)

Replace the current comment-based display of existing children. Instead, insert existing children (sorted by `order`, then `priority`, then `id`) into the `child_tickets` list as ID-prefixed strings before marshaling to YAML.

### Parsing

After YAML unmarshal, partition `child_tickets` into two groups:

1. **Existing children**: entries matching the pattern `^[0-9a-f]{8}: ` — extract the ID prefix, look up the full UUID from the fetched children list
2. **New children**: all other entries — these are descriptions for new tickets to create

Validate:
- All existing children from the original list must still be present (error if any are removed)
- New child descriptions must not be empty

### Order value calculation

Walk the final list and assign `order` values using minimal changes:

1. **No prior ordering exists** (all children have `order == nil`): assign 1.0, 2.0, 3.0, ... sequentially
2. **Reordering with existing values**: only update items that changed position:
   - Between two neighbors with known order: average of neighbors (e.g. between 3.0 and 4.0 -> 3.5)
   - Before the first ordered item: that item's order minus 1.0
   - After the last ordered item: that item's order plus 1.0
3. **New children**: treated the same as moved items — compute order from neighbors

Items that did not change position keep their existing `order` value. This minimizes database writes.

### Applying changes

After computing new order values:

1. Update `order` on each existing child that moved (via `UpdateTicket` or a batch update)
2. Create new child tickets with their computed `order` value (via `CreateTicket`)

This happens in `editLoop` after the ticket itself is updated, alongside the existing child ticket creation logic.

## What stays the same

- The `reorder` command and `ReorderTickets` RPC continue to work with `priority` as-is
- The `priority` field is not modified by this change
- The TUI displays children using `GetTicketsByParent`, which will automatically pick up the new sort order

## Files to modify

### Database/model layer
- `internal/migrations/13_add_order_to_tickets.up.sql` (new)
- `internal/migrations/13_add_order_to_tickets.down.sql` (new)
- `internal/tickets/ticket.go` — add `Order` field, update all queries

### API layer
- `api/ticket.proto` — add `order` field
- `api/ticket.pb.go` — regenerated
- `api/ticket_handler.go` — include `order` in conversions

### CLI/editor layer
- `slowmo/tickets/edit_ticket.go` — rework `child_tickets` marshaling/parsing, order calculation
- `slowmo/tickets/ticket.go` — add `Order` to client-side ticket struct if needed

### Tests
- `internal/tickets/` — test order column in queries, ordering behavior
- `slowmo/tickets/` — test YAML round-trip with ID-prefixed children, order calculation, validation
