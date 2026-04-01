# Reorder Tickets Design

## Overview

A new `slowmo reorder` command that opens the user's editor with a list of open tickets, allowing them to reorder lines to set new priorities. A new `ReorderTickets` gRPC RPC handles the batch update atomically.

## CLI Layer

**Command:** `slowmo reorder`

- No flags — operates on all open tickets for the authenticated user
- Fetches all open tickets via `GetTickets`, filters to open only
- Sorts: prioritized tickets first (ascending by priority), then unprioritized tickets (NULL priority), with ID as tiebreaker within each group
- Formats each ticket as `<id>: <description>` (one per line)
- Opens content in `$EDITOR` via the existing `ui.Interactor.Edit()` method
- On editor close:
  - If content is unchanged: print "No changes made", exit 0
  - If content is empty: all open tickets get priority cleared (NULL)
  - Parse each line, extract ticket IDs and their line position
  - Validate: reject any ID not in the original open ticket set (error)
  - Tickets present in the editor: assigned priority 1, 2, 3... by line order
  - Tickets removed from the editor: priority set to NULL
  - Call `ReorderTickets` RPC with ordered IDs and cleared IDs

## Protobuf & gRPC

**New RPC on `TicketServ`:**

```protobuf
rpc ReorderTickets(ReorderTicketsRequest) returns (ReorderTicketsResponse) {}
```

**New messages:**

```protobuf
message ReorderTicketsRequest {
  repeated int64 ticket_ids = 1;  // ordered list - position = new priority (1-based)
  repeated int64 clear_ids = 2;   // tickets whose priority should be set to NULL
}

message ReorderTicketsResponse {}
```

**Schema change:** Update `Ticket` message field 5 to `optional int64 priority = 5;`

## Server Handler & Database

**Handler** (`api/ticket_handler.go`):

- `ReorderTickets` handler extracts user ID from context
- Passes `ticket_ids` and `clear_ids` to a new database-layer function
- Validates all provided IDs belong to the authenticated user and are open — returns error if not

**Database layer** (`internal/tickets/`):

- New function `ReorderTickets(ctx context.Context, userID int64, orderedIDs []int64, clearIDs []int64) error`
- Runs in a single database transaction:
  1. Verify all IDs in both lists belong to `userID` and have `closed_at IS NULL`
  2. For `orderedIDs`: set `priority = position` (1-based) for each ticket
  3. For `clearIDs`: set `priority = NULL` for each ticket
- If any ID fails validation, roll back the transaction and return an error

**Go model change:** `Ticket.Priority` changes from `int64` to `*int64`

## Acceptance Criteria

### AC1: Happy path - reorder tickets

```
GIVEN a user has 3 open tickets with priorities 1, 2, 3
WHEN the user runs `slowmo reorder` and reverses the order in the editor
THEN the tickets are assigned priorities 3->1, 2->2, 1->3 respectively
AND the ReorderTickets RPC is called once with the new ordering
```

### AC2: Remove ticket from list (clear priority)

```
GIVEN a user has 3 open tickets with priorities 1, 2, 3
WHEN the user runs `slowmo reorder` and removes the second ticket from the list
THEN the remaining 2 tickets are assigned priorities 1 and 2
AND the removed ticket's priority is set to NULL
```

### AC3: No changes made

```
GIVEN a user has open tickets
WHEN the user runs `slowmo reorder` and closes the editor without changes
THEN the message "No changes made" is printed
AND no RPC call is made
```

### AC4: Empty editor clears all priorities

```
GIVEN a user has open tickets with priorities set
WHEN the user runs `slowmo reorder` and saves an empty file
THEN all open tickets have their priority set to NULL
AND the ReorderTickets RPC is called with an empty ticket_ids list and all IDs in clear_ids
```

### AC5: Unknown ticket ID rejected

```
GIVEN a user has open tickets with IDs 1, 2, 3
WHEN the user runs `slowmo reorder` and adds a line with ID 99
THEN an error is returned indicating an unrecognized ticket ID
AND no priorities are updated
```

### AC6: Editor shows correct ordering

```
GIVEN a user has open tickets: ID 5 (priority 2), ID 3 (priority 1), ID 7 (priority NULL)
WHEN the user runs `slowmo reorder`
THEN the editor shows tickets in order: ID 3, ID 5, ID 7
```

### AC7: Atomicity

```
GIVEN a user reorders tickets via `slowmo reorder`
WHEN the server processes the ReorderTickets RPC
THEN all priority updates occur in a single database transaction
AND if any update fails, no priorities are changed
```

### AC8: Authorization - tickets belong to user

```
GIVEN ticket ID 10 belongs to a different user
WHEN the ReorderTickets RPC is called with ID 10
THEN the server returns an error
AND no priorities are changed
```

### AC9: Priority field is nullable

```
GIVEN the priority field is updated to be optional
WHEN a ticket has no priority set
THEN the priority is stored as NULL in the database
AND represented as nil/absent in the protobuf and Go model
```
