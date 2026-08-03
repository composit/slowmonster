# `slowmo times` Command Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a `slowmo times` CLI command that lists time entries in descending `started_at` order, defaulting to the past week, with `--since`/`--until` flags to change the range.

**Architecture:** New Cobra command in `slowmo/cmd/` calls a new `tickets.ListTimesRange` function which queries the existing gRPC `GetTimes` endpoint (its `TimeQuery` already supports `started_after`/`started_before` nanosecond bounds), sorts client-side, and renders via the `ui.Interactor`. No proto, server, or database changes.

**Tech Stack:** Go, Cobra CLI, gRPC client wrapper in `slowmo/client/`, tests with stdlib `testing` + `slowmo/testhelper.Returner`.

**Spec:** `docs/superpowers/specs/2026-08-03-list-times-design.md`

**Working directory:** the `list-times` worktree at `/home/matt/repos/slowmonster/trees/list-times`. All paths below are relative to it.

**Repo conventions that lints enforce (golangci-lint config at `~/.config/golangci-lint/golangci-lint.yml`):**
- `paralleltest`: every test function starts with `t.Parallel()`.
- `testpackage`: test files use the `_test` package suffix, OR the internal package with `//nolint:testpackage // tests need access to unexported helpers` on the package line (the `cmd` package does the latter; see `slowmo/cmd/version_test.go:1`).
- `wsl`: blank lines between logical blocks (after `if` blocks, before `return`, etc.) — copy the spacing style of the code shown below exactly; it is written to pass.
- Every function takes `ctx context.Context` first where a context exists, and every error is checked.

---

### Task 1: Shared `parseTime` helper with date-only support

`parseTime` currently lives as a private helper in `slowmo/cmd/edittimes.go:63-74` and only accepts `2006-01-02T15:04:05`. Move it to a new shared file and add a date-only (`2006-01-02` → midnight local) fallback. `edittimes.go` keeps working because everything stays in package `cmd`.

**Files:**
- Create: `slowmo/cmd/timeflags.go`
- Create: `slowmo/cmd/timeflags_test.go`
- Modify: `slowmo/cmd/edittimes.go` (delete the `parseTime` function, lines 63-74, and the now-unused `"time"` import if nothing else in the file uses it — `"fmt"` is still used by nothing else in that file after the move, so remove unused imports until `go build` is clean)

- [ ] **Step 1: Write the failing tests**

Create `slowmo/cmd/timeflags_test.go`:

```go
package cmd //nolint:testpackage // tests need access to unexported helpers

import (
	"strings"
	"testing"
	"time"
)

func TestParseTimeDateTime(t *testing.T) {
	t.Parallel()

	loc := time.FixedZone("test", -5*3600)

	got, err := parseTime("2026-07-30T13:45:10", loc)
	if err != nil {
		t.Fatalf("parseTime() error = %v", err)
	}

	want := time.Date(2026, 7, 30, 13, 45, 10, 0, loc)
	if !got.Equal(want) {
		t.Errorf("parseTime() = %v, want %v", got, want)
	}
}

func TestParseTimeDateOnly(t *testing.T) {
	t.Parallel()

	loc := time.FixedZone("test", -5*3600)

	got, err := parseTime("2026-07-30", loc)
	if err != nil {
		t.Fatalf("parseTime() error = %v", err)
	}

	want := time.Date(2026, 7, 30, 0, 0, 0, 0, loc)
	if !got.Equal(want) {
		t.Errorf("parseTime() = %v, want %v", got, want)
	}
}

func TestParseTimeEmpty(t *testing.T) {
	t.Parallel()

	got, err := parseTime("", time.UTC)
	if err != nil {
		t.Fatalf("parseTime() error = %v", err)
	}

	if !got.IsZero() {
		t.Errorf("parseTime(\"\") = %v, want zero time", got)
	}
}

func TestParseTimeInvalid(t *testing.T) {
	t.Parallel()

	_, err := parseTime("not-a-time", time.UTC)
	if err == nil {
		t.Fatal("parseTime() error = nil, want parse error")
	}

	if !strings.Contains(err.Error(), "failed to parse time") {
		t.Errorf("error %q missing %q", err, "failed to parse time")
	}
}
```

- [ ] **Step 2: Run tests to verify the new ones fail**

Run: `cd /home/matt/repos/slowmonster/trees/list-times && just test -run 'TestParseTime' ./slowmo/cmd/...`
Expected: FAIL — `TestParseTimeDateOnly` fails (`parseTime` rejects the date-only form). The other three pass against the existing implementation; that's fine — the date-only test is the driving failure.

- [ ] **Step 3: Create the shared helper and remove the old one**

Create `slowmo/cmd/timeflags.go`:

```go
package cmd

import (
	"fmt"
	"time"
)

const (
	flagTimeFormat = "2006-01-02T15:04:05"
	flagDateFormat = "2006-01-02"
)

// parseTime parses a flag value in the user's location. It accepts a full
// datetime (2006-01-02T15:04:05) or a bare date (2006-01-02, meaning
// midnight local). An empty string parses to the zero time with no error.
func parseTime(t string, l *time.Location) (time.Time, error) {
	if t == "" {
		return time.Time{}, nil
	}

	parsed, err := time.ParseInLocation(flagTimeFormat, t, l)
	if err == nil {
		return parsed, nil
	}

	parsed, dateErr := time.ParseInLocation(flagDateFormat, t, l)
	if dateErr != nil {
		return time.Time{}, fmt.Errorf("failed to parse time %q (accepted formats %q, %q): %w", t, flagTimeFormat, flagDateFormat, err)
	}

	return parsed, nil
}
```

In `slowmo/cmd/edittimes.go`, delete the `parseTime` function (currently lines 63-74):

```go
func parseTime(t string, l *time.Location) (time.Time, error) {
	if t == "" {
		return time.Time{}, nil
	}

	parsed, err := time.ParseInLocation("2006-01-02T15:04:05", t, l)
	if err != nil {
		return time.Time{}, fmt.Errorf("failed to parse time %q: %w", t, err)
	}

	return parsed, nil
}
```

Then remove the imports `"fmt"` and `"time"` from `edittimes.go` **only if** `go build ./slowmo/...` reports them unused (the rest of the file uses `"strings"` and cobra; `"fmt"` and `"time"` were only used by `parseTime`). Its import block becomes:

```go
import (
	"strings"

	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /home/matt/repos/slowmonster/trees/list-times && just test -run 'TestParseTime|TestEditTimes' ./...`
Expected: PASS (all `TestParseTime*` and the existing `TestEditTimes*` suite).

- [ ] **Step 5: Commit**

```bash
cd /home/matt/repos/slowmonster/trees/list-times
git add slowmo/cmd/timeflags.go slowmo/cmd/timeflags_test.go slowmo/cmd/edittimes.go
git commit -m "refactor: share parseTime and accept date-only input"
```

---

### Task 2: `timesRange` flag-resolution helper

Pure helper in package `cmd` that turns the `--since`/`--until` strings into query bounds: empty `--since` defaults to `now` minus 7 days; empty `--until` means no upper bound (nil).

**Files:**
- Modify: `slowmo/cmd/timeflags.go` (append function)
- Modify: `slowmo/cmd/timeflags_test.go` (append tests)

- [ ] **Step 1: Write the failing tests**

Append to `slowmo/cmd/timeflags_test.go`:

```go
func TestTimesRangeDefaults(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)

	since, until, err := timesRange("", "", now, time.UTC)
	if err != nil {
		t.Fatalf("timesRange() error = %v", err)
	}

	want := time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC)
	if !since.Equal(want) {
		t.Errorf("since = %v, want %v", since, want)
	}

	if until != nil {
		t.Errorf("until = %v, want nil", until)
	}
}

func TestTimesRangeExplicitBounds(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)

	since, until, err := timesRange("2026-08-01", "2026-08-02T18:30:00", now, time.UTC)
	if err != nil {
		t.Fatalf("timesRange() error = %v", err)
	}

	wantSince := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	if !since.Equal(wantSince) {
		t.Errorf("since = %v, want %v", since, wantSince)
	}

	wantUntil := time.Date(2026, 8, 2, 18, 30, 0, 0, time.UTC)
	if until == nil || !until.Equal(wantUntil) {
		t.Errorf("until = %v, want %v", until, wantUntil)
	}
}

func TestTimesRangeBadSince(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)

	if _, _, err := timesRange("nope", "", now, time.UTC); err == nil || !strings.Contains(err.Error(), "--since") {
		t.Errorf("error = %v, want mention of --since", err)
	}
}

func TestTimesRangeBadUntil(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)

	if _, _, err := timesRange("", "nope", now, time.UTC); err == nil || !strings.Contains(err.Error(), "--until") {
		t.Errorf("error = %v, want mention of --until", err)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd /home/matt/repos/slowmonster/trees/list-times && just test -run 'TestTimesRange' ./slowmo/cmd/...`
Expected: FAIL to compile — `undefined: timesRange`.

- [ ] **Step 3: Implement `timesRange`**

Append to `slowmo/cmd/timeflags.go`:

```go
// timesRange resolves --since/--until flag values into started_at query
// bounds. An empty since defaults to one week before now; an empty until
// means no upper bound.
func timesRange(since, until string, now time.Time, l *time.Location) (*time.Time, *time.Time, error) {
	s := now.AddDate(0, 0, -7)

	if since != "" {
		parsed, err := parseTime(since, l)
		if err != nil {
			return nil, nil, fmt.Errorf("--since: %w", err)
		}

		s = parsed
	}

	var u *time.Time

	if until != "" {
		parsed, err := parseTime(until, l)
		if err != nil {
			return nil, nil, fmt.Errorf("--until: %w", err)
		}

		u = &parsed
	}

	return &s, u, nil
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /home/matt/repos/slowmonster/trees/list-times && just test -run 'TestTimesRange' ./slowmo/cmd/...`
Expected: PASS (4 tests).

- [ ] **Step 5: Commit**

```bash
cd /home/matt/repos/slowmonster/trees/list-times
git add slowmo/cmd/timeflags.go slowmo/cmd/timeflags_test.go
git commit -m "feat: add timesRange flag-resolution helper"
```

---

### Task 3: `tickets.ListTimesRange` business logic

Queries `GetTimes` with the bounds, sorts descending by `started_at`, renders each entry. Lives next to the existing `ListTimes` in `slowmo/tickets/time.go` (which stays untouched — it serves the `current` command).

**Files:**
- Modify: `slowmo/tickets/time.go` (append functions)
- Create: `slowmo/tickets/list_times_range_test.go`

- [ ] **Step 1: Write the failing tests**

Create `slowmo/tickets/list_times_range_test.go`. Note: package is `tickets_test` (matches `edit_times_test.go`; satisfies the `testpackage` lint). The fake records the query so bounds can be asserted; the existing `testTimeClient` in `edit_times_test.go` does not, hence a separate fake. Dates are in 2020 so `display.TimeStr` always uses the full "Mon, Jan 2, 2006" format (it prints time-only for today's date, which would make assertions flaky).

```go
package tickets_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/testhelper"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

var errRangeBoom = errors.New("boom")

type rangeTimeClient struct {
	query *api.TimeQuery
	times []*api.Time
	err   error
}

func (c *rangeTimeClient) GetTimes(_ context.Context, q *api.TimeQuery) ([]*api.Time, error) {
	c.query = q

	return c.times, c.err
}

func (c *rangeTimeClient) CreateTime(_ context.Context, _ *api.Time) error { return nil }

func (c *rangeTimeClient) UpdateTime(_ context.Context, _ *api.Time) error { return nil }

func (c *rangeTimeClient) DeleteTime(_ context.Context, _ *api.Time) error { return nil }

func TestListTimesRangeQueryBounds(t *testing.T) {
	t.Parallel()

	c := &rangeTimeClient{}
	u := testhelper.NewReturner()
	since := time.Date(2020, 3, 1, 0, 0, 0, 0, time.UTC)
	until := time.Date(2020, 3, 8, 0, 0, 0, 0, time.UTC)

	if err := tickets.ListTimesRange(t.Context(), c, u, &since, &until); err != nil {
		t.Fatalf("ListTimesRange() error = %v", err)
	}

	if got := c.query.GetStartedAfter(); got != since.UnixNano() {
		t.Errorf("StartedAfter = %d, want %d", got, since.UnixNano())
	}

	if got := c.query.GetStartedBefore(); got != until.UnixNano() {
		t.Errorf("StartedBefore = %d, want %d", got, until.UnixNano())
	}
}

func TestListTimesRangeNilUntil(t *testing.T) {
	t.Parallel()

	c := &rangeTimeClient{}
	u := testhelper.NewReturner()
	since := time.Date(2020, 3, 1, 0, 0, 0, 0, time.UTC)

	if err := tickets.ListTimesRange(t.Context(), c, u, &since, nil); err != nil {
		t.Fatalf("ListTimesRange() error = %v", err)
	}

	if got := c.query.GetStartedBefore(); got != 0 {
		t.Errorf("StartedBefore = %d, want 0 (unset)", got)
	}
}

func TestListTimesRangeSortsDescending(t *testing.T) {
	t.Parallel()

	day := 24 * time.Hour
	base := time.Date(2020, 3, 2, 9, 0, 0, 0, time.UTC)
	c := &rangeTimeClient{times: []*api.Time{
		{Id: "1", Description: "oldest", StartedAt: base.UnixNano(), EndedAt: base.Add(time.Hour).UnixNano()},
		{Id: "3", Description: "newest", StartedAt: base.Add(2 * day).UnixNano(), EndedAt: base.Add(2*day + time.Hour).UnixNano()},
		{Id: "2", Description: "middle", StartedAt: base.Add(day).UnixNano(), EndedAt: base.Add(day + time.Hour).UnixNano()},
	}}
	u := testhelper.NewReturner()
	since := time.Date(2020, 3, 1, 0, 0, 0, 0, time.UTC)

	if err := tickets.ListTimesRange(t.Context(), c, u, &since, nil); err != nil {
		t.Fatalf("ListTimesRange() error = %v", err)
	}

	out := u.Output()

	newest := strings.Index(out, "newest")
	middle := strings.Index(out, "middle")
	oldest := strings.Index(out, "oldest")

	if newest == -1 || middle == -1 || oldest == -1 {
		t.Fatalf("output missing entries; got %q", out)
	}

	if !(newest < middle && middle < oldest) {
		t.Errorf("output not in descending started_at order; got %q", out)
	}
}

func TestListTimesRangeRendersEndedAndRunning(t *testing.T) {
	t.Parallel()

	start := time.Date(2020, 3, 2, 9, 0, 0, 0, time.UTC)
	c := &rangeTimeClient{times: []*api.Time{
		{Id: "1", Description: "done work", StartedAt: start.UnixNano(), EndedAt: start.Add(90 * time.Minute).UnixNano()},
		{Id: "2", Description: "ongoing work", StartedAt: start.Add(time.Hour).UnixNano()},
	}}
	u := testhelper.NewReturner()
	since := time.Date(2020, 3, 1, 0, 0, 0, 0, time.UTC)

	if err := tickets.ListTimesRange(t.Context(), c, u, &since, nil); err != nil {
		t.Fatalf("ListTimesRange() error = %v", err)
	}

	out := u.Output()

	if !strings.Contains(out, "Ended:") {
		t.Errorf("output missing Ended line; got %q", out)
	}

	if !strings.Contains(out, "(1h30m0s)") {
		t.Errorf("output missing duration; got %q", out)
	}

	if !strings.Contains(out, "(running)") {
		t.Errorf("output missing running marker; got %q", out)
	}
}

func TestListTimesRangeAPIError(t *testing.T) {
	t.Parallel()

	c := &rangeTimeClient{err: errRangeBoom}
	u := testhelper.NewReturner()
	since := time.Date(2020, 3, 1, 0, 0, 0, 0, time.UTC)

	err := tickets.ListTimesRange(t.Context(), c, u, &since, nil)
	if err == nil {
		t.Fatal("ListTimesRange() error = nil, want error")
	}

	if !errors.Is(err, errRangeBoom) {
		t.Errorf("error %v does not wrap %v", err, errRangeBoom)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd /home/matt/repos/slowmonster/trees/list-times && just test -run 'TestListTimesRange' ./slowmo/tickets/...`
Expected: FAIL to compile — `undefined: tickets.ListTimesRange`.

- [ ] **Step 3: Implement `ListTimesRange`**

Append to `slowmo/tickets/time.go` (after `ListTimes`, before `AToTime`). Also add `"cmp"`, `"math"`, and `"slices"` to the file's import block:

```go
import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/display"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)
```

New functions:

```go
// ListTimesRange lists times started within [since, until), newest first.
// A nil bound leaves that side of the range open.
func ListTimesRange(ctx context.Context, c client.TimeClient, u ui.Interactor, since, until *time.Time) error {
	q := api.TimeQuery{}

	if since != nil {
		q.StartedAfter = since.UnixNano()
	}

	if until != nil {
		q.StartedBefore = until.UnixNano()
	}

	r, err := c.GetTimes(ctx, &q)
	if err != nil {
		return fmt.Errorf("API error: %w", err)
	}

	times := make([]Time, 0, len(r))
	for _, a := range r {
		times = append(times, AToTime(a))
	}

	slices.SortFunc(times, func(a, b Time) int {
		return cmp.Compare(startedNano(b), startedNano(a))
	})

	for _, t := range times {
		renderTimeEntry(u, t)
	}

	return nil
}

// startedNano orders times by start; entries with no start sort last (descending).
func startedNano(t Time) int64 {
	if t.StartedAt == nil {
		return math.MinInt64
	}

	return t.StartedAt.UnixNano()
}

func renderTimeEntry(u ui.Interactor, t Time) {
	u.Displayf("%s\n", t.Description)

	if t.StartedAt != nil {
		u.Displayf("Started: %s\n", display.TimeStr(t.StartedAt, u.Location()))
	}

	switch {
	case t.EndedAt != nil && t.StartedAt != nil:
		u.Displayf("Ended: %s (%s)\n", display.TimeStr(t.EndedAt, u.Location()), t.EndedAt.Sub(*t.StartedAt).Round(time.Second))
	case t.EndedAt != nil:
		u.Displayf("Ended: %s\n", display.TimeStr(t.EndedAt, u.Location()))
	default:
		u.Displayln("(running)")
	}

	u.Displayln()
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /home/matt/repos/slowmonster/trees/list-times && just test -run 'TestListTimesRange' ./slowmo/tickets/...`
Expected: PASS (5 tests).

- [ ] **Step 5: Commit**

```bash
cd /home/matt/repos/slowmonster/trees/list-times
git add slowmo/tickets/time.go slowmo/tickets/list_times_range_test.go
git commit -m "feat: add ListTimesRange for range-bounded, newest-first time listing"
```

---

### Task 4: `times` command wired into the CLI

Thin Cobra glue: resolve flags via `timesRange`, delegate to `tickets.ListTimesRange`. Registered without `withTicketSync` (it mutates nothing).

**Files:**
- Create: `slowmo/cmd/times.go`
- Create: `slowmo/cmd/times_test.go`
- Modify: `slowmo/cmd/root.go:71-73` (add to the `AddCommand` list)

- [ ] **Step 1: Write the failing test**

Create `slowmo/cmd/times_test.go`:

```go
package cmd //nolint:testpackage // tests need access to unexported helpers

import "testing"

func TestNewTimesCmdFlags(t *testing.T) {
	t.Parallel()

	cmd := newTimesCmd()

	if cmd.Use != "times" {
		t.Errorf("Use = %q, want %q", cmd.Use, "times")
	}

	for _, name := range []string{"since", "until"} {
		if cmd.Flags().Lookup(name) == nil {
			t.Errorf("missing --%s flag", name)
		}
	}
}

func TestRootCmdHasTimes(t *testing.T) {
	t.Parallel()

	for _, c := range NewRootCmd().Commands() {
		if c.Use == "times" {
			return
		}
	}

	t.Error("root command missing times subcommand")
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd /home/matt/repos/slowmonster/trees/list-times && just test -run 'TestNewTimesCmd|TestRootCmdHasTimes' ./slowmo/cmd/...`
Expected: FAIL to compile — `undefined: newTimesCmd`.

- [ ] **Step 3: Implement the command and register it**

Create `slowmo/cmd/times.go`:

```go
package cmd

import (
	"time"

	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

func newTimesCmd() *cobra.Command {
	var since, until string

	cmd := &cobra.Command{
		Use:   "times",
		Short: "list times started in a date range, newest first",
		Long:  `list times started in a date range, newest first (default: the past week)`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			s, u, err := timesRange(since, until, time.Now(), app.UI.Location())
			if err != nil {
				return err
			}

			return tickets.ListTimesRange(cmd.Context(), app.Client, app.UI, s, u)
		},
	}

	cmd.Flags().StringVar(&since, "since", "", "include times started at or after this time (2006-01-02T15:04:05 or 2006-01-02; default one week ago)")
	cmd.Flags().StringVar(&until, "until", "", "include times started before this time (same formats; default no upper bound)")

	return cmd
}
```

In `slowmo/cmd/root.go`, add `newTimesCmd(),` to the `AddCommand` call, after `newCurrentCmd(),` (line 72):

```go
	cmd.AddCommand(
		newLoginCmd(),
		newLogoutCmd(),
		newSignupCmd(),
		newListCmd(),
		newCurrentCmd(),
		newTimesCmd(),
		newVersionCmd(),
		withTicketSync(newCreateCmd()),
		withTicketSync(newNotesCmd()),
		withTicketSync(newStartCmd()),
		withTicketSync(newStopCmd()),
		withTicketSync(newAddCmd()),
		newAuthCmd(),
		newReportCmd(),
		newInvoiceCmd(),
		withTicketSync(newEditTimesCmd()),
		withTicketSync(newEditAmountsCmd()),
		withTicketSync(newReorderCmd()),
		newSyncCmd(),
	)
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /home/matt/repos/slowmonster/trees/list-times && just test -run 'TestNewTimesCmd|TestRootCmdHasTimes' ./slowmo/cmd/...`
Expected: PASS (2 tests).

- [ ] **Step 5: Commit**

```bash
cd /home/matt/repos/slowmonster/trees/list-times
git add slowmo/cmd/times.go slowmo/cmd/times_test.go slowmo/cmd/root.go
git commit -m "feat: add times command listing recent times newest-first"
```

---

### Task 5: Full verification

**Files:** none created; fixes only if verification finds problems.

- [ ] **Step 1: Format**

Run: `cd /home/matt/repos/slowmonster/trees/list-times && just format`
Expected: exits 0. If it rewrote any of the new/modified files, include those rewrites in the fix-up commit in Step 4.

- [ ] **Step 2: Full test suite**

Run: `cd /home/matt/repos/slowmonster/trees/list-times && just test`
Expected: `ok` for every package, no failures. (Integration tests are build-tag-gated and not run here.)

- [ ] **Step 3: Lint**

Run: `cd /home/matt/repos/slowmonster/trees/list-times && just lint`
Expected: exits 0 (runs golangci-lint over the whole repo plus nilaway). Fix any findings in the files this plan touched; do not "fix" pre-existing findings in unrelated files.

- [ ] **Step 4: Commit any fix-ups**

```bash
cd /home/matt/repos/slowmonster/trees/list-times
git status --short
# only if there are changes:
git add -u
git commit -m "chore: format and lint fixes for times command"
```
