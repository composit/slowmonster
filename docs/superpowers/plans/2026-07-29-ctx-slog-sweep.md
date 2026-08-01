# Context Threading + slog.XContext Sweep Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make every I/O-performing function accept `ctx context.Context` as its first parameter and convert every request-path `slog.X(...)` call to `slog.XContext(ctx, ...)`, collapsing the `slowmo/client` dual `Foo()`/`FooCtx()` API into a single ctx-first API.

**Architecture:** Three sequential tasks, each leaving the tree compiling, tested, linted, and committed. Task 1 makes the legacy `slowmo/client` methods ctx-first (keeping `FooCtx` as thin delegating wrappers so `internal/mcpserver` keeps compiling) and threads ctx through every `slowmo/*` caller. Task 2 deletes the wrappers and renames the `internal/mcpserver` call sites. Task 3 sweeps `web/` and `internal/timezones` (plus `web.NewServer` and `internal/invoice`) for the remaining plain `slog.X` calls and missing ctx params.

**Tech Stack:** Go 1.26, gRPC, cobra (`cmd.Context()`), bubbletea, `log/slog`. Worktree: `/home/matt/repos/slowmonster/trees/ctx-slog-sweep` (branch `ctx-slog-sweep`).

**Verification commands (used by every task):**
- Build: `go build ./...`
- Test: `just test` (runs `go test -race ./...`)
- Lint: `just lint` (golangci-lint + nilaway)
- Format: `just format` (gofumpt + goimports)

This is a behavior-preserving refactor; the existing test suite is the safety net (baseline: all packages pass). No new tests are required, but existing tests/fakes MUST be updated to the new signatures — never deleted or skipped.

**Out of scope (legitimate omissions — do NOT touch):** HTTP handler signatures (`w http.ResponseWriter, r *http.Request` is the idiom; they get ctx via `r.Context()`), gRPC streaming handlers (ctx via stream), pure converters/parsers with no I/O or logging, cobra command constructors (`newXxxCmd()`), `template.FuncMap` builders, `client.Session.GetTokenFile()` (pure getter).

---

### Task 1: ctx-first client API + thread ctx through slowmo/* callers

**Files:**
- Modify: `slowmo/client/tickets.go`, `slowmo/client/amounts.go`, `slowmo/client/times.go`, `slowmo/client/auth.go`, `slowmo/client/login.go`, `slowmo/client/user.go`, `slowmo/client/invoice.go`, `slowmo/client/reports.go`
- Modify: every caller in `slowmo/tickets/`, `slowmo/auth/`, `slowmo/sync/`, `slowmo/cmd/`, `slowmo/tui/`, `slowmo/invoice/`, `slowmo/reports/`, `slowmo/picker/`, `slowmo/browser/` (find with the greps in Step 2)
- Modify: all `*_test.go` fakes implementing the client interfaces in those packages

- [ ] **Step 1: Rewrite the client package to a ctx-first API with deprecated `Ctx` wrappers**

For every legacy no-ctx method, add `ctx context.Context` as the first parameter and use it in the gRPC call (replacing `context.Background()`). Where a `FooCtx` variant already exists, the legacy method adopts the `FooCtx` **body** (which is the better implementation: proto-merge writeback, richer returns), and `FooCtx` becomes a one-line deprecated wrapper delegating to `Foo`. The wrappers exist only so `internal/mcpserver` compiles until Task 2 — mark each `// Deprecated: use Foo.`

New signatures (the complete list — update the corresponding `XxxClient` interface declarations in the same files to match):

```go
// tickets.go — TicketClient interface lists the first five
func (s *Session) GetTickets(ctx context.Context) ([]*api.Ticket, error)
func (s *Session) CreateTicket(ctx context.Context, t *api.Ticket) (*api.Ticket, error) // adopts CreateTicketCtx body: returns server ticket
func (s *Session) UpdateTicket(ctx context.Context, t *api.Ticket) (*api.Ticket, error) // adopts UpdateTicketCtx body
func (s *Session) DeleteTicket(ctx context.Context, t *api.Ticket) error                // adopts DeleteTicketCtx body: returns ErrDeleteTicketUnimplemented
func (s *Session) ReorderTickets(ctx context.Context, orders []TicketOrder, clearIDs []string) error
func (s *Session) SearchTickets(ctx context.Context, query string, limit int) ([]*api.Ticket, error) // renamed from SearchTicketsCtx; add deprecated SearchTicketsCtx wrapper

// amounts.go — AmountClient interface lists all four
func (s *Session) GetAmounts(ctx context.Context, q *api.AmountQuery) ([]*api.Amount, error)
func (s *Session) CreateAmount(ctx context.Context, a *api.Amount) error // adopts CreateAmountCtx body (proto.Reset/Merge writeback)
func (s *Session) UpdateAmount(ctx context.Context, a *api.Amount) error // adopts UpdateAmountCtx body
func (s *Session) DeleteAmount(ctx context.Context, a *api.Amount) error

// times.go — TimeClient interface lists all four
func (s *Session) GetTimes(ctx context.Context, q *api.TimeQuery) ([]*api.Time, error)
func (s *Session) CreateTime(ctx context.Context, t *api.Time) error // adopts CreateTimeCtx body
func (s *Session) UpdateTime(ctx context.Context, t *api.Time) error // adopts UpdateTimeCtx body
func (s *Session) DeleteTime(ctx context.Context, t *api.Time) error

// auth.go — AuthClient interface lists all four
func (s *Session) Whoami(ctx context.Context) (*api.WhoamiResponse, error)
func (s *Session) ListTokens(ctx context.Context) (*api.ListTokensResponse, error)
func (s *Session) RevokeToken(ctx context.Context, req *api.RevokeTokenRequest) error
func (s *Session) RevokeCurrentToken(ctx context.Context) error

// login.go — SessionClient interface
func (s *Session) Login(ctx context.Context, l *api.Login) (*api.Session, error)

// user.go — UserClient interface (GetCurrentUser already ctx-first, unchanged)
func (s *Session) Signup(ctx context.Context, u *api.User) (*api.User, error)

// invoice.go — InvoiceClient interface
func (s *Session) GenerateInvoice(ctx context.Context, ticketID string, year, month int32) (*api.Invoice, error)

// reports.go — ReportClient interface lists CreateReport/ListReports/DeleteReport/RunReports
func (s *Session) CreateReport(ctx context.Context, name string, entries []*api.ReportEntry) (*api.Report, error)
func (s *Session) ListReports(ctx context.Context) ([]*api.Report, error)
func (s *Session) DeleteReport(ctx context.Context, name string) error
func (s *Session) RunReports(ctx context.Context) ([]*api.ExecutedReport, error)
func (s *Session) GetReport(ctx context.Context, name string) (*api.Report, error)                                      // renamed from GetReportCtx
func (s *Session) UpdateReport(ctx context.Context, name, newName string) (*api.Report, error)                          // renamed from UpdateReportCtx
func (s *Session) AddReportEntry(ctx context.Context, reportName string, e *api.ReportEntry) (*api.ReportEntry, error)  // renamed from AddReportEntryCtx
func (s *Session) UpdateReportEntry(ctx context.Context, req *api.UpdateReportEntryRequest) (*api.ReportEntry, error)   // renamed from UpdateReportEntryCtx
func (s *Session) DeleteReportEntry(ctx context.Context, id string) error                                               // renamed from DeleteReportEntryCtx
```

Every `FooCtx` name that exists today must still exist after this step as a deprecated wrapper, e.g.:

```go
// GetTicketsCtx is a deprecated alias for GetTickets.
//
// Deprecated: use GetTickets.
func (s *Session) GetTicketsCtx(ctx context.Context) ([]*api.Ticket, error) {
	return s.GetTickets(ctx)
}
```

Also in `slowmo/client/tickets.go`: the two `slog.DebugContext(context.Background(), ...)` calls in `CreateTicket`/`UpdateTicket` — the adopted Ctx bodies don't log; if you keep the debug logs, use the real `ctx`, never `context.Background()`.

- [ ] **Step 2: Thread ctx through every slowmo/* caller**

Find the worklist by compiling — `go build ./... 2>&1 | head -50` — and with:

```
grep -rn "\.GetTickets()\|\.GetAmounts(\|\.GetTimes(\|\.CreateTicket(\|\.UpdateTicket(\|\.ReorderTickets(\|\.CreateAmount(\|\.UpdateAmount(\|\.DeleteAmount(\|\.CreateTime(\|\.UpdateTime(\|\.DeleteTime(\|\.Whoami()\|\.ListTokens()\|\.RevokeToken(\|\.RevokeCurrentToken()\|\.Login(\|\.Signup(\|\.GenerateInvoice(\|\.CreateReport(\|\.ListReports()\|\.DeleteReport(\|\.RunReports()" slowmo
```

Rules, in order of preference for the ctx source:
1. Inside a cobra `RunE`/`PersistentPostRunE`: use `cmd.Context()`.
2. Inside a package function (`slowmo/tickets`, `slowmo/auth`, `slowmo/sync`, `slowmo/invoice`, `slowmo/reports`, `slowmo/picker`, `slowmo/browser`): add `ctx context.Context` as the **first** parameter and thread it down; update that function's callers recursively (they bottom out in `slowmo/cmd` where `cmd.Context()` is available, or in the TUI — see Step 3).
3. Never introduce a new `context.Background()`/`context.TODO()` outside `main`, tests, or the TUI model constructor's caller.

Exported signatures that change as a result (the ripple set — not exhaustive, follow the compiler, but these are known):

```go
// slowmo/sync
func Pull(ctx context.Context, c PullClient, loc *time.Location, dataDirOverride string) error
func Push(ctx context.Context, c PushClient, yamlPath string, loc *time.Location, dataDirOverride string) error
// + every unexported helper in pull.go/push.go that calls the client gains a leading ctx

// slowmo/auth
func Login(ctx context.Context, c client.SessionClient, ui ui.Interactor, username, password string) error   // keep existing param names; only prepend ctx
func Signup(ctx context.Context, ...) error
func Logout(ctx context.Context, ...) error

// slowmo/tickets — prepend ctx to every function that takes a client interface, e.g.
func ReorderTickets(ctx context.Context, c client.TicketClient, ui ui.Interactor) error
// same treatment: ticket.go, time.go, amount.go, notes.go, child_order.go,
// edit_ticket.go, edit_times.go, edit_amounts.go, reorder.go
```

Adapt legacy call sites whose method now returns richer values, e.g. `if err := c.CreateTicket(&t); err != nil` becomes `if _, err := c.CreateTicket(ctx, &t); err != nil`.

While editing `slowmo/sync/pull.go`, `slowmo/sync/push.go`, and `slowmo/auth/logout.go`, convert every plain `slog.Info`/`slog.Warn` to `slog.InfoContext(ctx, ...)`/`slog.WarnContext(ctx, ...)` — ctx is now in scope in all of them (pull.go lines 53, 154, 229, 235, 316, 318, 386, 391, 412, 434, 441, 488; push.go lines 161, 322, 436, 490, 515, 583, 597; logout.go line 17 — line numbers from the pre-edit files).

- [ ] **Step 3: Thread ctx into the TUI**

`slowmo/tui/tui.go`: bubbletea's `Update` loop has no ctx parameter, so the model carries the program's ctx (standard bubbletea practice for I/O commands):

```go
type Model struct {
	ctx    context.Context //nolint:containedctx // bubbletea's Update loop has no ctx param; the model carries the program context
	client Client
	// ... existing fields unchanged
}

// NewModel creates a new TUI model with the given tickets.
// client and ui can be nil for testing display logic only.
func NewModel(ctx context.Context, ts []*api.Ticket, c Client, u ui.Interactor) Model {
	return Model{
		ctx:     ctx,
		tickets: ts,
		client:  c,
		ui:      u,
	}
}
```

Use `m.ctx` at the two client call sites (`m.client.GetTickets(m.ctx)` in the refresh command, `m.client.CreateTime(m.ctx, &tm)` in the start-time command). Update `slowmo/cmd/root.go` `runRootTUI` to pass `cmd.Context()` to both `app.Client.GetTickets(...)` and `tui.NewModel(...)`, and update `slowmo/tui/*_test.go` callers of `NewModel` (pass `t.Context()` if available in this Go version's tests — otherwise `context.Background()` is acceptable in tests).

If the nolint directive above trips the linter differently (e.g. `containedctx` not enabled), keep the field anyway and match whatever suppression the config wants; the field is the deliberate design.

- [ ] **Step 4: Update test fakes**

Compile the test packages to find fakes implementing `TicketClient`, `TimeClient`, `AmountClient`, `AuthClient`, `SessionClient`, `ReportClient`, `InvoiceClient`, `PullClient`, `PushClient`, `tui.Client`:

```
go vet ./slowmo/... 2>&1 | head -40
```

Prepend `ctx context.Context` (or `_ context.Context` when unused) to each fake method; adjust return shapes for `CreateTicket`/`UpdateTicket` fakes to `(*api.Ticket, error)` (returning the input ticket and nil is a faithful fake). Update test call sites to pass `context.Background()` (or `t.Context()`).

- [ ] **Step 5: Verify**

Run: `go build ./... && just test`
Expected: build succeeds; all packages `ok` (same set as baseline).

Run: `just format && just lint`
Expected: no diff-breaking issues; fix any findings (unused `context` imports are the common one).

- [ ] **Step 6: Commit**

```bash
git add -A
git commit -m "refactor(slowmo): thread context through client API and all callers"
```

---

### Task 2: remove deprecated Ctx wrappers; rename mcpserver call sites

**Files:**
- Modify: `slowmo/client/tickets.go`, `slowmo/client/amounts.go`, `slowmo/client/times.go`, `slowmo/client/reports.go` (delete wrappers)
- Modify: `internal/mcpserver/tickets.go`, `internal/mcpserver/amounts.go`, `internal/mcpserver/times.go`, `internal/mcpserver/reports.go` (+ any `internal/mcpserver/*_test.go` that names a `FooCtx` method)

- [ ] **Step 1: Delete every deprecated `FooCtx` wrapper from `slowmo/client`**

After deletion the package must contain no method whose name ends in `Ctx`. Verify: `grep -rn "Ctx(" slowmo/client/*.go | grep -v "_test"` returns only `context.Context` parameter declarations (i.e. no method names ending in `Ctx`).

- [ ] **Step 2: Rename mcpserver call sites**

Mechanical rename — every `sess.FooCtx(ctx, ...)` becomes `sess.Foo(ctx, ...)`. The full set of names: `GetTicketsCtx`, `SearchTicketsCtx`, `CreateTicketCtx`, `UpdateTicketCtx`, `DeleteTicketCtx`, `ReorderTicketsCtx`, `GetAmountsCtx`, `CreateAmountCtx`, `UpdateAmountCtx`, `DeleteAmountCtx`, `GetTimesCtx`, `CreateTimeCtx`, `UpdateTimeCtx`, `DeleteTimeCtx`, `GetReportCtx`, `ListReportsCtx`, `CreateReportCtx`, `UpdateReportCtx`, `DeleteReportCtx`, `RunReportsCtx`, `AddReportEntryCtx`, `UpdateReportEntryCtx`, `DeleteReportEntryCtx`. Arguments are unchanged (they already pass ctx first). Sweep `internal/mcpserver/*_test.go` for the same names.

Verify no stragglers anywhere: `grep -rn "[A-Za-z]Ctx(" --include="*.go" . | grep -v "_test" | grep -v "context.Context"` → no method-call matches.

- [ ] **Step 3: Verify**

Run: `go build ./... && just test`
Expected: all packages `ok`.

Run: `just format && just lint`
Expected: clean.

- [ ] **Step 4: Commit**

```bash
git add -A
git commit -m "refactor(client): collapse FooCtx variants into ctx-first methods"
```

---

### Task 3: slog.XContext + ctx params in web/, internal/timezones, internal/invoice

**Files:**
- Modify: `internal/timezones/timezones.go`
- Modify: `internal/invoice/invoice.go` (caller of `timezones.Load`)
- Modify: `web/middleware.go`, `web/handlers.go`, `web/passkeys.go`, `web/oauth_register.go`, `web/oauth_token.go`, `web/server.go`
- Modify: `cmd/server/` (caller of `web.NewServer`)
- Modify: any `*_test.go` calling the changed signatures

- [ ] **Step 1: `timezones.Load` gains ctx**

```go
// Load returns the *time.Location for an IANA name. nil, empty, or unknown
// names fall back to time.UTC. Unknown names are logged at WARN.
func Load(ctx context.Context, name *string) *time.Location {
	if name == nil || *name == "" {
		return time.UTC
	}

	loc, err := time.LoadLocation(*name)
	if err != nil {
		slog.WarnContext(ctx, "unknown timezone, falling back to UTC", "name", *name, "error", err)

		return time.UTC
	}

	return loc
}
```

`Validate` is pure (no logging, no I/O) — leave it alone. Update callers: `web/middleware.go:69` passes `r.Context()`; `internal/invoice/invoice.go:78` passes the `ctx` already in scope in that function (it has one — check the enclosing signature; if it genuinely lacks ctx, prepend it and follow the compiler up to its callers, which are ctx-carrying api/web handlers). Update `internal/timezones/*_test.go` and any other test callers with `context.Background()`.

- [ ] **Step 2: web helpers gain ctx; handlers pass `r.Context()`**

New signatures (prepend ctx; bodies unchanged except `slog.X(...)` → `slog.XContext(ctx, ...)`):

```go
// web/handlers.go
func (h *handlers) renderWithLoc(ctx context.Context, w http.ResponseWriter, name string, data pageData, loc *time.Location, isSet bool)
func (h *handlers) serverError(ctx context.Context, w http.ResponseWriter, action string, err error)

// web/oauth_register.go
func writeOAuthError(ctx context.Context, w http.ResponseWriter, status int, code, desc string)

// web/oauth_token.go
func writeTokenResponse(ctx context.Context, w http.ResponseWriter, resp tokenResponse)

// web/passkeys.go
func writeJSON(ctx context.Context, w http.ResponseWriter, body any)
```

Every call site is inside an HTTP handler (or a helper that itself gains ctx by the same rule) — pass `r.Context()`. If `renderWithLoc` is called by a plain `render` helper, prepend ctx there too and continue up until reaching a function that has `r`.

Remaining direct conversions where ctx/r is already in scope (pre-edit line numbers):
- `web/middleware.go:44, 63` → `slog.WarnContext(r.Context(), ...)` / `slog.ErrorContext(r.Context(), ...)`
- `web/middleware.go:163` (requestLogger) → `slog.InfoContext(r.Context(), "http request", ...)`
- `web/handlers.go:173` (login failure) → `slog.WarnContext(r.Context(), ...)`
- `web/handlers.go:882` (loading running timers — enclosing func already has ctx) → `slog.WarnContext(ctx, ...)`; keep the existing `//nolint:gosec` comment attached
- `web/handlers.go:1246` (healthz) → rename the unused `_ *http.Request` param to `r` and use `slog.ErrorContext(r.Context(), ...)`

- [ ] **Step 3: `web.NewServer` gains ctx**

```go
func NewServer(ctx context.Context, port int, cfg Config) (*http.Server, error)
```

Its one `slog.Info("HTTP server configured", "port", port)` becomes `slog.InfoContext(ctx, ...)`. Update the caller in `cmd/server/` — it runs under an errgroup/signal context; pass the ctx already in scope there (follow the compiler; do not create a new `context.Background()` outside `main`). Update `web/*_test.go` callers with `t.Context()` or `context.Background()`.

- [ ] **Step 4: Full-tree sweep check**

Verify no plain request-path calls remain:

```
grep -rn "slog\.\(Info\|Warn\|Error\|Debug\)(" --include="*.go" api web slowmo internal cmd | grep -v "_test.go"
```

Expected: zero hits, or only hits in `cmd/*/main.go`-adjacent startup code that genuinely has no ctx (document any survivor in the commit message; there should be none — `cmd/server` has a ctx).

- [ ] **Step 5: Verify**

Run: `go build ./... && just test`
Expected: all packages `ok`.

Run: `just format && just lint`
Expected: clean.

- [ ] **Step 6: Commit**

```bash
git add -A
git commit -m "refactor(web): pass context to slog and thread ctx through web/timezones helpers"
```

---

## Final acceptance (run after Task 3)

1. `just test` — all packages pass.
2. `just lint` — clean.
3. `grep -rn "context.Background()" --include="*.go" api web slowmo internal | grep -v "_test.go"` — only pre-existing hits outside the refactored paths (none newly introduced by this work; `slowmo/client` must have zero).
4. `grep -rn "slog\.\(Info\|Warn\|Error\|Debug\)(" --include="*.go" api web slowmo internal cmd | grep -v "_test.go"` — zero hits.
