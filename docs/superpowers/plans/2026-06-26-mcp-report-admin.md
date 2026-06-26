# Report Administration in the MCP Server — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Expose full report administration through the slowmonster MCP server — list/get/run/create/delete reports plus rename and per-line (entry) add/update/delete — backed by new server-side gRPC + domain operations.

**Architecture:** New gRPC RPCs on `ReportServ` (`GetReport`, `UpdateReport`, `AddReportEntry`, `UpdateReportEntry`, `DeleteReportEntry`) backed by new functions in the `internal/reports` domain package, surfaced through `slowmo/client` `…Ctx` wrappers, and registered as nine MCP tools in a new `internal/mcpserver/reports.go` that mirrors the existing `amounts.go`. No DB migration: `report_entries` already has per-row UUIDs, an `order` column, and the needed constraints.

**Tech Stack:** Go 1.26, protobuf/gRPC (`just generate`), pgx v5 with `pgx.NamedArgs` (`@param` placeholders), `modelcontextprotocol/go-sdk`, `slog`. Lint: `just lint` (golangci-lint + nilaway). Tests: `just test` (unit) and `just test-integration` (gated by `//go:build integrationTest`, needs a live Postgres from `just dev` and `SLOWMONSTER_TEST_DATABASE_URL`).

**Conventions (do not violate):**
- Every function takes `ctx context.Context` first and passes it down.
- Every returned error is checked and wrapped with `fmt.Errorf("...: %w", err)`.
- Domain sentinels compared with `errors.Is`; new exported sentinels only if needed.
- `*.pb.go` is generated — never hand-edit; run `just generate` after `.proto` edits.
- Reports are addressed per-user by **name**; lines by **entry UUID**.
- Run `just format` before each commit; `just lint` must pass.

**Working directory:** `/home/matt/repos/slowmonster/trees/mcp-report-admin` (branch `mcp-report-admin`). All paths below are relative to it.

---

## File Structure

| File | Responsibility | Action |
|---|---|---|
| `api/report.proto` | RPC + message definitions | Modify |
| `api/report.pb.go`, `api/report_grpc.pb.go` | generated | Regenerate |
| `api/report_handler.go` | thin gRPC handlers, proto↔domain conversion | Modify |
| `internal/reports/report.go` | domain CRUD on reports + entries | Modify |
| `slowmo/client/reports.go` | gRPC client `…Ctx` wrappers | Modify |
| `internal/mcpserver/reports.go` | MCP DTOs, inputs, handlers, registration | Create |
| `internal/mcpserver/register.go` | central tool registration | Modify |
| `internal/mcpserver/export_test.go` | expose internals for tests | Modify |
| `internal/reports/report_admin_integration_test.go` | domain integration tests | Create |
| `internal/mcpserver/reports_test.go` | MCP unit tests | Create |

---

## Task 1: Add report admin RPCs and messages to the proto

**Files:**
- Modify: `api/report.proto`
- Regenerate: `api/report.pb.go`, `api/report_grpc.pb.go`

- [ ] **Step 1: Add the new RPCs to the `ReportServ` service**

In `api/report.proto`, replace the `service ReportServ { ... }` block (lines 5-10) with:

```protobuf
service ReportServ {
  rpc CreateReport(CreateReportRequest) returns (Report) {}
  rpc ListReports(ListReportsRequest) returns (Reports) {}
  rpc GetReport(GetReportRequest) returns (Report) {}
  rpc UpdateReport(UpdateReportRequest) returns (Report) {}
  rpc DeleteReport(DeleteReportRequest) returns (DeleteReportResponse) {}
  rpc RunReports(RunReportsRequest) returns (ExecutedReports) {}
  rpc AddReportEntry(AddReportEntryRequest) returns (ReportEntry) {}
  rpc UpdateReportEntry(UpdateReportEntryRequest) returns (ReportEntry) {}
  rpc DeleteReportEntry(DeleteReportEntryRequest) returns (DeleteReportEntryResponse) {}
}
```

- [ ] **Step 2: Add the new request/response messages**

In `api/report.proto`, immediately after the `DeleteReportResponse` message (line 23), add:

```protobuf
message GetReportRequest {
  string name = 1;
}

message UpdateReportRequest {
  string name = 1;
  string new_name = 2;
}

message AddReportEntryRequest {
  string report_name = 1;
  ReportEntry entry = 2;  // entry.id is ignored on input; server assigns it
}

message UpdateReportEntryRequest {
  string id = 1;
  optional string ticket_id = 2;
  optional string metric = 3;
  optional string style = 4;
  optional int32 period_weeks = 5;
  optional double goal = 6;
}

message DeleteReportEntryRequest {
  string id = 1;
}

message DeleteReportEntryResponse {}
```

- [ ] **Step 3: Regenerate protobuf code**

Run: `just generate`
Expected: regenerates `api/report.pb.go` and `api/report_grpc.pb.go` with the new messages/methods; no errors. If `protoc` plugins aren't on PATH, run inside `nix-shell` per the repo tooling.

- [ ] **Step 4: Verify it compiles**

Run: `go build ./api/...`
Expected: success. The hand-written `report_handler.go` still compiles because the `Server` already embeds `UnimplementedReportServServer`, so the new methods are stubbed until Task 6.

- [ ] **Step 5: Commit**

```bash
just format
git add api/report.proto api/report.pb.go api/report_grpc.pb.go
git commit -m "feat(api): add report admin RPCs and messages to proto"
```

---

## Task 2: Domain — `Rename`

**Files:**
- Modify: `internal/reports/report.go`
- Test: `internal/reports/report_admin_integration_test.go` (create)

- [ ] **Step 1: Write the failing integration test**

Create `internal/reports/report_admin_integration_test.go`:

```go
//go:build integrationTest

package reports_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
	"git.sr.ht/~mr_mattr/slowmonster/internal/reports"
	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// setupDB connects database.Pool to the dev DB named by
// SLOWMONSTER_TEST_DATABASE_URL. The DB must already have migrations applied
// (just dev runs them).
func setupDB(ctx context.Context, t *testing.T) {
	t.Helper()

	dsn := os.Getenv("SLOWMONSTER_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("SLOWMONSTER_TEST_DATABASE_URL not set; skipping DB integration test")
	}

	if err := database.SetPoolFromURL(ctx, dsn); err != nil {
		t.Fatalf("connecting to test db: %v", err)
	}
}

// makeReport creates a ticket and a one-entry report owned by a fresh user,
// returning the userID, the ticketID, and the report.
func makeReport(ctx context.Context, t *testing.T, name string) (uuid.UUID, uuid.UUID, *reports.Report) {
	t.Helper()

	userID := uuid.New()

	tk, err := tickets.CreateTicket(ctx, userID, &tickets.Ticket{Description: "rep ticket"})
	if err != nil {
		t.Fatalf("create ticket: %v", err)
	}

	rep, err := reports.Create(ctx, userID, name, []reports.Entry{{
		TicketID: tk.ID, Metric: "time", Style: "total", PeriodWeeks: 1, Goal: 5,
	}})
	if err != nil {
		t.Fatalf("create report: %v", err)
	}

	return userID, tk.ID, rep
}

func TestRename(t *testing.T) {
	ctx := context.Background()
	setupDB(ctx, t)

	userID, _, _ := makeReport(ctx, t, "rename-src")

	got, err := reports.Rename(ctx, userID, "rename-src", "rename-dst")
	if err != nil {
		t.Fatalf("rename: %v", err)
	}

	if got.Name != "rename-dst" {
		t.Errorf("name: got %q want %q", got.Name, "rename-dst")
	}

	if len(got.Entries) != 1 {
		t.Errorf("entries: got %d want 1", len(got.Entries))
	}

	if _, err := reports.GetByName(ctx, userID, "rename-src"); !errors.Is(err, reports.ErrNotFound) {
		t.Errorf("old name still resolves: %v", err)
	}
}

func TestRenameNotFound(t *testing.T) {
	ctx := context.Background()
	setupDB(ctx, t)

	if _, err := reports.Rename(ctx, uuid.New(), "nope", "also-nope"); !errors.Is(err, reports.ErrNotFound) {
		t.Errorf("got %v want ErrNotFound", err)
	}
}

func TestRenameDuplicate(t *testing.T) {
	ctx := context.Background()
	setupDB(ctx, t)

	userID, tk, _ := makeReport(ctx, t, "rename-dup-a")

	if _, err := reports.Create(ctx, userID, "rename-dup-b", []reports.Entry{{
		TicketID: tk, Metric: "time", Style: "total", PeriodWeeks: 1, Goal: 5,
	}}); err != nil {
		t.Fatalf("create second report: %v", err)
	}

	if _, err := reports.Rename(ctx, userID, "rename-dup-a", "rename-dup-b"); !errors.Is(err, reports.ErrDuplicateName) {
		t.Errorf("got %v want ErrDuplicateName", err)
	}
}

func TestRenameInvalidName(t *testing.T) {
	ctx := context.Background()
	setupDB(ctx, t)

	userID, _, _ := makeReport(ctx, t, "rename-bad-src")

	if _, err := reports.Rename(ctx, userID, "rename-bad-src", "Bad Name"); !errors.Is(err, reports.ErrInvalidName) {
		t.Errorf("got %v want ErrInvalidName", err)
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `just test-integration -run 'TestRename' ./internal/reports/...`
Expected: compile failure — `reports.Rename` undefined.

- [ ] **Step 3: Implement `Rename`**

Append to `internal/reports/report.go`:

```go
// Rename changes a report's name for the given user. Validates the new name,
// maps a unique-name conflict to ErrDuplicateName, and returns the renamed
// report with its entries loaded. Returns ErrNotFound if no report matched.
func Rename(ctx context.Context, userID uuid.UUID, oldName, newName string) (*Report, error) {
	if err := ValidateName(newName); err != nil {
		return nil, err
	}

	row := database.Pool.QueryRow(ctx,
		`UPDATE reports SET name = @new_name
		WHERE user_id = @user_id AND name = @old_name
		RETURNING id, user_id, name, created_at, updated_at`,
		pgx.NamedArgs{"user_id": userID, "old_name": oldName, "new_name": newName})

	var r Report
	if err := row.Scan(&r.ID, &r.UserID, &r.Name, &r.CreatedAt, &r.UpdatedAt); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == uniqueViolationCode {
			return nil, fmt.Errorf("%w: %q", ErrDuplicateName, newName)
		}

		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: %q", ErrNotFound, oldName)
		}

		return nil, fmt.Errorf("renaming report: %w", err)
	}

	entries, err := entriesForReport(ctx, r.ID)
	if err != nil {
		return nil, err
	}

	r.Entries = entries

	return &r, nil
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `just dev` (in another shell, leave running), then
`SLOWMONSTER_TEST_DATABASE_URL=postgres://slowmonster:slowmonster@localhost:5432/slowmonster?sslmode=disable just test-integration -run 'TestRename' ./internal/reports/...`
Expected: PASS (all four `TestRename*` cases).

- [ ] **Step 5: Commit**

```bash
just format
git add internal/reports/report.go internal/reports/report_admin_integration_test.go
git commit -m "feat(reports): add Rename domain function"
```

---

## Task 3: Domain — `AddEntry`

**Files:**
- Modify: `internal/reports/report.go`
- Test: `internal/reports/report_admin_integration_test.go`

- [ ] **Step 1: Write the failing test**

Append to `internal/reports/report_admin_integration_test.go`:

```go
func TestAddEntry(t *testing.T) {
	ctx := context.Background()
	setupDB(ctx, t)

	userID, _, _ := makeReport(ctx, t, "add-entry")

	tk2, err := tickets.CreateTicket(ctx, userID, &tickets.Ticket{Description: "second ticket"})
	if err != nil {
		t.Fatalf("create ticket: %v", err)
	}

	got, err := reports.AddEntry(ctx, userID, "add-entry", reports.Entry{
		TicketID: tk2.ID, Metric: "amount", Style: "average", PeriodWeeks: 4, Goal: 10,
	})
	if err != nil {
		t.Fatalf("add entry: %v", err)
	}

	if got.ID == (uuid.UUID{}) {
		t.Error("expected server-assigned entry id")
	}

	// New line appends after the existing one (order strictly greater).
	rep, err := reports.GetByName(ctx, userID, "add-entry")
	if err != nil {
		t.Fatalf("get report: %v", err)
	}

	if len(rep.Entries) != 2 {
		t.Fatalf("entries: got %d want 2", len(rep.Entries))
	}

	if rep.Entries[1].Order <= rep.Entries[0].Order {
		t.Errorf("new entry order %v not greater than %v", rep.Entries[1].Order, rep.Entries[0].Order)
	}
}

func TestAddEntryReportNotFound(t *testing.T) {
	ctx := context.Background()
	setupDB(ctx, t)

	userID, tk, _ := makeReport(ctx, t, "add-entry-missing-anchor")

	if _, err := reports.AddEntry(ctx, userID, "no-such-report", reports.Entry{
		TicketID: tk, Metric: "time", Style: "total", PeriodWeeks: 1, Goal: 1,
	}); !errors.Is(err, reports.ErrNotFound) {
		t.Errorf("got %v want ErrNotFound", err)
	}
}

func TestAddEntryTicketNotOwned(t *testing.T) {
	ctx := context.Background()
	setupDB(ctx, t)

	userID, _, _ := makeReport(ctx, t, "add-entry-bad-ticket")

	if _, err := reports.AddEntry(ctx, userID, "add-entry-bad-ticket", reports.Entry{
		TicketID: uuid.New(), Metric: "time", Style: "total", PeriodWeeks: 1, Goal: 1,
	}); !errors.Is(err, reports.ErrTicketNotOwned) {
		t.Errorf("got %v want ErrTicketNotOwned", err)
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `just test-integration -run 'TestAddEntry' ./internal/reports/...`
Expected: compile failure — `reports.AddEntry` undefined.

- [ ] **Step 3: Implement `AddEntry`**

Append to `internal/reports/report.go`. The caller (gRPC handler) is responsible for validating metric/style/period (same contract as `Create`); this function enforces report existence + ticket ownership and assigns the next `order`.

```go
// AddEntry appends a new entry to an existing report owned by userID. The
// caller must have validated e.Metric, e.Style, e.PeriodWeeks. Ticket
// ownership is enforced here. The new entry is ordered after all existing
// entries. e.ID and e.Order on input are ignored; the server assigns them.
// Returns ErrNotFound if the report does not exist, ErrTicketNotOwned if the
// ticket is not owned by userID.
func AddEntry(ctx context.Context, userID uuid.UUID, reportName string, e Entry) (*Entry, error) {
	if err := checkTicketOwnership(ctx, userID, []Entry{e}); err != nil {
		return nil, err
	}

	tx, err := database.Pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}

	defer func() {
		if rbErr := tx.Rollback(ctx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			slog.WarnContext(ctx, "reports: rollback failed", "error", rbErr)
		}
	}()

	var reportID uuid.UUID
	if err = tx.QueryRow(ctx,
		`SELECT id FROM reports WHERE user_id = @user_id AND name = @name`,
		pgx.NamedArgs{"user_id": userID, "name": reportName}).Scan(&reportID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: %q", ErrNotFound, reportName)
		}

		return nil, fmt.Errorf("looking up report: %w", err)
	}

	var nextOrder float64
	if err = tx.QueryRow(ctx,
		`SELECT COALESCE(MAX("order"), -1) + 1 FROM report_entries WHERE report_id = @report_id`,
		pgx.NamedArgs{"report_id": reportID}).Scan(&nextOrder); err != nil {
		return nil, fmt.Errorf("computing next order: %w", err)
	}

	entryID := uuid.Must(uuid.NewV7())

	row := tx.QueryRow(ctx,
		`INSERT INTO report_entries (id, report_id, ticket_id, "order", metric, style, period_weeks, goal)
		VALUES (@id, @report_id, @ticket_id, @order, @metric, @style, @period_weeks, @goal)
		RETURNING id, report_id, ticket_id, "order", metric, style, period_weeks, goal, created_at, updated_at`,
		pgx.NamedArgs{
			"id": entryID, "report_id": reportID, "ticket_id": e.TicketID, "order": nextOrder,
			"metric": e.Metric, "style": e.Style, "period_weeks": e.PeriodWeeks, "goal": e.Goal,
		})

	var inserted Entry
	if err = row.Scan(&inserted.ID, &inserted.ReportID, &inserted.TicketID, &inserted.Order,
		&inserted.Metric, &inserted.Style, &inserted.PeriodWeeks, &inserted.Goal,
		&inserted.CreatedAt, &inserted.UpdatedAt); err != nil {
		return nil, fmt.Errorf("inserting entry: %w", err)
	}

	if err = tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}

	return &inserted, nil
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `SLOWMONSTER_TEST_DATABASE_URL=... just test-integration -run 'TestAddEntry' ./internal/reports/...`
Expected: PASS (all three cases).

- [ ] **Step 5: Commit**

```bash
just format
git add internal/reports/report.go internal/reports/report_admin_integration_test.go
git commit -m "feat(reports): add AddEntry domain function"
```

---

## Task 4: Domain — `UpdateEntry` and `EntryPatch`

**Files:**
- Modify: `internal/reports/report.go`
- Test: `internal/reports/report_admin_integration_test.go`

- [ ] **Step 1: Write the failing test**

Append to `internal/reports/report_admin_integration_test.go`:

```go
func TestUpdateEntry(t *testing.T) {
	ctx := context.Background()
	setupDB(ctx, t)

	userID, _, rep := makeReport(ctx, t, "update-entry")
	entryID := rep.Entries[0].ID

	newGoal := 42.0
	newStyle := "average"

	got, err := reports.UpdateEntry(ctx, userID, entryID, reports.EntryPatch{
		Goal:  &newGoal,
		Style: &newStyle,
	})
	if err != nil {
		t.Fatalf("update entry: %v", err)
	}

	if got.Goal != newGoal {
		t.Errorf("goal: got %v want %v", got.Goal, newGoal)
	}

	if got.Style != newStyle {
		t.Errorf("style: got %q want %q", got.Style, newStyle)
	}

	// Unspecified fields are unchanged.
	if got.Metric != "time" {
		t.Errorf("metric changed unexpectedly: %q", got.Metric)
	}
}

func TestUpdateEntryNotOwned(t *testing.T) {
	ctx := context.Background()
	setupDB(ctx, t)

	_, _, rep := makeReport(ctx, t, "update-entry-not-owned")
	goal := 1.0

	if _, err := reports.UpdateEntry(ctx, uuid.New(), rep.Entries[0].ID, reports.EntryPatch{Goal: &goal}); !errors.Is(err, reports.ErrNotFound) {
		t.Errorf("got %v want ErrNotFound", err)
	}
}

func TestUpdateEntryInvalidMetric(t *testing.T) {
	ctx := context.Background()
	setupDB(ctx, t)

	userID, _, rep := makeReport(ctx, t, "update-entry-bad-metric")
	bad := "bogus"

	if _, err := reports.UpdateEntry(ctx, userID, rep.Entries[0].ID, reports.EntryPatch{Metric: &bad}); !errors.Is(err, reports.ErrInvalidMetric) {
		t.Errorf("got %v want ErrInvalidMetric", err)
	}
}

func TestUpdateEntryTicketNotOwned(t *testing.T) {
	ctx := context.Background()
	setupDB(ctx, t)

	userID, _, rep := makeReport(ctx, t, "update-entry-bad-ticket")
	other := uuid.New()

	if _, err := reports.UpdateEntry(ctx, userID, rep.Entries[0].ID, reports.EntryPatch{TicketID: &other}); !errors.Is(err, reports.ErrTicketNotOwned) {
		t.Errorf("got %v want ErrTicketNotOwned", err)
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `just test-integration -run 'TestUpdateEntry' ./internal/reports/...`
Expected: compile failure — `reports.EntryPatch` / `reports.UpdateEntry` undefined.

- [ ] **Step 3: Implement `EntryPatch` and `UpdateEntry`**

Append to `internal/reports/report.go`:

```go
// EntryPatch is a partial update to a report entry. Nil fields are left
// unchanged. TicketID, if set, must reference a ticket owned by the user.
type EntryPatch struct {
	TicketID    *uuid.UUID
	Metric      *string
	Style       *string
	PeriodWeeks *int32
	Goal        *float64
}

// UpdateEntry applies a partial update to a single report entry, scoped to
// userID via the entry's parent report. Validates any changed metric/style/
// period_weeks and re-checks ticket ownership only when TicketID changes.
// Returns ErrNotFound if the entry is not owned by userID.
func UpdateEntry(ctx context.Context, userID, entryID uuid.UUID, p EntryPatch) (*Entry, error) {
	if p.Metric != nil {
		if err := ValidateMetric(*p.Metric); err != nil {
			return nil, err
		}
	}

	if p.Style != nil {
		if err := ValidateStyle(*p.Style); err != nil {
			return nil, err
		}
	}

	if p.PeriodWeeks != nil {
		if err := ValidatePeriodWeeks(*p.PeriodWeeks); err != nil {
			return nil, err
		}
	}

	if p.TicketID != nil {
		if err := checkTicketOwnership(ctx, userID, []Entry{{TicketID: *p.TicketID}}); err != nil {
			return nil, err
		}
	}

	row := database.Pool.QueryRow(ctx,
		`UPDATE report_entries e SET
			ticket_id    = COALESCE(@ticket_id, e.ticket_id),
			metric       = COALESCE(@metric, e.metric),
			style        = COALESCE(@style, e.style),
			period_weeks = COALESCE(@period_weeks, e.period_weeks),
			goal         = COALESCE(@goal, e.goal)
		FROM reports r
		WHERE e.id = @id AND e.report_id = r.id AND r.user_id = @user_id
		RETURNING e.id, e.report_id, e.ticket_id, e."order", e.metric, e.style, e.period_weeks, e.goal, e.created_at, e.updated_at`,
		pgx.NamedArgs{
			"id": entryID, "user_id": userID,
			"ticket_id": p.TicketID, "metric": p.Metric, "style": p.Style,
			"period_weeks": p.PeriodWeeks, "goal": p.Goal,
		})

	var updated Entry
	if err := row.Scan(&updated.ID, &updated.ReportID, &updated.TicketID, &updated.Order,
		&updated.Metric, &updated.Style, &updated.PeriodWeeks, &updated.Goal,
		&updated.CreatedAt, &updated.UpdatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: entry %s", ErrNotFound, entryID)
		}

		return nil, fmt.Errorf("updating entry: %w", err)
	}

	return &updated, nil
}
```

Note: the `COALESCE(@param, col)` pattern relies on pgx encoding a nil `*T` named arg as SQL NULL, so unset fields fall through to the existing column value. Typed nil pointers (`*uuid.UUID`, `*string`, `*int32`, `*float64`) encode correctly.

- [ ] **Step 4: Run the test to verify it passes**

Run: `SLOWMONSTER_TEST_DATABASE_URL=... just test-integration -run 'TestUpdateEntry' ./internal/reports/...`
Expected: PASS (all four cases).

- [ ] **Step 5: Commit**

```bash
just format
git add internal/reports/report.go internal/reports/report_admin_integration_test.go
git commit -m "feat(reports): add UpdateEntry domain function with EntryPatch"
```

---

## Task 5: Domain — `DeleteEntry`

**Files:**
- Modify: `internal/reports/report.go`
- Test: `internal/reports/report_admin_integration_test.go`

- [ ] **Step 1: Write the failing test**

Append to `internal/reports/report_admin_integration_test.go`:

```go
func TestDeleteEntry(t *testing.T) {
	ctx := context.Background()
	setupDB(ctx, t)

	userID, _, rep := makeReport(ctx, t, "delete-entry")

	if err := reports.DeleteEntry(ctx, userID, rep.Entries[0].ID); err != nil {
		t.Fatalf("delete entry: %v", err)
	}

	// Deleting the last line is allowed; the report remains, now empty.
	got, err := reports.GetByName(ctx, userID, "delete-entry")
	if err != nil {
		t.Fatalf("get report: %v", err)
	}

	if len(got.Entries) != 0 {
		t.Errorf("entries: got %d want 0", len(got.Entries))
	}
}

func TestDeleteEntryNotOwned(t *testing.T) {
	ctx := context.Background()
	setupDB(ctx, t)

	_, _, rep := makeReport(ctx, t, "delete-entry-not-owned")

	if err := reports.DeleteEntry(ctx, uuid.New(), rep.Entries[0].ID); !errors.Is(err, reports.ErrNotFound) {
		t.Errorf("got %v want ErrNotFound", err)
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `just test-integration -run 'TestDeleteEntry' ./internal/reports/...`
Expected: compile failure — `reports.DeleteEntry` undefined.

- [ ] **Step 3: Implement `DeleteEntry`**

Append to `internal/reports/report.go`:

```go
// DeleteEntry removes a single report entry scoped to userID via its parent
// report. Deleting the last entry of a report is permitted. Returns
// ErrNotFound if the entry is not owned by userID.
func DeleteEntry(ctx context.Context, userID, entryID uuid.UUID) error {
	cmd, err := database.Pool.Exec(ctx,
		`DELETE FROM report_entries e
		USING reports r
		WHERE e.id = @id AND e.report_id = r.id AND r.user_id = @user_id`,
		pgx.NamedArgs{"id": entryID, "user_id": userID})
	if err != nil {
		return fmt.Errorf("deleting entry: %w", err)
	}

	if cmd.RowsAffected() == 0 {
		return fmt.Errorf("%w: entry %s", ErrNotFound, entryID)
	}

	return nil
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `SLOWMONSTER_TEST_DATABASE_URL=... just test-integration -run 'TestDeleteEntry' ./internal/reports/...`
Expected: PASS (both cases).

- [ ] **Step 5: Commit**

```bash
just format
git add internal/reports/report.go internal/reports/report_admin_integration_test.go
git commit -m "feat(reports): add DeleteEntry domain function"
```

---

## Task 6: gRPC handlers for the new RPCs

**Files:**
- Modify: `api/report_handler.go`

No new automated test here: the existing report handlers have no unit tests (handlers are thin and exercised via the MCP/integration paths). Verification is `go build` + `go vet` + the end-to-end run in Task 9.

- [ ] **Step 1: Add the `entryToProto` helper**

In `api/report_handler.go`, after `reportToProto` (ends line 160), add:

```go
func entryToProto(e *reports.Entry) *ReportEntry {
	return &ReportEntry{
		Id:          e.ID.String(),
		TicketId:    e.TicketID.String(),
		Metric:      e.Metric,
		Style:       e.Style,
		PeriodWeeks: e.PeriodWeeks,
		Goal:        e.Goal,
	}
}
```

- [ ] **Step 2: Implement `GetReport` and `UpdateReport` handlers**

In `api/report_handler.go`, after the `RunReports` method (ends line 111), add:

```go
// GetReport returns a single report by name for the calling user.
func (s *Server) GetReport(ctx context.Context, req *GetReportRequest) (*Report, error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting user ID: %w", err)
	}

	rep, err := reports.GetByName(ctx, userID, req.GetName())
	if err != nil {
		if errors.Is(err, reports.ErrNotFound) {
			return nil, status.Errorf(codes.NotFound, "%v", err)
		}

		return nil, fmt.Errorf("getting report: %w", err)
	}

	return reportToProto(rep), nil
}

// UpdateReport renames a report for the calling user.
func (s *Server) UpdateReport(ctx context.Context, req *UpdateReportRequest) (*Report, error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting user ID: %w", err)
	}

	rep, err := reports.Rename(ctx, userID, req.GetName(), req.GetNewName())
	if err != nil {
		switch {
		case errors.Is(err, reports.ErrNotFound):
			return nil, status.Errorf(codes.NotFound, "%v", err)
		case errors.Is(err, reports.ErrInvalidName):
			return nil, status.Errorf(codes.InvalidArgument, "%v", err)
		case errors.Is(err, reports.ErrDuplicateName):
			return nil, status.Errorf(codes.AlreadyExists, "%v", err)
		}

		return nil, fmt.Errorf("renaming report: %w", err)
	}

	return reportToProto(rep), nil
}
```

- [ ] **Step 3: Implement the entry handlers**

Append the entry handlers to `api/report_handler.go`:

```go
// AddReportEntry appends a new entry to an existing report.
func (s *Server) AddReportEntry(ctx context.Context, req *AddReportEntryRequest) (*ReportEntry, error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting user ID: %w", err)
	}

	entry, err := protoEntryToInternal(req.GetEntry())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "%v", err)
	}

	added, err := reports.AddEntry(ctx, userID, req.GetReportName(), entry)
	if err != nil {
		switch {
		case errors.Is(err, reports.ErrNotFound):
			return nil, status.Errorf(codes.NotFound, "%v", err)
		case errors.Is(err, reports.ErrTicketNotOwned):
			return nil, status.Errorf(codes.InvalidArgument, "%v", err)
		}

		return nil, fmt.Errorf("adding entry: %w", err)
	}

	return entryToProto(added), nil
}

// UpdateReportEntry applies a partial update to a single report entry.
func (s *Server) UpdateReportEntry(ctx context.Context, req *UpdateReportEntryRequest) (*ReportEntry, error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting user ID: %w", err)
	}

	entryID, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "parsing entry id: %v", err)
	}

	patch := reports.EntryPatch{
		Metric:      req.Metric,
		Style:       req.Style,
		PeriodWeeks: req.PeriodWeeks,
		Goal:        req.Goal,
	}

	if req.TicketId != nil {
		ticketID, errParse := uuid.Parse(req.GetTicketId())
		if errParse != nil {
			return nil, status.Errorf(codes.InvalidArgument, "parsing ticket id: %v", errParse)
		}

		patch.TicketID = &ticketID
	}

	updated, err := reports.UpdateEntry(ctx, userID, entryID, patch)
	if err != nil {
		switch {
		case errors.Is(err, reports.ErrNotFound):
			return nil, status.Errorf(codes.NotFound, "%v", err)
		case errors.Is(err, reports.ErrTicketNotOwned),
			errors.Is(err, reports.ErrInvalidMetric),
			errors.Is(err, reports.ErrInvalidStyle),
			errors.Is(err, reports.ErrInvalidPeriodWeeks):
			return nil, status.Errorf(codes.InvalidArgument, "%v", err)
		}

		return nil, fmt.Errorf("updating entry: %w", err)
	}

	return entryToProto(updated), nil
}

// DeleteReportEntry removes a single report entry by id.
func (s *Server) DeleteReportEntry(ctx context.Context, req *DeleteReportEntryRequest) (*DeleteReportEntryResponse, error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting user ID: %w", err)
	}

	entryID, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "parsing entry id: %v", err)
	}

	if err := reports.DeleteEntry(ctx, userID, entryID); err != nil {
		if errors.Is(err, reports.ErrNotFound) {
			return nil, status.Errorf(codes.NotFound, "%v", err)
		}

		return nil, fmt.Errorf("deleting entry: %w", err)
	}

	return &DeleteReportEntryResponse{}, nil
}
```

`req.Metric`, `req.Style`, `req.PeriodWeeks`, `req.Goal` are already `*string`/`*int32`/`*double` because the proto fields are `optional` — they map directly onto `EntryPatch`'s pointer fields.

- [ ] **Step 4: Verify build and vet**

Run: `go build ./api/... && go vet ./api/...`
Expected: success.

- [ ] **Step 5: Commit**

```bash
just format
git add api/report_handler.go
git commit -m "feat(api): implement report admin gRPC handlers"
```

---

## Task 7: Client `…Ctx` wrappers

**Files:**
- Modify: `slowmo/client/reports.go`

- [ ] **Step 1: Add context-aware session methods**

Append to `slowmo/client/reports.go`:

```go
// GetReportCtx fetches a single report by name, honoring ctx.
func (s *Session) GetReportCtx(ctx context.Context, name string) (*api.Report, error) {
	r, err := s.reports.GetReport(ctx, &api.GetReportRequest{Name: name})
	if err != nil {
		return nil, fmt.Errorf("calling GetReport: %w", err)
	}

	return r, nil
}

// ListReportsCtx returns all of the caller's reports, honoring ctx.
func (s *Session) ListReportsCtx(ctx context.Context) ([]*api.Report, error) {
	resp, err := s.reports.ListReports(ctx, &api.ListReportsRequest{})
	if err != nil {
		return nil, fmt.Errorf("calling ListReports: %w", err)
	}

	return resp.GetReports(), nil
}

// CreateReportCtx creates a new report definition, honoring ctx.
func (s *Session) CreateReportCtx(ctx context.Context, name string, entries []*api.ReportEntry) (*api.Report, error) {
	r, err := s.reports.CreateReport(ctx, &api.CreateReportRequest{Name: name, Entries: entries})
	if err != nil {
		return nil, fmt.Errorf("calling CreateReport: %w", err)
	}

	return r, nil
}

// UpdateReportCtx renames a report, honoring ctx.
func (s *Session) UpdateReportCtx(ctx context.Context, name, newName string) (*api.Report, error) {
	r, err := s.reports.UpdateReport(ctx, &api.UpdateReportRequest{Name: name, NewName: newName})
	if err != nil {
		return nil, fmt.Errorf("calling UpdateReport: %w", err)
	}

	return r, nil
}

// DeleteReportCtx deletes a report by name, honoring ctx.
func (s *Session) DeleteReportCtx(ctx context.Context, name string) error {
	if _, err := s.reports.DeleteReport(ctx, &api.DeleteReportRequest{Name: name}); err != nil {
		return fmt.Errorf("calling DeleteReport: %w", err)
	}

	return nil
}

// RunReportsCtx executes all of the caller's reports, honoring ctx.
func (s *Session) RunReportsCtx(ctx context.Context) ([]*api.ExecutedReport, error) {
	resp, err := s.reports.RunReports(ctx, &api.RunReportsRequest{})
	if err != nil {
		return nil, fmt.Errorf("calling RunReports: %w", err)
	}

	return resp.GetReports(), nil
}

// AddReportEntryCtx appends an entry to a report, honoring ctx.
func (s *Session) AddReportEntryCtx(ctx context.Context, reportName string, e *api.ReportEntry) (*api.ReportEntry, error) {
	out, err := s.reports.AddReportEntry(ctx, &api.AddReportEntryRequest{ReportName: reportName, Entry: e})
	if err != nil {
		return nil, fmt.Errorf("calling AddReportEntry: %w", err)
	}

	return out, nil
}

// UpdateReportEntryCtx applies a partial update to a report entry, honoring ctx.
func (s *Session) UpdateReportEntryCtx(ctx context.Context, req *api.UpdateReportEntryRequest) (*api.ReportEntry, error) {
	out, err := s.reports.UpdateReportEntry(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("calling UpdateReportEntry: %w", err)
	}

	return out, nil
}

// DeleteReportEntryCtx removes a report entry by id, honoring ctx.
func (s *Session) DeleteReportEntryCtx(ctx context.Context, id string) error {
	if _, err := s.reports.DeleteReportEntry(ctx, &api.DeleteReportEntryRequest{Id: id}); err != nil {
		return fmt.Errorf("calling DeleteReportEntry: %w", err)
	}

	return nil
}
```

- [ ] **Step 2: Verify build**

Run: `go build ./slowmo/...`
Expected: success.

- [ ] **Step 3: Commit**

```bash
just format
git add slowmo/client/reports.go
git commit -m "feat(client): add ctx-aware report session wrappers"
```

---

## Task 8: MCP report tools

**Files:**
- Create: `internal/mcpserver/reports.go`
- Modify: `internal/mcpserver/register.go`
- Modify: `internal/mcpserver/export_test.go`
- Test: `internal/mcpserver/reports_test.go` (create)

- [ ] **Step 1: Create `internal/mcpserver/reports.go`**

```go
package mcpserver

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

// ReportLineDTO is the MCP-side shape of a report entry ("line").
type ReportLineDTO struct {
	ID          string  `json:"id"`
	TicketID    string  `json:"ticket_id"`
	Metric      string  `json:"metric"`
	Style       string  `json:"style"`
	PeriodWeeks int32   `json:"period_weeks"`
	Goal        float64 `json:"goal"`
}

// ReportDTO is the MCP-side shape of a report definition.
type ReportDTO struct {
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Lines []ReportLineDTO `json:"lines"`
}

// ExecutedLineDTO is one evaluated line in a run result.
type ExecutedLineDTO struct {
	TicketID          string  `json:"ticket_id"`
	TicketDescription string  `json:"ticket_description"`
	Metric            string  `json:"metric"`
	Style             string  `json:"style"`
	PeriodWeeks       int32   `json:"period_weeks"`
	Goal              float64 `json:"goal"`
	Value             float64 `json:"value"`
}

// ExecutedReportDTO is a report's run result.
type ExecutedReportDTO struct {
	Name        string            `json:"name"`
	GeneratedAt string            `json:"generated_at"`
	Lines       []ExecutedLineDTO `json:"lines"`
}

func lineToDTO(e *api.ReportEntry) ReportLineDTO {
	return ReportLineDTO{
		ID: e.GetId(), TicketID: e.GetTicketId(), Metric: e.GetMetric(),
		Style: e.GetStyle(), PeriodWeeks: e.GetPeriodWeeks(), Goal: e.GetGoal(),
	}
}

func reportToDTO(r *api.Report) ReportDTO {
	out := ReportDTO{ID: r.GetId(), Name: r.GetName(), Lines: make([]ReportLineDTO, 0, len(r.GetEntries()))}
	for _, e := range r.GetEntries() {
		out.Lines = append(out.Lines, lineToDTO(e))
	}

	return out
}

func executedToDTO(e *api.ExecutedReport) ExecutedReportDTO {
	out := ExecutedReportDTO{Name: e.GetName(), GeneratedAt: formatUnixNano(e.GetGeneratedAt()), Lines: make([]ExecutedLineDTO, 0, len(e.GetEntries()))}
	for _, en := range e.GetEntries() {
		out.Lines = append(out.Lines, ExecutedLineDTO{
			TicketID: en.GetTicketId(), TicketDescription: en.GetTicketDescription(),
			Metric: en.GetMetric(), Style: en.GetStyle(), PeriodWeeks: en.GetPeriodWeeks(),
			Goal: en.GetGoal(), Value: en.GetValue(),
		})
	}

	return out
}

// --- inputs / outputs ---

// ReportLineInput is a line in create_report / add_report_line.
type ReportLineInput struct {
	TicketID    string  `json:"ticket_id"`
	Metric      string  `json:"metric"`
	Style       string  `json:"style"`
	PeriodWeeks int32   `json:"period_weeks"`
	Goal        float64 `json:"goal"`
}

func (l ReportLineInput) toProto() *api.ReportEntry {
	return &api.ReportEntry{
		TicketId: l.TicketID, Metric: l.Metric, Style: l.Style,
		PeriodWeeks: l.PeriodWeeks, Goal: l.Goal,
	}
}

// ListReportsInput is the input for list_reports.
type ListReportsInput struct{}

// ListReportsOutput is the output for list_reports.
type ListReportsOutput struct {
	Reports []ReportDTO `json:"reports"`
}

// GetReportInput is the input for get_report.
type GetReportInput struct {
	Name string `json:"name"`
}

// GetReportOutput is the output for get_report.
type GetReportOutput struct {
	Report ReportDTO `json:"report"`
}

// RunReportsInput is the input for run_reports.
type RunReportsInput struct{}

// RunReportsOutput is the output for run_reports.
type RunReportsOutput struct {
	Reports []ExecutedReportDTO `json:"reports"`
}

// CreateReportInput is the input for create_report.
type CreateReportInput struct {
	Name  string            `json:"name"`
	Lines []ReportLineInput `json:"lines"`
}

// CreateReportOutput is the output for create_report.
type CreateReportOutput struct {
	Report ReportDTO `json:"report"`
}

// UpdateReportInput is the input for update_report.
type UpdateReportInput struct {
	Name    string `json:"name"`
	NewName string `json:"new_name"`
}

// UpdateReportOutput is the output for update_report.
type UpdateReportOutput struct {
	Report ReportDTO `json:"report"`
}

// DeleteReportInput is the input for delete_report.
type DeleteReportInput struct {
	Name string `json:"name"`
}

// DeleteReportOutput is the output for delete_report.
type DeleteReportOutput struct {
	OK bool `json:"ok"`
}

// AddReportLineInput is the input for add_report_line.
type AddReportLineInput struct {
	ReportName string  `json:"report_name"`
	TicketID   string  `json:"ticket_id"`
	Metric     string  `json:"metric"`
	Style      string  `json:"style"`
	PeriodWeeks int32  `json:"period_weeks"`
	Goal       float64 `json:"goal"`
}

// AddReportLineOutput is the output for add_report_line.
type AddReportLineOutput struct {
	Line ReportLineDTO `json:"line"`
}

// UpdateReportLineInput is the input for update_report_line. Optional fields
// are pointers so omission means "leave unchanged".
type UpdateReportLineInput struct {
	ID          string   `json:"id"`
	TicketID    *string  `json:"ticket_id,omitempty"`
	Metric      *string  `json:"metric,omitempty"`
	Style       *string  `json:"style,omitempty"`
	PeriodWeeks *int32   `json:"period_weeks,omitempty"`
	Goal        *float64 `json:"goal,omitempty"`
}

// UpdateReportLineOutput is the output for update_report_line.
type UpdateReportLineOutput struct {
	Line ReportLineDTO `json:"line"`
}

// DeleteReportLineInput is the input for delete_report_line.
type DeleteReportLineInput struct {
	ID string `json:"id"`
}

// DeleteReportLineOutput is the output for delete_report_line.
type DeleteReportLineOutput struct {
	OK bool `json:"ok"`
}

func registerReportTools(s *mcp.Server, getSession getSessionFunc) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_reports",
		Description: "List all report definitions for the user (name + lines).",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, listReportsHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_report",
		Description: "Get a single report definition by name, including its lines and their ids.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, getReportHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "run_reports",
		Description: "Execute all of the user's reports and return their evaluated values.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, runReportsHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "create_report",
		Description: "Create a report. name must match ^[a-z0-9][a-z0-9-]*$. Each line: ticket_id, metric (time|amount), style (total|average), period_weeks (>0), goal.",
	}, createReportHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "update_report",
		Description: "Rename a report. new_name must match ^[a-z0-9][a-z0-9-]*$.",
	}, updateReportHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "delete_report",
		Description: "Delete a report and all its lines.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: new(true)},
	}, deleteReportHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "add_report_line",
		Description: "Append a line to an existing report. metric (time|amount), style (total|average), period_weeks (>0).",
	}, addReportLineHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "update_report_line",
		Description: "Partial update of a report line by id. Only provided fields change.",
	}, updateReportLineHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "delete_report_line",
		Description: "Delete a single report line by id.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: new(true)},
	}, deleteReportLineHandler(getSession))
}

func listReportsHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, ListReportsInput) (*mcp.CallToolResult, ListReportsOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, _ ListReportsInput) (*mcp.CallToolResult, ListReportsOutput, error) {
		if err := requireScope(ctx, "slowmo.read"); err != nil {
			return nil, ListReportsOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, ListReportsOutput{}, internalErr(err)
		}

		reps, err := sess.ListReportsCtx(ctx)
		if err != nil {
			return nil, ListReportsOutput{}, GRPCStatusToMCPError(err)
		}

		out := ListReportsOutput{Reports: make([]ReportDTO, 0, len(reps))}
		for _, r := range reps {
			out.Reports = append(out.Reports, reportToDTO(r))
		}

		return summaryResult(fmt.Sprintf("%d reports", len(out.Reports))), out, nil
	}
}

func getReportHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, GetReportInput) (*mcp.CallToolResult, GetReportOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in GetReportInput) (*mcp.CallToolResult, GetReportOutput, error) {
		if err := requireScope(ctx, "slowmo.read"); err != nil {
			return nil, GetReportOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, GetReportOutput{}, internalErr(err)
		}

		r, err := sess.GetReportCtx(ctx, in.Name)
		if err != nil {
			return nil, GetReportOutput{}, GRPCStatusToMCPError(err)
		}

		dto := reportToDTO(r)

		return summaryResult(fmt.Sprintf("%s (%d lines)", dto.Name, len(dto.Lines))), GetReportOutput{Report: dto}, nil
	}
}

func runReportsHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, RunReportsInput) (*mcp.CallToolResult, RunReportsOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, _ RunReportsInput) (*mcp.CallToolResult, RunReportsOutput, error) {
		if err := requireScope(ctx, "slowmo.read"); err != nil {
			return nil, RunReportsOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, RunReportsOutput{}, internalErr(err)
		}

		executed, err := sess.RunReportsCtx(ctx)
		if err != nil {
			return nil, RunReportsOutput{}, GRPCStatusToMCPError(err)
		}

		out := RunReportsOutput{Reports: make([]ExecutedReportDTO, 0, len(executed))}
		for _, e := range executed {
			out.Reports = append(out.Reports, executedToDTO(e))
		}

		return summaryResult(fmt.Sprintf("ran %d reports", len(out.Reports))), out, nil
	}
}

func createReportHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, CreateReportInput) (*mcp.CallToolResult, CreateReportOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in CreateReportInput) (*mcp.CallToolResult, CreateReportOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, CreateReportOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, CreateReportOutput{}, internalErr(err)
		}

		entries := make([]*api.ReportEntry, 0, len(in.Lines))
		for _, l := range in.Lines {
			entries = append(entries, l.toProto())
		}

		r, err := sess.CreateReportCtx(ctx, in.Name, entries)
		if err != nil {
			return nil, CreateReportOutput{}, GRPCStatusToMCPError(err)
		}

		return summaryResult(fmt.Sprintf("created %s", in.Name)), CreateReportOutput{Report: reportToDTO(r)}, nil
	}
}

func updateReportHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, UpdateReportInput) (*mcp.CallToolResult, UpdateReportOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in UpdateReportInput) (*mcp.CallToolResult, UpdateReportOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, UpdateReportOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, UpdateReportOutput{}, internalErr(err)
		}

		r, err := sess.UpdateReportCtx(ctx, in.Name, in.NewName)
		if err != nil {
			return nil, UpdateReportOutput{}, GRPCStatusToMCPError(err)
		}

		return summaryResult(fmt.Sprintf("renamed to %s", in.NewName)), UpdateReportOutput{Report: reportToDTO(r)}, nil
	}
}

func deleteReportHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, DeleteReportInput) (*mcp.CallToolResult, DeleteReportOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in DeleteReportInput) (*mcp.CallToolResult, DeleteReportOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, DeleteReportOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, DeleteReportOutput{}, internalErr(err)
		}

		if err := sess.DeleteReportCtx(ctx, in.Name); err != nil {
			return nil, DeleteReportOutput{}, GRPCStatusToMCPError(err)
		}

		return summaryResult("deleted"), DeleteReportOutput{OK: true}, nil
	}
}

func addReportLineHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, AddReportLineInput) (*mcp.CallToolResult, AddReportLineOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in AddReportLineInput) (*mcp.CallToolResult, AddReportLineOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, AddReportLineOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, AddReportLineOutput{}, internalErr(err)
		}

		entry := &api.ReportEntry{
			TicketId: in.TicketID, Metric: in.Metric, Style: in.Style,
			PeriodWeeks: in.PeriodWeeks, Goal: in.Goal,
		}

		out, err := sess.AddReportEntryCtx(ctx, in.ReportName, entry)
		if err != nil {
			return nil, AddReportLineOutput{}, GRPCStatusToMCPError(err)
		}

		return summaryResult("added line"), AddReportLineOutput{Line: lineToDTO(out)}, nil
	}
}

func updateReportLineHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, UpdateReportLineInput) (*mcp.CallToolResult, UpdateReportLineOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in UpdateReportLineInput) (*mcp.CallToolResult, UpdateReportLineOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, UpdateReportLineOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, UpdateReportLineOutput{}, internalErr(err)
		}

		req := &api.UpdateReportEntryRequest{
			Id: in.ID, TicketId: in.TicketID, Metric: in.Metric,
			Style: in.Style, PeriodWeeks: in.PeriodWeeks, Goal: in.Goal,
		}

		out, err := sess.UpdateReportEntryCtx(ctx, req)
		if err != nil {
			return nil, UpdateReportLineOutput{}, GRPCStatusToMCPError(err)
		}

		return summaryResult("updated line"), UpdateReportLineOutput{Line: lineToDTO(out)}, nil
	}
}

func deleteReportLineHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, DeleteReportLineInput) (*mcp.CallToolResult, DeleteReportLineOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in DeleteReportLineInput) (*mcp.CallToolResult, DeleteReportLineOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, DeleteReportLineOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, DeleteReportLineOutput{}, internalErr(err)
		}

		if err := sess.DeleteReportEntryCtx(ctx, in.ID); err != nil {
			return nil, DeleteReportLineOutput{}, GRPCStatusToMCPError(err)
		}

		return summaryResult("deleted line"), DeleteReportLineOutput{OK: true}, nil
	}
}
```

- [ ] **Step 2: Register the tools**

In `internal/mcpserver/register.go`, add `registerReportTools(s, getSession)` to `RegisterAll`, after the amount tools:

```go
func RegisterAll(s *mcp.Server, getSession func(ctx context.Context) (*client.Session, error)) {
	registerUserTools(s, getSession)
	registerTicketTools(s, getSession)
	registerTimeTools(s, getSession)
	registerAmountTools(s, getSession)
	registerReportTools(s, getSession)
}
```

- [ ] **Step 3: Expose internals for tests**

Append to `internal/mcpserver/export_test.go`:

```go
// RegisterReportTools exposes registerReportTools for external tests.
func RegisterReportTools(s *mcp.Server, getSession getSessionFunc) {
	registerReportTools(s, getSession)
}

// ReportToDTO exposes reportToDTO for external tests.
func ReportToDTO(r *api.Report) ReportDTO { return reportToDTO(r) }
```

- [ ] **Step 4: Write the MCP unit test**

Create `internal/mcpserver/reports_test.go`:

```go
package mcpserver_test

import (
	"context"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/internal/mcpserver"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
)

// TestRegisterReportTools_SchemaGen ensures the report tools register without
// the go-sdk panicking during input/output schema generation.
func TestRegisterReportTools_SchemaGen(t *testing.T) {
	t.Parallel()

	s := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "v0"}, nil)
	getSession := func(context.Context) (*client.Session, error) { return &client.Session{}, nil }
	mcpserver.RegisterReportTools(s, getSession) // panics if a schema fails to generate
}

func TestReportToDTO(t *testing.T) {
	t.Parallel()

	r := &api.Report{
		Id:   "rep-1",
		Name: "exercise",
		Entries: []*api.ReportEntry{
			{Id: "e1", TicketId: "tk1", Metric: "time", Style: "total", PeriodWeeks: 1, Goal: 5},
			{Id: "e2", TicketId: "tk2", Metric: "amount", Style: "average", PeriodWeeks: 4, Goal: 10},
		},
	}

	dto := mcpserver.ReportToDTO(r)

	if dto.Name != "exercise" || dto.ID != "rep-1" {
		t.Fatalf("unexpected header: %+v", dto)
	}

	if len(dto.Lines) != 2 {
		t.Fatalf("lines: got %d want 2", len(dto.Lines))
	}

	if dto.Lines[1].TicketID != "tk2" || dto.Lines[1].Metric != "amount" || dto.Lines[1].PeriodWeeks != 4 {
		t.Errorf("second line mismatch: %+v", dto.Lines[1])
	}
}
```

- [ ] **Step 5: Run the unit test to verify it passes**

Run: `just test ./internal/mcpserver/...`
Expected: PASS, including `TestRegisterReportTools_SchemaGen` and `TestReportToDTO`.

- [ ] **Step 6: Commit**

```bash
just format
git add internal/mcpserver/reports.go internal/mcpserver/register.go internal/mcpserver/export_test.go internal/mcpserver/reports_test.go
git commit -m "feat(mcp): add report admin tools"
```

---

## Task 9: Full verification

**Files:** none (verification only)

- [ ] **Step 1: Build everything**

Run: `go build ./...`
Expected: success.

- [ ] **Step 2: Lint**

Run: `just lint`
Expected: clean (golangci-lint + nilaway). If the parallel report handlers trip the `dupl` linter (as amounts/times do), add the same `//nolint:dupl // parallel per-resource handler` comment used in `amounts.go`, then re-run.

- [ ] **Step 3: Unit tests**

Run: `just test`
Expected: PASS across the repo.

- [ ] **Step 4: Integration tests**

In one shell: `just dev` (Postgres + migrate + server). In another:
`SLOWMONSTER_TEST_DATABASE_URL=postgres://slowmonster:slowmonster@localhost:5432/slowmonster?sslmode=disable just test-integration ./internal/reports/...`
Expected: PASS for all `TestRename*`, `TestAddEntry*`, `TestUpdateEntry*`, `TestDeleteEntry*`.

- [ ] **Step 5: Manual MCP smoke (optional but recommended)**

With the stack up, exercise the new tools end-to-end through the MCP server (e.g. via the `verify`/`run` flow or an MCP client): `create_report` → `add_report_line` → `get_report` (confirm the new line + its id) → `update_report_line` → `update_report` (rename) → `delete_report_line` → `delete_report`. Confirm each tool's text Content block carries the data (per the Claude.ai Content-block convention).

- [ ] **Step 6: Final commit (if any lint/format fixups were made)**

```bash
just format
git add -A
git commit -m "chore: lint/format fixups for report admin tools"
```

---

## Self-Review Notes

- **Spec coverage:** every tool in the spec's operation table maps to a task — `get_report`/`update_report`/`add`/`update`/`delete` line → Tasks 2-8; reorder is correctly absent (out of scope). All five layers (proto, domain, gRPC, client, MCP) are covered.
- **Type consistency:** `EntryPatch` (Task 4) field names/types match the gRPC handler's construction (Task 6) and proto `optional` getters; `ReportEntry`/`Report`/`UpdateReportEntryRequest` field names match the proto in Task 1; client `…Ctx` signatures (Task 7) match their MCP call sites (Task 8).
- **Behavior decisions** from the spec are enforced: append at `max(order)+1` (Task 3), partial update with ticket re-check (Task 4), last-line deletion allowed (Task 5).
- **No placeholders.**
