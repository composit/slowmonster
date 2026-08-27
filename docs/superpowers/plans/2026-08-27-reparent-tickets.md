# Transactional batch reparent — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add an atomic, single-target batch reparent — a `reparent_tickets(ids, parent_id)` MCP tool backed by a new `ReparentTickets` gRPC RPC — that moves N tickets under one parent (or null = roots) in a single transaction, ownership-validated and cycle-checked, returning the moved set.

**Architecture:** New RPC in `api/ticket.proto` → thin `api/` handler → transactional `internal/tickets/reparent.go` (mirrors `reorder.go`) → `slowmo/client` wrapper → `reparent_tickets` MCP tool. The DB work is one transaction: validate ownership → cycle-check (one recursive CTE up from the target) → batch `UPDATE parent_id` → fetch moved rows → commit. Any failure rolls back, so the tree is never half-moved.

**Tech Stack:** Go 1.26, protobuf/gRPC (`protoc` via `just generate`), pgx v5 (`pgx.NamedArgs`, `RowToStructByName`), `github.com/modelcontextprotocol/go-sdk/mcp`. Tests: `go test -race` (unit) + `//go:build integrationTest` (live Postgres) + golangci-lint/nilaway.

**Reference spec:** `docs/superpowers/specs/2026-08-27-reparent-tickets-design.md`

**House-style notes for the implementer:**
- Every function takes `ctx context.Context` first and every returned error is checked (repo convention).
- DB queries use `pgx.NamedArgs` with `@param` placeholders — never `$1`. Domain packages define exported sentinel errors and wrap with `fmt.Errorf("...: %w", err)`; callers use `errors.Is`.
- Generated `*.pb.go` files are NOT hand-edited — regenerate with `just generate` (`protoc` must be on PATH; if missing, `nix-shell -p protobuf protoc-gen-go protoc-gen-go-grpc` or the dev container provides them).
- **The repo lint gate is strict** (`just lint` = golangci-lint + nilaway): cyclop max complexity **10** (split branchy funcs; long/complex test funcs get `//nolint:cyclop,funlen,gocognit` with a reason), `wsl_v5`/`nlreturn` (blank line before `for`/`return`/`if`-blocks), `goconst` (extract a string literal repeated ≥3×), `err113` (no `errors.New` in a function body — use a package-level sentinel), `wrapcheck` (return `status.Errorf`, not `status.Error`). Run `just format` then `just lint` until `0 issues.`
- **Postgres for integration tests:** the `internal/tickets` reparent logic is DB-backed; its tests are `//go:build integrationTest` and need a live dev Postgres (`just dev`, then `just seed`). Where no DB is reachable, `connectTestPool` calls `t.Skipf`, so `go test -tags integrationTest` still *compiles* the file (catching compile errors) and skips at runtime. **CI runs the integration suite against a provisioned Postgres**, so these tests are the real gate — do not weaken them to pass locally.

---

## File Structure

- **Modify** `api/ticket.proto` — add the `ReparentTickets` RPC + `ReparentTicketsRequest`/`ReparentTicketsResponse` messages (Task 1). Regenerated `api/ticket.pb.go` / `api/ticket_grpc.pb.go` are committed with it.
- **Create** `internal/tickets/reparent.go` — transactional `ReparentTickets` + helpers `validateTicketsOwned`, `reparentWouldCycle`, `applyReparent`, `fetchTickets`; new sentinel `ErrNoTickets` (Task 2).
- **Create** `internal/tickets/reparent_integration_test.go` — `//go:build integrationTest` behavioral tests (Task 2).
- **Modify** `api/ticket_handler.go` — new `ReparentTickets` handler; generalize `mapUpdateTicketError` → `mapTicketError(op, err)` and re-wire `UpdateTicket` (Task 3).
- **Modify** `api/ticket_handler_test.go` — replace `TestMapUpdateTicketError` with `TestMapTicketError` (Task 3).
- **Modify** `slowmo/client/tickets.go` — `Session.ReparentTickets` wrapper (Task 4).
- **Modify** `internal/mcpserver/tickets.go` — `ReparentTicketsInput`/`Output`, `reparentTicketsInputSchema`, `reparent_tickets` tool + handler, pure `reparentResult` (Task 5).
- **Modify** `internal/mcpserver/export_test.go` — `ReparentResult` wrapper (Task 5).
- **Create** `internal/mcpserver/reparent_tickets_test.go` — schema tri-state + `reparentResult` projection tests (Task 5).
- **Modify** the spec file — flip Status to Implemented (Task 6).

---

## Task 1: Proto — `ReparentTickets` RPC + messages

**Files:**
- Modify: `api/ticket.proto` (service block ~line 5-10; append messages after `ReorderTicketsResponse` ~line 51)
- Regenerate: `api/ticket.pb.go`, `api/ticket_grpc.pb.go` (via `just generate`)

- [ ] **Step 1: Add the RPC and messages**

In `api/ticket.proto`, add the RPC inside `service TicketServ { ... }` (after the `ReorderTickets` line):

```proto
  rpc ReparentTickets(ReparentTicketsRequest) returns (ReparentTicketsResponse) {}
```

And append these two messages at the end of the file (after `message ReorderTicketsResponse {}`):

```proto
message ReparentTicketsRequest {
  repeated string ids = 1;        // tickets to move (must be non-empty)
  optional string parent_id = 2;  // new parent UUID; unset/empty => make roots
}

message ReparentTicketsResponse {
  repeated Ticket tickets = 1;    // the moved tickets, post-update
}
```

- [ ] **Step 2: Regenerate**

Run: `just generate`
Expected: no output, and `git status` shows `api/ticket.pb.go` and `api/ticket_grpc.pb.go` modified (new `ReparentTicketsRequest`, `ReparentTicketsResponse`, `ReparentTickets` client/server methods).

- [ ] **Step 3: Verify it compiles**

Run: `go build ./api/...`
Expected: success. (`api.Server` still satisfies `TicketServServer` because it embeds `UnimplementedTicketServServer`, which provides a default `ReparentTickets` until Task 3 adds the real one.)

- [ ] **Step 4: Commit**

```bash
git add api/ticket.proto api/ticket.pb.go api/ticket_grpc.pb.go
git commit -m "proto: add ReparentTickets RPC + messages"
```

---

## Task 2: `internal/tickets.ReparentTickets` (transactional)

**Files:**
- Create: `internal/tickets/reparent.go`
- Create: `internal/tickets/reparent_integration_test.go`

Note the reused sentinels live in this package already: `ErrCycleDetected` (`ticket.go`) and `ErrTicketNotOwned` (`reorder.go`). `ticketColumns` (the `SELECT` column list) is defined in `ticket.go`.

- [ ] **Step 1: Write the failing integration test**

Create `internal/tickets/reparent_integration_test.go`. It reuses `connectTestPool` and `devUserID` already defined in `internal/tickets/count_children_integration_test.go` (same `package tickets_test`, same build tag).

```go
//go:build integrationTest

package tickets_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// mkTicket creates a ticket (optionally with a parent) and registers cleanup.
func mkTicket(ctx context.Context, t *testing.T, userID uuid.UUID, desc string, parent *uuid.UUID) *tickets.Ticket {
	t.Helper()

	tk, err := tickets.CreateTicket(ctx, userID, &tickets.Ticket{Description: desc, ParentID: parent})
	if err != nil {
		t.Fatalf("create %q: %v", desc, err)
	}

	t.Cleanup(func() {
		_, _ = database.Pool.Exec(ctx, `DELETE FROM tickets WHERE id = @id`, pgx.NamedArgs{"id": tk.ID})
	})

	return tk
}

func parentOf(ctx context.Context, t *testing.T, userID, id uuid.UUID) *uuid.UUID {
	t.Helper()

	got, err := tickets.GetTicketByID(ctx, userID, id)
	if err != nil {
		t.Fatalf("get ticket %s: %v", id, err)
	}

	return got.ParentID
}

func TestReparentTickets_UnderParent(t *testing.T) {
	ctx := context.Background()
	connectTestPool(ctx, t)
	userID := devUserID(ctx, t)

	x := mkTicket(ctx, t, userID, "target X", nil)
	a := mkTicket(ctx, t, userID, "root A", nil)
	b := mkTicket(ctx, t, userID, "root B", nil)

	moved, err := tickets.ReparentTickets(ctx, userID, []uuid.UUID{a.ID, b.ID}, &x.ID)
	if err != nil {
		t.Fatalf("ReparentTickets: %v", err)
	}

	if len(moved) != 2 {
		t.Fatalf("moved = %d, want 2", len(moved))
	}

	for _, id := range []uuid.UUID{a.ID, b.ID} {
		if p := parentOf(ctx, t, userID, id); p == nil || *p != x.ID {
			t.Errorf("ticket %s parent = %v, want %s", id, p, x.ID)
		}
	}

	// updated_at was bumped on the moved tickets (reparent runs in a later tx).
	for i := range moved {
		if !moved[i].UpdatedAt.After(a.UpdatedAt) {
			t.Errorf("ticket %s updated_at not bumped: %v <= %v", moved[i].ID, moved[i].UpdatedAt, a.UpdatedAt)
		}
	}
}

func TestReparentTickets_ToRoots(t *testing.T) {
	ctx := context.Background()
	connectTestPool(ctx, t)
	userID := devUserID(ctx, t)

	x := mkTicket(ctx, t, userID, "target X", nil)
	a := mkTicket(ctx, t, userID, "child A", &x.ID)
	b := mkTicket(ctx, t, userID, "child B", &x.ID)

	if _, err := tickets.ReparentTickets(ctx, userID, []uuid.UUID{a.ID, b.ID}, nil); err != nil {
		t.Fatalf("ReparentTickets to roots: %v", err)
	}

	for _, id := range []uuid.UUID{a.ID, b.ID} {
		if p := parentOf(ctx, t, userID, id); p != nil {
			t.Errorf("ticket %s parent = %v, want nil (root)", id, p)
		}
	}
}

func TestReparentTickets_CycleRejectedAndRolledBack(t *testing.T) {
	ctx := context.Background()
	connectTestPool(ctx, t)
	userID := devUserID(ctx, t)

	// a is the parent of b. Moving a under b would create a cycle.
	a := mkTicket(ctx, t, userID, "A", nil)
	b := mkTicket(ctx, t, userID, "B under A", &a.ID)

	_, err := tickets.ReparentTickets(ctx, userID, []uuid.UUID{a.ID}, &b.ID)
	if !errors.Is(err, tickets.ErrCycleDetected) {
		t.Fatalf("err = %v, want ErrCycleDetected", err)
	}

	// Rollback: a is still a root, b is still under a.
	if p := parentOf(ctx, t, userID, a.ID); p != nil {
		t.Errorf("A parent = %v after rejected reparent, want nil", p)
	}
	if p := parentOf(ctx, t, userID, b.ID); p == nil || *p != a.ID {
		t.Errorf("B parent = %v after rejected reparent, want %s", p, a.ID)
	}
}

func TestReparentTickets_SelfParent(t *testing.T) {
	ctx := context.Background()
	connectTestPool(ctx, t)
	userID := devUserID(ctx, t)

	a := mkTicket(ctx, t, userID, "A", nil)

	_, err := tickets.ReparentTickets(ctx, userID, []uuid.UUID{a.ID}, &a.ID)
	if !errors.Is(err, tickets.ErrCycleDetected) {
		t.Fatalf("self-parent err = %v, want ErrCycleDetected", err)
	}
}

func TestReparentTickets_NotOwned(t *testing.T) {
	ctx := context.Background()
	connectTestPool(ctx, t)
	userID := devUserID(ctx, t)

	a := mkTicket(ctx, t, userID, "A", nil)
	ghost := uuid.New() // never inserted -> not owned

	_, err := tickets.ReparentTickets(ctx, userID, []uuid.UUID{a.ID, ghost}, nil)
	if !errors.Is(err, tickets.ErrTicketNotOwned) {
		t.Fatalf("err = %v, want ErrTicketNotOwned", err)
	}
}

func TestReparentTickets_Empty(t *testing.T) {
	ctx := context.Background()
	connectTestPool(ctx, t)
	userID := devUserID(ctx, t)

	_, err := tickets.ReparentTickets(ctx, userID, nil, nil)
	if !errors.Is(err, tickets.ErrNoTickets) {
		t.Fatalf("err = %v, want ErrNoTickets", err)
	}
}
```

- [ ] **Step 2: Run the test — verify it fails to compile**

Run: `go test -tags integrationTest -run TestReparentTickets ./internal/tickets/...`
Expected: **compile failure** — `undefined: tickets.ReparentTickets` and `undefined: tickets.ErrNoTickets`.

- [ ] **Step 3: Implement `internal/tickets/reparent.go`**

```go
package tickets

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
)

// ErrNoTickets is returned when a reparent request contains no ticket ids.
var ErrNoTickets = errors.New("no ticket ids provided")

// ReparentTickets atomically sets the parent of every ticket in ids to parentID
// (nil clears the parent, making them roots), in a single transaction. Every id
// and the parent (when non-nil) must belong to userID. Returns ErrCycleDetected
// if the move would create a cycle; on any error the transaction rolls back and
// nothing changes. Returns the moved tickets.
func ReparentTickets(ctx context.Context, userID uuid.UUID, ids []uuid.UUID, parentID *uuid.UUID) ([]Ticket, error) {
	if len(ids) == 0 {
		return nil, ErrNoTickets
	}

	tx, err := database.Pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("beginning transaction: %w", err)
	}

	defer tx.Rollback(ctx) //nolint:errcheck // rollback on committed tx is a no-op

	if ownErr := validateTicketsOwned(ctx, tx, userID, ids); ownErr != nil {
		return nil, ownErr
	}

	if parentID != nil {
		if ownErr := validateTicketsOwned(ctx, tx, userID, []uuid.UUID{*parentID}); ownErr != nil {
			return nil, ownErr
		}

		cyclic, cycErr := reparentWouldCycle(ctx, tx, userID, *parentID, ids)
		if cycErr != nil {
			return nil, cycErr
		}

		if cyclic {
			return nil, ErrCycleDetected
		}
	}

	if applyErr := applyReparent(ctx, tx, ids, parentID); applyErr != nil {
		return nil, applyErr
	}

	moved, err := fetchTickets(ctx, tx, ids)
	if err != nil {
		return nil, err
	}

	if commitErr := tx.Commit(ctx); commitErr != nil {
		return nil, fmt.Errorf("committing transaction: %w", commitErr)
	}

	return moved, nil
}

// validateTicketsOwned returns ErrTicketNotOwned unless every id belongs to
// userID. Unlike reorder's ownership check it does NOT require the ticket to be
// open, so closed tickets can be reparented (matching update_ticket).
func validateTicketsOwned(ctx context.Context, tx pgx.Tx, userID uuid.UUID, ids []uuid.UUID) error {
	var count int

	err := tx.QueryRow(
		ctx,
		"SELECT COUNT(*) FROM tickets WHERE id = ANY(@ids) AND user_id = @user_id",
		pgx.NamedArgs{"ids": ids, "user_id": userID},
	).Scan(&count)
	if err != nil {
		return fmt.Errorf("validating ticket ownership: %w", err)
	}

	if count != len(ids) {
		return fmt.Errorf("%w: expected %d owned tickets, found %d", ErrTicketNotOwned, len(ids), count)
	}

	return nil
}

// reparentWouldCycle reports whether setting the parent of every id to parentID
// would create a cycle: true iff parentID, or any of its ancestors, is itself in
// ids. Because all tickets move under the same fixed target, one walk up the
// parentID chain is sufficient.
func reparentWouldCycle(ctx context.Context, tx pgx.Tx, userID, parentID uuid.UUID, ids []uuid.UUID) (bool, error) {
	var exists bool

	err := tx.QueryRow(
		ctx,
		`WITH RECURSIVE chain AS (
			SELECT id, parent_id FROM tickets WHERE id = @parent_id AND user_id = @user_id
			UNION ALL
			SELECT t.id, t.parent_id FROM tickets t JOIN chain c ON t.id = c.parent_id
		)
		SELECT EXISTS (SELECT 1 FROM chain WHERE id = ANY(@ids))`,
		pgx.NamedArgs{"parent_id": parentID, "user_id": userID, "ids": ids},
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("checking reparent cycle: %w", err)
	}

	return exists, nil
}

// applyReparent sets parent_id (nil => SQL NULL) and bumps updated_at for all ids.
func applyReparent(ctx context.Context, tx pgx.Tx, ids []uuid.UUID, parentID *uuid.UUID) error {
	_, err := tx.Exec(
		ctx,
		`UPDATE tickets SET parent_id = @parent_id, updated_at = now() WHERE id = ANY(@ids)`,
		pgx.NamedArgs{"parent_id": parentID, "ids": ids},
	)
	if err != nil {
		return fmt.Errorf("applying reparent: %w", err)
	}

	return nil
}

// fetchTickets returns the tickets with the given ids (order unspecified).
func fetchTickets(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) ([]Ticket, error) {
	rows, err := tx.Query(
		ctx,
		`SELECT `+ticketColumns+` FROM tickets WHERE id = ANY(@ids)`,
		pgx.NamedArgs{"ids": ids},
	)
	if err != nil {
		return nil, fmt.Errorf("fetching reparented tickets: %w", err)
	}

	moved, err := pgx.CollectRows(rows, pgx.RowToStructByName[Ticket])
	if err != nil {
		return nil, fmt.Errorf("collecting reparented tickets: %w", err)
	}

	return moved, nil
}
```

- [ ] **Step 4: Verify the integration test compiles (and passes if Postgres is up)**

Run: `go test -tags integrationTest -run TestReparentTickets ./internal/tickets/...`
Expected: compiles now. With a dev Postgres (`just dev` + `just seed`): all six tests **PASS**. Without a DB: they **SKIP** (`connectTestPool` → `t.Skipf`). Either outcome confirms compilation; behavioral verification is the CI integration run.

- [ ] **Step 5: Verify the package still builds under the normal (non-integration) build**

Run: `go build ./internal/tickets/... && go test -run TestNothing ./internal/tickets/...`
Expected: builds; unit tests unaffected.

- [ ] **Step 6: Commit**

```bash
git add internal/tickets/reparent.go internal/tickets/reparent_integration_test.go
git commit -m "feat(tickets): transactional ReparentTickets with cycle check"
```

---

## Task 3: `api/` handler + shared error mapping

**Files:**
- Modify: `api/ticket_handler.go` — generalize `mapUpdateTicketError` → `mapTicketError`; re-wire `UpdateTicket`; add `ReparentTickets` handler
- Modify: `api/ticket_handler_test.go` — replace `TestMapUpdateTicketError` with `TestMapTicketError`

- [ ] **Step 1: Rewrite the error-mapping test**

In `api/ticket_handler_test.go`, replace the existing `TestMapUpdateTicketError` function with:

```go
func TestMapTicketError(t *testing.T) {
	t.Parallel()

	if got := mapTicketError("op", nil); got != nil {
		t.Fatalf("nil mapped to %v, want nil", got)
	}

	cases := []struct {
		name string
		err  error
		want codes.Code
	}{
		{"cycle", tickets.ErrCycleDetected, codes.InvalidArgument},
		{"not owned", tickets.ErrTicketNotOwned, codes.NotFound},
		{"no tickets", tickets.ErrNoTickets, codes.InvalidArgument},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := mapTicketError("op", fmt.Errorf("wrapped: %w", tc.err))
			st, ok := status.FromError(got)
			if !ok {
				t.Fatalf("%s: not a gRPC status: %v", tc.name, got)
			}
			if st.Code() != tc.want {
				t.Fatalf("%s: code = %v, want %v", tc.name, st.Code(), tc.want)
			}
		})
	}

	// Unknown errors are wrapped with the op context and pass through Is.
	got := mapTicketError("updating ticket", errMapTicketOther)
	if !errors.Is(got, errMapTicketOther) {
		t.Fatalf("unknown error not passed through: %v", got)
	}
	if st, ok := status.FromError(got); ok && st.Code() != codes.Unknown {
		t.Fatalf("unknown error should not carry a status code, got %v", st.Code())
	}
}
```

Ensure the test file's import block has `errors`, `fmt`, `testing`, `google.golang.org/grpc/codes`, `google.golang.org/grpc/status`, and `git.sr.ht/~mr_mattr/slowmonster/internal/tickets`. Rename the existing package-level sentinel `errMapUpdateTicketOther` to `errMapTicketOther` (a `var errMapTicketOther = errors.New("boom")` at package scope — satisfies `err113`), updating its declaration.

- [ ] **Step 2: Run the test — verify it fails to compile**

Run: `go test -run TestMapTicketError ./api/...`
Expected: compile failure — `undefined: mapTicketError` (and `errMapTicketOther` if not yet renamed).

- [ ] **Step 3: Generalize the mapper and add the handler**

In `api/ticket_handler.go`, replace the whole `mapUpdateTicketError` function with:

```go
// mapTicketError maps known ticket-domain sentinels to gRPC status codes with a
// clean message; unknown errors are wrapped with the op context. nil -> nil.
func mapTicketError(op string, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, tickets.ErrCycleDetected):
		return status.Errorf(codes.InvalidArgument, "%v", err)
	case errors.Is(err, tickets.ErrTicketNotOwned):
		return status.Errorf(codes.NotFound, "%v", err)
	case errors.Is(err, tickets.ErrNoTickets):
		return status.Errorf(codes.InvalidArgument, "%v", err)
	default:
		return fmt.Errorf("%s: %w", op, err)
	}
}
```

Re-wire `UpdateTicket`'s error return (it currently calls `mapUpdateTicketError(err)`):

```go
	updT, err := tickets.UpdateTicket(ctx, userID, ticket)
	if err != nil {
		return &Ticket{}, mapTicketError("updating ticket", err)
	}
```

Add the new handler (place it after `ReorderTickets`, near `parseReorderItems`):

```go
func (s *Server) ReparentTickets(ctx context.Context, req *ReparentTicketsRequest) (*ReparentTicketsResponse, error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, err
	}

	ids, err := parseUUIDs(req.GetIds())
	if err != nil {
		return nil, fmt.Errorf("parsing ticket ids: %w", err)
	}

	var parentID *uuid.UUID

	if p := req.GetParentId(); p != "" {
		pid, perr := uuid.Parse(p)
		if perr != nil {
			return nil, fmt.Errorf("parsing parent id %q: %w", p, perr)
		}

		parentID = &pid
	}

	moved, err := tickets.ReparentTickets(ctx, userID, ids, parentID)
	if err != nil {
		return nil, mapTicketError("reparenting tickets", err)
	}

	out := make([]*Ticket, len(moved))
	for i := range moved {
		out[i] = ticketToA(&moved[i])
	}

	return &ReparentTicketsResponse{Tickets: out}, nil
}
```

- [ ] **Step 4: Run the test — verify it passes**

Run: `go test -run TestMapTicketError ./api/...`
Expected: PASS.

- [ ] **Step 5: Build + format + lint**

Run: `go build ./... && just format && just lint`
Expected: builds; `just lint` → `0 issues.`

- [ ] **Step 6: Commit**

```bash
git add api/ticket_handler.go api/ticket_handler_test.go
git commit -m "feat(api): ReparentTickets handler + shared mapTicketError"
```

---

## Task 4: client wrapper `Session.ReparentTickets`

**Files:**
- Modify: `slowmo/client/tickets.go` (add the method; `api` and `fmt` are already imported)

- [ ] **Step 1: Add the wrapper**

Append to `slowmo/client/tickets.go`:

```go
// ReparentTickets moves the given tickets under parentID (nil => make them
// top-level roots) atomically, returning the moved tickets.
func (s *Session) ReparentTickets(ctx context.Context, ids []string, parentID *string) ([]*api.Ticket, error) {
	req := &api.ReparentTicketsRequest{Ids: ids}
	if parentID != nil {
		req.ParentId = parentID
	}

	resp, err := s.tickets.ReparentTickets(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to reparent tickets: %w", err)
	}

	return resp.GetTickets(), nil
}
```

(`ReparentTicketsRequest.ParentId` is `*string` because the proto field is `optional string`, so assigning `parentID` directly is correct.)

- [ ] **Step 2: Verify it compiles**

Run: `go build ./slowmo/...`
Expected: success. (This wrapper is a thin passthrough to the generated gRPC client; it has no unit test — it's exercised through the MCP tool and covered by `go build`.)

- [ ] **Step 3: Commit**

```bash
git add slowmo/client/tickets.go
git commit -m "feat(client): Session.ReparentTickets wrapper"
```

---

## Task 5: MCP `reparent_tickets` tool

**Files:**
- Modify: `internal/mcpserver/tickets.go` — input/output types, schema override, tool registration, handler, pure `reparentResult`
- Modify: `internal/mcpserver/export_test.go` — `ReparentResult` wrapper
- Create: `internal/mcpserver/reparent_tickets_test.go`

Context: `Nullable[string]` (tri-state), `updateTicketInputSchema` (the schema-override pattern), `ticketToListItem`, `formatTicketList`, `summaryResult`, `requireScope`, `internalErr`, `GRPCStatusToMCPError`, and `getSessionFunc` all already exist in this package. `RegisterTicketTools` / `TestRegisterTicketTools_SchemaGen` are the registration + schema-gen smoke test.

- [ ] **Step 1: Write the failing tests**

Create `internal/mcpserver/reparent_tickets_test.go`:

```go
package mcpserver_test

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/internal/mcpserver"
)

// TestReparentTicketsInputSchema_ParentNull verifies parent_id is advertised as
// string-or-null and is not required (only ids is).
func TestReparentTicketsInputSchema_ParentNull(t *testing.T) {
	t.Parallel()

	schema := mcpserver.ReparentTicketsInputSchema()

	prop, ok := schema.Properties["parent_id"]
	if !ok || prop == nil {
		t.Fatalf("schema has no parent_id property; properties: %v", schema.Properties)
	}
	if want := []string{"null", "string"}; !reflect.DeepEqual(prop.Types, want) {
		t.Fatalf("parent_id Types = %v, want %v", prop.Types, want)
	}
	if slices.Contains(schema.Required, "parent_id") {
		t.Fatalf("parent_id must not be required; required = %v", schema.Required)
	}
	if !slices.Contains(schema.Required, "ids") {
		t.Fatalf("ids must be required; required = %v", schema.Required)
	}
}

// TestReparentTicketsInput_ParentTriState verifies absent / null / value all
// unmarshal into the Nullable[string] tri-state correctly.
func TestReparentTicketsInput_ParentTriState(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		body        string
		wantPresent bool
		wantNil     bool
	}{
		{"absent", `{"ids":["a"]}`, false, false},
		{"null", `{"ids":["a"],"parent_id":null}`, true, true},
		{"value", `{"ids":["a"],"parent_id":"p"}`, true, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var in mcpserver.ReparentTicketsInput
			if err := json.Unmarshal([]byte(tc.body), &in); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if in.ParentID.Present != tc.wantPresent {
				t.Fatalf("Present = %v, want %v", in.ParentID.Present, tc.wantPresent)
			}
			if tc.wantPresent && (in.ParentID.Value == nil) != tc.wantNil {
				t.Fatalf("Value nil = %v, want %v", in.ParentID.Value == nil, tc.wantNil)
			}
		})
	}
}

// TestReparentResult projects the moved tickets to list items and renders the
// parent token in the text block.
func TestReparentResult(t *testing.T) {
	t.Parallel()

	moved := []*api.Ticket{
		{Id: "child-id", Description: "child", ParentId: new("root-id"), CreatedAt: 1, UpdatedAt: 1},
	}

	res, out := mcpserver.ReparentResult(moved)

	if len(out.Tickets) != 1 || out.Tickets[0].ID != "child-id" || out.Tickets[0].ParentID != "root-id" {
		t.Fatalf("output tickets = %+v, want one child-id with parent root-id", out.Tickets)
	}

	tc, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("content[0] is not *mcp.TextContent: %T", res.Content[0])
	}
	if !strings.Contains(tc.Text, "child-id\tchild\tparent=root-id") {
		t.Fatalf("text missing reparented child line:\n%s", tc.Text)
	}
}
```

- [ ] **Step 2: Add export wrappers**

Add to `internal/mcpserver/export_test.go`:

```go
// ReparentTicketsInputSchema exposes reparentTicketsInputSchema for external tests.
func ReparentTicketsInputSchema() *jsonschema.Schema { return reparentTicketsInputSchema() }

// ReparentResult exposes reparentResult for external tests.
func ReparentResult(moved []*api.Ticket) (*mcp.CallToolResult, ReparentTicketsOutput) {
	return reparentResult(moved)
}
```

(`jsonschema`, `mcp`, and `api` are already imported in `export_test.go`.)

- [ ] **Step 3: Run the tests — verify they fail to compile**

Run: `just test -run 'TestReparent' ./internal/mcpserver/...`
Expected: compile failure — `undefined: ReparentTicketsInput`, `reparentTicketsInputSchema`, `reparentResult`, `ReparentTicketsOutput`.

- [ ] **Step 4: Implement the tool**

In `internal/mcpserver/tickets.go`:

(a) Add the input/output types (near the other `*Input`/`*Output` types):

```go
// ReparentTicketsInput is the input for reparent_tickets.
type ReparentTicketsInput struct {
	IDs      []string         `json:"ids"                jsonschema:"ticket UUIDs to move (non-empty)"`
	ParentID Nullable[string] `json:"parent_id,omitzero" jsonschema:"new parent UUID; null makes the tickets top-level roots"`
}

// ReparentTicketsOutput is the output for reparent_tickets.
type ReparentTicketsOutput struct {
	Tickets []TicketListItem `json:"tickets"`
}
```

(b) Add the schema override (next to `updateTicketInputSchema`):

```go
// reparentTicketsInputSchema builds the reparent_tickets input schema, overriding
// the Nullable[string] parent_id field so an explicit JSON null is accepted.
func reparentTicketsInputSchema() *jsonschema.Schema {
	s, err := jsonschema.For[ReparentTicketsInput](&jsonschema.ForOptions{
		TypeSchemas: map[reflect.Type]*jsonschema.Schema{
			reflect.TypeFor[Nullable[string]](): {Types: []string{"null", "string"}},
		},
	})
	if err != nil {
		panic(fmt.Sprintf("mcpserver: building reparent_tickets input schema: %v", err))
	}

	return s
}
```

(c) Register the tool inside `registerTicketTools` (after the `reorder_tickets` registration):

```go
	mcp.AddTool(s, &mcp.Tool{
		Name:        "reparent_tickets",
		Description: "Atomically move a batch of tickets under one parent. Pass `ids` (the tickets to move) and `parent_id` (the new parent UUID, or null to make them top-level roots). All-or-nothing: an unknown/again-unowned id or a move that would create a cycle fails the whole batch and moves nothing. Returns the moved tickets.",
		InputSchema: reparentTicketsInputSchema(),
	}, reparentTicketsHandler(getSession))
```

(d) Add the pure result builder and the handler (near `reorderTicketsHandler`):

```go
// reparentResult projects the moved tickets into the reparent_tickets result.
// Split from the handler so it is testable without a live session.
func reparentResult(moved []*api.Ticket) (*mcp.CallToolResult, ReparentTicketsOutput) {
	out := ReparentTicketsOutput{}
	for _, t := range moved {
		out.Tickets = append(out.Tickets, ticketToListItem(t))
	}

	return summaryResult(formatTicketList(out.Tickets)), out
}

func reparentTicketsHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, ReparentTicketsInput) (*mcp.CallToolResult, ReparentTicketsOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in ReparentTicketsInput) (*mcp.CallToolResult, ReparentTicketsOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, ReparentTicketsOutput{}, err
		}

		if len(in.IDs) == 0 {
			return nil, ReparentTicketsOutput{}, &Error{Code: "invalid_input", Message: "ids must be non-empty"}
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, ReparentTicketsOutput{}, internalErr(err)
		}

		var parent *string
		if in.ParentID.Present && in.ParentID.Value != nil {
			parent = in.ParentID.Value
		}

		moved, err := sess.ReparentTickets(ctx, in.IDs, parent)
		if err != nil {
			return nil, ReparentTicketsOutput{}, GRPCStatusToMCPError(err)
		}

		res, out := reparentResult(moved)

		return res, out, nil
	}
}
```

- [ ] **Step 5: Run the tests — verify they pass**

Run: `just test -run 'TestReparent|TestRegisterTicketTools_SchemaGen' ./internal/mcpserver/...`
Expected: PASS (the new tool's schema still generates; tri-state + projection tests pass).

- [ ] **Step 6: Format + lint**

Run: `just format && just lint`
Expected: `0 issues.` (add `//nolint:cyclop,funlen` on any test function the linter flags, matching the house pattern.)

- [ ] **Step 7: Commit**

```bash
git add internal/mcpserver/tickets.go internal/mcpserver/export_test.go internal/mcpserver/reparent_tickets_test.go
git commit -m "feat(mcp): reparent_tickets tool"
```

---

## Task 6: full verification + spec status

**Files:**
- Modify: `docs/superpowers/specs/2026-08-27-reparent-tickets-design.md` (Status line)

- [ ] **Step 1: Full unit suite (race)**

Run: `just test`
Expected: `go test -race ./...` all pass. If any package fails, STOP and report as BLOCKED.

- [ ] **Step 2: Integration test compiles (and runs if Postgres is up)**

Run: `go test -tags integrationTest -run TestReparentTickets ./internal/tickets/...`
Expected: compiles. With `just dev` Postgres up + `just seed`: PASS; otherwise SKIP. (CI runs the full integration suite against a provisioned Postgres.)

- [ ] **Step 3: Lint**

Run: `just lint`
Expected: `0 issues.`

- [ ] **Step 4: Flip the spec status**

In `docs/superpowers/specs/2026-08-27-reparent-tickets-design.md`, change `**Status:** Approved design, ready for implementation planning` to `**Status:** Implemented on branch reparent-tickets`.

- [ ] **Step 5: Commit**

```bash
git add docs/superpowers/specs/2026-08-27-reparent-tickets-design.md
git commit -m "docs: mark reparent-tickets spec implemented"
```

---

## Self-review notes (for the executor)

- **Single-target batch only** — every id moves under the same `parent_id`; do not add per-item parents.
- **Symbol names are consistent across tasks:** `ReparentTickets` (proto RPC / internal / client), `ReparentTicketsRequest`/`Response`, `ErrNoTickets`, `validateTicketsOwned`, `reparentWouldCycle`, `applyReparent`, `fetchTickets`, `mapTicketError`, `ReparentTicketsInput`/`Output`, `reparentTicketsInputSchema`, `reparentResult`.
- **`mapTicketError` is shared** by `UpdateTicket` and `ReparentTickets`; the Task-6-era `mapUpdateTicketError` is fully replaced (its test becomes `TestMapTicketError`).
- **Cycle check is one query** and is skipped entirely when `parent_id` is null (roots can't cycle).
- **Atomicity:** every validation/cycle failure returns before `tx.Commit`, and `defer tx.Rollback` undoes any partial work — the integration test `TestReparentTickets_CycleRejectedAndRolledBack` asserts nothing moved.
- **DB tests gate in CI**, not necessarily locally — don't weaken them to pass without Postgres.
