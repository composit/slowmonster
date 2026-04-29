# Per-User Timezones in the Web UI — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a per-user timezone setting (footer link → dialog) so all times in the slowmonster web UI are displayed and parsed in the user's timezone, with auto-detection on first authenticated page load.

**Architecture:** A `timezone TEXT` column on `users` (nullable; NULL = "not yet asked"). The auth middleware loads the user, resolves a `*time.Location`, and puts it on the request context. `handlers.render` clones the parsed templates per request and binds location-aware format funcs via `template.Clone()` + `Funcs()`, so existing template literals like `{{formatDateTime .X}}` keep working. Form `datetime-local` parsing uses the same location. A wrapped footer (`<div id="footer">`) holds the timezone link, the picker `<dialog>`, and a one-shot auto-detect script when the column is NULL — HTMX swaps the whole `#footer` after a save.

**Tech Stack:** Go 1.22+, `html/template`, HTMX 2.x, native HTML `<dialog>`, PostgreSQL via `pgx/v5`.

---

## File Structure

**New files:**
- `internal/migrations/17_add_timezone_to_users.up.sql` — `ALTER TABLE users ADD COLUMN timezone TEXT`
- `internal/migrations/17_add_timezone_to_users.down.sql` — drop the column
- `internal/timezones/timezones.go` — `Load(*string) *time.Location` and `Validate(string) error`
- `internal/timezones/timezones_test.go` — unit tests for both
- `internal/timezones/zones.go` — generated `var IANAZones = []string{...}` (~430 entries)
- `internal/timezones/gen/main.go` — small generator program; runs against the system tzdata or a curated source list
- `web/funcs_test.go` — unit tests for `timezoneAwareFuncs`

**Modified files:**
- `internal/keys/keys.go` — add `Timezone` and `TimezoneIsSet` context key types
- `internal/auth/user.go` — add `Timezone *string` field; update SELECT/INSERT; add `GetUserByID`; add `UpdateUserTimezone`
- `web/middleware.go` — load user in `requireAuth`, resolve loc, put on context
- `web/funcs.go` — keep stubs at parse time; add `timezoneAwareFuncs(loc) template.FuncMap`
- `web/handlers.go` — `render` takes `r *http.Request` and clones+rebinds; add `renderWithLoc`; `parseFormDateTime` takes `loc`; add `setTimezone` handler; thread `loc` through every form-parsing handler; remove `gosmopolitan` nolint
- `web/handlers_test.go` — extend `parseFormDateTime` test for new signature
- `web/server.go` — register `POST /settings/timezone`
- `web/templates/layout.html` — add `{{define "footer"}}` block
- `web/templates/ticket_list_page.html` — add `{{template "footer" .}}` before `</body>`
- `web/templates/ticket_detail_page.html` — same
- `web/templates/current_timers.html` — same
- `web/templates/ticket_form.html` — same
- `web/static/style.css` — `footer`, `dialog`, `.dialog-actions` rules

---

## Task 1: Migration — add `timezone` column to `users`

**Files:**
- Create: `internal/migrations/17_add_timezone_to_users.up.sql`
- Create: `internal/migrations/17_add_timezone_to_users.down.sql`

- [ ] **Step 1: Write the up migration**

Create `internal/migrations/17_add_timezone_to_users.up.sql`:

```sql
ALTER TABLE users ADD COLUMN timezone TEXT;
```

- [ ] **Step 2: Write the down migration**

Create `internal/migrations/17_add_timezone_to_users.down.sql`:

```sql
ALTER TABLE users DROP COLUMN timezone;
```

- [ ] **Step 3: Verify the migration files compile into the embed**

Run: `go build ./internal/migrations/...`
Expected: success (no output).

- [ ] **Step 4: Commit**

```bash
git add internal/migrations/17_add_timezone_to_users.up.sql internal/migrations/17_add_timezone_to_users.down.sql
git commit -m "migration: add timezone column to users"
```

---

## Task 2: `internal/timezones` package — `Load` and `Validate`

**Files:**
- Create: `internal/timezones/timezones.go`
- Create: `internal/timezones/timezones_test.go`

- [ ] **Step 1: Write the failing test**

Create `internal/timezones/timezones_test.go`:

```go
package timezones_test

import (
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/timezones"
)

func strPtr(s string) *string { return &s }

func TestLoad(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   *string
		want string
	}{
		{"nil falls back to UTC", nil, "UTC"},
		{"empty string falls back to UTC", strPtr(""), "UTC"},
		{"explicit UTC", strPtr("UTC"), "UTC"},
		{"valid IANA name", strPtr("America/New_York"), "America/New_York"},
		{"unknown name falls back to UTC", strPtr("Mars/Olympus_Mons"), "UTC"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := timezones.Load(tc.in)
			if got == nil {
				t.Fatalf("Load returned nil; want non-nil location")
			}

			if got.String() != tc.want {
				t.Fatalf("Load(%v).String() = %q, want %q", tc.in, got.String(), tc.want)
			}
		})
	}
}

func TestLoadReturnsTimeUTCSentinelForUTC(t *testing.T) {
	t.Parallel()

	got := timezones.Load(strPtr("UTC"))
	if got != time.UTC {
		t.Fatalf("Load(\"UTC\") = %p, want time.UTC (%p)", got, time.UTC)
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		in      string
		wantErr bool
	}{
		{"valid IANA name", "America/New_York", false},
		{"explicit UTC", "UTC", false},
		{"empty rejected", "", true},
		{"unknown rejected", "Mars/Olympus_Mons", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := timezones.Validate(tc.in)
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate(%q) err = %v, wantErr %v", tc.in, err, tc.wantErr)
			}
		})
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/timezones/... -run TestLoad -v`
Expected: build failure — the `timezones` package doesn't exist yet.

- [ ] **Step 3: Write the package**

Create `internal/timezones/timezones.go`:

```go
// Package timezones loads and validates IANA timezone names.
package timezones

import (
	"errors"
	"fmt"
	"log/slog"
	"time"
)

// ErrInvalid is returned by Validate when the name is not a known IANA zone.
var ErrInvalid = errors.New("invalid timezone")

// Load returns the *time.Location for an IANA name. nil, empty, or unknown
// names fall back to time.UTC. Unknown names are logged at WARN.
func Load(name *string) *time.Location {
	if name == nil || *name == "" {
		return time.UTC
	}

	loc, err := time.LoadLocation(*name)
	if err != nil {
		slog.Warn("unknown timezone, falling back to UTC", "name", *name, "error", err)
		return time.UTC
	}

	return loc
}

// Validate returns nil if name is a known IANA zone, ErrInvalid otherwise.
func Validate(name string) error {
	if name == "" {
		return fmt.Errorf("%w: empty", ErrInvalid)
	}

	if _, err := time.LoadLocation(name); err != nil {
		return fmt.Errorf("%w: %s", ErrInvalid, name)
	}

	return nil
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/timezones/... -v`
Expected: PASS for all subtests.

- [ ] **Step 5: Commit**

```bash
git add internal/timezones/timezones.go internal/timezones/timezones_test.go
git commit -m "feat: add timezones package with Load and Validate"
```

---

## Task 3: `internal/timezones/zones.go` — generated IANA list

**Files:**
- Create: `internal/timezones/gen/main.go`
- Create: `internal/timezones/zones.go`

- [ ] **Step 1: Write the generator program**

Create `internal/timezones/gen/main.go`:

```go
//go:build ignore

// Generator for internal/timezones/zones.go. Walks /usr/share/zoneinfo,
// keeps every name LoadLocation accepts, and writes a sorted slice.
//
// Run with:  go run ./internal/timezones/gen
package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/template"
	"time"
)

const zoneinfoDir = "/usr/share/zoneinfo"

var skipPrefixes = []string{
	"posix/", "right/", "SystemV/",
}

var skipExact = map[string]bool{
	"localtime":     true,
	"posixrules":    true,
	"tzdata.zi":     true,
	"leapseconds":   true,
	"leap-seconds.list": true,
	"iso3166.tab":   true,
	"zone.tab":      true,
	"zone1970.tab":  true,
}

func main() {
	var names []string

	err := filepath.WalkDir(zoneinfoDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}

		rel, err := filepath.Rel(zoneinfoDir, path)
		if err != nil {
			return err
		}

		if skipExact[rel] {
			return nil
		}
		for _, p := range skipPrefixes {
			if strings.HasPrefix(rel, p) {
				return nil
			}
		}

		if _, lerr := time.LoadLocation(rel); lerr != nil {
			return nil
		}

		names = append(names, rel)

		return nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "walk:", err)
		os.Exit(1)
	}

	sort.Strings(names)

	const tmplSrc = `// Code generated by internal/timezones/gen; DO NOT EDIT.

package timezones

// IANAZones is the list of zones offered to users in the picker dialog.
var IANAZones = []string{
{{- range . }}
	"{{.}}",
{{- end }}
}
`

	tmpl := template.Must(template.New("zones").Parse(tmplSrc))

	out, err := os.Create("internal/timezones/zones.go")
	if err != nil {
		fmt.Fprintln(os.Stderr, "create:", err)
		os.Exit(1)
	}
	defer out.Close()

	if err := tmpl.Execute(out, names); err != nil {
		fmt.Fprintln(os.Stderr, "execute:", err)
		os.Exit(1)
	}

	fmt.Printf("wrote %d zones\n", len(names))
}
```

- [ ] **Step 2: Run the generator**

Run from the repo root:

```bash
go run ./internal/timezones/gen
```

Expected: `wrote N zones` (N around 400+); creates `internal/timezones/zones.go`.

- [ ] **Step 3: Verify the package builds and the slice is non-empty**

Add a quick smoke check by extending `internal/timezones/timezones_test.go` (append, do not replace existing tests):

```go
func TestIANAZonesNonEmpty(t *testing.T) {
	t.Parallel()

	if len(timezones.IANAZones) < 100 {
		t.Fatalf("IANAZones has only %d entries; expected several hundred",
			len(timezones.IANAZones))
	}

	for _, name := range timezones.IANAZones {
		if err := timezones.Validate(name); err != nil {
			t.Fatalf("IANAZones contains invalid entry %q: %v", name, err)
		}
	}
}
```

Run: `go test ./internal/timezones/... -v`
Expected: PASS.

- [ ] **Step 4: Add a `gen-zones` recipe to the justfile**

Append to `justfile`:

```makefile
# Regenerate the IANA timezone list (reads /usr/share/zoneinfo)
gen-zones:
    go run ./internal/timezones/gen
    gofumpt -w internal/timezones/zones.go
```

- [ ] **Step 5: Commit**

```bash
git add internal/timezones/gen/main.go internal/timezones/zones.go internal/timezones/timezones_test.go justfile
git commit -m "feat: generate IANA timezone list for picker"
```

---

## Task 4: Context keys — `Timezone` and `TimezoneIsSet`

**Files:**
- Modify: `internal/keys/keys.go`

- [ ] **Step 1: Read the current file**

Read `internal/keys/keys.go`. The existing file defines `UserID`, `RequestID`, `RequestIDMetadataKey`, and `GenerateRequestID`.

- [ ] **Step 2: Add the two new key types**

Append these two type declarations to `internal/keys/keys.go`, after the existing `UserID` and `RequestID` definitions:

```go
// Timezone is the *time.Location resolved for the authenticated user.
type Timezone struct{}

// TimezoneIsSet is a bool: true iff the user has a non-NULL timezone in the DB.
// Used by the layout to decide whether to emit the auto-detect <script>.
type TimezoneIsSet struct{}
```

- [ ] **Step 3: Verify build**

Run: `go build ./internal/keys/...`
Expected: success.

- [ ] **Step 4: Commit**

```bash
git add internal/keys/keys.go
git commit -m "feat: add Timezone and TimezoneIsSet context keys"
```

---

## Task 5: `auth.User` — add `Timezone` field; add `GetUserByID` and `UpdateUserTimezone`

**Files:**
- Modify: `internal/auth/user.go`

- [ ] **Step 1: Read the current file**

Read `internal/auth/user.go`. Note the existing `User` struct fields, `GetUserByUsername`, and `CreateUser`.

- [ ] **Step 2: Add the `Timezone` field on the `User` struct**

Edit the `User` struct in `internal/auth/user.go`:

```go
// User represents a single system user.
type User struct {
	Username       string    `db:"username" json:"username"`
	Password       string    `db:"-" json:"password"`
	HashedPassword []byte    `db:"hashed_password"`
	Timezone       *string   `db:"timezone" json:"timezone,omitempty"`
	CreatedAt      time.Time `db:"created_at" json:"created_at"`
	UpdatedAt      time.Time `db:"updated_at" json:"updated_at"`
	ID             uuid.UUID `db:"id" json:"id"`
}
```

- [ ] **Step 3: Update `GetUserByUsername` SELECT to include `timezone`**

Edit the SELECT in `GetUserByUsername`:

```go
rows, err := database.Pool.Query(ctx,
    "SELECT id, username, hashed_password, timezone, created_at, updated_at FROM users WHERE username = @username",
    pgx.NamedArgs{"username": username})
```

(`pgx.RowToStructByName[User]` already maps the new `db:"timezone"` tag — no other change needed in this function.)

- [ ] **Step 4: Add `GetUserByID`**

Append to `internal/auth/user.go`, after `GetUserByUsername`:

```go
// GetUserByID returns a persisted user given a UUID.
func GetUserByID(ctx context.Context, id uuid.UUID) (User, error) {
	rows, err := database.Pool.Query(ctx,
		"SELECT id, username, hashed_password, timezone, created_at, updated_at FROM users WHERE id = @id",
		pgx.NamedArgs{"id": id})
	if err != nil {
		return User{}, fmt.Errorf("error fetching user by ID: %w", err)
	}

	user, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[User])
	if err != nil {
		return User{}, fmt.Errorf("error fetching user by ID: %w", err)
	}

	return user, nil
}
```

- [ ] **Step 5: Add `UpdateUserTimezone`**

Append after `GetUserByID`:

```go
// UpdateUserTimezone sets users.timezone for the given user. Caller must have
// already validated the IANA name (see internal/timezones.Validate).
func UpdateUserTimezone(ctx context.Context, id uuid.UUID, timezone string) error {
	tag, err := database.Pool.Exec(ctx,
		"UPDATE users SET timezone = @timezone WHERE id = @id",
		pgx.NamedArgs{"id": id, "timezone": timezone})
	if err != nil {
		return fmt.Errorf("updating user timezone: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return fmt.Errorf("updating user timezone: no rows affected for id %s", id)
	}

	return nil
}
```

- [ ] **Step 6: Verify the package builds**

Run: `go build ./internal/auth/...`
Expected: success.

- [ ] **Step 7: Run the existing auth tests**

Run: `go test ./internal/auth/... -v`
Expected: PASS — the existing `TestUserHashPassword` is purely in-memory and unaffected.

- [ ] **Step 8: Commit**

```bash
git add internal/auth/user.go
git commit -m "feat: add Timezone column to users with read/write helpers"
```

---

## Task 6: Auth middleware — load user, put loc on context

**Files:**
- Modify: `web/middleware.go`

- [ ] **Step 1: Read the current file**

Read `web/middleware.go`. The existing `requireAuth` extracts `userID` from the JWT, puts it on the context, and proceeds.

- [ ] **Step 2: Update the imports and the body of `requireAuth`**

In `web/middleware.go`, ensure imports include:

```go
import (
	"context"
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"log/slog"
	"net/http"
	"os"

	jwt "github.com/dgrijalva/jwt-go"
	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
	"git.sr.ht/~mr_mattr/slowmonster/internal/keys"
	"git.sr.ht/~mr_mattr/slowmonster/internal/timezones"
)
```

Replace the body of `requireAuth` to load the user and resolve a location:

```go
func (h *handlers) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(cookieName)
		if err != nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		userID, err := h.validateToken(cookie.Value)
		if err != nil {
			slog.Warn("invalid session token", "error", err)
			clearSessionCookie(w)
			http.Redirect(w, r, "/login", http.StatusSeeOther)

			return
		}

		user, err := auth.GetUserByID(r.Context(), userID)
		if err != nil {
			slog.Error("loading user", "user_id", userID, "error", err)
			http.Error(w, "Something went wrong", http.StatusInternalServerError)

			return
		}

		loc := timezones.Load(user.Timezone)

		ctx := context.WithValue(r.Context(), keys.UserID{}, userID)
		ctx = context.WithValue(ctx, keys.RequestID{}, keys.GenerateRequestID())
		ctx = context.WithValue(ctx, keys.Timezone{}, loc)
		ctx = context.WithValue(ctx, keys.TimezoneIsSet{}, user.Timezone != nil)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
```

- [ ] **Step 3: Verify the package builds**

Run: `go build ./web/...`
Expected: success.

- [ ] **Step 4: Commit**

```bash
git add web/middleware.go
git commit -m "feat: load user timezone in auth middleware and put on context"
```

---

## Task 7: Template funcs — add `timezoneAwareFuncs`, keep stubs

**Files:**
- Modify: `web/funcs.go`
- Create: `web/funcs_test.go`

- [ ] **Step 1: Write the failing test**

Create `web/funcs_test.go`:

```go
package web

import (
	"strings"
	"testing"
	"time"
)

func mustLoc(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("LoadLocation(%q): %v", name, err)
	}
	return loc
}

func TestTimezoneAwareFormatDateTime(t *testing.T) {
	t.Parallel()

	// 2026-04-29 18:00:00 UTC == 2026-04-29 14:00 EDT (NY)
	instant := time.Date(2026, 4, 29, 18, 0, 0, 0, time.UTC)

	tests := []struct {
		name string
		loc  *time.Location
		want string
	}{
		{"UTC formats in UTC", time.UTC, "Apr 29, 2026 6:00 PM"},
		{"NY formats in EDT", mustLoc(t, "America/New_York"), "Apr 29, 2026 2:00 PM"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			funcs := timezoneAwareFuncs(tc.loc)
			fn, ok := funcs["formatDateTime"].(func(*time.Time) string)
			if !ok {
				t.Fatalf("formatDateTime not registered or wrong signature")
			}

			got := fn(&instant)
			if got != tc.want {
				t.Fatalf("formatDateTime = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTimezoneAwareFormatHandlesNil(t *testing.T) {
	t.Parallel()

	funcs := timezoneAwareFuncs(time.UTC)

	for _, key := range []string{"formatDate", "formatDateTime", "formatDateInput", "formatDateTimeInput"} {
		fn, ok := funcs[key].(func(*time.Time) string)
		if !ok {
			t.Fatalf("%s not registered or wrong signature", key)
		}

		if got := fn(nil); got != "" {
			t.Fatalf("%s(nil) = %q, want empty string", key, got)
		}
	}
}

func TestTimezoneAwareFormatDateInputUsesLocalCalendarDay(t *testing.T) {
	t.Parallel()

	// 2026-04-30 03:00:00 UTC == 2026-04-29 23:00 in NY.
	// formatDateInput must reflect the user's calendar day, not UTC's.
	instant := time.Date(2026, 4, 30, 3, 0, 0, 0, time.UTC)

	funcs := timezoneAwareFuncs(mustLoc(t, "America/New_York"))
	fn, ok := funcs["formatDateInput"].(func(*time.Time) string)
	if !ok {
		t.Fatalf("formatDateInput not registered or wrong signature")
	}

	got := fn(&instant)
	if !strings.HasPrefix(got, "2026-04-29") {
		t.Fatalf("formatDateInput = %q, want prefix 2026-04-29", got)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./web/ -run TestTimezoneAware -v`
Expected: build failure — `timezoneAwareFuncs` is undefined.

- [ ] **Step 3: Add `timezoneAwareFuncs` to `web/funcs.go`**

Read `web/funcs.go`. Replace its full contents with:

```go
package web

import (
	"html/template"
	"time"
)

// dateLayout is the calendar-date display format used by formatDate.
const dateLayout = "Jan 2, 2006"

// dateTimeLayout is the wall-clock display format used by formatDateTime.
const dateTimeLayout = "Jan 2, 2006 3:04 PM"

// dateInputLayout matches the value format of <input type="date">.
const dateInputLayout = "2006-01-02"

// dateTimeInputLayout matches the value format of <input type="datetime-local">.
const dateTimeInputLayout = "2006-01-02T15:04"

// templateFuncs is registered at parse time. The four format funcs here are
// stubs returning empty strings — they exist so templates parse outside of a
// request. Per-request rendering shadows them via timezoneAwareFuncs.
func templateFuncs() template.FuncMap { //nolint:funlen // template func registry
	stub := func(*time.Time) string { return "" }

	return template.FuncMap{
		"dict": func(values ...any) map[string]any {
			if len(values)%2 != 0 {
				return nil
			}

			m := make(map[string]any, len(values)/2)

			for i := 0; i < len(values); i += 2 {
				key, ok := values[i].(string)
				if !ok {
					continue
				}

				m[key] = values[i+1]
			}

			return m
		},
		"formatDate":          stub,
		"formatDateTime":      stub,
		"formatDateInput":     stub,
		"formatDateTimeInput": stub,
		"deref": func(s *string) string {
			if s == nil {
				return ""
			}

			return *s
		},
		"shortID": func(id string) string {
			if len(id) >= 8 {
				return id[len(id)-8:]
			}

			return id
		},
		"isOpen": func(t *time.Time) bool {
			return t == nil
		},
	}
}

// timezoneAwareFuncs returns a FuncMap that overrides the four format funcs
// with versions that convert the input time into loc before formatting. Bind
// per-request with template.Clone().Funcs(timezoneAwareFuncs(loc)).
func timezoneAwareFuncs(loc *time.Location) template.FuncMap {
	format := func(layout string) func(*time.Time) string {
		return func(t *time.Time) string {
			if t == nil {
				return ""
			}

			return t.In(loc).Format(layout)
		}
	}

	return template.FuncMap{
		"formatDate":          format(dateLayout),
		"formatDateTime":      format(dateTimeLayout),
		"formatDateInput":     format(dateInputLayout),
		"formatDateTimeInput": format(dateTimeInputLayout),
	}
}
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `go test ./web/ -run TestTimezoneAware -v`
Expected: PASS.

- [ ] **Step 5: Run the full web test suite**

Run: `go test ./web/...`
Expected: PASS — `TestParseFormFloat` is unaffected.

- [ ] **Step 6: Commit**

```bash
git add web/funcs.go web/funcs_test.go
git commit -m "feat: per-request timezone-aware template format funcs"
```

---

## Task 8: `parseFormDateTime` — accept a `*time.Location`

**Files:**
- Modify: `web/handlers.go`
- Modify: `web/handlers_test.go`

- [ ] **Step 1: Write the failing test**

Append to `web/handlers_test.go`:

```go
func TestParseFormDateTime(t *testing.T) {
	t.Parallel()

	ny := mustLoc(t, "America/New_York")

	tests := []struct {
		name    string
		in      string
		loc     *time.Location
		wantNil bool
		wantUTC string // expected RFC3339 in UTC; ignored if wantNil
	}{
		{"empty returns nil", "", time.UTC, true, ""},
		{"invalid returns nil", "not-a-date", time.UTC, true, ""},
		{
			name:    "UTC interpretation",
			in:      "2026-04-29T15:00",
			loc:     time.UTC,
			wantUTC: "2026-04-29T15:00:00Z",
		},
		{
			name:    "NY interpretation (EDT, UTC-4)",
			in:      "2026-04-29T15:00",
			loc:     ny,
			wantUTC: "2026-04-29T19:00:00Z",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := parseFormDateTime(tc.in, tc.loc)
			if (got == nil) != tc.wantNil {
				t.Fatalf("parseFormDateTime nil = %v, want %v", got == nil, tc.wantNil)
			}

			if tc.wantNil {
				return
			}

			gotUTC := got.UTC().Format(time.RFC3339)
			if gotUTC != tc.wantUTC {
				t.Fatalf("parseFormDateTime = %s, want %s", gotUTC, tc.wantUTC)
			}
		})
	}
}
```

Add `"time"` to the imports of `web/handlers_test.go` if not already present.

- [ ] **Step 2: Run the test to confirm it fails to compile**

Run: `go test ./web/ -run TestParseFormDateTime -v`
Expected: build failure — `parseFormDateTime` currently takes one argument.

- [ ] **Step 3: Update `parseFormDateTime`**

In `web/handlers.go`, replace the existing `parseFormDateTime` (around the bottom of the file) with:

```go
// parseFormDateTime parses a value from an HTML datetime-local input into a
// *time.Time using loc, treating empty as nil.
func parseFormDateTime(s string, loc *time.Location) *time.Time {
	if s == "" {
		return nil
	}

	t, err := time.ParseInLocation("2006-01-02T15:04", s, loc)
	if err != nil {
		return nil
	}

	return &t
}
```

The previous function had a `//nolint:gosmopolitan // no per-user timezone today` comment — that comment is removed now that the function takes an explicit location.

- [ ] **Step 4: Run the test alone — it will compile but other handlers will not yet**

Run: `go vet ./web/...`
Expected: complaints from every existing call site of `parseFormDateTime` (e.g., `not enough arguments in call to parseFormDateTime`). That's expected — the next task fixes them.

Do NOT commit yet.

---

## Task 9: Thread `loc` through every form-parsing handler

**Files:**
- Modify: `web/handlers.go`

- [ ] **Step 1: Add a small helper to fetch loc from the request**

At the top of `web/handlers.go`, near `userIDFromRequest` and `isHTMX`, add:

```go
// locFromRequest returns the *time.Location stored on the request context by
// the auth middleware. Callers in protected routes can rely on it being
// non-nil; callers in unauthenticated routes (login) must not call this.
func locFromRequest(r *http.Request) *time.Location {
	return r.Context().Value(keys.Timezone{}).(*time.Location) //nolint:forcetypeassert // guaranteed by auth middleware
}
```

Add `"git.sr.ht/~mr_mattr/slowmonster/internal/keys"` to the imports if not already present (it is — but verify).

- [ ] **Step 2: Update `createTicket`**

In `createTicket`, replace the two `parseFormDateTime` calls so each takes the loc:

```go
loc := locFromRequest(r)

ticket := &tickets.Ticket{
    Description: r.FormValue("description"),
    Notes:       r.FormValue("notes"),
    StartTime:   parseFormDateTime(r.FormValue("start_time"), loc),
    DueDate:     parseFormDateTime(r.FormValue("due_date"), loc),
}
```

- [ ] **Step 3: Update `updateTicket`**

In `updateTicket`, after parsing `ticketID`:

```go
loc := locFromRequest(r)

ticket := &tickets.Ticket{
    ID:          ticketID,
    Description: r.FormValue("description"),
    Notes:       r.FormValue("notes"),
    StartTime:   parseFormDateTime(r.FormValue("start_time"), loc),
    DueDate:     parseFormDateTime(r.FormValue("due_date"), loc),
}
```

- [ ] **Step 4: Update `updateTime`**

In `updateTime`, after parsing `timeID`:

```go
loc := locFromRequest(r)

startedAt := parseFormDateTime(r.FormValue("started_at"), loc)
if startedAt == nil {
    http.Error(w, "started_at is required", http.StatusBadRequest)
    return
}

endedAt := parseFormDateTime(r.FormValue("ended_at"), loc)
```

- [ ] **Step 5: Update `updateAmount`**

In `updateAmount`, after the `parseFormFloat` block:

```go
loc := locFromRequest(r)

amountedAt := parseFormDateTime(r.FormValue("amounted_at"), loc)
if amountedAt == nil {
    http.Error(w, "amounted_at is required", http.StatusBadRequest)
    return
}
```

- [ ] **Step 6: Run `go vet` and the tests**

Run: `go vet ./web/...`
Expected: clean.

Run: `go test ./web/...`
Expected: all PASS, including the new `TestParseFormDateTime`.

- [ ] **Step 7: Commit**

```bash
git add web/handlers.go web/handlers_test.go
git commit -m "feat: parse form datetimes in the user's timezone"
```

---

## Task 10: `render` becomes per-request and clones+rebinds the template

**Files:**
- Modify: `web/handlers.go`

- [ ] **Step 1: Read the current `render` and `pageData` declarations**

In `web/handlers.go`, locate `pageData` (top of file) and `render` (around the middle of the file).

- [ ] **Step 2: Add new fields to `pageData`**

Add three fields to the existing `pageData` struct:

```go
type pageData struct {
    Title         string
    Ticket        *tickets.Ticket
    Tickets       []tickets.Ticket
    Times         []tickets.Time
    Amounts       []tickets.Amount
    Time          *tickets.Time
    Amount        *tickets.Amount
    Breadcrumbs   []tickets.Ticket
    ParentID      string
    RunningTime   *tickets.Time
    Error         string
    TimezoneName  string
    TimezoneIsSet bool
    IANAZones     []string
}
```

- [ ] **Step 3: Replace `render` with a request-aware version**

Replace the existing `render` method with:

```go
func (h *handlers) render(w http.ResponseWriter, r *http.Request, name string, data pageData) {
    loc, _ := r.Context().Value(keys.Timezone{}).(*time.Location)
    if loc == nil {
        loc = time.UTC
    }

    isSet, _ := r.Context().Value(keys.TimezoneIsSet{}).(bool)

    h.renderWithLoc(w, name, data, loc, isSet)
}

// renderWithLoc renders name with the supplied loc and TimezoneIsSet flag,
// bypassing the request context. Used by setTimezone to render the freshly
// updated footer (the middleware-loaded loc is stale by the time we save).
func (h *handlers) renderWithLoc(w http.ResponseWriter, name string, data pageData, loc *time.Location, isSet bool) {
    data.TimezoneName = loc.String()
    data.TimezoneIsSet = isSet
    data.IANAZones = timezones.IANAZones

    tmpl, err := h.tmpl.Clone()
    if err != nil {
        slog.Error("template clone", "error", err)
        http.Error(w, "Something went wrong", http.StatusInternalServerError)

        return
    }

    tmpl = tmpl.Funcs(timezoneAwareFuncs(loc))

    if err := tmpl.ExecuteTemplate(w, name, data); err != nil {
        slog.Error("template render error", "template", name, "error", err)
    }
}
```

Add `"git.sr.ht/~mr_mattr/slowmonster/internal/timezones"` to the imports of `web/handlers.go`.

- [ ] **Step 4: Update every existing call site to pass `r`**

Run a search for `h.render(w,` in `web/handlers.go` (there are 17 call sites). Update each from:

```go
h.render(w, "...", pageData{...})
```

to:

```go
h.render(w, r, "...", pageData{...})
```

The handlers each already have `r *http.Request` in scope.

- [ ] **Step 5: Run the build**

Run: `go build ./web/...`
Expected: success.

- [ ] **Step 6: Run the tests**

Run: `go test ./web/...`
Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add web/handlers.go
git commit -m "feat: per-request render path that clones and rebinds template funcs"
```

---

## Task 11: `setTimezone` handler and route

**Files:**
- Modify: `web/handlers.go`
- Modify: `web/server.go`

- [ ] **Step 1: Write the handler**

Append to `web/handlers.go`:

```go
// setTimezone validates the submitted IANA name, persists it on the user, and
// re-renders the footer (HTMX) or 303s back to the referer (non-HTMX).
func (h *handlers) setTimezone(w http.ResponseWriter, r *http.Request) {
    userID := userIDFromRequest(r)
    name := strings.TrimSpace(r.FormValue("timezone"))

    if err := timezones.Validate(name); err != nil {
        http.Error(w, "invalid timezone", http.StatusBadRequest)
        return
    }

    if err := auth.UpdateUserTimezone(r.Context(), userID, name); err != nil {
        h.serverError(w, "updating timezone", err)
        return
    }

    if isHTMX(r) {
        loc, lerr := time.LoadLocation(name)
        if lerr != nil {
            // Should not happen — Validate just succeeded — but be safe.
            loc = time.UTC
        }

        h.renderWithLoc(w, "footer", pageData{}, loc, true)

        return
    }

    redirectTo := r.Header.Get("Referer")
    if redirectTo == "" {
        redirectTo = "/"
    }

    http.Redirect(w, r, redirectTo, http.StatusSeeOther)
}
```

Add `"git.sr.ht/~mr_mattr/slowmonster/internal/auth"` to the imports of `web/handlers.go` if not already present.

- [ ] **Step 2: Register the route**

In `web/server.go`, just below the existing `mux.Handle(...)` block for protected routes, add:

```go
mux.Handle("POST /settings/timezone", h.requireAuth(http.HandlerFunc(h.setTimezone)))
```

- [ ] **Step 3: Verify the build**

Run: `go build ./...`
Expected: success.

- [ ] **Step 4: Run all tests**

Run: `go test ./...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add web/handlers.go web/server.go
git commit -m "feat: POST /settings/timezone for saving a user's IANA zone"
```

---

## Task 12: Layout footer template and dialog

**Files:**
- Modify: `web/templates/layout.html`

- [ ] **Step 1: Append the `footer` block to the layout**

Read `web/templates/layout.html`. Append the following at the end of the file (after the existing `{{define "nav"}}...{{end}}` block):

```html
{{define "footer"}}
<div id="footer">
  <footer>
    <button type="button" class="link-button"
            onclick="document.getElementById('tz-dialog').showModal()">
      Timezone: {{.TimezoneName}}
    </button>
  </footer>

  <dialog id="tz-dialog">
    <form method="POST" action="/settings/timezone"
          hx-post="/settings/timezone" hx-target="#footer" hx-swap="outerHTML"
          hx-on::after-request="document.getElementById('tz-dialog').close()">
      <label>Timezone
        <select name="timezone" required>
          {{range $z := .IANAZones}}
          <option value="{{$z}}"{{if eq $z $.TimezoneName}} selected{{end}}>{{$z}}</option>
          {{end}}
        </select>
      </label>
      <div class="dialog-actions">
        <button type="submit">Save</button>
        <button type="button"
                onclick="document.getElementById('tz-dialog').close()">Cancel</button>
      </div>
    </form>
  </dialog>

  {{if not .TimezoneIsSet}}
  <script>
    (function () {
      var tz = Intl.DateTimeFormat().resolvedOptions().timeZone;
      if (!tz) return;
      var fd = new FormData();
      fd.append('timezone', tz);
      fd.append('auto', '1');
      fetch('/settings/timezone', {method: 'POST', body: fd, credentials: 'same-origin'})
        .then(function (r) { if (r.ok) location.reload(); });
    })();
  </script>
  {{end}}
</div>
{{end}}
```

- [ ] **Step 2: Verify the templates still parse**

Run: `go build ./web/...`
Expected: success. (Templates parse at server startup, but the `go:embed` and `template.New(...).ParseFS(...)` happen in `web/server.go`'s `NewServer`.)

Run: `go test ./web/...`
Expected: PASS.

- [ ] **Step 3: Commit**

```bash
git add web/templates/layout.html
git commit -m "feat: add footer template with timezone link, dialog, auto-detect"
```

---

## Task 13: Include the footer on every authenticated full-page template

**Files:**
- Modify: `web/templates/ticket_list_page.html`
- Modify: `web/templates/ticket_detail_page.html`
- Modify: `web/templates/current_timers.html`
- Modify: `web/templates/ticket_form.html`

- [ ] **Step 1: Add `{{template "footer" .}}` to `ticket_list_page.html`**

Read `web/templates/ticket_list_page.html`. Replace its content with:

```html
{{define "ticket_list_page.html"}}
<!DOCTYPE html>
<html lang="en">
<head>
  {{template "head"}}
  <title>Tickets - slowmonster</title>
</head>
<body>
  {{template "nav"}}
  <main>
    <div class="page-header">
      <h1>Tickets</h1>
      <a href="/tickets/new" class="button">New Ticket</a>
    </div>
    {{template "ticket_list" .}}
  </main>
  {{template "footer" .}}
</body>
</html>
{{end}}
```

- [ ] **Step 2: Add `{{template "footer" .}}` to `ticket_detail_page.html`**

Read `web/templates/ticket_detail_page.html`. Add `{{template "footer" .}}` immediately before `</body>`. Do not change anything else.

- [ ] **Step 3: Add `{{template "footer" .}}` to `current_timers.html`**

Read `web/templates/current_timers.html`. Add `{{template "footer" .}}` immediately before `</body>`. Do not change anything else.

- [ ] **Step 4: Add `{{template "footer" .}}` to `ticket_form.html`**

Read `web/templates/ticket_form.html`. Add `{{template "footer" .}}` immediately before `</body>`. Do not change anything else.

- [ ] **Step 5: Verify the build**

Run: `go build ./web/...`
Expected: success.

- [ ] **Step 6: Run the web tests**

Run: `go test ./web/...`
Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add web/templates/ticket_list_page.html web/templates/ticket_detail_page.html web/templates/current_timers.html web/templates/ticket_form.html
git commit -m "feat: include footer on all authenticated full-page templates"
```

---

## Task 14: CSS for footer and dialog

**Files:**
- Modify: `web/static/style.css`

- [ ] **Step 1: Append footer and dialog styles**

Read `web/static/style.css`. Append:

```css
footer {
    margin-top: 2rem;
    padding: 1rem 0;
    border-top: 1px solid #e5e5e5;
    text-align: center;
    color: #666;
    font-size: 0.875rem;
}

footer .link-button {
    color: inherit;
}

dialog {
    border: 1px solid #ccc;
    border-radius: 4px;
    padding: 1.5rem;
    min-width: 320px;
}

dialog::backdrop {
    background: rgba(0, 0, 0, 0.4);
}

dialog form {
    display: flex;
    flex-direction: column;
    gap: 1rem;
}

dialog .dialog-actions {
    display: flex;
    justify-content: flex-end;
    gap: 0.5rem;
}
```

- [ ] **Step 2: Verify the build**

Run: `go build ./web/...`
Expected: success.

- [ ] **Step 3: Commit**

```bash
git add web/static/style.css
git commit -m "style: footer and dialog CSS"
```

---

## Task 15: Manual verification (UI smoke test)

**Files:** none — manual.

- [ ] **Step 1: Run the local dev stack**

Run: `just dev`
Expected: db comes up, migrations run (including the new 17), server starts.

- [ ] **Step 2: Sign in and confirm auto-detect**

In a browser:
1. Visit the local URL, log in.
2. Observe the page reloads once (auto-detect script firing).
3. The footer reads `Timezone: <browser's IANA name>`.
4. Open the database (`psql` via the compose) and confirm `users.timezone` is now non-NULL for the logged-in user.

- [ ] **Step 3: Confirm display uses the user's zone**

1. From the ticket list, open a ticket that has a `closed_at` or `start_time`.
2. Note the displayed time.
3. In the dialog, switch to a wildly different zone (e.g., `Asia/Tokyo` if you're in NY).
4. After save, the displayed time shifts.

- [ ] **Step 4: Confirm form round-trip**

1. Edit a ticket; set `start_time` to `2026-04-29T15:00`.
2. Save, then re-open the edit form.
3. The input still shows `2026-04-29T15:00` (no drift across zones).
4. Switch the timezone to a different zone and reload — the input now shows the *equivalent* time in that zone, but the underlying instant is unchanged.

- [ ] **Step 5: Confirm the auto-detect script no longer emits**

View the HTML source of any authenticated page. The `<script>` block from `{{if not .TimezoneIsSet}}` should be absent.

- [ ] **Step 6: Tear down**

Run: `just clear-dev`

---

## Task 16: Lint and final test run

**Files:** none — verification.

- [ ] **Step 1: Run the linter**

Run: `just lint`
Expected: clean. The previous `gosmopolitan` nolint comment in `web/handlers.go` is gone, and the linter is happy because `parseFormDateTime` now takes an explicit location.

- [ ] **Step 2: Run all tests with race detection**

Run: `just test`
Expected: PASS.

- [ ] **Step 3: Format**

Run: `just format`
Expected: no changes (or trivial whitespace).

- [ ] **Step 4: If `format` produced changes, commit them**

```bash
git add -u
git commit -m "chore: gofumpt"
```

(Skip the commit if there were no changes.)

---
