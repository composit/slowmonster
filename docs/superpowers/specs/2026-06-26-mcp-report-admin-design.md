# Report administration in the MCP server — design

Status: draft for review
Date: 2026-06-26
Branch: `mcp-report-admin`

## Goal

Let an AI client drive report administration through the MCP server, the same
way it already drives tickets, times, and amounts. Today the MCP server exposes
**no** report tools, and the underlying gRPC `ReportServ` only supports
`CreateReport`, `ListReports`, `DeleteReport`, and `RunReports` — there is no way
to read a single report, rename one, or edit its lines after creation.

This work adds the missing server-side operations (proto → domain → gRPC →
client) and then exposes the full report surface as MCP tools.

Out of scope: line reordering. Report lines are always displayed sorted by
percentage-complete at run time, so the stored `order` field needs only to stay
deterministic — there is no user-facing reordering.

## Vocabulary

The schema, proto, and domain layer call them **entries** (`report_entries`
table, `ReportEntry` message, `reports.Entry` struct). Throughout the codebase
that term is kept. The **MCP tool surface** uses **line** (`add_report_line`,
etc.) because that is the user's term and the surface the AI interacts with. The
mapping is 1:1; "line" and "entry" are the same thing.

A report is `{ name, entries[] }`. Each entry is
`{ id, ticket_id, metric (time|amount), style (total|average), period_weeks (>0), goal, order }`.
Reports are identified per-user by **name** (unique, `^[a-z0-9][a-z0-9-]*$`).
Entries are identified by **UUID**.

## 1. Operation set

Existing server-side ops, newly exposed via MCP:

| MCP tool | gRPC | Kind |
|---|---|---|
| `list_reports` | `ListReports` (exists) | read |
| `run_reports` | `RunReports` (exists) | read/execute |
| `create_report` | `CreateReport` (exists) | write |
| `delete_report` | `DeleteReport` (exists) | write (destructive) |

New, built this change:

| MCP tool | gRPC (new) | Domain (new unless noted) | Kind |
|---|---|---|---|
| `get_report` | `GetReport` | `GetByName` (exists) | read |
| `update_report` | `UpdateReport` | `Rename` | write |
| `add_report_line` | `AddReportEntry` | `AddEntry` | write |
| `update_report_line` | `UpdateReportEntry` | `UpdateEntry` | write |
| `delete_report_line` | `DeleteReportEntry` | `DeleteEntry` | write (destructive) |

## 2. Layer-by-layer changes

### 2.1 `api/report.proto`

Add to `service ReportServ`:

```protobuf
rpc GetReport(GetReportRequest) returns (Report) {}
rpc UpdateReport(UpdateReportRequest) returns (Report) {}
rpc AddReportEntry(AddReportEntryRequest) returns (ReportEntry) {}
rpc UpdateReportEntry(UpdateReportEntryRequest) returns (ReportEntry) {}
rpc DeleteReportEntry(DeleteReportEntryRequest) returns (DeleteReportEntryResponse) {}
```

New request messages:

- `GetReportRequest { string name = 1; }`
- `UpdateReportRequest { string name = 1; string new_name = 2; }`
- `AddReportEntryRequest { string report_name = 1; ReportEntry entry = 2; }`
  (entry.id ignored on input; server assigns it)
- `UpdateReportEntryRequest` — entry id required, plus optional fields. Because
  proto3 scalars can't distinguish "unset" from "zero", optional mutable fields
  use `optional` (presence) wrappers: `string id = 1; optional string ticket_id;
  optional string metric; optional string style; optional int32 period_weeks;
  optional double goal;`
- `DeleteReportEntryRequest { string id = 1; }` and
  `DeleteReportEntryResponse {}` (matching the existing `DeleteReport` shape).

Regenerate with `just generate` (do not hand-edit `*.pb.go`).

### 2.2 `internal/reports/` domain

New functions, each in its own transaction, each taking `ctx` first and
`userID` for ownership scoping, reusing the existing validators
(`ValidateName/Metric/Style/PeriodWeeks`) and sentinels (`ErrNotFound`,
`ErrTicketNotOwned`, `ErrDuplicateName`, `ErrInvalidName`, …):

- `Rename(ctx, userID, oldName, newName string) (*Report, error)`
  — validates `newName`, updates the row scoped by `(user_id, oldName)`, maps the
  unique-violation to `ErrDuplicateName`, returns the renamed report with entries.
- `AddEntry(ctx, userID uuid.UUID, reportName string, e Entry) (*Entry, error)`
  — resolves the report by `(user_id, name)` (→ `ErrNotFound`), re-validates
  ticket ownership (→ `ErrTicketNotOwned`), inserts with
  `order = COALESCE(MAX("order"),0)+1` within the report, returns the new entry
  with its server-assigned id.
- `UpdateEntry(ctx, userID uuid.UUID, entryID uuid.UUID, p EntryPatch) (*Entry, error)`
  — partial update; loads the entry joined to its report to enforce ownership
  (→ `ErrNotFound` if not owned), re-validates ticket ownership only if
  `ticket_id` changes, validates any changed metric/style/period_weeks.
- `DeleteEntry(ctx, userID uuid.UUID, entryID uuid.UUID) error`
  — ownership-scoped delete; `ErrNotFound` if the entry isn't owned.

`EntryPatch` is a small struct of pointer fields (`*uuid.UUID`, `*string`,
`*int32`, `*float64`) expressing presence, mirroring how the gRPC handler will
translate proto `optional` fields.

`GetByName` already exists and is reused directly by the new `GetReport` handler.

Guardrail: `AddEntry`/`UpdateEntry`/`DeleteEntry` do **not** let a report drop to
zero entries via add/update (only `DeleteEntry` can), but `ErrNoEntries` is a
*create-time* invariant today. Deleting the last line is allowed (a report may
be temporarily empty); this matches `delete_report_line` being a normal op. If
we later want "can't delete last line", it's a one-line guard — flagged here, not
implemented.

### 2.3 `api/report_handler.go`

Thin handlers for each new RPC: extract `userID` via `getUserIDFromContext`,
call the domain function, convert with the existing `protoEntryToInternal` /
`reportToProto` helpers (add an `entryToProto` helper for the single-entry
returns), and map domain sentinels to gRPC `status` codes the same way the
existing report handlers do (`ErrNotFound`→`NotFound`,
`ErrTicketNotOwned`/`ErrInvalid*`→`InvalidArgument`,
`ErrDuplicateName`→`AlreadyExists`).

### 2.4 `slowmo/client/reports.go`

Add context-aware session methods matching the `…Ctx` convention the MCP
handlers use: `GetReportCtx`, `UpdateReportCtx`, `AddReportEntryCtx`,
`UpdateReportEntryCtx`, `DeleteReportEntryCtx`. (The existing context-free
`CreateReport/ListReports/DeleteReport/RunReports` stay; the MCP handlers will
use `…Ctx` variants — add `ListReportsCtx`/`CreateReportCtx`/`DeleteReportCtx`/
`RunReportsCtx` if not already present, following the amounts client.)

### 2.5 `internal/mcpserver/reports.go` (new) + `register.go`

New file modeled exactly on `amounts.go`:

- `ReportDTO` / `ReportLineDTO` with string ids and RFC3339 timestamps.
- Input/Output structs per tool. Mutating tools use pointer fields for optional
  inputs (`update_report_line`), required `id`/`name` as plain strings.
- `registerReportTools(s, getSession)` registering all nine tools with correct
  annotations: `ReadOnlyHint` for `list/get/run`, `DestructiveHint` for
  `delete_report` and `delete_report_line`.
- Each handler: `requireScope` (`slowmo.read` for reads, `slowmo.write` for
  mutations) → `getSession` → call client `…Ctx` → map errors via
  `GRPCStatusToMCPError` → return **both** a human-readable `summaryResult(...)`
  text block (the only thing Claude.ai reads) **and** the structured output.

Add `registerReportTools(s, getSession)` to `RegisterAll` in `register.go`.

## 3. Key behavior decisions

- **Line identity:** update/delete target a line by its entry UUID. `get_report`
  and `add_report_line` return those UUIDs so the model can target them.
- **add_report_line** appends at `max(order)+1`; no explicit ordering is exposed.
- **update_report_line** is a partial update; only provided fields change. Ticket
  ownership is re-checked only when `ticket_id` changes.
- **Report-level ops** (`get/update/delete/create`) address the report by
  **name**; **line ops** address the line by **UUID**.
- **Deleting the last line** is permitted (report may be temporarily empty).

## 4. Testing

- Domain unit/integration tests (`//go:build integrationTest`, live Postgres) for
  `Rename` (incl. duplicate-name), `AddEntry` (order assignment, ticket
  ownership), `UpdateEntry` (partial semantics, ownership, validation),
  `DeleteEntry` (ownership, last-line-allowed).
- gRPC handler tests with a fake authenticator for sentinel→status mapping.
- MCP handler tests mirroring `amounts` tests: scope enforcement, error mapping,
  and that the Content text block carries the data.
- `just lint` (golangci-lint + nilaway) and `just test` / `just test-integration`
  must pass.

## 5. Files touched

| File | Change |
|---|---|
| `api/report.proto` | new RPCs + messages |
| `api/report.pb.go`, `api/report_grpc.pb.go` | regenerated (`just generate`) |
| `api/report_handler.go` | new handlers + `entryToProto` helper |
| `internal/reports/report.go` (+ maybe `entry.go`) | `Rename`, `AddEntry`, `UpdateEntry`, `DeleteEntry`, `EntryPatch` |
| `slowmo/client/reports.go` | new `…Ctx` session methods |
| `internal/mcpserver/reports.go` | new file: DTOs, inputs, handlers, `registerReportTools` |
| `internal/mcpserver/register.go` | call `registerReportTools` |
| tests across `internal/reports`, `api`, `internal/mcpserver` | new coverage |

No new DB migration is required — `report_entries` already has per-row UUIDs,
`order`, and the necessary constraints.
