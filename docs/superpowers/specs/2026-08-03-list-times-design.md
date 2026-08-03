# `slowmo times` — list times in a date range

**Date:** 2026-08-03
**Status:** Approved

## Purpose

Add a CLI command that lists a user's time entries in descending order by
`started_at`. By default it shows times started within the past week; flags
adjust the range.

## Command & flags

New Cobra command `times` in `slowmo/cmd/times.go`, registered in
`NewRootCmd` (`slowmo/cmd/root.go`).

Flags (both optional, both strings):

- `--since` — inclusive lower bound on `started_at`. Default: now minus 7
  days (computed at run time in the user's location).
- `--until` — exclusive upper bound on `started_at`. Default: unset (no
  upper bound), i.e. "through now".

Accepted formats for both flags:

- `2006-01-02T15:04:05` — the existing `parseTime` convention from
  `slowmo/cmd/edittimes.go`, parsed in the user's location
  (`ui.Interactor.Location()`).
- `2006-01-02` — date only, interpreted as midnight local.

The parse helper is shared, not duplicated: promote the private `parseTime`
in `edittimes.go` into a shared helper in the `cmd` package (extended with
the date-only fallback) and use it from both call sites.

An unparseable flag value is an error: the command returns a wrapped error
naming the flag and the accepted formats.

## Business logic

New function in `slowmo/tickets/time.go`:

```go
func ListTimesRange(ctx context.Context, c client.TimeClient, u ui.Interactor, since, until *time.Time) error
```

- Builds `*api.TimeQuery` with `StartedAfter` set from `since` and
  `StartedBefore` set from `until` (nanosecond epochs via `UnixNano()`;
  zero when the corresponding pointer is nil). `since` is always non-nil in
  practice (the command supplies the 7-day default), but the function
  tolerates nil for both.
- Calls `c.GetTimes(ctx, q)`; checks and wraps the error.
- Sorts the returned times by `started_at` descending with
  `slices.SortFunc`.
- Renders each entry (see Output) via the `ui.Interactor`.

No proto, server, or database changes. The existing `TimeQuery` fields
`started_after`/`started_before` already filter server-side; ordering is
done client-side because a week of entries is small. (Server-side ordering
was considered and rejected as cross-cutting scope for this feature.)

## Output

Per time entry, in the style of the existing `ListTimes`
(`slowmo/tickets/time.go`), using `u.Displayf` and
`display.TimeStr(t, u.Location())`:

- Ticket description (the `Time` proto carries `description` from the
  joined ticket).
- `Started:` line.
- For ended entries: `Ended:` line and a computed duration
  (`ended_at - started_at`, formatted as `time.Duration` rounded to the
  second).
- For open entries: `(running)` instead of an `Ended:` line.

Plain text, no table dependency. Entries are separated by a blank line.

## Errors & context

Per repo convention: `ctx context.Context` is the first parameter
everywhere and is passed through; every returned error is checked and
wrapped with `fmt.Errorf("...: %w", err)`.

## Testing

- `slowmo/tickets/` unit tests for `ListTimesRange` using a fake
  `client.TimeClient` and `testhelper.NewReturner()`:
  - the query passed to `GetTimes` carries the given bounds,
  - a deliberately unsorted response renders in descending `started_at`
    order,
  - ended vs. running entries render correctly,
  - `GetTimes` errors are propagated wrapped.
- `slowmo/cmd/` test for the `times` command following
  `version_test.go`'s pattern: default `--since` is ~7 days ago, explicit
  flags parse (both datetime and date-only forms), bad input errors.
- Lint via the repo's all-lint target; tests via the all-test target
  (integration tests gated behind `-tags integrationTest` as usual).

## Out of scope

- Server-side `ORDER BY` / proto ordering field.
- Filtering by ticket, `--days`-style relative flags, table output.
