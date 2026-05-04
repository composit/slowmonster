# Invoice View Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a `GenerateInvoice` capability that, given a parent ticket and a calendar month, returns one invoice line per direct child ticket with non-zero time/amount activity in that month (in the user's timezone). Surface it as a gRPC RPC and as a `slowmo invoice` CLI command with interactive prompts.

**Architecture:**
- Pure-logic helpers (`MonthRange`, `BuildLines`) and the DB-bound `Generate` live in a new `internal/invoice/` package.
- A new `api/invoice.proto` defines `InvoiceServ.GenerateInvoice`; the handler in `api/invoice_handler.go` translates proto → internal → proto and looks up the caller's timezone via `internal/auth` + `internal/timezones`.
- A new `slowmo/invoice/` package renders an `*api.Invoice` to bytes (mirroring `slowmo/reports/markdown.go`).
- The `slowmo invoice` cobra command takes optional `--ticket`, `--year`, `--month` flags and prompts for any that are missing (matching `slowmo create` / `slowmo report create` patterns).
- Direct-children listing comes from `tickets.GetTicketsByParent`; per-child aggregation reuses `tickets.GetTotals` with `reportType="total"`, which already does recursive subtree rollup per ticket via `WITH RECURSIVE subtree`. Children with zero time AND zero amount are absent from `GetTotals`'s result, so the zero-row exclusion is implicit.

**Tech Stack:**
- Go 1.x, pgx/v5, gRPC + protobuf, cobra, viper
- DB: PostgreSQL (existing pool via `internal/database`)
- Timezone: per-user IANA name in `users.timezone`, loaded via `internal/timezones.Load`
- Linter: `just lint` (golangci-lint + nilaway). Tests: `just test`.
- Commits: `git -c include.path=$HOME/.config/codetyper/gitconfig commit ...` (per user global rule)
- Working directory: `/home/user/codes/worktrees/invoice-view` (branch `invoice-view`, already created off `main`)

---

## File Structure

**Create:**
- `internal/invoice/invoice.go` — `Line`, `Invoice` types; `Generate`; `BuildLines`
- `internal/invoice/invoice_test.go` — pure tests for `BuildLines`
- `internal/invoice/month.go` — `MonthRange` + validation errors
- `internal/invoice/month_test.go` — pure tests for `MonthRange`
- `api/invoice.proto` — `InvoiceServ`, request, `Invoice`, `InvoiceLine`
- `api/invoice.pb.go` — generated (via `just generate`)
- `api/invoice_grpc.pb.go` — generated (via `just generate`)
- `api/invoice_handler.go` — gRPC handler + `invoiceToProto`
- `api/invoice_handler_test.go` — pure conversion test for `invoiceToProto`
- `slowmo/client/invoice.go` — `InvoiceClient` interface + `Session.GenerateInvoice`
- `slowmo/invoice/format.go` — `RenderText(*api.Invoice, *time.Location) []byte`
- `slowmo/invoice/format_test.go` — golden-style test for `RenderText`
- `slowmo/cmd/invoice.go` — cobra command + prompts

**Modify:**
- `api/server.go` — add `UnimplementedInvoiceServServer` to `Server` embeds
- `cmd/server/main.go` — add `api.RegisterInvoiceServServer(grpcServer, &s)`
- `slowmo/client/session.go` — add `invoices api.InvoiceServClient` field; wire in `NewSession`
- `slowmo/cmd/root.go` — register `newInvoiceCmd()` in `cmd.AddCommand(...)`

---

## Task 1: `MonthRange` helper (pure)

**Files:**
- Create: `internal/invoice/month.go`
- Test: `internal/invoice/month_test.go`

- [ ] **Step 1: Write the failing tests**

Create `internal/invoice/month_test.go`:

```go
package invoice_test

import (
	"errors"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/invoice"
)

func TestMonthRangeFebruaryNonLeap(t *testing.T) {
	t.Parallel()

	loc := time.UTC

	start, end, err := invoice.MonthRange(loc, 2025, time.February)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	wantStart := time.Date(2025, time.February, 1, 0, 0, 0, 0, loc)
	wantEnd := time.Date(2025, time.March, 1, 0, 0, 0, 0, loc)

	if !start.Equal(wantStart) {
		t.Errorf("start: got %v want %v", start, wantStart)
	}

	if !end.Equal(wantEnd) {
		t.Errorf("end: got %v want %v", end, wantEnd)
	}
}

func TestMonthRangeDecemberRollsToNextYear(t *testing.T) {
	t.Parallel()

	loc := time.UTC

	start, end, err := invoice.MonthRange(loc, 2025, time.December)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	wantStart := time.Date(2025, time.December, 1, 0, 0, 0, 0, loc)
	wantEnd := time.Date(2026, time.January, 1, 0, 0, 0, 0, loc)

	if !start.Equal(wantStart) {
		t.Errorf("start: got %v want %v", start, wantStart)
	}

	if !end.Equal(wantEnd) {
		t.Errorf("end: got %v want %v", end, wantEnd)
	}
}

func TestMonthRangeUsesProvidedLocation(t *testing.T) {
	t.Parallel()

	loc, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Fatalf("loading location: %v", err)
	}

	start, _, err := invoice.MonthRange(loc, 2025, time.March)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if start.Location().String() != "America/Los_Angeles" {
		t.Errorf("location: got %q want America/Los_Angeles", start.Location().String())
	}
}

func TestMonthRangeNilLocationFallsBackToUTC(t *testing.T) {
	t.Parallel()

	start, _, err := invoice.MonthRange(nil, 2025, time.March)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if start.Location() != time.UTC {
		t.Errorf("location: got %v want UTC", start.Location())
	}
}

func TestMonthRangeRejectsBadYear(t *testing.T) {
	t.Parallel()

	cases := []int{1899, 2201, 0, -5}
	for _, y := range cases {
		_, _, err := invoice.MonthRange(time.UTC, y, time.January)
		if !errors.Is(err, invoice.ErrInvalidYear) {
			t.Errorf("year=%d: got %v, want ErrInvalidYear", y, err)
		}
	}
}

func TestMonthRangeRejectsBadMonth(t *testing.T) {
	t.Parallel()

	cases := []time.Month{0, 13, -1}
	for _, m := range cases {
		_, _, err := invoice.MonthRange(time.UTC, 2025, m)
		if !errors.Is(err, invoice.ErrInvalidMonth) {
			t.Errorf("month=%d: got %v, want ErrInvalidMonth", m, err)
		}
	}
}
```

- [ ] **Step 2: Run tests to verify they fail to compile**

Run: `cd /home/user/codes/worktrees/invoice-view && go test ./internal/invoice/...`
Expected: FAIL — `package git.sr.ht/~mr_mattr/slowmonster/internal/invoice: no Go files` (or similar — package doesn't exist yet)

- [ ] **Step 3: Write the implementation**

Create `internal/invoice/month.go`:

```go
// Package invoice generates monthly invoice data for a parent ticket.
package invoice

import (
	"errors"
	"fmt"
	"time"
)

// ErrInvalidYear is returned when MonthRange receives a year outside [1900, 2200].
var ErrInvalidYear = errors.New("invalid year")

// ErrInvalidMonth is returned when MonthRange receives a month outside [1, 12].
var ErrInvalidMonth = errors.New("invalid month")

const (
	minYear = 1900
	maxYear = 2200
)

// MonthRange returns the half-open interval [start, end) covering the calendar
// month in loc. If loc is nil it falls back to time.UTC. Year must be within
// [1900, 2200] and month must be in [1, 12], otherwise the corresponding
// sentinel error is returned.
func MonthRange(loc *time.Location, year int, month time.Month) (time.Time, time.Time, error) {
	if loc == nil {
		loc = time.UTC
	}

	if year < minYear || year > maxYear {
		return time.Time{}, time.Time{}, fmt.Errorf("%w: %d", ErrInvalidYear, year)
	}

	if month < time.January || month > time.December {
		return time.Time{}, time.Time{}, fmt.Errorf("%w: %d", ErrInvalidMonth, month)
	}

	start := time.Date(year, month, 1, 0, 0, 0, 0, loc)
	end := start.AddDate(0, 1, 0)

	return start, end, nil
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /home/user/codes/worktrees/invoice-view && go test ./internal/invoice/...`
Expected: PASS — all six tests.

- [ ] **Step 5: Commit**

```bash
cd /home/user/codes/worktrees/invoice-view
git add internal/invoice/month.go internal/invoice/month_test.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "feat(invoice): add MonthRange helper"
```

---

## Task 2: `BuildLines` helper (pure)

**Files:**
- Create: `internal/invoice/invoice.go` (only `Line` + `BuildLines` for now; `Generate` follows in Task 3)
- Test: `internal/invoice/invoice_test.go`

- [ ] **Step 1: Write the failing tests**

Create `internal/invoice/invoice_test.go`:

```go
package invoice_test

import (
	"testing"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/invoice"
	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

func TestBuildLinesDropsAllZeroRows(t *testing.T) {
	t.Parallel()

	id1 := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	id2 := uuid.MustParse("00000000-0000-0000-0000-000000000002")

	in := []tickets.TicketTotals{
		{TicketID: id1, Description: "alpha", TimeTotal: 0, AmountTotal: 0},
		{TicketID: id2, Description: "beta", TimeTotal: 1.5, AmountTotal: 0},
	}

	got := invoice.BuildLines(in)

	if len(got) != 1 {
		t.Fatalf("len: got %d want 1", len(got))
	}

	if got[0].TicketID != id2 {
		t.Errorf("ticket id: got %v want %v", got[0].TicketID, id2)
	}
}

func TestBuildLinesKeepsAmountOnlyAndTimeOnlyRows(t *testing.T) {
	t.Parallel()

	id1 := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	id2 := uuid.MustParse("00000000-0000-0000-0000-000000000002")

	in := []tickets.TicketTotals{
		{TicketID: id1, Description: "time-only", TimeTotal: 2.0, AmountTotal: 0},
		{TicketID: id2, Description: "amount-only", TimeTotal: 0, AmountTotal: 50.0},
	}

	got := invoice.BuildLines(in)

	if len(got) != 2 {
		t.Fatalf("len: got %d want 2", len(got))
	}
}

func TestBuildLinesSortsByDescriptionCaseInsensitive(t *testing.T) {
	t.Parallel()

	id1 := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	id2 := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	id3 := uuid.MustParse("00000000-0000-0000-0000-000000000003")

	in := []tickets.TicketTotals{
		{TicketID: id1, Description: "Charlie", TimeTotal: 1, AmountTotal: 0},
		{TicketID: id2, Description: "alpha", TimeTotal: 1, AmountTotal: 0},
		{TicketID: id3, Description: "bravo", TimeTotal: 1, AmountTotal: 0},
	}

	got := invoice.BuildLines(in)

	wantOrder := []string{"alpha", "bravo", "Charlie"}
	for i, ln := range got {
		if ln.Description != wantOrder[i] {
			t.Errorf("position %d: got %q want %q", i, ln.Description, wantOrder[i])
		}
	}
}

func TestBuildLinesCopiesTotals(t *testing.T) {
	t.Parallel()

	id := uuid.MustParse("00000000-0000-0000-0000-000000000001")

	in := []tickets.TicketTotals{
		{TicketID: id, Description: "x", TimeTotal: 3.5, AmountTotal: 200.0},
	}

	got := invoice.BuildLines(in)

	if len(got) != 1 {
		t.Fatalf("len: got %d want 1", len(got))
	}

	if got[0].TimeHours != 3.5 || got[0].AmountTotal != 200.0 {
		t.Errorf("totals: got time=%v amount=%v want 3.5/200.0", got[0].TimeHours, got[0].AmountTotal)
	}
}

func TestBuildLinesEmptyInputReturnsEmpty(t *testing.T) {
	t.Parallel()

	got := invoice.BuildLines(nil)
	if len(got) != 0 {
		t.Errorf("len: got %d want 0", len(got))
	}
}
```

- [ ] **Step 2: Run tests to verify they fail to compile**

Run: `cd /home/user/codes/worktrees/invoice-view && go test ./internal/invoice/...`
Expected: FAIL — `undefined: invoice.BuildLines` and `undefined: invoice.Line`.

- [ ] **Step 3: Write the implementation**

Create `internal/invoice/invoice.go`:

```go
package invoice

import (
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// Line is one invoice row: a direct child ticket with non-zero activity in
// the invoice period.
type Line struct {
	Description string
	TicketID    uuid.UUID
	TimeHours   float64
	AmountTotal float64
}

// Invoice is the full result for one (parent, month) pair.
type Invoice struct {
	TicketDescription string
	PeriodStart       time.Time
	PeriodEnd         time.Time
	Lines             []Line
	TicketID          uuid.UUID
}

// BuildLines converts per-ticket totals into invoice lines. Rows with zero
// time AND zero amount are dropped; the result is sorted by description
// (case-insensitive) for stable invoice output.
func BuildLines(totals []tickets.TicketTotals) []Line {
	out := make([]Line, 0, len(totals))

	for _, t := range totals {
		if t.TimeTotal == 0 && t.AmountTotal == 0 {
			continue
		}

		out = append(out, Line{
			TicketID:    t.TicketID,
			Description: t.Description,
			TimeHours:   t.TimeTotal,
			AmountTotal: t.AmountTotal,
		})
	}

	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(out[i].Description) < strings.ToLower(out[j].Description)
	})

	return out
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /home/user/codes/worktrees/invoice-view && go test ./internal/invoice/...`
Expected: PASS — all five new tests plus the six from Task 1.

- [ ] **Step 5: Commit**

```bash
cd /home/user/codes/worktrees/invoice-view
git add internal/invoice/invoice.go internal/invoice/invoice_test.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "feat(invoice): add Line/Invoice types and BuildLines"
```

---

## Task 3: `Generate` (DB-bound)

**Files:**
- Modify: `internal/invoice/invoice.go` (append `Generate`)

This task wires the helpers to the database. It's not unit-tested (matches the project's pattern: `internal/reports/run.go` has no DB-touching unit tests either; verification happens via end-to-end smoke in Task 12).

- [ ] **Step 1: Append `Generate` to `internal/invoice/invoice.go`**

Add these imports at the top of `internal/invoice/invoice.go` alongside the existing ones:

```go
import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
	"git.sr.ht/~mr_mattr/slowmonster/internal/timezones"
)
```

Append this function to the bottom of `internal/invoice/invoice.go`:

```go
// Generate builds the invoice for parentTicketID covering the given calendar
// month in the calling user's configured timezone (UTC if unset). Direct
// children of parentTicketID are listed; each child's totals roll up its own
// descendants via tickets.GetTotals. Children with zero activity are
// implicitly excluded — GetTotals only returns rows for tickets with at least
// one time/amount entry in the window.
func Generate(ctx context.Context, userID, parentTicketID uuid.UUID, year int, month time.Month) (Invoice, error) {
	parent, err := tickets.GetTicketByID(ctx, userID, parentTicketID)
	if err != nil {
		return Invoice{}, fmt.Errorf("loading parent ticket: %w", err)
	}

	user, err := auth.GetUserByID(ctx, userID)
	if err != nil {
		return Invoice{}, fmt.Errorf("loading user: %w", err)
	}

	loc := timezones.Load(user.Timezone)

	start, end, err := MonthRange(loc, year, month)
	if err != nil {
		return Invoice{}, fmt.Errorf("computing month range: %w", err)
	}

	children, err := tickets.GetTicketsByParent(ctx, userID, &parentTicketID)
	if err != nil {
		return Invoice{}, fmt.Errorf("loading children: %w", err)
	}

	out := Invoice{
		TicketID:          parent.ID,
		TicketDescription: parent.Description,
		PeriodStart:       start,
		PeriodEnd:         end,
	}

	if len(children) == 0 {
		return out, nil
	}

	childIDs := make([]uuid.UUID, len(children))
	for i, c := range children {
		childIDs[i] = c.ID
	}

	totals, err := tickets.GetTotals(ctx, userID, childIDs, start, end, "total")
	if err != nil {
		return Invoice{}, fmt.Errorf("computing totals: %w", err)
	}

	out.Lines = BuildLines(totals)

	return out, nil
}
```

- [ ] **Step 2: Verify it builds and existing tests still pass**

Run: `cd /home/user/codes/worktrees/invoice-view && go build ./... && go test ./internal/invoice/...`
Expected: build succeeds; all 11 tests pass.

- [ ] **Step 3: Commit**

```bash
cd /home/user/codes/worktrees/invoice-view
git add internal/invoice/invoice.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "feat(invoice): add Generate"
```

---

## Task 4: Define `api/invoice.proto`

**Files:**
- Create: `api/invoice.proto`

- [ ] **Step 1: Create the proto file**

Create `api/invoice.proto`:

```proto
syntax = "proto3";
package api;
option go_package = "git.sr.ht/~mr_mattr/slowmonster/api";

service InvoiceServ {
  rpc GenerateInvoice(GenerateInvoiceRequest) returns (Invoice) {}
}

message GenerateInvoiceRequest {
  string ticket_id = 1;
  int32 year = 2;
  int32 month = 3;
}

message Invoice {
  string ticket_id = 1;
  string ticket_description = 2;
  int64 period_start = 3;
  int64 period_end = 4;
  repeated InvoiceLine lines = 5;
}

message InvoiceLine {
  string ticket_id = 1;
  string ticket_description = 2;
  double time_hours = 3;
  double amount_total = 4;
}
```

- [ ] **Step 2: Generate Go code**

Run: `cd /home/user/codes/worktrees/invoice-view && just generate`
Expected: creates `api/invoice.pb.go` and `api/invoice_grpc.pb.go`. No errors.

- [ ] **Step 3: Verify build still succeeds**

Run: `cd /home/user/codes/worktrees/invoice-view && go build ./...`
Expected: build succeeds. (The new generated server interface is not yet embedded in `Server`; that's Task 5. `go build` should still pass since nothing references the new interface yet.)

- [ ] **Step 4: Commit**

```bash
cd /home/user/codes/worktrees/invoice-view
git add api/invoice.proto api/invoice.pb.go api/invoice_grpc.pb.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "feat(invoice): add InvoiceServ proto"
```

---

## Task 5: Embed `UnimplementedInvoiceServServer` into `api.Server`

**Files:**
- Modify: `api/server.go`

- [ ] **Step 1: Add the embed**

Edit `api/server.go`. Replace the `Server` struct definition:

```go
// Server represents the gRPC server.
type Server struct {
	UnimplementedAmountServServer
	UnimplementedReportServServer
	UnimplementedSessionServServer
	UnimplementedTicketServServer
	UnimplementedTimeServServer
	UnimplementedUserServServer

	Auth           Authenticator
	PrivateKeyFile string
}
```

with:

```go
// Server represents the gRPC server.
type Server struct {
	UnimplementedAmountServServer
	UnimplementedInvoiceServServer
	UnimplementedReportServServer
	UnimplementedSessionServServer
	UnimplementedTicketServServer
	UnimplementedTimeServServer
	UnimplementedUserServServer

	Auth           Authenticator
	PrivateKeyFile string
}
```

- [ ] **Step 2: Verify build**

Run: `cd /home/user/codes/worktrees/invoice-view && go build ./...`
Expected: build succeeds.

- [ ] **Step 3: Commit**

```bash
cd /home/user/codes/worktrees/invoice-view
git add api/server.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "feat(invoice): embed UnimplementedInvoiceServServer"
```

---

## Task 6: Implement `api/invoice_handler.go`

**Files:**
- Create: `api/invoice_handler.go`
- Create: `api/invoice_handler_test.go`

- [ ] **Step 1: Write the failing test**

Create `api/invoice_handler_test.go`:

```go
package api //nolint:testpackage // tests need access to unexported conversion functions

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/invoice"
)

func TestInvoiceToProtoCopiesAllFields(t *testing.T) {
	t.Parallel()

	parentID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	childID := uuid.MustParse("00000000-0000-0000-0000-000000000002")

	loc := time.UTC
	start := time.Date(2025, time.March, 1, 0, 0, 0, 0, loc)
	end := time.Date(2025, time.April, 1, 0, 0, 0, 0, loc)

	in := invoice.Invoice{
		TicketID:          parentID,
		TicketDescription: "client X",
		PeriodStart:       start,
		PeriodEnd:         end,
		Lines: []invoice.Line{
			{TicketID: childID, Description: "design", TimeHours: 4.5, AmountTotal: 200.0},
		},
	}

	got := invoiceToProto(in)

	if got.GetTicketId() != parentID.String() {
		t.Errorf("ticket id: got %q want %q", got.GetTicketId(), parentID.String())
	}

	if got.GetTicketDescription() != "client X" {
		t.Errorf("description: got %q want %q", got.GetTicketDescription(), "client X")
	}

	if got.GetPeriodStart() != start.UnixNano() {
		t.Errorf("period start: got %d want %d", got.GetPeriodStart(), start.UnixNano())
	}

	if got.GetPeriodEnd() != end.UnixNano() {
		t.Errorf("period end: got %d want %d", got.GetPeriodEnd(), end.UnixNano())
	}

	if len(got.GetLines()) != 1 {
		t.Fatalf("lines: got %d want 1", len(got.GetLines()))
	}

	ln := got.GetLines()[0]
	if ln.GetTicketId() != childID.String() {
		t.Errorf("line ticket id: got %q want %q", ln.GetTicketId(), childID.String())
	}

	if ln.GetTimeHours() != 4.5 {
		t.Errorf("line hours: got %v want 4.5", ln.GetTimeHours())
	}

	if ln.GetAmountTotal() != 200.0 {
		t.Errorf("line amount: got %v want 200.0", ln.GetAmountTotal())
	}
}

func TestInvoiceToProtoEmptyLinesYieldsEmptySlice(t *testing.T) {
	t.Parallel()

	in := invoice.Invoice{
		TicketID:          uuid.MustParse("00000000-0000-0000-0000-000000000001"),
		TicketDescription: "x",
	}

	got := invoiceToProto(in)
	if got.GetLines() == nil {
		t.Fatal("lines: got nil, want empty non-nil slice")
	}

	if len(got.GetLines()) != 0 {
		t.Errorf("lines: got %d want 0", len(got.GetLines()))
	}
}
```

- [ ] **Step 2: Run test to verify it fails to compile**

Run: `cd /home/user/codes/worktrees/invoice-view && go test ./api/... -run TestInvoiceToProto`
Expected: FAIL — `undefined: invoiceToProto`.

- [ ] **Step 3: Write the handler**

Create `api/invoice_handler.go`:

```go
package api

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"git.sr.ht/~mr_mattr/slowmonster/internal/invoice"
)

// GenerateInvoice computes the invoice for a parent ticket over a calendar month.
func (s *Server) GenerateInvoice(ctx context.Context, req *GenerateInvoiceRequest) (*Invoice, error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting user ID: %w", err)
	}

	ticketID, err := uuid.Parse(req.GetTicketId())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "parsing ticket id: %v", err)
	}

	inv, err := invoice.Generate(ctx, userID, ticketID, int(req.GetYear()), time.Month(req.GetMonth()))
	if err != nil {
		switch {
		case errors.Is(err, invoice.ErrInvalidYear), errors.Is(err, invoice.ErrInvalidMonth):
			return nil, status.Errorf(codes.InvalidArgument, "%v", err)
		}

		return nil, fmt.Errorf("generating invoice: %w", err)
	}

	return invoiceToProto(inv), nil
}

func invoiceToProto(inv invoice.Invoice) *Invoice {
	out := &Invoice{
		TicketId:          inv.TicketID.String(),
		TicketDescription: inv.TicketDescription,
		PeriodStart:       inv.PeriodStart.UnixNano(),
		PeriodEnd:         inv.PeriodEnd.UnixNano(),
		Lines:             make([]*InvoiceLine, 0, len(inv.Lines)),
	}

	for _, ln := range inv.Lines {
		out.Lines = append(out.Lines, &InvoiceLine{
			TicketId:          ln.TicketID.String(),
			TicketDescription: ln.Description,
			TimeHours:         ln.TimeHours,
			AmountTotal:       ln.AmountTotal,
		})
	}

	return out
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /home/user/codes/worktrees/invoice-view && go test ./api/... -run TestInvoiceToProto`
Expected: PASS — both tests.

- [ ] **Step 5: Commit**

```bash
cd /home/user/codes/worktrees/invoice-view
git add api/invoice_handler.go api/invoice_handler_test.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "feat(invoice): add gRPC handler"
```

---

## Task 7: Register `InvoiceServ` in the gRPC server

**Files:**
- Modify: `cmd/server/main.go:62-68` (the `RegisterXxxServServer` block)

- [ ] **Step 1: Add registration call**

Edit `cmd/server/main.go`. Find the block:

```go
	api.RegisterAmountServServer(grpcServer, &s)
	api.RegisterReportServServer(grpcServer, &s)
	api.RegisterSessionServServer(grpcServer, &s)
	api.RegisterTicketServServer(grpcServer, &s)
	api.RegisterTimeServServer(grpcServer, &s)
	api.RegisterUserServServer(grpcServer, &s)
```

Replace with:

```go
	api.RegisterAmountServServer(grpcServer, &s)
	api.RegisterInvoiceServServer(grpcServer, &s)
	api.RegisterReportServServer(grpcServer, &s)
	api.RegisterSessionServServer(grpcServer, &s)
	api.RegisterTicketServServer(grpcServer, &s)
	api.RegisterTimeServServer(grpcServer, &s)
	api.RegisterUserServServer(grpcServer, &s)
```

- [ ] **Step 2: Verify build**

Run: `cd /home/user/codes/worktrees/invoice-view && go build ./...`
Expected: build succeeds.

- [ ] **Step 3: Commit**

```bash
cd /home/user/codes/worktrees/invoice-view
git add cmd/server/main.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "feat(invoice): register InvoiceServ on gRPC server"
```

---

## Task 8: Wire `InvoiceServ` client into `slowmo/client`

**Files:**
- Modify: `slowmo/client/session.go`
- Create: `slowmo/client/invoice.go`

- [ ] **Step 1: Add the field and constructor wiring in `session.go`**

Edit `slowmo/client/session.go`. In the `Session` struct (currently lines 24-34), add an `invoices` field. Replace:

```go
// Session represents a session with the API endpoint
type Session struct {
	Conn      *grpc.ClientConn
	TokenFile string

	tickets  api.TicketServClient
	times    api.TimeServClient
	amounts  api.AmountServClient
	reports  api.ReportServClient
	users    api.UserServClient
	sessions api.SessionServClient
}
```

with:

```go
// Session represents a session with the API endpoint
type Session struct {
	Conn      *grpc.ClientConn
	TokenFile string

	tickets  api.TicketServClient
	times    api.TimeServClient
	amounts  api.AmountServClient
	reports  api.ReportServClient
	invoices api.InvoiceServClient
	users    api.UserServClient
	sessions api.SessionServClient
}
```

In `NewSession` (currently lines 63-68), add the constructor line. Replace:

```go
	s.tickets = api.NewTicketServClient(s.Conn)
	s.times = api.NewTimeServClient(s.Conn)
	s.amounts = api.NewAmountServClient(s.Conn)
	s.reports = api.NewReportServClient(s.Conn)
	s.users = api.NewUserServClient(s.Conn)
	s.sessions = api.NewSessionServClient(s.Conn)
```

with:

```go
	s.tickets = api.NewTicketServClient(s.Conn)
	s.times = api.NewTimeServClient(s.Conn)
	s.amounts = api.NewAmountServClient(s.Conn)
	s.reports = api.NewReportServClient(s.Conn)
	s.invoices = api.NewInvoiceServClient(s.Conn)
	s.users = api.NewUserServClient(s.Conn)
	s.sessions = api.NewSessionServClient(s.Conn)
```

- [ ] **Step 2: Create `slowmo/client/invoice.go`**

```go
package client

import (
	"context"
	"fmt"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

// InvoiceClient is the interface to the invoices API.
type InvoiceClient interface {
	GenerateInvoice(ticketID string, year, month int32) (*api.Invoice, error)
}

// GenerateInvoice asks the server to compute an invoice for ticketID and the
// given calendar (year, month).
func (s *Session) GenerateInvoice(ticketID string, year, month int32) (*api.Invoice, error) {
	inv, err := s.invoices.GenerateInvoice(context.Background(), &api.GenerateInvoiceRequest{
		TicketId: ticketID,
		Year:     year,
		Month:    month,
	})
	if err != nil {
		return nil, fmt.Errorf("calling GenerateInvoice: %w", err)
	}

	return inv, nil
}
```

- [ ] **Step 3: Verify build**

Run: `cd /home/user/codes/worktrees/invoice-view && go build ./...`
Expected: build succeeds.

- [ ] **Step 4: Commit**

```bash
cd /home/user/codes/worktrees/invoice-view
git add slowmo/client/session.go slowmo/client/invoice.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "feat(invoice): add InvoiceClient"
```

---

## Task 9: `slowmo/invoice` text rendering

**Files:**
- Create: `slowmo/invoice/format.go`
- Create: `slowmo/invoice/format_test.go`

- [ ] **Step 1: Write the failing test**

Create `slowmo/invoice/format_test.go`:

```go
package invoice_test

import (
	"strings"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/invoice"
)

func TestRenderTextIncludesHeaderPeriodAndLines(t *testing.T) {
	t.Parallel()

	loc := time.UTC
	start := time.Date(2025, time.March, 1, 0, 0, 0, 0, loc)
	end := time.Date(2025, time.April, 1, 0, 0, 0, 0, loc)

	inv := &api.Invoice{
		TicketId:          "00000000-0000-0000-0000-000000000001",
		TicketDescription: "client X",
		PeriodStart:       start.UnixNano(),
		PeriodEnd:         end.UnixNano(),
		Lines: []*api.InvoiceLine{
			{TicketId: "00000000-0000-0000-0000-000000000002", TicketDescription: "design", TimeHours: 4.5, AmountTotal: 200.0},
			{TicketId: "00000000-0000-0000-0000-000000000003", TicketDescription: "implementation", TimeHours: 10.25, AmountTotal: 0},
		},
	}

	got := string(invoice.RenderText(inv, loc))

	mustContain := []string{
		"client X",
		"2025-03-01",
		"2025-03-31",
		"design",
		"4.50",
		"200.00",
		"implementation",
		"10.25",
		"TOTAL",
		"14.75",
	}

	for _, want := range mustContain {
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q\n--- output ---\n%s", want, got)
		}
	}
}

func TestRenderTextEmptyLinesShowsZeroTotal(t *testing.T) {
	t.Parallel()

	loc := time.UTC
	start := time.Date(2025, time.March, 1, 0, 0, 0, 0, loc)
	end := time.Date(2025, time.April, 1, 0, 0, 0, 0, loc)

	inv := &api.Invoice{
		TicketId:          "00000000-0000-0000-0000-000000000001",
		TicketDescription: "client Y",
		PeriodStart:       start.UnixNano(),
		PeriodEnd:         end.UnixNano(),
	}

	got := string(invoice.RenderText(inv, loc))

	if !strings.Contains(got, "TOTAL") {
		t.Errorf("output missing TOTAL\n%s", got)
	}

	if !strings.Contains(got, "0.00") {
		t.Errorf("output missing 0.00 totals\n%s", got)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd /home/user/codes/worktrees/invoice-view && go test ./slowmo/invoice/...`
Expected: FAIL — `package git.sr.ht/~mr_mattr/slowmonster/slowmo/invoice: no Go files`.

- [ ] **Step 3: Write the implementation**

Create `slowmo/invoice/format.go`:

```go
// Package invoice renders invoice data for the slowmo CLI.
package invoice

import (
	"bytes"
	"fmt"
	"text/tabwriter"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

// RenderText writes a human-readable invoice table for inv with timestamps
// rendered in loc.
func RenderText(inv *api.Invoice, loc *time.Location) []byte {
	var b bytes.Buffer

	start := time.Unix(0, inv.GetPeriodStart()).In(loc)
	endExclusive := time.Unix(0, inv.GetPeriodEnd()).In(loc)
	endInclusive := endExclusive.AddDate(0, 0, -1)

	fmt.Fprintf(&b, "Invoice: %s\n", inv.GetTicketDescription())
	fmt.Fprintf(&b, "Period: %s to %s\n\n",
		start.Format("2006-01-02"),
		endInclusive.Format("2006-01-02"))

	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "Description\tHours\tAmount")

	var totalHours, totalAmount float64
	for _, ln := range inv.GetLines() {
		fmt.Fprintf(tw, "%s\t%.2f\t%.2f\n",
			ln.GetTicketDescription(), ln.GetTimeHours(), ln.GetAmountTotal())

		totalHours += ln.GetTimeHours()
		totalAmount += ln.GetAmountTotal()
	}

	fmt.Fprintf(tw, "TOTAL\t%.2f\t%.2f\n", totalHours, totalAmount)

	_ = tw.Flush() // tabwriter writes to bytes.Buffer; cannot fail.

	return b.Bytes()
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /home/user/codes/worktrees/invoice-view && go test ./slowmo/invoice/...`
Expected: PASS — both tests.

- [ ] **Step 5: Commit**

```bash
cd /home/user/codes/worktrees/invoice-view
git add slowmo/invoice/format.go slowmo/invoice/format_test.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "feat(invoice): add RenderText"
```

---

## Task 10: `slowmo invoice` cobra command

**Files:**
- Create: `slowmo/cmd/invoice.go`
- Modify: `slowmo/cmd/root.go:83-99` (the `cmd.AddCommand(...)` block)

The command takes optional `--ticket`, `--year`, `--month` flags. If `--ticket` is empty, it uses the existing `pickTicket` helper from `slowmo/cmd/start.go:50`. If `--year` or `--month` is zero, it prompts via a new `promptInt` helper modeled on `promptPeriodWeeks` in `slowmo/cmd/report.go:242`.

- [ ] **Step 1: Create the command**

Create `slowmo/cmd/invoice.go`:

```go
package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/invoice"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

func newInvoiceCmd() *cobra.Command {
	var (
		ticketID string
		year     int
		month    int
	)

	cmd := &cobra.Command{
		Use:   "invoice",
		Short: "generate a monthly invoice for a ticket's direct children",
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			return runInvoice(app.Client, app.UI, app.Client, ticketID, year, month)
		},
	}

	cmd.Flags().StringVar(&ticketID, "ticket", "", "parent ticket ID (will prompt if omitted)")
	cmd.Flags().IntVar(&year, "year", 0, "calendar year (will prompt if omitted)")
	cmd.Flags().IntVar(&month, "month", 0, "calendar month 1-12 (will prompt if omitted)")

	return cmd
}

func runInvoice(tc client.TicketClient, u ui.Interactor, ic client.InvoiceClient, ticketID string, year, month int) error {
	if ticketID == "" {
		picked, err := pickTicket(tc, u)
		if err != nil {
			if errors.Is(err, ui.ErrSelectionCanceled) {
				return nil
			}

			return err
		}

		ticketID = picked
	}

	if year == 0 {
		y, err := promptInt(u, "Year: ", 1900, 2200)
		if err != nil {
			if errors.Is(err, ui.ErrSelectionCanceled) {
				return nil
			}

			return err
		}

		year = y
	}

	if month == 0 {
		m, err := promptInt(u, "Month (1-12): ", 1, 12)
		if err != nil {
			if errors.Is(err, ui.ErrSelectionCanceled) {
				return nil
			}

			return err
		}

		month = m
	}

	inv, err := ic.GenerateInvoice(ticketID, int32(year), int32(month))
	if err != nil {
		return fmt.Errorf("generating invoice: %w", err)
	}

	if _, err := os.Stdout.Write(invoice.RenderText(inv, u.Location())); err != nil {
		return fmt.Errorf("writing invoice: %w", err)
	}

	return nil
}

// promptInt reads an integer in [min, max] from the user, looping until valid.
// Returns ui.ErrSelectionCanceled if the user closes input (EOF).
func promptInt(u ui.Interactor, prompt string, minVal, maxVal int) (int, error) {
	for {
		u.Display(prompt)

		s, err := u.Read()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return 0, ui.ErrSelectionCanceled
			}

			return 0, fmt.Errorf("reading number: %w", err)
		}

		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil || n < minVal || n > maxVal {
			u.Displayf("must be an integer in [%d, %d]\n", minVal, maxVal)

			continue
		}

		return n, nil
	}
}

// Compile-time assertion: a *time.Location is what the renderer expects.
// Documented here so future readers see why u.Location() is passed through.
var _ *time.Location = (*time.Location)(nil)
```

- [ ] **Step 2: Register the command in `root.go`**

Edit `slowmo/cmd/root.go`. Find the `cmd.AddCommand(...)` block (currently lines 83-99):

```go
	cmd.AddCommand(
		newLoginCmd(),
		newLogoutCmd(),
		newSignupCmd(),
		newListCmd(),
		newCurrentCmd(),
		newCreateCmd(),
		newNotesCmd(),
		newStartCmd(),
		newStopCmd(),
		newAddCmd(),
		newReportCmd(),
		newEditTimesCmd(),
		newEditAmountsCmd(),
		newReorderCmd(),
		newSyncCmd(),
	)
```

Replace with:

```go
	cmd.AddCommand(
		newLoginCmd(),
		newLogoutCmd(),
		newSignupCmd(),
		newListCmd(),
		newCurrentCmd(),
		newCreateCmd(),
		newNotesCmd(),
		newStartCmd(),
		newStopCmd(),
		newAddCmd(),
		newReportCmd(),
		newInvoiceCmd(),
		newEditTimesCmd(),
		newEditAmountsCmd(),
		newReorderCmd(),
		newSyncCmd(),
	)
```

- [ ] **Step 3: Verify build**

Run: `cd /home/user/codes/worktrees/invoice-view && go build ./...`
Expected: build succeeds.

- [ ] **Step 4: Verify CLI help works**

Run: `cd /home/user/codes/worktrees/invoice-view && go run ./cmd/slowmo invoice --help`
Expected: prints command help including `--ticket`, `--year`, `--month` flags.

- [ ] **Step 5: Commit**

```bash
cd /home/user/codes/worktrees/invoice-view
git add slowmo/cmd/invoice.go slowmo/cmd/root.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "feat(invoice): add 'slowmo invoice' command"
```

---

## Task 11: Lint pass

**Files:** all changed files.

- [ ] **Step 1: Run the project linter**

Run: `cd /home/user/codes/worktrees/invoice-view && just lint`
Expected: no errors. If golangci-lint or nilaway flag anything, fix it before continuing.

Common possible findings and fixes (do **not** apply preemptively — only if linter reports them):
- `nilaway` flagging the trailing `var _ *time.Location` declaration in `slowmo/cmd/invoice.go` as unused: delete that line and the comment above it.
- `goimports` ordering: re-run `just format` (`fd -e go -E '*.pb.go' | xargs goimports -w -local git.sr.ht/~mr_mattr/slowmonster`).
- `errcheck` on `tw.Flush()` in `slowmo/invoice/format.go`: the comment already documents why it's safe to ignore; add a `//nolint:errcheck // tabwriter writes to bytes.Buffer; cannot fail` directive on that line if needed.

- [ ] **Step 2: Commit any lint fixes**

If any fixes were needed:

```bash
cd /home/user/codes/worktrees/invoice-view
git add -A
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "chore(invoice): satisfy linters"
```

---

## Task 12: End-to-end smoke test

**Files:** none modified — manual verification only.

- [ ] **Step 1: Bring up the dev environment**

In one terminal:
```bash
cd /home/user/codes/worktrees/invoice-view
just dev
```
Expected: server starts, gRPC port listens.

- [ ] **Step 2: Seed and authenticate**

In a second terminal:
```bash
cd /home/user/codes/worktrees/invoice-view
just seed
go run ./cmd/slowmo login   # use seed credentials
```
Expected: token written.

- [ ] **Step 3: Create a parent ticket with two child tickets and log activity**

```bash
go run ./cmd/slowmo create --description "client X"
# note the parent ID
go run ./cmd/slowmo create --description "design"         --parent <parent-id>
go run ./cmd/slowmo create --description "implementation" --parent <parent-id>
go run ./cmd/slowmo add  # to log time/amount on each child for the current month — pick child via prompt
```

- [ ] **Step 4: Generate an invoice with all flags**

```bash
go run ./cmd/slowmo invoice --ticket <parent-id> --year 2026 --month 5
```
Expected: a table with one row per child that has activity in May 2026, sorted by description, with a TOTAL row. Children with zero activity are absent.

- [ ] **Step 5: Generate an invoice with prompts**

```bash
go run ./cmd/slowmo invoice
```
Expected: prompted for ticket (picker), then "Year: ", then "Month (1-12): ". Same output as Step 4.

- [ ] **Step 6: Verify error mapping**

```bash
go run ./cmd/slowmo invoice --ticket <parent-id> --year 2026 --month 13
```
Expected: client surfaces an `InvalidArgument` error message mentioning month.

```bash
go run ./cmd/slowmo invoice --ticket 00000000-0000-0000-0000-000000000000 --year 2026 --month 5
```
Expected: client surfaces an error from the server (parent not found / not owned). The exact wording is whatever pgx's no-rows error gets wrapped to — that's the project's existing pattern. If the message is unhelpful, file a follow-up; do not expand scope here.

- [ ] **Step 7: Verify timezone handling (optional but recommended)**

```bash
go run ./cmd/slowmo  # or set users.timezone via the web /settings/timezone form
# Set the user's timezone to one well east or west of UTC, e.g. Pacific/Auckland.
# Log a time entry close to midnight UTC on the boundary date for the chosen month.
go run ./cmd/slowmo invoice --ticket <parent-id> --year <Y> --month <M>
```
Expected: the entry appears in the month that corresponds to the user's timezone calendar date, not UTC's.

- [ ] **Step 8: Tear down**

In the dev terminal: Ctrl+C, then `just clear-dev`.

If everything passes, the feature is complete. The branch can be merged or pushed for review.

---

## Self-Review Notes

**Spec coverage check (against the conversation):**
- "Totals for a one month period (first to last of the month)" → `MonthRange` (Task 1) gives `[first 00:00, first-of-next-month 00:00)`; the renderer prints "first to last day" inclusive (Task 9).
- "List all the direct children of the ticket selected that have times/amounts during that month" → `Generate` (Task 3) calls `tickets.GetTicketsByParent` for direct children only and `tickets.GetTotals` for the window; `BuildLines` (Task 2) drops zero-only rows.
- "Without overcomplicating the report config" → no changes to `internal/reports`, `report.proto`, or `report_handler.go`. Invoice is its own package and its own RPC.
- "Ad-hoc, no persistence" → no schema migration, no new DB table.
- "Prompts for ticket, month, and year" → Task 10 prompts for any flag left unset; matches `slowmo create` / `slowmo report create`.
- "Side-by-side time and amount" → one row per child with both columns (Tasks 2, 9).
- "Exclude direct children with zeros" → enforced in `BuildLines` (Task 2) and additionally implicit in `tickets.GetTotals` returning no row for empty tickets.
- "Explicit year/month input" → no defaulting; prompts and flags require both.
- Timezone handling → `Generate` (Task 3) reads `users.timezone` and uses `internal/timezones.Load`; UTC fallback is the package's documented behavior.
- "API only" (no web UI) → no changes under `web/`.

**Type/name consistency check:**
- `invoice.Line` fields: `TicketID`, `Description`, `TimeHours`, `AmountTotal` — referenced consistently in `BuildLines`, `invoiceToProto`, and tests.
- `invoice.Invoice` fields: `TicketID`, `TicketDescription`, `PeriodStart`, `PeriodEnd`, `Lines` — match proto field names (`ticket_id`, `ticket_description`, `period_start`, `period_end`, `lines`).
- Proto `InvoiceLine` fields: `ticket_id`, `ticket_description`, `time_hours`, `amount_total` — handler converter writes all four.
- `pickTicket` is reused from `slowmo/cmd/start.go:50` (same package, no import needed).
- `promptInt` is new in `slowmo/cmd/invoice.go`; deliberately not added to `slowmo/cmd/report.go` (YAGNI — `promptPeriodWeeks` is single-purpose there).
