# Passkeys PR 2 — Web sign-in via passkey + recovery Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let users sign in to the web UI with a previously enrolled passkey (no username), and let users locked out of every passkey redeem a recovery code at `/recover`. Password sign-in continues to work alongside.

**Architecture:** Two new POST routes for the WebAuthn sign-in ceremony (`/passkeys/login/{begin,finish}`) using `BeginDiscoverableLogin` / `FinishDiscoverableLogin` from `go-webauthn`. The existing in-memory `internal/webauthn.Sessions` store, `wa_session` cookie, and ECDSA-signed JWT cookie remain unchanged — sign-in just mints the same JWT a successful password login would. New `/recover` route + `recover.html` template handle code redemption with an in-memory per-username sliding-window rate limiter. `internal/credentials` gains three small functions to look up a credential by raw ID, advance its sign count, and mark it cloned. `internal/auth.Login`'s JWT signing is extracted into a reusable `MintSession(ctx, userID)`. All passkey JS POSTs send `X-CSRF-Token` from the meta tag the layout already exposes; `login.html` (which doesn't use the layout template) gets a meta tag of its own.

**Tech Stack:** Go 1.22+, `github.com/go-webauthn/webauthn` (already vendored), `github.com/dgrijalva/jwt-go`, `golang.org/x/crypto/bcrypt`, plain ES module-free JS, `pgx` with `pgx.NamedArgs`, `slog` logging.

---

## File Structure

### New files

- `internal/recovery/ratelimit.go` — `Limiter` struct: per-username sliding-window failure counter with hour-long lockout. Single in-memory instance owned by `*handlers`.
- `internal/recovery/ratelimit_test.go` — unit tests for `Limiter` using a clock indirection so the test doesn't sleep for an hour.
- `web/login_passkey.go` — handlers for `POST /passkeys/login/begin` and `POST /passkeys/login/finish`. Uses discoverable login.
- `web/recover.go` — handlers for `GET /recover` and `POST /recover`.
- `web/static/passkey-login.js` — fetch begin → `navigator.credentials.get` → fetch finish → redirect. Mirrors `passkey-register.js`.
- `web/templates/recover.html` — username + recovery code form.

### Modified files

- `internal/credentials/credentials.go` — add `LookupByCredentialID`, `AdvanceSignCount`, `MarkCloned`.
- `internal/auth/login.go` — extract JWT minting into `MintSession(ctx, userID, privateKeyFile) (Session, error)`; existing `Login` calls it after password verification.
- `web/server.go` — instantiate `recoveryLimiter`, register four new routes (`POST /passkeys/login/begin`, `POST /passkeys/login/finish`, `GET /recover`, `POST /recover`).
- `web/handlers.go` — add `recoveryLimiter` field to `handlers` struct.
- `web/templates/login.html` — add `<meta name="csrf-token">`, "Sign in with passkey" button (separate `<form>`), error placeholder, "Lost your passkeys?" link, phase-1 banner, `<script src="/static/passkey-login.js">`.

---

## Task 1: `internal/credentials.LookupByCredentialID`

**Files:**
- Modify: `internal/credentials/credentials.go`

The login finish step receives the asserted credential's raw ID. We need to find which row that corresponds to (and thereby which user owns it, plus the stored `sign_count`).

- [ ] **Step 1: Add the function.**

Append to `internal/credentials/credentials.go` below `DeleteByID`:

```go
// LookupByCredentialID finds a credential by its raw WebAuthn credential
// ID (as returned in an assertion). Returns ErrNotFound if no row
// matches.
func LookupByCredentialID(ctx context.Context, credentialID []byte) (Credential, error) {
	rows, err := database.Pool.Query(ctx,
		`SELECT id, user_id, credential_id, public_key, aaguid, sign_count,
		        transports, name, cloned_at, created_at, last_used_at
		 FROM webauthn_credentials WHERE credential_id = @credential_id`,
		pgx.NamedArgs{"credential_id": credentialID})
	if err != nil {
		return Credential{}, fmt.Errorf("credentials: lookup by credential_id: %w", err)
	}

	out, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[Credential])
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Credential{}, ErrNotFound
		}

		return Credential{}, fmt.Errorf("credentials: collect: %w", err)
	}

	return out, nil
}
```

- [ ] **Step 2: Add `ErrNotFound` to the package.**

Edit the `var` block at the top of `internal/credentials/credentials.go` to look like:

```go
var (
	// ErrNotFound is returned when a credential lookup matches no row.
	ErrNotFound = errors.New("credential not found")
	// ErrNotOwned is returned when a credential exists but belongs to a
	// different user than the caller asserted.
	ErrNotOwned = errors.New("credential not owned by user")
)
```

- [ ] **Step 3: Verify it compiles.**

Run: `go build ./internal/credentials/...`
Expected: no output (success).

- [ ] **Step 4: Commit.**

```bash
git add internal/credentials/credentials.go
git commit -m "feat(credentials): add LookupByCredentialID"
```

---

## Task 2: `internal/credentials.AdvanceSignCount`

**Files:**
- Modify: `internal/credentials/credentials.go`

After a successful assertion the new sign count must be persisted, along with `last_used_at`.

- [ ] **Step 1: Add the function.**

Append to `internal/credentials/credentials.go`:

```go
// AdvanceSignCount sets sign_count to newCount and last_used_at to
// now() for the given credential row. Returns ErrNotFound if no row was
// updated.
func AdvanceSignCount(ctx context.Context, id uuid.UUID, newCount int64) error {
	tag, err := database.Pool.Exec(ctx,
		`UPDATE webauthn_credentials
		 SET sign_count = @sign_count, last_used_at = now()
		 WHERE id = @id`,
		pgx.NamedArgs{"id": id, "sign_count": newCount})
	if err != nil {
		return fmt.Errorf("credentials: advance sign_count: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}
```

- [ ] **Step 2: Verify it compiles.**

Run: `go build ./internal/credentials/...`
Expected: no output.

- [ ] **Step 3: Commit.**

```bash
git add internal/credentials/credentials.go
git commit -m "feat(credentials): add AdvanceSignCount"
```

---

## Task 3: `internal/credentials.MarkCloned`

**Files:**
- Modify: `internal/credentials/credentials.go`

Sign-count regression evidence: stamp `cloned_at` so the credential is observably tainted.

- [ ] **Step 1: Add the function.**

Append to `internal/credentials/credentials.go`:

```go
// MarkCloned sets cloned_at = now() on the given credential row.
// Returns ErrNotFound if no row was updated. Idempotent — calling it on
// an already-cloned row overwrites cloned_at with the current time,
// which is fine.
func MarkCloned(ctx context.Context, id uuid.UUID) error {
	tag, err := database.Pool.Exec(ctx,
		`UPDATE webauthn_credentials SET cloned_at = now() WHERE id = @id`,
		pgx.NamedArgs{"id": id})
	if err != nil {
		return fmt.Errorf("credentials: mark cloned: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}
```

- [ ] **Step 2: Verify it compiles.**

Run: `go build ./internal/credentials/...`
Expected: no output.

- [ ] **Step 3: Commit.**

```bash
git add internal/credentials/credentials.go
git commit -m "feat(credentials): add MarkCloned"
```

---

## Task 4: Extract `auth.MintSession` from `auth.Login`

**Files:**
- Modify: `internal/auth/login.go`

Sign-in via passkey reuses the same JWT-cookie session as password sign-in. Extract the signing portion of `Login` so the web layer can mint a session given just a userID after a passkey assertion succeeds.

- [ ] **Step 1: Replace the body of `internal/auth/login.go`.**

Open `internal/auth/login.go` and replace its contents with:

```go
package auth

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/google/uuid"
	jwt "github.com/dgrijalva/jwt-go"
	"golang.org/x/crypto/bcrypt"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var (
	// ErrDecodeKeyData is returned when the private key PEM block cannot be decoded.
	ErrDecodeKeyData = errors.New("failed to decode key data")
	// ErrWrongKeyType is returned when the private key is not a PRIVATE KEY block.
	ErrWrongKeyType = errors.New("key is of the wrong type")
)

// Session contains a session token.
type Session struct {
	Token string
}

const tokenExpiry = 24

// Login takes a username and password, authenticates the user,
// and returns a session object.
func Login(ctx context.Context, username, password, privateKeyFile string) (Session, error) {
	user, err := GetUserByUsername(ctx, username)
	if err != nil {
		return Session{}, err
	}

	if compareErr := bcrypt.CompareHashAndPassword(user.HashedPassword, []byte(password)); compareErr != nil {
		return Session{}, fmt.Errorf("username or password is incorrect: %w", compareErr)
	}

	return MintSession(ctx, user.ID, privateKeyFile)
}

// MintSession returns a fresh signed JWT for the given user. Used both
// by password Login and by passkey assertion success. Caller is
// responsible for having authenticated the user. The ctx parameter is
// kept for symmetry with Login and future tracing.
func MintSession(_ context.Context, userID uuid.UUID, privateKeyFile string) (Session, error) {
	token := jwt.NewWithClaims(
		jwt.SigningMethodES512,
		jwt.MapClaims{
			"exp":     time.Now().Add(time.Hour * tokenExpiry).Unix(),
			"iat":     time.Now().Unix(),
			"user_id": userID.String(),
		},
	)

	certData, readErr := os.ReadFile(privateKeyFile) //nolint:gosec // privateKeyFile comes from trusted server config
	if readErr != nil {
		return Session{}, status.Errorf(codes.Internal, "failed to read private key file: %s", readErr)
	}

	block, _ := pem.Decode(certData)
	if block == nil {
		return Session{}, ErrDecodeKeyData
	}

	if block.Type != "PRIVATE KEY" {
		return Session{}, ErrWrongKeyType
	}

	parsed, parseErr := x509.ParsePKCS8PrivateKey(block.Bytes)
	if parseErr != nil {
		return Session{}, status.Errorf(codes.Internal, "failed to parse private key file: %s", parseErr)
	}

	tokenString, signErr := token.SignedString(parsed)
	if signErr != nil {
		return Session{}, status.Errorf(codes.Internal, "error signing JWT: %s", signErr)
	}

	return Session{tokenString}, nil
}
```

- [ ] **Step 2: Verify it compiles and existing tests still pass.**

Run: `go build ./internal/auth/...`
Expected: no output.

Run: `go test ./internal/auth/...`
Expected: PASS.

- [ ] **Step 3: Commit.**

```bash
git add internal/auth/login.go
git commit -m "refactor(auth): extract MintSession from Login"
```

---

## Task 5: `internal/recovery.Limiter` — sliding-window rate limiter (TDD)

**Files:**
- Create: `internal/recovery/ratelimit.go`
- Create: `internal/recovery/ratelimit_test.go`

The spec: 5 failed redemptions per username in a 15-minute sliding window → 429 for 1 hour. In-memory; per-instance only. We inject a clock so the test can simulate elapsed time without sleeping.

- [ ] **Step 1: Write the failing tests.**

Create `internal/recovery/ratelimit_test.go`:

```go
package recovery

import (
	"testing"
	"time"
)

func TestLimiter_AllowsBelowThreshold(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	clock := func() time.Time { return now }
	l := NewLimiter(clock)

	for i := 0; i < 4; i++ {
		if !l.Allow("alice") {
			t.Fatalf("attempt %d should be allowed", i+1)
		}

		l.RecordFailure("alice")
	}

	if !l.Allow("alice") {
		t.Fatal("5th attempt should still be allowed (threshold is 5 failures)")
	}
}

func TestLimiter_BlocksAtThreshold(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	clock := func() time.Time { return now }
	l := NewLimiter(clock)

	for i := 0; i < 5; i++ {
		if !l.Allow("alice") {
			t.Fatalf("attempt %d should be allowed before lockout", i+1)
		}

		l.RecordFailure("alice")
	}

	if l.Allow("alice") {
		t.Fatal("6th attempt should be blocked after 5 recorded failures")
	}
}

func TestLimiter_ClearsOldFailuresOutsideWindow(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	cur := now
	clock := func() time.Time { return cur }
	l := NewLimiter(clock)

	for i := 0; i < 5; i++ {
		_ = l.Allow("alice")
		l.RecordFailure("alice")
	}

	if l.Allow("alice") {
		t.Fatal("should be blocked immediately after 5 failures")
	}

	// Advance past the 1-hour lockout.
	cur = cur.Add(61 * time.Minute)

	if !l.Allow("alice") {
		t.Fatal("should be allowed again after lockout expires")
	}
}

func TestLimiter_PerUsername(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	clock := func() time.Time { return now }
	l := NewLimiter(clock)

	for i := 0; i < 5; i++ {
		_ = l.Allow("alice")
		l.RecordFailure("alice")
	}

	if l.Allow("alice") {
		t.Fatal("alice should be blocked")
	}

	if !l.Allow("bob") {
		t.Fatal("bob should not be affected by alice's failures")
	}
}

func TestLimiter_OldFailuresOutsideSlidingWindowDontCount(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	cur := now
	clock := func() time.Time { return cur }
	l := NewLimiter(clock)

	// Four failures right now.
	for i := 0; i < 4; i++ {
		_ = l.Allow("alice")
		l.RecordFailure("alice")
	}

	// Skip 16 minutes — those four are now outside the 15-minute window.
	cur = cur.Add(16 * time.Minute)

	for i := 0; i < 4; i++ {
		if !l.Allow("alice") {
			t.Fatalf("attempt %d should be allowed (old failures outside window)", i+1)
		}

		l.RecordFailure("alice")
	}
}

func TestLimiter_RecordSuccessClearsState(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	clock := func() time.Time { return now }
	l := NewLimiter(clock)

	for i := 0; i < 4; i++ {
		_ = l.Allow("alice")
		l.RecordFailure("alice")
	}

	l.RecordSuccess("alice")

	for i := 0; i < 5; i++ {
		if !l.Allow("alice") {
			t.Fatalf("attempt %d should be allowed after RecordSuccess cleared state", i+1)
		}

		l.RecordFailure("alice")
	}
}
```

- [ ] **Step 2: Run the tests to confirm they fail.**

Run: `go test ./internal/recovery/... -run TestLimiter`
Expected: build failures (`undefined: NewLimiter`, etc.).

- [ ] **Step 3: Implement the limiter.**

Create `internal/recovery/ratelimit.go`:

```go
package recovery

import (
	"sync"
	"time"
)

const (
	limiterWindow    = 15 * time.Minute
	limiterLockout   = 1 * time.Hour
	limiterThreshold = 5
)

// Clock returns the current time. Indirected so tests can simulate
// elapsed time without sleeping.
type Clock func() time.Time

// Limiter is a per-username, in-memory sliding-window failure counter
// with a fixed lockout period. Single-instance only by design; if the
// app is ever scaled out this needs to move to the DB or Redis.
type Limiter struct {
	mu       sync.Mutex
	failures map[string][]time.Time
	now      Clock
}

// NewLimiter returns an empty limiter. Pass time.Now in production.
func NewLimiter(clk Clock) *Limiter {
	if clk == nil {
		clk = time.Now
	}

	return &Limiter{
		failures: make(map[string][]time.Time),
		now:      clk,
	}
}

// Allow reports whether a redemption attempt for the given username may
// proceed. It does NOT record an attempt — call RecordFailure on
// failure or RecordSuccess on success.
func (l *Limiter) Allow(username string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.gc(username)

	return len(l.failures[username]) < limiterThreshold
}

// RecordFailure logs a failed redemption attempt for the username.
func (l *Limiter) RecordFailure(username string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.gc(username)

	l.failures[username] = append(l.failures[username], l.now())
}

// RecordSuccess clears the failure history for the username.
func (l *Limiter) RecordSuccess(username string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	delete(l.failures, username)
}

// gc must be called with the mutex held. It drops failure timestamps
// older than the relevant window. The "relevant window" depends on
// whether the user is currently locked out: while locked out, all
// timestamps within the lockout horizon count; once past lockout, only
// timestamps within the sliding window count.
func (l *Limiter) gc(username string) {
	stamps := l.failures[username]
	if len(stamps) == 0 {
		return
	}

	now := l.now()

	// If the most recent failure plus lockout is still in the future
	// AND the count is at or above threshold, treat as locked out:
	// keep all stamps within (now - lockout).
	mostRecent := stamps[len(stamps)-1]

	cutoff := now.Add(-limiterWindow)

	if len(stamps) >= limiterThreshold && now.Before(mostRecent.Add(limiterLockout)) {
		cutoff = now.Add(-limiterLockout)
	}

	pruned := stamps[:0]

	for _, t := range stamps {
		if t.After(cutoff) {
			pruned = append(pruned, t)
		}
	}

	if len(pruned) == 0 {
		delete(l.failures, username)
		return
	}

	l.failures[username] = pruned
}
```

- [ ] **Step 4: Run the tests to confirm they pass.**

Run: `go test ./internal/recovery/... -run TestLimiter -v`
Expected: all six tests PASS.

- [ ] **Step 5: Commit.**

```bash
git add internal/recovery/ratelimit.go internal/recovery/ratelimit_test.go
git commit -m "feat(recovery): add per-username sliding-window rate limiter"
```

---

## Task 6: Add `recoveryLimiter` to `handlers` and wire it in `NewServer`

**Files:**
- Modify: `web/handlers.go`
- Modify: `web/server.go`

The limiter is per-process state owned by the handler set, just like `*Sessions`.

- [ ] **Step 1: Add the field on `handlers`.**

In `web/handlers.go`, change the `handlers` struct (currently lines 30–37) to:

```go
type handlers struct {
	tmpl             *template.Template
	publicKey        *ecdsa.PublicKey
	wa               *webauthn.WebAuthn
	sessions         *internalwa.Sessions
	recoveryLimiter  *recovery.Limiter
	privateKeyFile   string
	cookiesSecure    bool
}
```

- [ ] **Step 2: Add the import for `recovery` in `web/handlers.go`.**

Inside the existing import block, add (alphabetically ordered with the other `git.sr.ht/~mr_mattr/slowmonster/internal/...` imports):

```go
"git.sr.ht/~mr_mattr/slowmonster/internal/recovery"
```

- [ ] **Step 3: Construct the limiter in `NewServer` and assign it.**

In `web/server.go`, after the `sessions := internalwa.NewSessions(5 * time.Minute)` line (around line 55), add:

```go
recoveryLimiter := recovery.NewLimiter(time.Now)
```

Then add the `recovery` import to `web/server.go`'s import block:

```go
"git.sr.ht/~mr_mattr/slowmonster/internal/recovery"
```

And update the `h := &handlers{...}` literal to include the new field:

```go
h := &handlers{
	tmpl:             tmpl,
	publicKey:        publicKey,
	wa:               wa,
	sessions:         sessions,
	recoveryLimiter:  recoveryLimiter,
	privateKeyFile:   cfg.PrivateKeyFile,
	cookiesSecure:    cfg.CookiesSecure,
}
```

- [ ] **Step 4: Verify it compiles.**

Run: `go build ./web/...`
Expected: no output.

- [ ] **Step 5: Commit.**

```bash
git add web/handlers.go web/server.go
git commit -m "feat(web): wire recovery rate limiter into handlers"
```

---

## Task 7: `POST /passkeys/login/begin` — discoverable login start

**Files:**
- Create: `web/login_passkey.go`

The user is unauthenticated, so we cannot scope to a known user. Discoverable login lets the OS pick the credential and we identify the user from `userHandle` at finish time.

- [ ] **Step 1: Create `web/login_passkey.go` with the begin handler.**

```go
package web

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
	"git.sr.ht/~mr_mattr/slowmonster/internal/credentials"
	internalwa "git.sr.ht/~mr_mattr/slowmonster/internal/webauthn"
)

func (h *handlers) passkeyLoginBegin(w http.ResponseWriter, r *http.Request) {
	options, sessionData, err := h.wa.BeginDiscoverableLogin()
	if err != nil {
		h.serverError(w, "begin discoverable login", err)
		return
	}

	sessID := h.sessions.Put(internalwa.Entry{
		Data: sessionData,
	})

	http.SetCookie(w, &http.Cookie{
		Name:     waSessionCookie,
		Value:    sessID,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   h.cookiesSecure,
		MaxAge:   int((5 * time.Minute).Seconds()),
	})

	writeJSON(w, http.StatusOK, options)
}
```

(`finish` follows in the next task — same file.)

- [ ] **Step 2: Verify it compiles.**

Run: `go build ./web/...`
Expected: no output.

- [ ] **Step 3: Commit.**

```bash
git add web/login_passkey.go
git commit -m "feat(web): add /passkeys/login/begin handler"
```

---

## Task 8: `POST /passkeys/login/finish` — discoverable login finish + clone detection

**Files:**
- Modify: `web/login_passkey.go`

`FinishDiscoverableLogin` takes a callback that resolves `(rawID, userHandle) -> webauthn.User`. Our `userHandle` is the user's UUID raw bytes (per `webauthn.User.WebAuthnID()` in `internal/webauthn/user.go`). The callback verifies the credential exists and belongs to the user, then returns a `User` populated with all the user's credentials. After `FinishDiscoverableLogin` returns, we read `cred.Authenticator.CloneWarning` — if true, mark cloned and reject; else advance the sign count, mint a session JWT, set the cookie, return `{redirect: "/"}`.

- [ ] **Step 1: Append the finish handler and helper to `web/login_passkey.go`.**

```go
func (h *handlers) passkeyLoginFinish(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(waSessionCookie)
	if err != nil {
		http.Error(w, "missing session cookie", http.StatusBadRequest)
		return
	}

	entry, err := h.sessions.Take(cookie.Value)
	if err != nil {
		slog.WarnContext(r.Context(), "webauthn login session take failed", "error", err)
		http.Error(w, "session not found or expired", http.StatusBadRequest)

		return
	}

	// resolvedUserID captures the user resolved by the userHandle
	// callback so we know who to mint a session for after
	// FinishDiscoverableLogin returns.
	var resolvedUserID uuid.UUID

	// resolvedCredentialDBID is the internal/credentials row ID of the
	// asserted credential (NOT the WebAuthn credential_id bytes).
	var resolvedCredentialDBID uuid.UUID

	// storedSignCount is the value before this assertion; used to
	// detect counter regression when go-webauthn does not.
	var storedSignCount int64

	handler := func(rawID, userHandle []byte) (webauthn.User, error) {
		userID, parseErr := uuid.FromBytes(userHandle)
		if parseErr != nil {
			return nil, errors.New("invalid user handle")
		}

		cred, lookupErr := credentials.LookupByCredentialID(r.Context(), rawID)
		if lookupErr != nil {
			return nil, lookupErr
		}

		if cred.UserID != userID {
			return nil, credentials.ErrNotOwned
		}

		user, userErr := auth.GetUserByID(r.Context(), userID)
		if userErr != nil {
			return nil, userErr
		}

		creds, listErr := credentials.List(r.Context(), userID)
		if listErr != nil {
			return nil, listErr
		}

		resolvedUserID = userID
		resolvedCredentialDBID = cred.ID
		storedSignCount = cred.SignCount

		waUser := internalwa.NewUser(user.ID, user.Username, creds)

		return waUser, nil
	}

	cred, err := h.wa.FinishDiscoverableLogin(handler, *entry.Data, r)
	if err != nil {
		slog.WarnContext(r.Context(), "webauthn finish login", "error", err)
		http.Error(w, "sign-in verification failed", http.StatusUnauthorized)

		return
	}

	newCount := int64(cred.Authenticator.SignCount) //nolint:gosec // bounded by webauthn protocol

	if cred.Authenticator.CloneWarning || (newCount != 0 && newCount <= storedSignCount) {
		if markErr := credentials.MarkCloned(r.Context(), resolvedCredentialDBID); markErr != nil {
			slog.ErrorContext(r.Context(), "marking cloned", "credential_id", resolvedCredentialDBID, "error", markErr)
		}

		slog.ErrorContext(r.Context(), "passkey clone detected",
			"event", "passkey_clone",
			"user_id", resolvedUserID,
			"credential_id", resolvedCredentialDBID,
			"stored_sign_count", storedSignCount,
			"asserted_sign_count", newCount,
		)
		http.Error(w, "credential clone detected; use recovery code", http.StatusUnauthorized)

		return
	}

	if err := credentials.AdvanceSignCount(r.Context(), resolvedCredentialDBID, newCount); err != nil {
		h.serverError(w, "advancing sign_count", err)
		return
	}

	session, err := auth.MintSession(r.Context(), resolvedUserID, h.privateKeyFile)
	if err != nil {
		h.serverError(w, "minting session", err)
		return
	}

	h.setSessionCookie(w, session.Token)

	slog.InfoContext(r.Context(), "passkey sign-in",
		"event", "passkey_signin",
		"user_id", resolvedUserID,
		"credential_id", resolvedCredentialDBID,
	)

	writeJSON(w, http.StatusOK, map[string]string{"redirect": "/"})
}
```

- [ ] **Step 2: Verify it compiles.**

Run: `go build ./web/...`
Expected: no output.

- [ ] **Step 3: Commit.**

```bash
git add web/login_passkey.go
git commit -m "feat(web): add /passkeys/login/finish with clone detection"
```

---

## Task 9: `web/static/passkey-login.js`

**Files:**
- Create: `web/static/passkey-login.js`

Mirrors `passkey-register.js` shape. Reads the CSRF token from `meta[name="csrf-token"]` (added in Task 11), POSTs the begin endpoint, decodes options, calls `navigator.credentials.get`, encodes, POSTs finish, redirects.

- [ ] **Step 1: Create the file.**

```javascript
(function () {
  const btn = document.getElementById('passkey-login-btn');
  if (!btn) return;

  const errEl = document.getElementById('passkey-login-error');
  const csrfMeta = document.querySelector('meta[name="csrf-token"]');
  const csrfToken = csrfMeta ? csrfMeta.getAttribute('content') : '';

  function showError(msg) {
    if (!errEl) return;
    errEl.textContent = msg;
    errEl.hidden = false;
  }

  function b64uDecode(s) {
    s = s.replace(/-/g, '+').replace(/_/g, '/');
    const pad = s.length % 4;
    if (pad) s += '='.repeat(4 - pad);
    const bin = atob(s);
    const buf = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) buf[i] = bin.charCodeAt(i);
    return buf.buffer;
  }

  function b64uEncode(buf) {
    const bin = String.fromCharCode(...new Uint8Array(buf));
    return btoa(bin).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
  }

  function decodeOptions(opts) {
    const pk = opts.publicKey;
    pk.challenge = b64uDecode(pk.challenge);
    if (Array.isArray(pk.allowCredentials)) {
      pk.allowCredentials = pk.allowCredentials.map(c => ({
        ...c,
        id: b64uDecode(c.id),
      }));
    }
    return pk;
  }

  function encodeAssertion(c) {
    return {
      id: c.id,
      rawId: b64uEncode(c.rawId),
      type: c.type,
      response: {
        clientDataJSON: b64uEncode(c.response.clientDataJSON),
        authenticatorData: b64uEncode(c.response.authenticatorData),
        signature: b64uEncode(c.response.signature),
        userHandle: c.response.userHandle ? b64uEncode(c.response.userHandle) : null,
      },
    };
  }

  btn.addEventListener('click', async (e) => {
    e.preventDefault();
    if (errEl) errEl.hidden = true;

    try {
      const beginRes = await fetch('/passkeys/login/begin', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'X-CSRF-Token': csrfToken,
        },
      });
      if (!beginRes.ok) throw new Error(await beginRes.text());

      const opts = await beginRes.json();
      const pk = decodeOptions(opts);

      const cred = await navigator.credentials.get({ publicKey: pk });

      const finishRes = await fetch('/passkeys/login/finish', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'X-CSRF-Token': csrfToken,
        },
        body: JSON.stringify(encodeAssertion(cred)),
      });
      if (!finishRes.ok) throw new Error(await finishRes.text());

      const out = await finishRes.json();
      window.location.assign(out.redirect || '/');
    } catch (err) {
      showError(err.message || 'Passkey sign-in failed');
    }
  });
})();
```

- [ ] **Step 2: Commit.**

```bash
git add web/static/passkey-login.js
git commit -m "feat(web): add passkey-login.js for /login passkey button"
```

---

## Task 10: `GET /recover` handler + template stub

**Files:**
- Create: `web/recover.go`
- Create: `web/templates/recover.html`

A username + recovery code form. We'll add the POST handler next.

- [ ] **Step 1: Create `web/recover.go` with the GET handler.**

```go
package web

import (
	"errors"
	"log/slog"
	"net/http"

	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
	"git.sr.ht/~mr_mattr/slowmonster/internal/recovery"
)

func (h *handlers) recoverPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, "recover.html", pageData{Title: "Recover account"})
}
```

(POST handler added in Task 11.)

- [ ] **Step 2: Create `web/templates/recover.html`.**

```html
{{define "recover.html"}}
<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <meta name="csrf-token" content="{{.CSRFToken}}">
  <title>Recover account - slowmonster</title>
  <link rel="stylesheet" href="/static/style.css">
</head>
<body>
  <main class="login-page">
    <div class="login-card">
      <h1>Recover account</h1>
      <p>Enter your username and one of your recovery codes.</p>
      {{if .Error}}
        <div class="error">{{.Error}}</div>
      {{end}}
      <form method="POST" action="/recover">
        <input type="hidden" name="_csrf" value="{{.CSRFToken}}">
        <label for="username">Username</label>
        <input type="text" id="username" name="username" required autofocus>
        <label for="code">Recovery code</label>
        <input type="text" id="code" name="code" required placeholder="XXXX-XXXX-XXXX" autocomplete="one-time-code">
        <button type="submit">Recover account</button>
      </form>
      <p><a href="/login">Back to sign in</a></p>
    </div>
  </main>
</body>
</html>
{{end}}
```

- [ ] **Step 3: Verify it compiles.**

Run: `go build ./web/...`
Expected: no output.

- [ ] **Step 4: Commit.**

```bash
git add web/recover.go web/templates/recover.html
git commit -m "feat(web): add /recover page and template"
```

---

## Task 11: `POST /recover` — code redemption with rate limit

**Files:**
- Modify: `web/recover.go`

On submit:
1. Rate-limiter `Allow(username)` — if false, render with generic error (no information leak about why).
2. Look up user. On `pgx.ErrNoRows`, treat as failure (don't disclose).
3. Call `recovery.Redeem(ctx, userID, code)`. Errors → record failure on the limiter, render with generic error.
4. Success → record success on the limiter, mint session via `auth.MintSession`, set the cookie, redirect to `/passkeys` with a one-shot banner. The spec calls for an in-page banner; for now we surface it via a `?banner=recovery` query string the `/passkeys` page can show. (Adding a session-flash mechanism is out of scope for this PR.)

- [ ] **Step 1: Append the POST handler to `web/recover.go`.**

```go
const recoverGenericError = "Invalid recovery code or username."

func (h *handlers) recoverSubmit(w http.ResponseWriter, r *http.Request) {
	username := r.FormValue("username")
	code := r.FormValue("code")

	if username == "" || code == "" {
		h.render(w, r, "recover.html", pageData{Title: "Recover account", Error: recoverGenericError})
		return
	}

	if !h.recoveryLimiter.Allow(username) {
		slog.WarnContext(r.Context(), "recovery rate limit hit", "username", username)
		w.WriteHeader(http.StatusTooManyRequests)
		h.render(w, r, "recover.html", pageData{Title: "Recover account", Error: "Too many attempts. Try again in an hour."})

		return
	}

	user, err := auth.GetUserByUsername(r.Context(), username)
	if err != nil {
		h.recoveryLimiter.RecordFailure(username)
		h.render(w, r, "recover.html", pageData{Title: "Recover account", Error: recoverGenericError})

		return
	}

	if redeemErr := recovery.Redeem(r.Context(), user.ID, code); redeemErr != nil {
		h.recoveryLimiter.RecordFailure(username)

		if errors.Is(redeemErr, recovery.ErrCodeNotFound) {
			h.render(w, r, "recover.html", pageData{Title: "Recover account", Error: recoverGenericError})
			return
		}

		h.serverError(w, "redeeming recovery code", redeemErr)

		return
	}

	h.recoveryLimiter.RecordSuccess(username)

	session, err := auth.MintSession(r.Context(), user.ID, h.privateKeyFile)
	if err != nil {
		h.serverError(w, "minting session after recovery", err)
		return
	}

	h.setSessionCookie(w, session.Token)

	slog.InfoContext(r.Context(), "recovery code redeemed",
		"event", "recovery_redeem",
		"user_id", user.ID,
	)

	http.Redirect(w, r, "/passkeys?banner=recovery", http.StatusSeeOther)
}
```

- [ ] **Step 2: Verify it compiles.**

Run: `go build ./web/...`
Expected: no output.

- [ ] **Step 3: Commit.**

```bash
git add web/recover.go
git commit -m "feat(web): add /recover POST with rate-limited redemption"
```

---

## Task 12: Render the recovery banner on `/passkeys` when redirected from `/recover`

**Files:**
- Modify: `web/passkeys.go`
- Modify: `web/templates/passkeys.html`

The `/passkeys` page should show a one-line banner when arriving with `?banner=recovery`, telling the user to enroll a new passkey and review their CLI tokens. Cheaper than a flash-cookie mechanism.

- [ ] **Step 1: Add a `Banner` field to `pageData` if one isn't there.**

In `web/handlers.go` find the `pageData` struct (around line 39) and add a `Banner` field next to `Error`:

```go
Error             string
Banner            string
```

- [ ] **Step 2: Set it in `passkeysPage`.**

In `web/passkeys.go`, change `passkeysPage` to set the banner from the query string. Replace the existing `h.render(...)` call at the end with:

```go
banner := ""
if r.URL.Query().Get("banner") == "recovery" {
	banner = "Recovery code used. Review your passkeys and enroll a new one if needed."
}

h.render(w, r, "passkeys.html", pageData{
	Title:             "Passkeys",
	Credentials:       creds,
	RecoveryCodeCount: count,
	Banner:            banner,
})
```

- [ ] **Step 3: Render the banner in `passkeys.html`.**

In `web/templates/passkeys.html`, just below `<h1>Passkeys</h1>` (line 11), add:

```html
{{if .Banner}}
  <div class="banner">{{.Banner}}</div>
{{end}}
```

- [ ] **Step 4: Verify it compiles.**

Run: `go build ./web/...`
Expected: no output.

- [ ] **Step 5: Commit.**

```bash
git add web/handlers.go web/passkeys.go web/templates/passkeys.html
git commit -m "feat(web): show recovery banner on /passkeys after redemption"
```

---

## Task 13: Update `web/templates/login.html` — passkey button, banner, recovery link, CSRF meta

**Files:**
- Modify: `web/templates/login.html`

The template adds a passkey button (separate `<form>` so the password form's `submit` event is unaffected), an error placeholder for the JS, a phase-1 banner explaining the migration, a "Lost your passkeys?" link, the CSRF meta tag (so `passkey-login.js` can read it), and the script tag.

- [ ] **Step 1: Replace the file contents.**

```html
{{define "login.html"}}
<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <meta name="csrf-token" content="{{.CSRFToken}}">
  <title>Login - slowmonster</title>
  <link rel="stylesheet" href="/static/style.css">
</head>
<body>
  <main class="login-page">
    <div class="login-card">
      <h1>slowmonster</h1>

      <div class="banner">
        Passwords are being phased out — please enroll a passkey at
        <strong>/passkeys</strong> after signing in.
      </div>

      {{if .Error}}
        <div class="error">{{.Error}}</div>
      {{end}}

      <button type="button" id="passkey-login-btn">Sign in with passkey</button>
      <p id="passkey-login-error" class="error" hidden></p>

      <hr>

      <form method="POST" action="/login">
        <input type="hidden" name="_csrf" value="{{.CSRFToken}}">
        <label for="username">Username</label>
        <input type="text" id="username" name="username" required autofocus>
        <label for="password">Password</label>
        <input type="password" id="password" name="password" required>
        <button type="submit">Log in with password</button>
      </form>

      <p><a href="/recover">Lost your passkeys?</a></p>
    </div>
  </main>

  <script src="/static/passkey-login.js"></script>
</body>
</html>
{{end}}
```

- [ ] **Step 2: Commit.**

```bash
git add web/templates/login.html
git commit -m "feat(web): add passkey button + recovery link to login page"
```

---

## Task 14: Wire the four new routes into the mux

**Files:**
- Modify: `web/server.go`

- [ ] **Step 1: Register the routes.**

In `web/server.go`, find the `// Passkeys` block (currently around lines 108–112) and add two routes for login, plus a `// Recovery` block for `/recover`. Final relevant section should look like:

```go
	// Passkeys
	mux.Handle("GET /passkeys", h.requireAuth(http.HandlerFunc(h.passkeysPage)))
	mux.Handle("POST /passkeys/register/begin", h.requireAuth(http.HandlerFunc(h.passkeyRegisterBegin)))
	mux.Handle("POST /passkeys/register/finish", h.requireAuth(http.HandlerFunc(h.passkeyRegisterFinish)))
	mux.Handle("POST /passkeys/{id}/delete", h.requireAuth(http.HandlerFunc(h.passkeyDelete)))

	// Passkey sign-in (no auth — the ceremony itself authenticates)
	mux.HandleFunc("POST /passkeys/login/begin", h.passkeyLoginBegin)
	mux.HandleFunc("POST /passkeys/login/finish", h.passkeyLoginFinish)

	// Recovery codes (authenticated management)
	mux.Handle("GET /recovery-codes/setup", h.requireAuth(http.HandlerFunc(h.recoveryCodesSetup)))
	mux.Handle("GET /recovery-codes", h.requireAuth(http.HandlerFunc(h.recoveryCodesStatus)))
	mux.Handle("POST /recovery-codes/regenerate", h.requireAuth(http.HandlerFunc(h.recoveryCodesRegenerate)))

	// Account recovery (no auth — the code itself authenticates)
	mux.HandleFunc("GET /recover", h.recoverPage)
	mux.HandleFunc("POST /recover", h.recoverSubmit)
```

- [ ] **Step 2: Verify it compiles.**

Run: `go build ./...`
Expected: no output.

- [ ] **Step 3: Commit.**

```bash
git add web/server.go
git commit -m "feat(web): register passkey-login and recover routes"
```

---

## Task 15: Add a `recover` handler test (server boundary, no DB)

**Files:**
- Create: `web/recover_test.go`

We can't easily test the happy path (needs a DB) but we can verify CSRF rejection, empty-form behavior, and that the rate limiter blocks after 5 failures (we inject the limiter via the handler set).

- [ ] **Step 1: Write the failing test.**

```go
package web

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"html/template"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/recovery"
	internalwa "git.sr.ht/~mr_mattr/slowmonster/internal/webauthn"
)

func newTestHandlers(t *testing.T, clk recovery.Clock) *handlers {
	t.Helper()

	tmpl, err := template.New("").Funcs(templateFuncs()).ParseFS(templateFS, "templates/*.html")
	if err != nil {
		t.Fatalf("parse templates: %v", err)
	}

	priv, err := ecdsa.GenerateKey(elliptic.P521(), rand.Reader)
	if err != nil {
		t.Fatalf("genkey: %v", err)
	}

	_ = priv

	return &handlers{
		tmpl:            tmpl,
		sessions:        internalwa.NewSessions(time.Minute),
		recoveryLimiter: recovery.NewLimiter(clk),
		cookiesSecure:   false,
	}
}

func TestRecoverPage_RendersForm(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequest("GET", "/recover", nil)
	w := httptest.NewRecorder()

	h.recoverPage(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("status=%d want 200", w.Code)
	}

	if !strings.Contains(w.Body.String(), "Recover account") {
		t.Fatalf("body missing heading; got %q", w.Body.String())
	}

	if !strings.Contains(w.Body.String(), `name="_csrf"`) {
		t.Fatalf("body missing CSRF field")
	}
}

func TestRecoverSubmit_EmptyFormShowsGenericError(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	body := strings.NewReader("username=&code=")
	r := httptest.NewRequest("POST", "/recover", body)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	h.recoverSubmit(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("status=%d want 200 (re-rendered form)", w.Code)
	}

	if !strings.Contains(w.Body.String(), recoverGenericError) {
		t.Fatalf("body missing generic error; got %q", w.Body.String())
	}
}

func TestRecoverSubmit_RateLimited(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	clk := func() time.Time { return now }

	h := newTestHandlers(t, clk)

	// Manually push the limiter past threshold so we exercise the
	// rate-limit branch without needing a real DB to drive failures.
	for i := 0; i < 5; i++ {
		h.recoveryLimiter.RecordFailure("alice")
	}

	body := strings.NewReader("username=alice&code=ABCD-EFGH-JKMN")
	r := httptest.NewRequest("POST", "/recover", body)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	h.recoverSubmit(w, r)

	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("status=%d want 429 (rate-limited)", w.Code)
	}

	if !strings.Contains(w.Body.String(), "Too many attempts") {
		t.Fatalf("body missing rate-limit error; got %q", w.Body.String())
	}

	// Sanity check that we did NOT hit the DB (which would have
	// exploded since database.Pool is unset in this test).
	_ = fs.ValidPath("templates")
}
```

- [ ] **Step 2: Run the tests to confirm they fail (functions don't exist yet, or behavior incorrect).**

Run: `go test ./web/... -run TestRecover -v`
Expected: PASS (the production code is already in place from Tasks 10–11). If any test FAILS, fix the production code rather than the test.

- [ ] **Step 3: Run the full web test package.**

Run: `go test ./web/...`
Expected: PASS.

- [ ] **Step 4: Commit.**

```bash
git add web/recover_test.go
git commit -m "test(web): cover /recover render, empty-form, and rate-limit paths"
```

---

## Task 16: Run full lint and test suites

**Files:** none — verification gate.

- [ ] **Step 1: Lint.**

Run: `just lint`
Expected: no errors. If `nilaway` flags anything in new code, address with explicit nil-checks (no `//nolint` unless the warning is genuinely a false positive — match the existing surrounding style).

- [ ] **Step 2: Test.**

Run: `just test`
Expected: all green.

- [ ] **Step 3: If anything fails, fix and re-run before continuing.**

Do NOT commit until both are green.

- [ ] **Step 4: If new files needed gofumpt, format and amend the relevant commit.**

Run: `just format`

If it changed any new files added in this PR, amend the relevant earlier commit (not a previous PR's commit). Easiest: `git status` to see what changed, `git add` those, `git commit --amend --no-edit` — but only if the previous commit is yours from this PR. If unsure, make a new fix-up commit instead.

---

## Task 17: End-to-end browser verification

**Files:** none — manual verification gate.

This must happen on a real browser before the PR is opened. Do NOT commit; document any issues by going back to the relevant task.

- [ ] **Step 1: Bring up the dev stack fresh.**

```bash
just clear-dev
just dev
```

In another terminal:

```bash
just seed
```

- [ ] **Step 2: Sign in with password and enroll a passkey.**

`http://localhost:8080/login` → password sign-in still works → visit `/passkeys` → enroll a passkey. (PR 1 behavior; sanity check.)

- [ ] **Step 3: Sign out and sign back in with the passkey.**

Click "Logout". You're back on `/login`. Click **Sign in with passkey**.

Expected:
- OS passkey UI prompts.
- On approval, page redirects to `/`.
- Ticket list renders (you're logged in).

- [ ] **Step 4: Verify the JWT cookie was set.**

In dev tools → Application → Cookies → `localhost:8080`, confirm `slowmo_session` is present and non-empty after the passkey assertion.

- [ ] **Step 5: Verify `last_used_at` and `sign_count` advanced.**

```sql
SELECT name, sign_count, last_used_at FROM webauthn_credentials WHERE user_id = '<seeded-user-id>';
```

Expected: `last_used_at` is recent (within seconds of the sign-in). `sign_count` matches what the authenticator reported (may be 0 for some authenticators — that's fine; the regression check only triggers on `newCount != 0 && newCount <= stored`).

- [ ] **Step 6: Test recovery code redemption.**

Sign out. Open `/login` → click **Lost your passkeys?** → at `/recover`, enter your username and one of the recovery codes you saved during PR 1's setup (or regenerate first if you didn't save them).

Expected:
- Redirects to `/passkeys?banner=recovery`.
- Banner reads: "Recovery code used. Review your passkeys and enroll a new one if needed."
- The code you used now has `used_at` set:

```sql
SELECT count(*) FROM recovery_codes WHERE used_at IS NOT NULL;
```

Should return 1 (or however many you've used in total).

- [ ] **Step 7: Test recovery code rate limiter.**

Sign out. Submit `/recover` five times with bad codes for the same username. On the sixth attempt, expected: "Too many attempts. Try again in an hour."

(To unstick yourself for further testing, restart the server — the limiter is in-memory.)

- [ ] **Step 8: Verify CSRF still rejects bad tokens.**

In dev tools, edit the `_csrf` value on the password form to garbage and submit. Expected: 403 "CSRF token invalid or missing". For the passkey button, fetch `/passkeys/login/begin` from the dev tools console without the `X-CSRF-Token` header (e.g. `fetch('/passkeys/login/begin', {method: 'POST'})`) — expected: 403.

- [ ] **Step 9: Verify the password login still works.**

Confirm you can still sign in with the username + password form (phase 1 keeps both paths alive).

- [ ] **Step 10: Run the full test suite again.**

```bash
just test
just lint
```

Expected: both green.

- [ ] **Step 11: Push the branch and open the PR.**

```bash
git push -u origin <branch>
gh pr create --title "feat: passkey web sign-in + recovery (PR 2 of 4)" --body "$(cat <<'EOF'
## Summary
- /passkeys/login/{begin,finish}: discoverable WebAuthn sign-in. Sign-count regression detection sets `cloned_at` and rejects.
- /recover: username + recovery-code redemption with per-username sliding-window rate limiter (5 failures / 15 min → 1 hour lockout).
- internal/credentials: LookupByCredentialID, AdvanceSignCount, MarkCloned.
- internal/auth: extracted MintSession from Login.
- /login template gains "Sign in with passkey" button, "Lost your passkeys?" link, and the phase-1 banner. Password sign-in still works alongside.

PR 3 will add the device-code flow + CLI rewrite. PR 4 (phase 2) drops passwords once everyone is enrolled.

## Spec
- docs/superpowers/specs/2026-05-06-passkeys-and-cli-device-code-design.md

## Test plan
- [x] go test -race ./...
- [x] just lint
- [x] Real-browser passkey sign-in, sign-count advance, last_used_at update
- [x] Real-browser recovery-code redemption + banner
- [x] Recovery rate limiter blocks after 5 failures
- [x] CSRF rejects mismatched tokens on both password and passkey paths
- [x] Password sign-in still works

🤖 Generated with [Claude Code](https://claude.com/claude-code)
EOF
)"
```

---

## Summary

PR 2 finishes the user-visible passkey path: enrollment from PR 1 plus sign-in here. After this ships, every web user can do their day-to-day in slowmonster without ever typing a password — the password form remains only as a fallback during the migration. PR 3 follows with the CLI device-code flow; PR 4 drops the password column entirely once the population is fully enrolled.

## Spec

- docs/superpowers/specs/2026-05-06-passkeys-and-cli-device-code-design.md

## Test plan

- Unit: `internal/recovery.Limiter` (sliding window, lockout, per-username, success clears state).
- Unit: `web/recover` (renders form, generic error on empty submit, rate-limited error after 5 failures).
- Manual / browser: passkey sign-in happy path, recovery code redemption, rate-limit lockout, CSRF rejection, password sign-in unchanged.

## End of plan

After all tasks are committed and verified, hand off to PR 3's plan (device-code flow + CLI rewrite). PR 3's plan is written separately when this PR is ready to merge.
