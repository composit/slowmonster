# Passkeys PR 3 — Device Code Flow + CLI Rewrite Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add an RFC 8628 device authorization grant so `slowmo` can authenticate against the server via a browser handoff, plus a new `AuthServ` gRPC service for token introspection and management. Keep all existing password paths (web login, `slowmo login --password`, `slowmo signup`) working unchanged — PR 4 (password removal) is no longer planned.

**Architecture:** Three new unauthenticated/authenticated HTTP endpoints (`POST /oauth/device/code`, `POST /oauth/token`, `GET|POST /activate`) hang off the existing HTTP mux. State lives in the `device_codes` and `cli_tokens` tables, both already created by PR 1's migrations 20 and 22. The gRPC auth interceptor grows a second branch: tokens starting with `slm_` hash-and-look-up against `cli_tokens`; everything else stays JWT. New `AuthServ` exposes `Whoami`, `ListTokens`, `RevokeToken`, `RevokeCurrentToken`. CLI gains a device-code login path (default), keeps password login behind `--password`, keeps `signup`, and adds `slowmo auth status|list|revoke`. In-memory state — per-`device_code` poll-rate guard, per-`user_code` failed-lookup lockout — sits alongside the existing `internalwa.Sessions` store; single-instance only by design.

**Tech Stack:** Go 1.22+, `github.com/dgrijalva/jwt-go` (existing), `github.com/jackc/pgx/v5` with `pgx.NamedArgs`, `github.com/google/uuid`, `github.com/spf13/cobra`/`viper`, `google.golang.org/grpc`, `crypto/rand` + `encoding/base32` (no base32 padding) for token/code generation, `crypto/sha256`, `github.com/cli/browser` for best-effort browser launching, `slog` logging.

---

## File Structure

### New files

- `internal/clitokens/clitokens.go` — `Generate()`, `Insert()`, `LookupByHash()`, `List()`, `RevokeByID()`, `RevokeByName()`, `AdvanceLastUsed()`. Token plaintext is `slm_` + 32 random bytes base32-encoded (no padding); SHA-256 over UTF-8 plaintext for storage.
- `internal/clitokens/clitokens_test.go` — unit tests for `Generate` (prefix, entropy, alphabet).
- `internal/clitokens/errors.go` — `ErrTokenNotFound`, `ErrTokenRevoked`, `ErrAmbiguousName`.
- `internal/devicecodes/devicecodes.go` — `Create()` (also opportunistically purges expired rows), `LookupByDeviceCodeHash()`, `LookupByUserCode()`, `Approve()`, `Deny()`, `RedeemTx()` (transactional: hash+insert cli_token, delete device_code).
- `internal/devicecodes/devicecodes_test.go` — `generateDeviceCode`, `generateUserCode`, `normalizeUserCode` (TDD).
- `internal/devicecodes/errors.go` — `ErrNotFound`, `ErrExpired`, `ErrAlreadyApproved`, `ErrAlreadyDenied`, `ErrPolledTooFast`.
- `internal/devicecodes/pollguard.go` — `PollGuard`: per-`device_code` last-poll timestamp + per-code added interval. `Allow(deviceCode)` returns the wait duration if too fast; `Bump(deviceCode)` adds 5s to that device_code's enforced interval.
- `internal/devicecodes/pollguard_test.go` — TDD: first poll always allowed, second within interval returns wait, bump increases interval, GC removes stale.
- `internal/devicecodes/usercodelockout.go` — `UserCodeLockout`: per-`user_code` failed-lookup counter; 5 failures → 1 hour lockout (shape mirrors `recovery.Limiter`).
- `internal/devicecodes/usercodelockout_test.go` — TDD.
- `internal/keys/cli.go` — `CLITokenID` context key type.
- `api/authserv.proto` — `AuthServ` service plus `WhoamiResponse`, `ListTokensResponse`, `Token`, `RevokeTokenRequest`.
- `api/authserv_handler.go` — server-side `Whoami`, `ListTokens`, `RevokeToken`, `RevokeCurrentToken`.
- `api/authserv_handler_test.go` — unit tests with fake DB (or skip and rely on integration; see Task 12).
- `web/oauth_device.go` — `POST /oauth/device/code`, `POST /oauth/token` handlers.
- `web/activate.go` — `GET /activate`, `POST /activate` handlers (form step routing).
- `web/templates/activate.html` — code-input form (step 1, after `GET` with optional `?code=`).
- `web/templates/activate_confirm.html` — Approve/Deny confirmation page (step 2).
- `web/templates/activate_done.html` — terminal page (approved or denied).
- `slowmo/auth/devicecode.go` — HTTP client for `/oauth/device/code` and `/oauth/token`, polling loop.
- `slowmo/auth/devicecode_test.go` — table-driven tests against `httptest.Server`.
- `slowmo/client/auth.go` — `AuthClient` interface + `Session` implementations of `Whoami`, `ListTokens`, `RevokeToken`, `RevokeCurrentToken`.
- `slowmo/cmd/auth.go` — Cobra subtree: `slowmo auth status|list|revoke`.

### Modified files

- `internal/auth/interceptor.go` — `authenticate` dispatches on `slm_` prefix to a new `authenticateOpaque`. The existing JWT path becomes `authenticateJWT`. On opaque success, stash `keys.CLITokenID` alongside `keys.UserID`.
- `internal/auth/interceptor_test.go` — add cases: valid opaque token (with prepared DB? See Task 11 for the chosen approach), revoked, unknown, wrong-prefix (falls to JWT path).
- `internal/keys/keys.go` — re-export `CLITokenID` via new `cli.go` (no source change here, but `keys` package gains a member).
- `cmd/server/main.go` — register the new `AuthServServer` on the gRPC server.
- `api/server.go` — embed `UnimplementedAuthServServer` on `Server`.
- `web/server.go` — register `/oauth/device/code`, `/oauth/token`, `/activate` routes; pass `http_base_url` (verification URI base) into config; add `web.Config.PublicHTTPBaseURL`.
- `web/handlers.go` — `loginSubmit` honours `?next=` (whitelisted relative path) and redirects there on success.
- `web/login_passkey.go` — passkey finish honours `?next=` similarly.
- `web/templates/login.html` — add hidden `<input name="next">`.
- `web/static/passkey-login.js` — read `?next=` from `window.location.search` and append to the finish redirect target.
- `slowmo/cmd/login.go` — add `--password` flag; default branches into `devicecode.Login`, `--password` branches into the legacy `auth.Login`.
- `slowmo/cmd/logout.go` — best-effort `RevokeCurrentToken` via `AuthClient`, then file-delete regardless.
- `slowmo/cmd/root.go` — register `newAuthCmd()`, ensure new gRPC client wiring is initialized.
- `slowmo/client/session.go` — instantiate `api.NewAuthServClient(s.Conn)`; expose via getter or by extending `Session` with `auth` field.

### Generated / regenerated files

- `api/authserv.pb.go`, `api/authserv_grpc.pb.go` — produced by `just generate`. Never hand-edit.

---

## Task 1: `internal/clitokens` — sentinel errors and `Token` type

**Files:**
- Create: `internal/clitokens/errors.go`
- Create: `internal/clitokens/clitokens.go` (stub — just package decl + `Token` type for now)

The data type and error sentinels need to exist before tests and queries can compile.

- [ ] **Step 1: Create `internal/clitokens/errors.go`.**

```go
// Package clitokens persists opaque CLI session tokens.
package clitokens

import "errors"

var (
	// ErrTokenNotFound is returned when a hash lookup matches no row.
	ErrTokenNotFound = errors.New("cli token not found")
	// ErrTokenRevoked is returned when a row exists but revoked_at is non-NULL.
	ErrTokenRevoked = errors.New("cli token has been revoked")
	// ErrAmbiguousName is returned when RevokeByName matches >1 row.
	ErrAmbiguousName = errors.New("multiple cli tokens share this name")
)
```

- [ ] **Step 2: Create `internal/clitokens/clitokens.go` with the `Token` struct.**

```go
package clitokens

import (
	"time"

	"github.com/google/uuid"
)

// Token is the persistent shape of a CLI session token row.
// Plaintext is never persisted — only the SHA-256 hash.
type Token struct {
	ID         uuid.UUID  `db:"id"`
	UserID     uuid.UUID  `db:"user_id"`
	TokenHash  []byte     `db:"token_hash"`
	Name       string     `db:"name"`
	CreatedAt  time.Time  `db:"created_at"`
	LastUsedAt time.Time  `db:"last_used_at"`
	RevokedAt  *time.Time `db:"revoked_at"`
}
```

- [ ] **Step 3: Verify it compiles.**

Run: `go build ./internal/clitokens/...`
Expected: no output.

- [ ] **Step 4: Commit.**

```bash
git add internal/clitokens/errors.go internal/clitokens/clitokens.go
git commit -m "feat(clitokens): scaffold package with Token type and errors"
```

---

## Task 2: `internal/clitokens.Generate` — token plaintext generator (TDD)

**Files:**
- Modify: `internal/clitokens/clitokens.go`
- Create: `internal/clitokens/clitokens_test.go`

Token format: `slm_` + 32 random bytes encoded in **lowercase** base32 with padding stripped. That's ~52 base32 chars after the prefix, ≈56 total. SHA-256 over the UTF-8 bytes for the stored hash.

- [ ] **Step 1: Write the failing tests.**

Create `internal/clitokens/clitokens_test.go`:

```go
package clitokens

import (
	"crypto/sha256"
	"strings"
	"testing"
)

func TestGenerate_PrefixAndShape(t *testing.T) {
	t.Parallel()

	tok, hash, err := Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	if !strings.HasPrefix(tok, "slm_") {
		t.Fatalf("token missing slm_ prefix: %q", tok)
	}

	if strings.Contains(tok, "=") {
		t.Fatalf("token contains base32 padding: %q", tok)
	}

	if len(tok) < 40 {
		t.Fatalf("token unexpectedly short (%d): %q", len(tok), tok)
	}

	want := sha256.Sum256([]byte(tok))
	if string(hash) != string(want[:]) {
		t.Fatalf("hash mismatch")
	}
}

func TestGenerate_Unique(t *testing.T) {
	t.Parallel()

	seen := make(map[string]struct{}, 100)
	for i := 0; i < 100; i++ {
		tok, _, err := Generate()
		if err != nil {
			t.Fatalf("Generate: %v", err)
		}

		if _, dup := seen[tok]; dup {
			t.Fatalf("duplicate token after %d generations: %q", i, tok)
		}

		seen[tok] = struct{}{}
	}
}

func TestGenerate_AlphabetIsLowercaseBase32(t *testing.T) {
	t.Parallel()

	tok, _, err := Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	body := strings.TrimPrefix(tok, "slm_")
	for _, r := range body {
		ok := (r >= 'a' && r <= 'z') || (r >= '2' && r <= '7')
		if !ok {
			t.Fatalf("token body has non base32-lower char %q in %q", r, tok)
		}
	}
}
```

- [ ] **Step 2: Run the tests and confirm they fail to build.**

Run: `go test ./internal/clitokens/... -run TestGenerate`
Expected: build failure (`undefined: Generate`).

- [ ] **Step 3: Implement `Generate`.**

Append to `internal/clitokens/clitokens.go`:

```go
import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"fmt"
	"strings"
)

// TokenPrefix is the literal prefix every CLI token plaintext starts with.
// Exposed so the auth interceptor can dispatch on it.
const TokenPrefix = "slm_"

const tokenRandomBytes = 32

var tokenEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// Generate returns a fresh token plaintext and its SHA-256 hash. The hash
// is what should be stored; the plaintext is returned to the CLI exactly
// once and never persisted.
func Generate() (string, []byte, error) {
	buf := make([]byte, tokenRandomBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", nil, fmt.Errorf("clitokens: rand: %w", err)
	}

	body := strings.ToLower(tokenEncoding.EncodeToString(buf))
	plain := TokenPrefix + body

	sum := sha256.Sum256([]byte(plain))

	return plain, sum[:], nil
}

// HashPlaintext returns the SHA-256 hash for a plaintext token. Useful
// for the interceptor when it receives a plaintext over the wire.
func HashPlaintext(plain string) []byte {
	sum := sha256.Sum256([]byte(plain))
	return sum[:]
}
```

Make sure the file's top-level `import` block is consolidated (no duplicate import blocks).

- [ ] **Step 4: Run the tests and confirm they pass.**

Run: `go test ./internal/clitokens/... -run TestGenerate -v`
Expected: three PASS lines.

- [ ] **Step 5: Commit.**

```bash
git add internal/clitokens/clitokens.go internal/clitokens/clitokens_test.go
git commit -m "feat(clitokens): add token Generate and HashPlaintext"
```

---

## Task 3: `internal/clitokens` — DB operations: Insert, LookupByHash, List, RevokeByID, RevokeByName, AdvanceLastUsed

**Files:**
- Modify: `internal/clitokens/clitokens.go`

DB queries follow the project pattern (`pgx.NamedArgs`, `pgx.RowToStructByName`, `database.Pool`). The `webauthn_credentials` and `recovery_codes` packages are good references — see `internal/credentials/credentials.go`.

- [ ] **Step 1: Append the DB operations.**

```go
import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
)

// Insert persists a freshly generated token row. Caller provides the
// SHA-256 hash from Generate and the name the user chose.
func Insert(ctx context.Context, userID uuid.UUID, name string, hash []byte) (Token, error) {
	id := uuid.Must(uuid.NewV7())

	row := Token{
		ID:        id,
		UserID:    userID,
		TokenHash: hash,
		Name:      name,
	}

	err := database.Pool.QueryRow(ctx,
		`INSERT INTO cli_tokens (id, user_id, token_hash, name)
		 VALUES (@id, @user_id, @token_hash, @name)
		 RETURNING created_at, last_used_at`,
		pgx.NamedArgs{
			"id":         id,
			"user_id":    userID,
			"token_hash": hash,
			"name":       name,
		},
	).Scan(&row.CreatedAt, &row.LastUsedAt)
	if err != nil {
		return Token{}, fmt.Errorf("clitokens: insert: %w", err)
	}

	return row, nil
}

// LookupByHash returns the row matching the given hash. Returns
// ErrTokenNotFound on miss and ErrTokenRevoked if the row exists but has
// revoked_at set.
func LookupByHash(ctx context.Context, hash []byte) (Token, error) {
	rows, err := database.Pool.Query(ctx,
		`SELECT id, user_id, token_hash, name, created_at, last_used_at, revoked_at
		 FROM cli_tokens WHERE token_hash = @token_hash`,
		pgx.NamedArgs{"token_hash": hash})
	if err != nil {
		return Token{}, fmt.Errorf("clitokens: lookup: %w", err)
	}

	row, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[Token])
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Token{}, ErrTokenNotFound
		}

		return Token{}, fmt.Errorf("clitokens: collect: %w", err)
	}

	if row.RevokedAt != nil {
		return row, ErrTokenRevoked
	}

	return row, nil
}

// List returns all tokens for the user (revoked included) ordered by
// most-recently-used-first. Callers should filter or mark revoked rows
// at the presentation layer.
func List(ctx context.Context, userID uuid.UUID) ([]Token, error) {
	rows, err := database.Pool.Query(ctx,
		`SELECT id, user_id, token_hash, name, created_at, last_used_at, revoked_at
		 FROM cli_tokens WHERE user_id = @user_id
		 ORDER BY last_used_at DESC`,
		pgx.NamedArgs{"user_id": userID})
	if err != nil {
		return nil, fmt.Errorf("clitokens: list: %w", err)
	}

	out, err := pgx.CollectRows(rows, pgx.RowToStructByName[Token])
	if err != nil {
		return nil, fmt.Errorf("clitokens: collect: %w", err)
	}

	return out, nil
}

// RevokeByID sets revoked_at = now() on the row, scoped to the user.
// Returns ErrTokenNotFound if the row is missing or not owned.
func RevokeByID(ctx context.Context, userID, id uuid.UUID) error {
	tag, err := database.Pool.Exec(ctx,
		`UPDATE cli_tokens SET revoked_at = now()
		 WHERE id = @id AND user_id = @user_id AND revoked_at IS NULL`,
		pgx.NamedArgs{"id": id, "user_id": userID})
	if err != nil {
		return fmt.Errorf("clitokens: revoke by id: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrTokenNotFound
	}

	return nil
}

// RevokeByName revokes the user's token with the given name. Returns
// ErrTokenNotFound if no unrevoked row matches; ErrAmbiguousName if
// more than one unrevoked row matches.
func RevokeByName(ctx context.Context, userID uuid.UUID, name string) error {
	rows, err := database.Pool.Query(ctx,
		`SELECT id FROM cli_tokens
		 WHERE user_id = @user_id AND name = @name AND revoked_at IS NULL`,
		pgx.NamedArgs{"user_id": userID, "name": name})
	if err != nil {
		return fmt.Errorf("clitokens: lookup by name: %w", err)
	}

	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return fmt.Errorf("clitokens: collect names: %w", err)
	}

	switch len(ids) {
	case 0:
		return ErrTokenNotFound
	case 1:
		return RevokeByID(ctx, userID, ids[0])
	default:
		return ErrAmbiguousName
	}
}

// AdvanceLastUsed bumps last_used_at to now() for the row. Best-effort:
// the caller fires this in a goroutine and ignores the error.
func AdvanceLastUsed(ctx context.Context, id uuid.UUID) error {
	_, err := database.Pool.Exec(ctx,
		`UPDATE cli_tokens SET last_used_at = now() WHERE id = @id`,
		pgx.NamedArgs{"id": id})
	if err != nil {
		return fmt.Errorf("clitokens: advance last_used: %w", err)
	}

	return nil
}

// _ time import marker (already imported above).
var _ = time.Now
```

(Drop the `var _ = time.Now` line — that's a placeholder reminder. Ensure `time` is actually imported only if used. After writing the queries, gofumpt will clean unused imports anyway.)

- [ ] **Step 2: Verify it compiles.**

Run: `go build ./internal/clitokens/...`
Expected: no output.

- [ ] **Step 3: Format.**

Run: `gofumpt -w internal/clitokens/`

- [ ] **Step 4: Commit.**

```bash
git add internal/clitokens/clitokens.go
git commit -m "feat(clitokens): add Insert, LookupByHash, List, Revoke*, AdvanceLastUsed"
```

---

## Task 4: `internal/devicecodes` — sentinel errors and `DeviceCode` type

**Files:**
- Create: `internal/devicecodes/errors.go`
- Create: `internal/devicecodes/devicecodes.go` (stub)

- [ ] **Step 1: Create `internal/devicecodes/errors.go`.**

```go
// Package devicecodes implements the RFC 8628 device authorization grant
// state machine: code generation, persistence, and approval/redemption.
package devicecodes

import "errors"

var (
	// ErrNotFound is returned when a device_code or user_code lookup misses.
	ErrNotFound = errors.New("device code not found")
	// ErrExpired is returned when the row exists but expires_at is in the past.
	ErrExpired = errors.New("device code expired")
	// ErrAlreadyApproved is returned when the device code has already been approved.
	ErrAlreadyApproved = errors.New("device code already approved")
	// ErrAlreadyDenied is returned when the device code has already been denied.
	ErrAlreadyDenied = errors.New("device code already denied")
	// ErrPolledTooFast is returned by the poll guard when /oauth/token is
	// hit again before the enforced interval has elapsed.
	ErrPolledTooFast = errors.New("polled too fast")
)
```

- [ ] **Step 2: Create `internal/devicecodes/devicecodes.go` with the `DeviceCode` struct.**

```go
package devicecodes

import (
	"time"

	"github.com/google/uuid"
)

// DeviceCode is the persistent shape of a device_codes row.
type DeviceCode struct {
	ID                uuid.UUID  `db:"id"`
	DeviceCodeHash    []byte     `db:"device_code_hash"`
	UserCode          string     `db:"user_code"`
	ClientName        *string    `db:"client_name"`
	ExpiresAt         time.Time  `db:"expires_at"`
	ApprovedAt        *time.Time `db:"approved_at"`
	ApprovedUserID    *uuid.UUID `db:"approved_user_id"`
	ApprovedTokenName *string    `db:"approved_token_name"`
	DeniedAt          *time.Time `db:"denied_at"`
}
```

- [ ] **Step 3: Verify it compiles.**

Run: `go build ./internal/devicecodes/...`
Expected: no output.

- [ ] **Step 4: Commit.**

```bash
git add internal/devicecodes/errors.go internal/devicecodes/devicecodes.go
git commit -m "feat(devicecodes): scaffold package with DeviceCode type and errors"
```

---

## Task 5: `internal/devicecodes` — code generators (TDD)

**Files:**
- Modify: `internal/devicecodes/devicecodes.go`
- Create: `internal/devicecodes/devicecodes_test.go`

`device_code`: `slm_dc_` + 32 random bytes base32 (no padding, lowercase). `user_code`: 8 chars from the unambiguous alphabet `ABCDEFGHJKLMNPQRSTUVWXYZ23456789` (excludes `O`, `0`, `I`, `1` — matches the recovery-code alphabet philosophy without being identical). Displayed as `XXXX-XXXX` but stored as 8 contiguous uppercase chars. `normalizeUserCode` strips whitespace and dashes and uppercases.

- [ ] **Step 1: Write the failing tests.**

Create `internal/devicecodes/devicecodes_test.go`:

```go
package devicecodes

import (
	"crypto/sha256"
	"strings"
	"testing"
)

func TestGenerateDeviceCode_PrefixAndHash(t *testing.T) {
	t.Parallel()

	plain, hash, err := generateDeviceCode()
	if err != nil {
		t.Fatalf("generateDeviceCode: %v", err)
	}

	if !strings.HasPrefix(plain, "slm_dc_") {
		t.Fatalf("missing slm_dc_ prefix: %q", plain)
	}

	if strings.Contains(plain, "=") {
		t.Fatalf("unexpected padding: %q", plain)
	}

	want := sha256.Sum256([]byte(plain))
	if string(hash) != string(want[:]) {
		t.Fatalf("hash mismatch")
	}
}

func TestGenerateUserCode_ShapeAndAlphabet(t *testing.T) {
	t.Parallel()

	for i := 0; i < 50; i++ {
		code, err := generateUserCode()
		if err != nil {
			t.Fatalf("generateUserCode: %v", err)
		}

		if len(code) != UserCodeLength {
			t.Fatalf("len=%d want %d (%q)", len(code), UserCodeLength, code)
		}

		for _, r := range code {
			if !strings.ContainsRune(userCodeAlphabet, r) {
				t.Fatalf("code has out-of-alphabet rune %q in %q", r, code)
			}
		}
	}
}

func TestNormalizeUserCode(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"abcd-efgh":   "ABCDEFGH",
		"ABCD-EFGH":   "ABCDEFGH",
		" abcd efgh ": "ABCDEFGH",
		"a-b-c-d":     "ABCD",
		"":            "",
	}

	for in, want := range cases {
		got := NormalizeUserCode(in)
		if got != want {
			t.Fatalf("NormalizeUserCode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFormatUserCode(t *testing.T) {
	t.Parallel()

	if got := FormatUserCode("ABCDEFGH"); got != "ABCD-EFGH" {
		t.Fatalf("FormatUserCode(ABCDEFGH) = %q, want ABCD-EFGH", got)
	}

	if got := FormatUserCode("ABCD"); got != "ABCD" {
		t.Fatalf("FormatUserCode(ABCD) = %q, want ABCD", got)
	}
}
```

- [ ] **Step 2: Run the tests and confirm they fail to build.**

Run: `go test ./internal/devicecodes/... -run TestGenerate -v`
Expected: build failure.

- [ ] **Step 3: Implement the generators.**

Append to `internal/devicecodes/devicecodes.go`:

```go
import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"fmt"
	"math/big"
	"strings"
)

// DeviceCodePrefix is the literal prefix returned to clients in /oauth/device/code.
const DeviceCodePrefix = "slm_dc_"

// UserCodeLength is the number of characters in a user_code (before display formatting).
const UserCodeLength = 8

// userCodeAlphabet excludes visually-ambiguous chars (O/0, I/1).
const userCodeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

const deviceCodeRandomBytes = 32

var deviceCodeEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

func generateDeviceCode() (string, []byte, error) {
	buf := make([]byte, deviceCodeRandomBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", nil, fmt.Errorf("devicecodes: rand: %w", err)
	}

	body := strings.ToLower(deviceCodeEncoding.EncodeToString(buf))
	plain := DeviceCodePrefix + body

	sum := sha256.Sum256([]byte(plain))

	return plain, sum[:], nil
}

func generateUserCode() (string, error) {
	alphabetLen := big.NewInt(int64(len(userCodeAlphabet)))

	var b strings.Builder

	b.Grow(UserCodeLength)

	for i := 0; i < UserCodeLength; i++ {
		n, err := rand.Int(rand.Reader, alphabetLen)
		if err != nil {
			return "", fmt.Errorf("devicecodes: rand int: %w", err)
		}

		b.WriteByte(userCodeAlphabet[n.Int64()])
	}

	return b.String(), nil
}

// NormalizeUserCode strips dashes and whitespace and uppercases. Use it
// on any user-supplied user_code before lookup.
func NormalizeUserCode(s string) string {
	var b strings.Builder

	b.Grow(len(s))

	for _, r := range s {
		switch {
		case r == '-' || r == ' ' || r == '\t':
			continue
		case r >= 'a' && r <= 'z':
			b.WriteRune(r - ('a' - 'A'))
		default:
			b.WriteRune(r)
		}
	}

	return b.String()
}

// FormatUserCode inserts a dash in the middle of an 8-char code for
// display. Codes that aren't UserCodeLength are returned unchanged.
func FormatUserCode(code string) string {
	if len(code) != UserCodeLength {
		return code
	}

	half := UserCodeLength / 2

	return code[:half] + "-" + code[half:]
}

// HashDeviceCode returns the SHA-256 hash for a plaintext device_code.
// Used by the /oauth/token handler to look up the row.
func HashDeviceCode(plain string) []byte {
	sum := sha256.Sum256([]byte(plain))
	return sum[:]
}
```

- [ ] **Step 4: Run the tests and confirm they pass.**

Run: `go test ./internal/devicecodes/... -run "TestGenerate|TestNormalize|TestFormat" -v`
Expected: four PASS lines.

- [ ] **Step 5: Commit.**

```bash
git add internal/devicecodes/devicecodes.go internal/devicecodes/devicecodes_test.go
git commit -m "feat(devicecodes): add device_code and user_code generators"
```

---

## Task 6: `internal/devicecodes` — DB operations (Create, Lookup, Approve, Deny, RedeemTx, purge)

**Files:**
- Modify: `internal/devicecodes/devicecodes.go`

`Create` retries `generateUserCode` on uniqueness violation. `RedeemTx` runs in a single transaction: re-reads the row `FOR UPDATE`, validates state, calls `clitokens.Insert` with hash, deletes the device_codes row, returns the new token plaintext.

- [ ] **Step 1: Append the DB ops.**

```go
import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgconn"
	"github.com/jackc/pgx/v5"

	"git.sr.ht/~mr_mattr/slowmonster/internal/clitokens"
	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
)

// DeviceCodeTTL is how long a device_code remains valid.
const DeviceCodeTTL = 10 * time.Minute

// PurgeOlderThan is the grace window used by PurgeExpired.
const PurgeOlderThan = 1 * time.Hour

// CreateResult is what Create returns: the row plus the plaintext
// device_code (only available at creation time).
type CreateResult struct {
	Row             DeviceCode
	DeviceCodePlain string
	UserCodePlain   string
}

const userCodeCollisionRetries = 10

// Create opportunistically purges old rows and inserts a fresh
// device_code + user_code. Retries on user_code collision.
func Create(ctx context.Context, clientName string) (CreateResult, error) {
	if err := PurgeExpired(ctx); err != nil {
		// Purge is best-effort; do not block creation.
		_ = err
	}

	plain, hash, err := generateDeviceCode()
	if err != nil {
		return CreateResult{}, err
	}

	var clientPtr *string
	if clientName != "" {
		clientPtr = &clientName
	}

	for attempt := 0; attempt < userCodeCollisionRetries; attempt++ {
		userCode, ucErr := generateUserCode()
		if ucErr != nil {
			return CreateResult{}, ucErr
		}

		id := uuid.Must(uuid.NewV7())

		row := DeviceCode{
			ID:             id,
			DeviceCodeHash: hash,
			UserCode:       userCode,
			ClientName:     clientPtr,
			ExpiresAt:      time.Now().Add(DeviceCodeTTL),
		}

		_, execErr := database.Pool.Exec(ctx,
			`INSERT INTO device_codes
			   (id, device_code_hash, user_code, client_name, expires_at)
			 VALUES (@id, @device_code_hash, @user_code, @client_name, @expires_at)`,
			pgx.NamedArgs{
				"id":               id,
				"device_code_hash": hash,
				"user_code":        userCode,
				"client_name":      clientPtr,
				"expires_at":       row.ExpiresAt,
			})
		if execErr == nil {
			return CreateResult{
				Row:             row,
				DeviceCodePlain: plain,
				UserCodePlain:   userCode,
			}, nil
		}

		var pgErr *pgconn.PgError
		if errors.As(execErr, &pgErr) && pgErr.Code == "23505" {
			// unique_violation — most likely user_code; retry.
			continue
		}

		return CreateResult{}, fmt.Errorf("devicecodes: insert: %w", execErr)
	}

	return CreateResult{}, fmt.Errorf("devicecodes: insert: too many user_code collisions") //nolint:err113 // local sentinel
}

// LookupByDeviceCodeHash fetches the row by hash. Returns ErrNotFound,
// ErrExpired, ErrAlreadyDenied as appropriate (callers care about state).
// ErrAlreadyApproved is not returned — approved rows are a normal step
// in the redemption flow and the caller distinguishes via ApprovedAt.
func LookupByDeviceCodeHash(ctx context.Context, hash []byte) (DeviceCode, error) {
	rows, err := database.Pool.Query(ctx,
		`SELECT id, device_code_hash, user_code, client_name, expires_at,
		        approved_at, approved_user_id, approved_token_name, denied_at
		 FROM device_codes WHERE device_code_hash = @hash`,
		pgx.NamedArgs{"hash": hash})
	if err != nil {
		return DeviceCode{}, fmt.Errorf("devicecodes: lookup: %w", err)
	}

	row, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[DeviceCode])
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return DeviceCode{}, ErrNotFound
		}

		return DeviceCode{}, fmt.Errorf("devicecodes: collect: %w", err)
	}

	if row.ExpiresAt.Before(time.Now()) {
		return row, ErrExpired
	}

	if row.DeniedAt != nil {
		return row, ErrAlreadyDenied
	}

	return row, nil
}

// LookupByUserCode fetches a row by user_code, normalized. Same error
// shape as LookupByDeviceCodeHash.
func LookupByUserCode(ctx context.Context, userCode string) (DeviceCode, error) {
	rows, err := database.Pool.Query(ctx,
		`SELECT id, device_code_hash, user_code, client_name, expires_at,
		        approved_at, approved_user_id, approved_token_name, denied_at
		 FROM device_codes WHERE user_code = @user_code`,
		pgx.NamedArgs{"user_code": NormalizeUserCode(userCode)})
	if err != nil {
		return DeviceCode{}, fmt.Errorf("devicecodes: lookup by user_code: %w", err)
	}

	row, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[DeviceCode])
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return DeviceCode{}, ErrNotFound
		}

		return DeviceCode{}, fmt.Errorf("devicecodes: collect: %w", err)
	}

	if row.ExpiresAt.Before(time.Now()) {
		return row, ErrExpired
	}

	if row.DeniedAt != nil {
		return row, ErrAlreadyDenied
	}

	return row, nil
}

// Approve stamps approval onto the row. Errors if the row no longer
// exists, is denied, or is already approved (state-changed protection).
func Approve(ctx context.Context, id, userID uuid.UUID, tokenName string) error {
	tag, err := database.Pool.Exec(ctx,
		`UPDATE device_codes
		 SET approved_at = now(),
		     approved_user_id = @user_id,
		     approved_token_name = @token_name
		 WHERE id = @id
		   AND approved_at IS NULL
		   AND denied_at IS NULL
		   AND expires_at > now()`,
		pgx.NamedArgs{
			"id":         id,
			"user_id":    userID,
			"token_name": tokenName,
		})
	if err != nil {
		return fmt.Errorf("devicecodes: approve: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}

// Deny stamps denial onto the row. Errors if the row no longer exists,
// is approved, or is already denied.
func Deny(ctx context.Context, id uuid.UUID) error {
	tag, err := database.Pool.Exec(ctx,
		`UPDATE device_codes
		 SET denied_at = now()
		 WHERE id = @id
		   AND approved_at IS NULL
		   AND denied_at IS NULL
		   AND expires_at > now()`,
		pgx.NamedArgs{"id": id})
	if err != nil {
		return fmt.Errorf("devicecodes: deny: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}

// DeleteByID removes a row regardless of state. Used after the CLI's
// poll observes a terminal state (expired or denied) so it isn't
// re-observed.
func DeleteByID(ctx context.Context, id uuid.UUID) error {
	_, err := database.Pool.Exec(ctx,
		`DELETE FROM device_codes WHERE id = @id`,
		pgx.NamedArgs{"id": id})
	if err != nil {
		return fmt.Errorf("devicecodes: delete: %w", err)
	}

	return nil
}

// RedeemTx is the transactional finalization step: re-read FOR UPDATE,
// verify the row is approved and not expired, insert the cli_tokens
// row, delete the device_codes row, return the token plaintext.
func RedeemTx(ctx context.Context, id uuid.UUID) (plain string, tokenRow clitokens.Token, err error) { //nolint:nonamedreturns // multi-return clarity
	tx, txErr := database.Pool.Begin(ctx)
	if txErr != nil {
		return "", clitokens.Token{}, fmt.Errorf("devicecodes: begin tx: %w", txErr)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback(ctx)
		}
	}()

	var row DeviceCode

	queryErr := tx.QueryRow(ctx,
		`SELECT id, device_code_hash, user_code, client_name, expires_at,
		        approved_at, approved_user_id, approved_token_name, denied_at
		 FROM device_codes WHERE id = @id FOR UPDATE`,
		pgx.NamedArgs{"id": id},
	).Scan(
		&row.ID, &row.DeviceCodeHash, &row.UserCode, &row.ClientName, &row.ExpiresAt,
		&row.ApprovedAt, &row.ApprovedUserID, &row.ApprovedTokenName, &row.DeniedAt,
	)
	if queryErr != nil {
		if errors.Is(queryErr, pgx.ErrNoRows) {
			return "", clitokens.Token{}, ErrNotFound
		}

		return "", clitokens.Token{}, fmt.Errorf("devicecodes: tx select: %w", queryErr)
	}

	switch {
	case row.ExpiresAt.Before(time.Now()):
		return "", clitokens.Token{}, ErrExpired
	case row.DeniedAt != nil:
		return "", clitokens.Token{}, ErrAlreadyDenied
	case row.ApprovedAt == nil || row.ApprovedUserID == nil:
		return "", clitokens.Token{}, fmt.Errorf("devicecodes: row not yet approved") //nolint:err113 // local sentinel
	}

	plain, hash, genErr := clitokens.Generate()
	if genErr != nil {
		return "", clitokens.Token{}, genErr
	}

	tokenName := ""
	if row.ApprovedTokenName != nil {
		tokenName = *row.ApprovedTokenName
	}

	newID := uuid.Must(uuid.NewV7())

	tokenRow = clitokens.Token{
		ID:        newID,
		UserID:    *row.ApprovedUserID,
		TokenHash: hash,
		Name:      tokenName,
	}

	if insErr := tx.QueryRow(ctx,
		`INSERT INTO cli_tokens (id, user_id, token_hash, name)
		 VALUES (@id, @user_id, @token_hash, @name)
		 RETURNING created_at, last_used_at`,
		pgx.NamedArgs{
			"id":         newID,
			"user_id":    *row.ApprovedUserID,
			"token_hash": hash,
			"name":       tokenName,
		},
	).Scan(&tokenRow.CreatedAt, &tokenRow.LastUsedAt); insErr != nil {
		return "", clitokens.Token{}, fmt.Errorf("devicecodes: tx insert token: %w", insErr)
	}

	if _, delErr := tx.Exec(ctx,
		`DELETE FROM device_codes WHERE id = @id`,
		pgx.NamedArgs{"id": id},
	); delErr != nil {
		return "", clitokens.Token{}, fmt.Errorf("devicecodes: tx delete: %w", delErr)
	}

	if commitErr := tx.Commit(ctx); commitErr != nil {
		return "", clitokens.Token{}, fmt.Errorf("devicecodes: tx commit: %w", commitErr)
	}

	return plain, tokenRow, nil
}

// PurgeExpired removes rows whose expires_at is more than PurgeOlderThan
// in the past. Called opportunistically from Create.
func PurgeExpired(ctx context.Context) error {
	_, err := database.Pool.Exec(ctx,
		`DELETE FROM device_codes WHERE expires_at < now() - @grace::interval`,
		pgx.NamedArgs{"grace": PurgeOlderThan.String()})
	if err != nil {
		return fmt.Errorf("devicecodes: purge expired: %w", err)
	}

	return nil
}
```

- [ ] **Step 2: Verify it compiles.**

Run: `go build ./internal/devicecodes/...`
Expected: no output.

- [ ] **Step 3: Format.**

Run: `gofumpt -w internal/devicecodes/`

- [ ] **Step 4: Commit.**

```bash
git add internal/devicecodes/devicecodes.go
git commit -m "feat(devicecodes): add DB ops (Create/Lookup/Approve/Deny/RedeemTx/Purge)"
```

---

## Task 7: `internal/devicecodes.PollGuard` — per-device-code poll-rate guard (TDD)

**Files:**
- Create: `internal/devicecodes/pollguard.go`
- Create: `internal/devicecodes/pollguard_test.go`

A small in-memory struct: per-device_code-hash entry holding `lastPoll time.Time` and `extraSeconds int`. `Allow(hash)` returns `(ok bool, retryAfter time.Duration)` — `ok=true` means the caller may proceed and should call `Recorded` (i.e., the poll happens); `ok=false` means returning `slow_down`. `Bump(hash)` adds 5s to the effective interval for that hash. A goroutine evicts entries older than 15 minutes.

- [ ] **Step 1: Write the failing tests.**

Create `internal/devicecodes/pollguard_test.go`:

```go
package devicecodes

import (
	"testing"
	"time"
)

func TestPollGuard_FirstPollAllowed(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	clk := func() time.Time { return now }
	g := NewPollGuard(5*time.Second, clk)

	ok, _ := g.Allow("hash-a")
	if !ok {
		t.Fatal("first poll should be allowed")
	}
}

func TestPollGuard_SecondPollWithinIntervalDenied(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	clk := func() time.Time { return now }
	g := NewPollGuard(5*time.Second, clk)

	if ok, _ := g.Allow("hash-a"); !ok {
		t.Fatal("first poll should be allowed")
	}

	g.Recorded("hash-a")

	now = now.Add(2 * time.Second)

	ok, retry := g.Allow("hash-a")
	if ok {
		t.Fatal("second poll within interval should be denied")
	}

	if retry < 3*time.Second-time.Millisecond || retry > 3*time.Second {
		t.Fatalf("retry-after = %v, want ~3s", retry)
	}
}

func TestPollGuard_AllowedAfterInterval(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	clk := func() time.Time { return now }
	g := NewPollGuard(5*time.Second, clk)

	_, _ = g.Allow("hash-a")
	g.Recorded("hash-a")

	now = now.Add(6 * time.Second)

	if ok, _ := g.Allow("hash-a"); !ok {
		t.Fatal("poll after interval should be allowed")
	}
}

func TestPollGuard_BumpAddsToInterval(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	clk := func() time.Time { return now }
	g := NewPollGuard(5*time.Second, clk)

	_, _ = g.Allow("hash-a")
	g.Recorded("hash-a")
	g.Bump("hash-a")

	now = now.Add(6 * time.Second)

	ok, retry := g.Allow("hash-a")
	if ok {
		t.Fatalf("after bump, interval should be 10s; retry-after=%v", retry)
	}
}

func TestPollGuard_PerDeviceIsolation(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	clk := func() time.Time { return now }
	g := NewPollGuard(5*time.Second, clk)

	_, _ = g.Allow("hash-a")
	g.Recorded("hash-a")

	if ok, _ := g.Allow("hash-b"); !ok {
		t.Fatal("hash-b should be allowed independently of hash-a")
	}
}
```

- [ ] **Step 2: Run the tests and confirm they fail to build.**

Run: `go test ./internal/devicecodes/... -run TestPollGuard`
Expected: build failure.

- [ ] **Step 3: Implement `PollGuard`.**

Create `internal/devicecodes/pollguard.go`:

```go
package devicecodes

import (
	"sync"
	"time"
)

// PollGuard is an in-memory per-device_code poll-rate gate. Single
// instance only by design.
type PollGuard struct {
	mu       sync.Mutex
	baseline time.Duration
	now      func() time.Time
	entries  map[string]pollEntry
}

type pollEntry struct {
	lastPoll time.Time
	extra    time.Duration
}

// NewPollGuard returns a guard with the given baseline interval. Pass
// time.Now in production.
func NewPollGuard(baseline time.Duration, clk func() time.Time) *PollGuard {
	if clk == nil {
		clk = time.Now
	}

	return &PollGuard{
		baseline: baseline,
		now:      clk,
		entries:  make(map[string]pollEntry),
	}
}

// Allow reports whether a poll for the given key may proceed. The
// second return is how long the caller should advise the client to wait
// (zero if ok is true).
func (g *PollGuard) Allow(key string) (bool, time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()

	e, ok := g.entries[key]
	if !ok {
		return true, 0
	}

	want := g.baseline + e.extra

	elapsed := g.now().Sub(e.lastPoll)
	if elapsed >= want {
		return true, 0
	}

	return false, want - elapsed
}

// Recorded must be called after a successful Allow when the poll
// actually happened.
func (g *PollGuard) Recorded(key string) {
	g.mu.Lock()
	defer g.mu.Unlock()

	e := g.entries[key]
	e.lastPoll = g.now()
	g.entries[key] = e
}

// Bump adds 5s to the enforced interval for this key. Called after a
// slow_down response so subsequent polls are spaced further.
func (g *PollGuard) Bump(key string) {
	g.mu.Lock()
	defer g.mu.Unlock()

	e := g.entries[key]
	e.extra += 5 * time.Second
	g.entries[key] = e
}

// Forget removes a key's entry. Call this after the device_code reaches
// a terminal state (redeemed, denied, expired).
func (g *PollGuard) Forget(key string) {
	g.mu.Lock()
	defer g.mu.Unlock()

	delete(g.entries, key)
}

// Sweep drops entries that have not been polled in evictAfter. Suitable
// for a 1-minute ticker goroutine.
func (g *PollGuard) Sweep(evictAfter time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()

	cutoff := g.now().Add(-evictAfter)
	for k, e := range g.entries {
		if e.lastPoll.Before(cutoff) {
			delete(g.entries, k)
		}
	}
}

// StartSweeper runs Sweep on the given ticker until ctx is cancelled.
// Wire this from cmd/server with a context that ends on shutdown.
func (g *PollGuard) StartSweeper(ctx context.Context, every, evictAfter time.Duration) {
	ticker := time.NewTicker(every)

	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				g.Sweep(evictAfter)
			}
		}
	}()
}
```

Add `"context"` to `internal/devicecodes/pollguard.go` imports.

- [ ] **Step 4: Run the tests and confirm they pass.**

Run: `go test ./internal/devicecodes/... -run TestPollGuard -v`
Expected: five PASS lines.

- [ ] **Step 5: Commit.**

```bash
git add internal/devicecodes/pollguard.go internal/devicecodes/pollguard_test.go
git commit -m "feat(devicecodes): add per-device_code PollGuard"
```

---

## Task 8: `internal/devicecodes.UserCodeLockout` — per-user_code failed-lookup counter (TDD)

**Files:**
- Create: `internal/devicecodes/usercodelockout.go`
- Create: `internal/devicecodes/usercodelockout_test.go`

Shape mirrors `recovery.Limiter`: 5 failures → 1 hour lockout, sliding window for hygiene. Per `user_code` rather than per username.

- [ ] **Step 1: Write the failing tests.**

Create `internal/devicecodes/usercodelockout_test.go`:

```go
package devicecodes

import (
	"testing"
	"time"
)

func TestUserCodeLockout_BelowThreshold(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	clk := func() time.Time { return now }
	l := NewUserCodeLockout(clk)

	for i := 0; i < 4; i++ {
		if !l.Allow("ABCDEFGH") {
			t.Fatalf("attempt %d should be allowed", i+1)
		}

		l.RecordFailure("ABCDEFGH")
	}

	if !l.Allow("ABCDEFGH") {
		t.Fatal("5th attempt (still below threshold) should be allowed")
	}
}

func TestUserCodeLockout_BlocksAtThreshold(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	clk := func() time.Time { return now }
	l := NewUserCodeLockout(clk)

	for i := 0; i < 5; i++ {
		_ = l.Allow("ABCDEFGH")
		l.RecordFailure("ABCDEFGH")
	}

	if l.Allow("ABCDEFGH") {
		t.Fatal("after 5 failures should be blocked")
	}
}

func TestUserCodeLockout_ClearsAfterLockout(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	cur := now
	clk := func() time.Time { return cur }
	l := NewUserCodeLockout(clk)

	for i := 0; i < 5; i++ {
		_ = l.Allow("ABCDEFGH")
		l.RecordFailure("ABCDEFGH")
	}

	cur = cur.Add(61 * time.Minute)

	if !l.Allow("ABCDEFGH") {
		t.Fatal("after lockout should be allowed")
	}
}

func TestUserCodeLockout_PerCode(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	clk := func() time.Time { return now }
	l := NewUserCodeLockout(clk)

	for i := 0; i < 5; i++ {
		_ = l.Allow("ABCDEFGH")
		l.RecordFailure("ABCDEFGH")
	}

	if !l.Allow("WXYZ1234") {
		t.Fatal("other code should be unaffected")
	}
}
```

- [ ] **Step 2: Run the tests and confirm they fail to build.**

Run: `go test ./internal/devicecodes/... -run TestUserCodeLockout`
Expected: build failure.

- [ ] **Step 3: Implement.**

Create `internal/devicecodes/usercodelockout.go`:

```go
package devicecodes

import (
	"sync"
	"time"
)

const (
	userCodeWindow    = 15 * time.Minute
	userCodeLockout   = 1 * time.Hour
	userCodeThreshold = 5
)

// UserCodeLockout is an in-memory per-user_code failed-lookup counter.
// Single instance per process; mirrors recovery.Limiter's shape.
type UserCodeLockout struct {
	mu       sync.Mutex
	failures map[string][]time.Time
	now      func() time.Time
}

// NewUserCodeLockout returns an empty lockout. Pass time.Now in
// production.
func NewUserCodeLockout(clk func() time.Time) *UserCodeLockout {
	if clk == nil {
		clk = time.Now
	}

	return &UserCodeLockout{
		failures: make(map[string][]time.Time),
		now:      clk,
	}
}

// Allow reports whether a /activate lookup for the given user_code may
// proceed. Does not record an attempt.
func (l *UserCodeLockout) Allow(userCode string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.gc(userCode)

	return len(l.failures[userCode]) < userCodeThreshold
}

// RecordFailure logs a failed lookup for the user_code.
func (l *UserCodeLockout) RecordFailure(userCode string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.gc(userCode)

	l.failures[userCode] = append(l.failures[userCode], l.now())
}

// RecordSuccess clears the failure history (e.g., after a successful
// approve/deny so the code's pending lockout is cleared).
func (l *UserCodeLockout) RecordSuccess(userCode string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	delete(l.failures, userCode)
}

func (l *UserCodeLockout) gc(userCode string) {
	stamps := l.failures[userCode]
	if len(stamps) == 0 {
		return
	}

	now := l.now()
	mostRecent := stamps[len(stamps)-1]

	cutoff := now.Add(-userCodeWindow)
	if len(stamps) >= userCodeThreshold && now.Before(mostRecent.Add(userCodeLockout)) {
		cutoff = now.Add(-userCodeLockout)
	}

	pruned := stamps[:0]
	for _, t := range stamps {
		if t.After(cutoff) {
			pruned = append(pruned, t)
		}
	}

	if len(pruned) == 0 {
		delete(l.failures, userCode)
		return
	}

	l.failures[userCode] = pruned
}
```

- [ ] **Step 4: Run the tests and confirm they pass.**

Run: `go test ./internal/devicecodes/... -run TestUserCodeLockout -v`
Expected: four PASS lines.

- [ ] **Step 5: Commit.**

```bash
git add internal/devicecodes/usercodelockout.go internal/devicecodes/usercodelockout_test.go
git commit -m "feat(devicecodes): add per-user_code lockout"
```

---

## Task 9: `internal/keys.CLITokenID` context key

**Files:**
- Modify: `internal/keys/keys.go`

The interceptor needs a context key to stash the authenticating CLI token's row ID.

- [ ] **Step 1: Add the key type.**

In `internal/keys/keys.go`, after the existing `Timezone` / `TimezoneIsSet` definitions, append:

```go
// CLITokenID is the cli_tokens.id of the token that authenticated the
// current request, if any. Only set when authentication succeeded via
// the opaque-token path; JWT-authenticated requests do not set this.
type CLITokenID struct{}
```

- [ ] **Step 2: Verify it compiles.**

Run: `go build ./internal/keys/...`
Expected: no output.

- [ ] **Step 3: Commit.**

```bash
git add internal/keys/keys.go
git commit -m "feat(keys): add CLITokenID context key"
```

---

## Task 10: gRPC `AuthServ` proto + generated code

**Files:**
- Create: `api/authserv.proto`
- Modify: `api/server.go` (embed `UnimplementedAuthServServer`)

After writing the proto, `just generate` produces `api/authserv.pb.go` and `api/authserv_grpc.pb.go`.

- [ ] **Step 1: Create `api/authserv.proto`.**

```proto
syntax = "proto3";
package api;
option go_package = "git.sr.ht/~mr_mattr/slowmonster/api";

service AuthServ {
  rpc Whoami(Empty) returns (WhoamiResponse) {}
  rpc ListTokens(Empty) returns (ListTokensResponse) {}
  rpc RevokeToken(RevokeTokenRequest) returns (Empty) {}
  rpc RevokeCurrentToken(Empty) returns (Empty) {}
}

message Empty {}

message WhoamiResponse {
  string username = 1;
  string current_token_id = 2;
  string current_token_name = 3;
  int64  current_token_created_at = 4;
  int64  current_token_last_used_at = 5;
}

message ListTokensResponse {
  repeated Token tokens = 1;
}

message Token {
  string id = 1;
  string name = 2;
  int64  created_at = 3;
  int64  last_used_at = 4;
  bool   revoked = 5;
  bool   is_current = 6;
}

message RevokeTokenRequest {
  // Exactly one of id or name must be set.
  string id = 1;
  string name = 2;
}
```

- [ ] **Step 2: Generate Go code.**

Run: `just generate`
Expected: `api/authserv.pb.go` and `api/authserv_grpc.pb.go` are created. No diff in other `*.pb.go` files.

- [ ] **Step 3: Embed `UnimplementedAuthServServer` on `Server`.**

In `api/server.go`, add to the `Server` struct's embedded list (alphabetically):

```go
type Server struct {
	UnimplementedAmountServServer
	UnimplementedAuthServServer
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

- [ ] **Step 4: Verify it compiles.**

Run: `go build ./api/...`
Expected: no output.

- [ ] **Step 5: Commit.**

```bash
git add api/authserv.proto api/authserv.pb.go api/authserv_grpc.pb.go api/server.go
git commit -m "feat(api): add AuthServ proto and embed unimplemented server"
```

---

## Task 11: gRPC interceptor — dual-path auth (TDD)

**Files:**
- Modify: `internal/auth/interceptor.go`
- Modify: `internal/auth/interceptor_test.go`

`authenticate` becomes a dispatcher: tokens starting with `clitokens.TokenPrefix` (`slm_`) go to `authenticateOpaque`; everything else uses the existing JWT logic, now extracted into `authenticateJWT`. On opaque success the context gains `keys.UserID` and `keys.CLITokenID`; the call site fires a goroutine to bump `last_used_at`.

Test approach: the existing `interceptor_test.go` uses a `PublicKeyFile: "/nonexistent/test.pub"` so the JWT branch ends in a parse error rather than a real verification. We follow the same pattern: add tests asserting the dispatch (token with `slm_` prefix is routed to opaque path, token without prefix to JWT path) by observing the error message shape. End-to-end success-path opaque testing happens in an integration test (gated on `integrationTest`), not here.

- [ ] **Step 1: Read the existing test to confirm the harness style.**

Run: `cat internal/auth/interceptor_test.go`
Note the pattern (test gRPC handler invocation through `interceptor.Unary` with a fake `info`, metadata via `metadata.NewIncomingContext`).

- [ ] **Step 2: Modify `internal/auth/interceptor.go` — split JWT path and add opaque dispatch.**

Replace the `authenticate` method with the following, and add `authenticateJWT` plus `authenticateOpaque`:

```go
import (
	"context"
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"

	jwt "github.com/dgrijalva/jwt-go"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"git.sr.ht/~mr_mattr/slowmonster/internal/clitokens"
	"git.sr.ht/~mr_mattr/slowmonster/internal/keys"
)
```

```go
func (i *Interceptor) authenticate(ctx context.Context) (context.Context, error) {
	meta, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ctx, status.Errorf(codes.Unauthenticated, "missing context metadata")
	}

	if len(meta["token"]) != 1 {
		return ctx, status.Errorf(codes.Unauthenticated, "invalid token")
	}

	raw := meta["token"][0]

	if strings.HasPrefix(raw, clitokens.TokenPrefix) {
		return i.authenticateOpaque(ctx, raw)
	}

	return i.authenticateJWT(ctx, raw)
}
```

Move the body of the existing `authenticate` (everything from `token, err := jwt.Parse...` onward) into a new method `func (i *Interceptor) authenticateJWT(ctx context.Context, raw string) (context.Context, error)`. Replace `meta["token"][0]` references with `raw`.

Add `authenticateOpaque`:

```go
func (i *Interceptor) authenticateOpaque(ctx context.Context, raw string) (context.Context, error) {
	hash := clitokens.HashPlaintext(raw)

	tok, err := clitokens.LookupByHash(ctx, hash)
	if err != nil {
		if errors.Is(err, clitokens.ErrTokenNotFound) || errors.Is(err, clitokens.ErrTokenRevoked) {
			return ctx, status.Errorf(codes.Unauthenticated, "invalid cli token")
		}

		return ctx, fmt.Errorf("clitokens lookup: %w", err)
	}

	go func() {
		bumpCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		if bumpErr := clitokens.AdvanceLastUsed(bumpCtx, tok.ID); bumpErr != nil {
			slog.Warn("advancing cli token last_used_at", "cli_token_id", tok.ID, "error", bumpErr)
		}
	}()

	ctx = context.WithValue(ctx, keys.UserID{}, tok.UserID)
	ctx = context.WithValue(ctx, keys.CLITokenID{}, tok.ID)

	return ctx, nil
}
```

(Add `"time"` to the imports if it isn't already present.)

- [ ] **Step 3: Add dispatch tests to `internal/auth/interceptor_test.go`.**

Find the existing test that exercises the JWT failure path. Append:

```go
func TestInterceptor_OpaqueTokenDispatched(t *testing.T) {
	t.Parallel()

	i := &Interceptor{PublicKeyFile: "/nonexistent/test.pub"}

	md := metadata.New(map[string]string{"token": "slm_fakebutprefixedright"})
	ctx := metadata.NewIncomingContext(context.Background(), md)

	_, err := i.authenticate(ctx)
	if err == nil {
		t.Fatal("expected error; lookup of a fake hash should miss the DB")
	}

	// We expect Unauthenticated, NOT "failed to parse token" (which is what
	// the JWT path returns). This proves the dispatch worked.
	if strings.Contains(err.Error(), "failed to parse token") {
		t.Fatalf("opaque token was routed to JWT path: %v", err)
	}
}

func TestInterceptor_JWTPathStillUsedForNonOpaqueTokens(t *testing.T) {
	t.Parallel()

	i := &Interceptor{PublicKeyFile: "/nonexistent/test.pub"}

	md := metadata.New(map[string]string{"token": "not.a.real.jwt"})
	ctx := metadata.NewIncomingContext(context.Background(), md)

	_, err := i.authenticate(ctx)
	if err == nil {
		t.Fatal("expected error")
	}

	if !strings.Contains(err.Error(), "failed to parse token") {
		t.Fatalf("non-opaque token did not hit JWT path: %v", err)
	}
}
```

Add `"strings"` to the test file's imports if not present.

- [ ] **Step 4: Run the tests.**

Run: `go test ./internal/auth/... -v`
Expected: all PASS. `TestInterceptor_OpaqueTokenDispatched` fails the DB lookup (since `database.Pool` is nil in the test), but the error must not be "failed to parse token". You may need to recover from a panic if `database.Pool` dereferencing crashes — if so, wrap `clitokens.LookupByHash` calls so a nil pool returns a clean error. Easiest fix: in `internal/database/database.go`, guard the package-level `Pool` getter (or rely on the fact that pgxpool's `nil.Query` returns an error rather than panicking — verify with a quick `go test` run).

If pgxpool nil-deref does panic, add a guard in `clitokens.LookupByHash` that returns `ErrTokenNotFound` when the pool is nil. Cleaner alternative: in the dispatch test, inject a stub by abstracting the lookup behind a function variable on `Interceptor`. Use whichever the surrounding code already does; the existing tests' use of `/nonexistent/test.pub` suggests "let it fail at the lowest layer" is the convention.

- [ ] **Step 5: Commit.**

```bash
git add internal/auth/interceptor.go internal/auth/interceptor_test.go
git commit -m "feat(auth): interceptor dispatches slm_ tokens to clitokens lookup"
```

---

## Task 12: `AuthServ` handler (Whoami, ListTokens, RevokeToken, RevokeCurrentToken)

**Files:**
- Create: `api/authserv_handler.go`

The handler reads `keys.UserID` (always present in authenticated calls) and `keys.CLITokenID` (only set when authenticated via opaque token; `Whoami`/`ListTokens` mark the current row using this). Pass-through to `internal/auth.GetUserByID` and `internal/clitokens`.

- [ ] **Step 1: Create `api/authserv_handler.go`.**

```go
package api

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
	"git.sr.ht/~mr_mattr/slowmonster/internal/clitokens"
	"git.sr.ht/~mr_mattr/slowmonster/internal/keys"
)

func userIDFromCtx(ctx context.Context) (uuid.UUID, error) {
	id, ok := ctx.Value(keys.UserID{}).(uuid.UUID)
	if !ok {
		return uuid.Nil, status.Errorf(codes.Unauthenticated, "missing user id in context")
	}

	return id, nil
}

func cliTokenIDFromCtx(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(keys.CLITokenID{}).(uuid.UUID)
	return id, ok
}

// Whoami returns the authenticated user plus a summary of the
// authenticating token (if it was a CLI token).
func (s *Server) Whoami(ctx context.Context, _ *Empty) (*WhoamiResponse, error) {
	userID, err := userIDFromCtx(ctx)
	if err != nil {
		return nil, err
	}

	user, err := auth.GetUserByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("loading user: %w", err)
	}

	resp := &WhoamiResponse{Username: user.Username}

	if tokenID, ok := cliTokenIDFromCtx(ctx); ok {
		toks, listErr := clitokens.List(ctx, userID)
		if listErr != nil {
			return nil, fmt.Errorf("listing cli tokens: %w", listErr)
		}

		for i := range toks {
			if toks[i].ID == tokenID {
				resp.CurrentTokenId = toks[i].ID.String()
				resp.CurrentTokenName = toks[i].Name
				resp.CurrentTokenCreatedAt = toks[i].CreatedAt.UnixNano()
				resp.CurrentTokenLastUsedAt = toks[i].LastUsedAt.UnixNano()

				break
			}
		}
	}

	return resp, nil
}

// ListTokens returns all CLI tokens for the authenticated user,
// marking the one used for this request (if any).
func (s *Server) ListTokens(ctx context.Context, _ *Empty) (*ListTokensResponse, error) {
	userID, err := userIDFromCtx(ctx)
	if err != nil {
		return nil, err
	}

	toks, err := clitokens.List(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("listing cli tokens: %w", err)
	}

	currentID, hasCurrent := cliTokenIDFromCtx(ctx)

	out := make([]*Token, 0, len(toks))
	for i := range toks {
		out = append(out, &Token{
			Id:         toks[i].ID.String(),
			Name:       toks[i].Name,
			CreatedAt:  toks[i].CreatedAt.UnixNano(),
			LastUsedAt: toks[i].LastUsedAt.UnixNano(),
			Revoked:    toks[i].RevokedAt != nil,
			IsCurrent:  hasCurrent && toks[i].ID == currentID,
		})
	}

	return &ListTokensResponse{Tokens: out}, nil
}

// RevokeToken revokes the named or identified token. Exactly one of
// id/name must be set.
func (s *Server) RevokeToken(ctx context.Context, req *RevokeTokenRequest) (*Empty, error) {
	userID, err := userIDFromCtx(ctx)
	if err != nil {
		return nil, err
	}

	idStr := req.GetId()
	name := req.GetName()

	switch {
	case idStr != "" && name != "":
		return nil, status.Errorf(codes.InvalidArgument, "specify id or name, not both")
	case idStr == "" && name == "":
		return nil, status.Errorf(codes.InvalidArgument, "id or name is required")
	case idStr != "":
		id, parseErr := uuid.Parse(idStr)
		if parseErr != nil {
			return nil, status.Errorf(codes.InvalidArgument, "bad token id: %s", parseErr)
		}

		if revErr := clitokens.RevokeByID(ctx, userID, id); revErr != nil {
			if errors.Is(revErr, clitokens.ErrTokenNotFound) {
				return nil, status.Errorf(codes.NotFound, "token not found")
			}

			return nil, fmt.Errorf("revoking token by id: %w", revErr)
		}
	default:
		if revErr := clitokens.RevokeByName(ctx, userID, name); revErr != nil {
			switch {
			case errors.Is(revErr, clitokens.ErrTokenNotFound):
				return nil, status.Errorf(codes.NotFound, "token not found")
			case errors.Is(revErr, clitokens.ErrAmbiguousName):
				return nil, status.Errorf(codes.FailedPrecondition, "multiple tokens share that name; specify by id")
			}

			return nil, fmt.Errorf("revoking token by name: %w", revErr)
		}
	}

	return &Empty{}, nil
}

// RevokeCurrentToken revokes the token authenticating this request.
// Errors with FailedPrecondition if the request used a JWT (web cookie)
// rather than an opaque CLI token.
func (s *Server) RevokeCurrentToken(ctx context.Context, _ *Empty) (*Empty, error) {
	userID, err := userIDFromCtx(ctx)
	if err != nil {
		return nil, err
	}

	tokenID, ok := cliTokenIDFromCtx(ctx)
	if !ok {
		return nil, status.Errorf(codes.FailedPrecondition, "current request did not use a CLI token")
	}

	if revErr := clitokens.RevokeByID(ctx, userID, tokenID); revErr != nil {
		if errors.Is(revErr, clitokens.ErrTokenNotFound) {
			return nil, status.Errorf(codes.NotFound, "token not found")
		}

		return nil, fmt.Errorf("revoking current token: %w", revErr)
	}

	return &Empty{}, nil
}
```

- [ ] **Step 2: Verify it compiles.**

Run: `go build ./api/...`
Expected: no output.

- [ ] **Step 3: Commit.**

```bash
git add api/authserv_handler.go
git commit -m "feat(api): implement AuthServ handlers"
```

---

## Task 13: Register `AuthServ` in `cmd/server/main.go`

**Files:**
- Modify: `cmd/server/main.go`

- [ ] **Step 1: Add the registration line.**

After `api.RegisterAmountServServer(grpcServer, &s)` (and adjacent to the other `Register*Server` calls), add:

```go
api.RegisterAuthServServer(grpcServer, &s)
```

Place it alphabetically with the others (between `AmountServ` and `InvoiceServ`).

- [ ] **Step 2: Verify it compiles.**

Run: `go build ./...`
Expected: no output.

- [ ] **Step 3: Commit.**

```bash
git add cmd/server/main.go
git commit -m "feat(server): register AuthServ on the gRPC server"
```

---

## Task 14: `POST /oauth/device/code` HTTP handler

**Files:**
- Create: `web/oauth_device.go`
- Modify: `web/server.go` (route registration happens in Task 20; this task only adds the handler)

The handler is **unauthenticated** by design — the CLI calls it before the user logs in. The CSRF middleware also needs to permit this route. We solve that by exempting `/oauth/*` from CSRF (these are programmatic, not browser-driven, and the request bodies don't act on browser session state).

- [ ] **Step 1: Adjust `csrfMiddleware` to skip `/oauth/`.**

In `web/csrf.go`, change `csrfMiddleware`'s `switch r.Method` block:

```go
func csrfMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}

		// /oauth/* is programmatic (CLI), not browser-form-driven.
		if strings.HasPrefix(r.URL.Path, "/oauth/") {
			next.ServeHTTP(w, r)
			return
		}

		if !verifyCSRF(r) {
			http.Error(w, "CSRF token invalid or missing", http.StatusForbidden)
			return
		}

		next.ServeHTTP(w, r)
	})
}
```

Add `"strings"` to `web/csrf.go`'s imports.

- [ ] **Step 2: Create `web/oauth_device.go`.**

```go
package web

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"git.sr.ht/~mr_mattr/slowmonster/internal/devicecodes"
)

type deviceCodeRequest struct {
	ClientName string `json:"client_name"`
}

type deviceCodeResponse struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete"`
	ExpiresIn               int    `json:"expires_in"`
	Interval               int    `json:"interval"`
}

func (h *handlers) oauthDeviceCode(w http.ResponseWriter, r *http.Request) {
	var body deviceCodeRequest

	if r.ContentLength > 0 {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
	}

	result, err := devicecodes.Create(r.Context(), body.ClientName)
	if err != nil {
		h.serverError(w, "creating device code", err)
		return
	}

	verifBase := h.publicHTTPBaseURL + "/activate"
	resp := deviceCodeResponse{
		DeviceCode:              result.DeviceCodePlain,
		UserCode:                devicecodes.FormatUserCode(result.UserCodePlain),
		VerificationURI:         verifBase,
		VerificationURIComplete: verifBase + "?code=" + devicecodes.FormatUserCode(result.UserCodePlain),
		ExpiresIn:               int(devicecodes.DeviceCodeTTL.Seconds()),
		Interval:                int(h.pollIntervalSeconds),
	}

	slog.InfoContext(r.Context(), "device code created",
		"event", "device_code_create",
		"user_code", result.UserCodePlain,
		"client_name", body.ClientName,
	)

	writeJSON(w, http.StatusOK, resp)
}
```

Note the new `handlers` fields used here (`publicHTTPBaseURL`, `pollIntervalSeconds`). They are wired in Task 20.

- [ ] **Step 3: Verify it compiles.** (It won't yet — the `handlers` struct doesn't have those fields.) Skip and let Task 20 reconcile, or do the struct edit now:

In `web/handlers.go`, add to the `handlers` struct:

```go
publicHTTPBaseURL   string
pollIntervalSeconds int
pollGuard           *devicecodes.PollGuard
userCodeLockout     *devicecodes.UserCodeLockout
```

And add the import `"git.sr.ht/~mr_mattr/slowmonster/internal/devicecodes"`.

Run: `go build ./web/...`
Expected: no output (the new fields are unused for now — Go is fine with that on struct types).

- [ ] **Step 4: Commit.**

```bash
git add web/csrf.go web/oauth_device.go web/handlers.go
git commit -m "feat(web): add POST /oauth/device/code handler and exempt /oauth from CSRF"
```

---

## Task 15: `POST /oauth/token` HTTP handler

**Files:**
- Modify: `web/oauth_device.go`

State machine per the spec:
1. Lookup by hash.
2. Not found / expired → `expired_token` (and delete expired row).
3. Denied → `access_denied` (and delete).
4. Polled too fast → `slow_down`; bump.
5. Not yet approved → `authorization_pending`.
6. Approved → `RedeemTx` → return `access_token`.

- [ ] **Step 1: Append the handler to `web/oauth_device.go`.**

```go
import (
	"errors"

	"git.sr.ht/~mr_mattr/slowmonster/internal/clitokens"
)

const grantTypeDeviceCode = "urn:ietf:params:oauth:grant-type:device_code"

type tokenRequest struct {
	GrantType  string `json:"grant_type"`
	DeviceCode string `json:"device_code"`
}

type tokenSuccess struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
}

type tokenError struct {
	Error string `json:"error"`
}

func writeOAuthError(w http.ResponseWriter, code string) {
	writeJSON(w, http.StatusBadRequest, tokenError{Error: code})
}

func (h *handlers) oauthToken(w http.ResponseWriter, r *http.Request) {
	var body tokenRequest

	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	if body.GrantType != grantTypeDeviceCode {
		writeOAuthError(w, "unsupported_grant_type")
		return
	}

	if body.DeviceCode == "" {
		writeOAuthError(w, "invalid_request")
		return
	}

	hash := devicecodes.HashDeviceCode(body.DeviceCode)

	row, err := devicecodes.LookupByDeviceCodeHash(r.Context(), hash)
	switch {
	case errors.Is(err, devicecodes.ErrNotFound):
		writeOAuthError(w, "expired_token")
		return
	case errors.Is(err, devicecodes.ErrExpired):
		_ = devicecodes.DeleteByID(r.Context(), row.ID)
		h.pollGuard.Forget(string(hash))
		writeOAuthError(w, "expired_token")
		return
	case errors.Is(err, devicecodes.ErrAlreadyDenied):
		_ = devicecodes.DeleteByID(r.Context(), row.ID)
		h.pollGuard.Forget(string(hash))
		writeOAuthError(w, "access_denied")
		return
	case err != nil:
		h.serverError(w, "looking up device code", err)
		return
	}

	if ok, _ := h.pollGuard.Allow(string(hash)); !ok {
		h.pollGuard.Bump(string(hash))
		writeOAuthError(w, "slow_down")

		return
	}

	h.pollGuard.Recorded(string(hash))

	if row.ApprovedAt == nil {
		writeOAuthError(w, "authorization_pending")
		return
	}

	plain, tok, redeemErr := devicecodes.RedeemTx(r.Context(), row.ID)
	if redeemErr != nil {
		switch {
		case errors.Is(redeemErr, devicecodes.ErrExpired):
			writeOAuthError(w, "expired_token")
		case errors.Is(redeemErr, devicecodes.ErrAlreadyDenied):
			writeOAuthError(w, "access_denied")
		case errors.Is(redeemErr, devicecodes.ErrNotFound):
			writeOAuthError(w, "expired_token")
		default:
			h.serverError(w, "redeeming device code", redeemErr)
		}

		return
	}

	h.pollGuard.Forget(string(hash))

	slog.InfoContext(r.Context(), "cli token issued",
		"event", "cli_token_issue",
		"cli_token_id", tok.ID,
		"user_id", tok.UserID,
	)

	writeJSON(w, http.StatusOK, tokenSuccess{
		AccessToken: plain,
		TokenType:   "bearer",
	})

	_ = clitokens.HashPlaintext // retained for clarity; ensures the package import is used
}
```

(The trailing `_ = clitokens.HashPlaintext` is a placeholder — drop it; the import is used via `tokenRequest`/`tokenSuccess` flow only if needed. If `gofumpt` flags the import as unused, remove the `clitokens` import.)

- [ ] **Step 2: Verify it compiles.**

Run: `go build ./web/...`
Expected: no output. If `clitokens` is unused, remove the import.

- [ ] **Step 3: Commit.**

```bash
git add web/oauth_device.go
git commit -m "feat(web): add POST /oauth/token with RFC 8628 state machine"
```

---

## Task 16: `GET /activate` handler + template

**Files:**
- Create: `web/activate.go`
- Create: `web/templates/activate.html`

`GET /activate?code=XXXX-XXXX` renders the code-input form with the value pre-filled. Authentication is enforced upstream by `requireAuth` (added in Task 20). If the user isn't logged in, `requireAuth` already redirects to `/login` — but it does NOT preserve query params; that's handled in Task 19.

- [ ] **Step 1: Create `web/activate.go` with the GET handler.**

```go
package web

import (
	"net/http"

	"git.sr.ht/~mr_mattr/slowmonster/internal/devicecodes"
)

type activatePageData struct {
	UserCode     string
	ClientName   string
	Decided      bool
	Approved     bool
	Error        string
	TokenName    string
	CSRFToken    string
	Step         string
}

func (h *handlers) activatePage(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")

	h.render(w, r, "activate.html", pageData{
		Title:    "Activate device",
		UserCode: devicecodes.FormatUserCode(devicecodes.NormalizeUserCode(code)),
	})
}
```

In `web/handlers.go`'s `pageData` struct, add:

```go
UserCode   string
ClientName string
TokenName  string
```

- [ ] **Step 2: Create `web/templates/activate.html`.**

```html
{{define "activate.html"}}
<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <meta name="csrf-token" content="{{.CSRFToken}}">
  <title>Activate device - slowmonster</title>
  <link rel="stylesheet" href="/static/style.css">
</head>
<body>
  <main class="login-page">
    <div class="login-card">
      <h1>Activate device</h1>
      <p>Enter the code shown by your CLI.</p>
      {{if .Error}}
        <div class="error">{{.Error}}</div>
      {{end}}
      <form method="POST" action="/activate">
        <input type="hidden" name="_csrf" value="{{.CSRFToken}}">
        <input type="hidden" name="step" value="lookup">
        <label for="user_code">Code</label>
        <input type="text" id="user_code" name="user_code"
               required autofocus autocomplete="off"
               value="{{.UserCode}}" placeholder="XXXX-XXXX">
        <button type="submit">Continue</button>
      </form>
    </div>
  </main>
</body>
</html>
{{end}}
```

- [ ] **Step 3: Verify it compiles and the template parses.**

Run: `go build ./web/...`
Expected: no output.

- [ ] **Step 4: Commit.**

```bash
git add web/activate.go web/templates/activate.html web/handlers.go
git commit -m "feat(web): add GET /activate page and template"
```

---

## Task 17: `POST /activate` — lookup step

**Files:**
- Modify: `web/activate.go`
- Create: `web/templates/activate_confirm.html`

Two-step POST flow distinguished by hidden `step` field. `step=lookup` normalizes and validates the user_code through `UserCodeLockout`, then renders the confirmation page.

- [ ] **Step 1: Append the POST handler to `web/activate.go`.**

```go
import (
	"errors"
	"log/slog"
)

const activateGenericError = "Code is invalid or expired."

func (h *handlers) activateSubmit(w http.ResponseWriter, r *http.Request) {
	step := r.FormValue("step")
	userCode := devicecodes.NormalizeUserCode(r.FormValue("user_code"))

	switch step {
	case "lookup":
		h.activateLookup(w, r, userCode)
	case "decide":
		h.activateDecide(w, r, userCode)
	default:
		http.Error(w, "invalid step", http.StatusBadRequest)
	}
}

func (h *handlers) activateLookup(w http.ResponseWriter, r *http.Request, userCode string) {
	if userCode == "" {
		h.render(w, r, "activate.html", pageData{
			Title:    "Activate device",
			Error:    activateGenericError,
			UserCode: "",
		})

		return
	}

	if !h.userCodeLockout.Allow(userCode) {
		w.WriteHeader(http.StatusTooManyRequests)
		h.render(w, r, "activate.html", pageData{
			Title:    "Activate device",
			Error:    "Too many attempts. Try again in an hour.",
			UserCode: devicecodes.FormatUserCode(userCode),
		})

		return
	}

	row, err := devicecodes.LookupByUserCode(r.Context(), userCode)
	if err != nil {
		h.userCodeLockout.RecordFailure(userCode)

		slog.WarnContext(r.Context(), "activate lookup failed",
			"user_code", userCode,
			"error", err,
		)
		h.render(w, r, "activate.html", pageData{
			Title:    "Activate device",
			Error:    activateGenericError,
			UserCode: devicecodes.FormatUserCode(userCode),
		})

		return
	}

	if row.ApprovedAt != nil || row.DeniedAt != nil {
		// User_code already decided; nothing to confirm.
		h.userCodeLockout.RecordSuccess(userCode)
		h.render(w, r, "activate_done.html", pageData{
			Title:    "Activate device",
			Banner:   "This code has already been handled.",
		})

		return
	}

	clientName := ""
	if row.ClientName != nil {
		clientName = *row.ClientName
	}

	tokenName := clientName
	if tokenName == "" {
		tokenName = "cli"
	}

	h.render(w, r, "activate_confirm.html", pageData{
		Title:      "Confirm device",
		UserCode:   devicecodes.FormatUserCode(userCode),
		ClientName: clientName,
		TokenName:  tokenName,
	})
}

// activateDecide is implemented in Task 18; placeholder for now.
func (h *handlers) activateDecide(w http.ResponseWriter, r *http.Request, userCode string) {
	_ = errors.New
	http.Error(w, "not yet implemented", http.StatusNotImplemented)
}
```

- [ ] **Step 2: Create `web/templates/activate_confirm.html`.**

```html
{{define "activate_confirm.html"}}
<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <meta name="csrf-token" content="{{.CSRFToken}}">
  <title>Confirm device - slowmonster</title>
  <link rel="stylesheet" href="/static/style.css">
</head>
<body>
  <main class="login-page">
    <div class="login-card">
      <h1>Confirm device</h1>
      <p>You are about to grant CLI access from
        <strong>{{if .ClientName}}{{.ClientName}}{{else}}(unnamed client){{end}}</strong>
        using code <strong>{{.UserCode}}</strong>.</p>

      <form method="POST" action="/activate">
        <input type="hidden" name="_csrf" value="{{.CSRFToken}}">
        <input type="hidden" name="step" value="decide">
        <input type="hidden" name="user_code" value="{{.UserCode}}">
        <label for="token_name">Token name</label>
        <input type="text" id="token_name" name="token_name" value="{{.TokenName}}" required maxlength="64">
        <button type="submit" name="decision" value="approve">Approve</button>
        <button type="submit" name="decision" value="deny">Deny</button>
      </form>
    </div>
  </main>
</body>
</html>
{{end}}
```

- [ ] **Step 3: Create `web/templates/activate_done.html`** (used by both the lookup-step "already handled" path and the decide step in Task 18).

```html
{{define "activate_done.html"}}
<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>Device activation - slowmonster</title>
  <link rel="stylesheet" href="/static/style.css">
</head>
<body>
  <main class="login-page">
    <div class="login-card">
      <h1>Device activation</h1>
      {{if .Banner}}<div class="banner">{{.Banner}}</div>{{end}}
      {{if .Error}}<div class="error">{{.Error}}</div>{{end}}
      <p><a href="/">Back to slowmonster</a></p>
    </div>
  </main>
</body>
</html>
{{end}}
```

- [ ] **Step 4: Verify it compiles.**

Run: `go build ./web/...`
Expected: no output.

- [ ] **Step 5: Commit.**

```bash
git add web/activate.go web/templates/activate_confirm.html web/templates/activate_done.html
git commit -m "feat(web): add /activate POST lookup step and confirmation page"
```

---

## Task 18: `POST /activate` — decide step (approve/deny)

**Files:**
- Modify: `web/activate.go`

`step=decide` reads `user_code`, `decision` (`approve`/`deny`), and `token_name`. Re-validates lookup; if state has changed in the meantime (already approved/denied/expired), renders the "already handled" terminal page. Otherwise calls `devicecodes.Approve` or `devicecodes.Deny` with the authenticated user's ID.

- [ ] **Step 1: Replace the placeholder `activateDecide`.**

```go
func (h *handlers) activateDecide(w http.ResponseWriter, r *http.Request, userCode string) {
	userID := userIDFromRequest(r)

	decision := r.FormValue("decision")
	tokenName := strings.TrimSpace(r.FormValue("token_name"))

	if userCode == "" || (decision != "approve" && decision != "deny") {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}

	if decision == "approve" && (tokenName == "" || len(tokenName) > 64) {
		h.render(w, r, "activate_confirm.html", pageData{
			Title:     "Confirm device",
			UserCode:  devicecodes.FormatUserCode(userCode),
			TokenName: tokenName,
			Error:     "Token name is required (max 64 chars).",
		})

		return
	}

	row, err := devicecodes.LookupByUserCode(r.Context(), userCode)
	if err != nil {
		h.render(w, r, "activate_done.html", pageData{
			Title:  "Activate device",
			Banner: "This code is no longer valid.",
		})

		return
	}

	if row.ApprovedAt != nil || row.DeniedAt != nil {
		h.render(w, r, "activate_done.html", pageData{
			Title:  "Activate device",
			Banner: "This code has already been handled.",
		})

		return
	}

	switch decision {
	case "approve":
		if approveErr := devicecodes.Approve(r.Context(), row.ID, userID, tokenName); approveErr != nil {
			slog.WarnContext(r.Context(), "activate approve failed",
				"user_code", userCode,
				"error", approveErr,
			)
			h.render(w, r, "activate_done.html", pageData{
				Title:  "Activate device",
				Error:  "Could not approve this device — it may have just expired.",
			})

			return
		}

		slog.InfoContext(r.Context(), "device approved",
			"event", "device_approve",
			"user_code", userCode,
			"user_id", userID,
			"token_name", tokenName,
		)

		h.render(w, r, "activate_done.html", pageData{
			Title:  "Activate device",
			Banner: "Device approved. Return to your CLI — it should complete sign-in within a few seconds.",
		})

	case "deny":
		if denyErr := devicecodes.Deny(r.Context(), row.ID); denyErr != nil {
			slog.WarnContext(r.Context(), "activate deny failed",
				"user_code", userCode,
				"error", denyErr,
			)
			h.render(w, r, "activate_done.html", pageData{
				Title:  "Activate device",
				Error:  "Could not deny this device — it may have just expired.",
			})

			return
		}

		slog.InfoContext(r.Context(), "device denied",
			"event", "device_deny",
			"user_code", userCode,
			"user_id", userID,
		)

		h.render(w, r, "activate_done.html", pageData{
			Title:  "Activate device",
			Banner: "Device denied. The CLI will see access_denied on its next poll.",
		})
	}
}
```

Add `"strings"` to the imports.

- [ ] **Step 2: Verify it compiles.**

Run: `go build ./web/...`
Expected: no output.

- [ ] **Step 3: Commit.**

```bash
git add web/activate.go
git commit -m "feat(web): add /activate decide step (approve/deny)"
```

---

## Task 19: Honour `?next=` on `/login` for the activation handoff

**Files:**
- Modify: `web/handlers.go` (loginPage, loginSubmit)
- Modify: `web/login_passkey.go` (passkeyLoginFinish)
- Modify: `web/templates/login.html`
- Modify: `web/static/passkey-login.js`
- Modify: `web/middleware.go` (requireAuth preserves `?next=`)

Spec line 378: unauthenticated GET to `/activate?code=...` → 302 to `/login?next=/activate?code=...`. Make this work for both password and passkey login. Only allow whitelisted relative paths to avoid open-redirect.

- [ ] **Step 1: Add a `safeNext` helper to `web/handlers.go`.**

After the `userIDFromRequest` helper, add:

```go
// safeNext returns a path-only redirect target if it is a same-origin
// relative path (starts with "/", does not start with "//"). Anything
// else collapses to the default ("/").
func safeNext(next string) string {
	if next == "" {
		return "/"
	}

	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") {
		return "/"
	}

	return next
}
```

- [ ] **Step 2: Update `requireAuth` to preserve the requested path on the login redirect.**

In `web/middleware.go`, replace the two `http.Redirect(w, r, "/login", http.StatusSeeOther)` calls inside `requireAuth` with:

```go
target := "/login"
if r.Method == http.MethodGet {
	if next := r.URL.RequestURI(); next != "" && next != "/" {
		target = "/login?next=" + url.QueryEscape(next)
	}
}

http.Redirect(w, r, target, http.StatusSeeOther)
```

Add `"net/url"` to the imports.

- [ ] **Step 3: Update `loginPage` and `loginSubmit` to propagate `next`.**

In `web/handlers.go`:

```go
func (h *handlers) loginPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, "login.html", pageData{
		Title: "Login",
		Next:  r.URL.Query().Get("next"),
	})
}

func (h *handlers) loginSubmit(w http.ResponseWriter, r *http.Request) {
	username := r.FormValue("username")
	password := r.FormValue("password")
	next := r.FormValue("next")

	session, err := auth.Login(r.Context(), username, password, h.privateKeyFile)
	if err != nil {
		slog.Warn("login failed", "username", username, "error", err)
		h.render(w, r, "login.html", pageData{
			Title: "Login",
			Error: "Invalid username or password",
			Next:  next,
		})

		return
	}

	h.setSessionCookie(w, session.Token)
	http.Redirect(w, r, safeNext(next), http.StatusSeeOther)
}
```

In `pageData`, add:

```go
Next string
```

- [ ] **Step 4: Update `passkeyLoginFinish` to honour `next`.**

In `web/login_passkey.go`, change the final response from a fixed `"/"` to read `next` off the query string:

```go
redirect := safeNext(r.URL.Query().Get("next"))
writeJSON(w, http.StatusOK, map[string]string{"redirect": redirect})
```

- [ ] **Step 5: Add the hidden input + query param to `web/templates/login.html`.**

Inside the `<form method="POST" action="/login">`, add (right after `_csrf`):

```html
<input type="hidden" name="next" value="{{.Next}}">
```

- [ ] **Step 6: Update `web/static/passkey-login.js` to forward `next`.**

Near the top of the IIFE (after CSRF setup), add:

```javascript
const params = new URLSearchParams(window.location.search);
const next = params.get('next') || '';
```

Change the two `fetch` URLs from constants to functions that append `?next=`:

```javascript
function withNext(path) {
  return next ? `${path}?next=${encodeURIComponent(next)}` : path;
}

// ...
const beginRes = await fetch(withNext('/passkeys/login/begin'), { /* ... */ });
// ...
const finishRes = await fetch(withNext('/passkeys/login/finish'), { /* ... */ });
```

- [ ] **Step 7: Verify it compiles.**

Run: `go build ./...`
Expected: no output.

- [ ] **Step 8: Add a small unit test for `safeNext`.**

In `web/handlers_test.go` (create if absent — minimal file):

```go
package web

import "testing"

func TestSafeNext(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"":                            "/",
		"/":                           "/",
		"/activate?code=AAAA-BBBB":    "/activate?code=AAAA-BBBB",
		"//evil.example/x":            "/",
		"https://evil.example/x":      "/",
		"javascript:alert(1)":         "/",
	}

	for in, want := range cases {
		if got := safeNext(in); got != want {
			t.Fatalf("safeNext(%q) = %q, want %q", in, got, want)
		}
	}
}
```

Run: `go test ./web/... -run TestSafeNext -v`
Expected: PASS.

- [ ] **Step 9: Commit.**

```bash
git add web/handlers.go web/middleware.go web/login_passkey.go \
        web/templates/login.html web/static/passkey-login.js \
        web/handlers_test.go
git commit -m "feat(web): preserve ?next= through login redirects"
```

---

## Task 20: Wire `/oauth/*` and `/activate` routes; instantiate poll guard, lockout, base URL

**Files:**
- Modify: `web/server.go`
- Modify: `cmd/server/main.go`

`Config` gains `PublicHTTPBaseURL` (e.g. `https://staging.slowmonster.com`) and `PollIntervalSeconds` (default 5). The handler set instantiates a `PollGuard` and `UserCodeLockout`.

- [ ] **Step 1: Extend `web.Config`.**

In `web/server.go`:

```go
type Config struct {
	PublicKeyFile        string
	PrivateKeyFile       string
	CookiesSecure        bool
	RPDisplayName        string
	RPID                 string
	RPOrigins            []string
	PublicHTTPBaseURL    string
	PollIntervalSeconds  int
}
```

- [ ] **Step 2: Default the interval if unset, and instantiate the new helpers.**

After the existing `recoveryLimiter := recovery.NewLimiter(time.Now)` line:

```go
pollIntervalSeconds := cfg.PollIntervalSeconds
if pollIntervalSeconds <= 0 {
	pollIntervalSeconds = 5
}

pollGuard := devicecodes.NewPollGuard(
	time.Duration(pollIntervalSeconds)*time.Second,
	time.Now,
)
userCodeLockout := devicecodes.NewUserCodeLockout(time.Now)

// Background sweep of the poll-guard map; drops entries idle >15min.
pollGuard.StartSweeper(context.Background(), time.Minute, 15*time.Minute)
```

Add `"context"` and `"git.sr.ht/~mr_mattr/slowmonster/internal/devicecodes"` to `web/server.go` imports.

- [ ] **Step 3: Populate the new `handlers` fields.**

Where `h := &handlers{...}` is constructed, add:

```go
publicHTTPBaseURL:   cfg.PublicHTTPBaseURL,
pollIntervalSeconds: pollIntervalSeconds,
pollGuard:           pollGuard,
userCodeLockout:     userCodeLockout,
```

- [ ] **Step 4: Register the new routes.**

After the `// Account recovery (no auth — the code itself authenticates)` block:

```go
// OAuth device authorization grant (no auth — CLI flow)
mux.HandleFunc("POST /oauth/device/code", h.oauthDeviceCode)
mux.HandleFunc("POST /oauth/token", h.oauthToken)

// Device activation (authenticated; user approves a CLI sign-in)
mux.Handle("GET /activate", h.requireAuth(http.HandlerFunc(h.activatePage)))
mux.Handle("POST /activate", h.requireAuth(http.HandlerFunc(h.activateSubmit)))
```

- [ ] **Step 5: Plumb the new config keys through `cmd/server/main.go`.**

In the call to `web.NewServer` (in `cmd/server/main.go`'s `serve` function), add:

```go
PublicHTTPBaseURL:   viper.GetString("public_http_base_url"),
PollIntervalSeconds: viper.GetInt("poll_interval_seconds"),
```

- [ ] **Step 6: Verify it compiles.**

Run: `go build ./...`
Expected: no output.

- [ ] **Step 7: Commit.**

```bash
git add web/server.go cmd/server/main.go
git commit -m "feat(web): wire /oauth/* and /activate routes with poll guard"
```

---

## Task 21: CLI `client/auth.go` — AuthServ wrapper

**Files:**
- Create: `slowmo/client/auth.go`
- Modify: `slowmo/client/session.go`

- [ ] **Step 1: Create `slowmo/client/auth.go`.**

```go
package client

import (
	"context"
	"fmt"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

// AuthClient is the slice of AuthServ used by the CLI commands.
type AuthClient interface {
	Whoami() (*api.WhoamiResponse, error)
	ListTokens() (*api.ListTokensResponse, error)
	RevokeToken(req *api.RevokeTokenRequest) error
	RevokeCurrentToken() error
}

// Whoami calls AuthServ.Whoami.
func (s *Session) Whoami() (*api.WhoamiResponse, error) {
	resp, err := s.authsvc.Whoami(context.Background(), &api.Empty{})
	if err != nil {
		return nil, fmt.Errorf("whoami: %w", err)
	}

	return resp, nil
}

// ListTokens calls AuthServ.ListTokens.
func (s *Session) ListTokens() (*api.ListTokensResponse, error) {
	resp, err := s.authsvc.ListTokens(context.Background(), &api.Empty{})
	if err != nil {
		return nil, fmt.Errorf("list tokens: %w", err)
	}

	return resp, nil
}

// RevokeToken calls AuthServ.RevokeToken.
func (s *Session) RevokeToken(req *api.RevokeTokenRequest) error {
	if _, err := s.authsvc.RevokeToken(context.Background(), req); err != nil {
		return fmt.Errorf("revoke token: %w", err)
	}

	return nil
}

// RevokeCurrentToken calls AuthServ.RevokeCurrentToken.
func (s *Session) RevokeCurrentToken() error {
	if _, err := s.authsvc.RevokeCurrentToken(context.Background(), &api.Empty{}); err != nil {
		return fmt.Errorf("revoke current token: %w", err)
	}

	return nil
}
```

- [ ] **Step 2: Add `authsvc` field to `Session` and wire it.**

In `slowmo/client/session.go`, add to the `Session` struct:

```go
authsvc api.AuthServClient
```

In `NewSession`, after `s.sessions = api.NewSessionServClient(s.Conn)`:

```go
s.authsvc = api.NewAuthServClient(s.Conn)
```

- [ ] **Step 3: Verify it compiles.**

Run: `go build ./slowmo/...`
Expected: no output.

- [ ] **Step 4: Commit.**

```bash
git add slowmo/client/auth.go slowmo/client/session.go
git commit -m "feat(slowmo): add AuthServ client wrapper"
```

---

## Task 22: `slowmo/auth/devicecode.go` — HTTP device-code login (TDD)

**Files:**
- Create: `slowmo/auth/devicecode.go`
- Create: `slowmo/auth/devicecode_test.go`

Encapsulates the CLI's interaction with `/oauth/device/code` and `/oauth/token`. Tests use `httptest.Server`; production code uses the configured `http_base_url`.

- [ ] **Step 1: Write the failing tests.**

Create `slowmo/auth/devicecode_test.go`:

```go
package auth_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/auth"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/testhelper"
)

func TestDeviceCodeLogin_HappyPath(t *testing.T) {
	t.Parallel()

	var polls int32

	mux := http.NewServeMux()
	mux.HandleFunc("/oauth/device/code", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"device_code":               "slm_dc_test",
			"user_code":                 "ABCD-EFGH",
			"verification_uri":          "http://example/activate",
			"verification_uri_complete": "http://example/activate?code=ABCD-EFGH",
			"expires_in":                600,
			"interval":                  0, // make the poll loop fire fast
		})
	})

	mux.HandleFunc("/oauth/token", func(w http.ResponseWriter, _ *http.Request) {
		n := atomic.AddInt32(&polls, 1)
		if n < 2 {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "authorization_pending"})
			return
		}

		_ = json.NewEncoder(w).Encode(map[string]string{
			"access_token": "slm_thisisreal",
			"token_type":   "bearer",
		})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	tmp := t.TempDir()
	tokenFile := filepath.Join(tmp, "token")

	u := testhelper.NewReturner()

	err := auth.DeviceCodeLogin(auth.DeviceCodeConfig{
		BaseURL:    srv.URL,
		ClientName: "test-client",
		TokenFile:  tokenFile,
		OpenBrowser: func(string) error { return nil },
		Sleep:      func(time.Duration) {},
	}, u)
	if err != nil {
		t.Fatalf("DeviceCodeLogin: %v", err)
	}

	b, readErr := os.ReadFile(tokenFile)
	if readErr != nil {
		t.Fatalf("read token: %v", readErr)
	}

	if got, want := strings.TrimSpace(string(b)), "slm_thisisreal"; got != want {
		t.Fatalf("token = %q, want %q", got, want)
	}
}

func TestDeviceCodeLogin_AccessDenied(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("/oauth/device/code", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"device_code":               "slm_dc_test",
			"user_code":                 "ABCD-EFGH",
			"verification_uri":          "http://example/activate",
			"verification_uri_complete": "http://example/activate?code=ABCD-EFGH",
			"expires_in":                600,
			"interval":                  0,
		})
	})

	mux.HandleFunc("/oauth/token", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "access_denied"})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	tmp := t.TempDir()
	tokenFile := filepath.Join(tmp, "token")

	u := testhelper.NewReturner()

	err := auth.DeviceCodeLogin(auth.DeviceCodeConfig{
		BaseURL:    srv.URL,
		ClientName: "test-client",
		TokenFile:  tokenFile,
		OpenBrowser: func(string) error { return nil },
		Sleep:      func(time.Duration) {},
	}, u)
	if err == nil {
		t.Fatal("expected error on access_denied")
	}

	if !strings.Contains(err.Error(), "denied") {
		t.Fatalf("error did not mention denial: %v", err)
	}
}

func TestDeviceCodeLogin_SlowDownBumps(t *testing.T) {
	t.Parallel()

	var responseOrder atomic.Int32

	mux := http.NewServeMux()
	mux.HandleFunc("/oauth/device/code", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"device_code":               "slm_dc_test",
			"user_code":                 "ABCD-EFGH",
			"verification_uri":          "http://example/activate",
			"verification_uri_complete": "http://example/activate?code=ABCD-EFGH",
			"expires_in":                600,
			"interval":                  0,
		})
	})

	mux.HandleFunc("/oauth/token", func(w http.ResponseWriter, _ *http.Request) {
		idx := responseOrder.Add(1)
		switch idx {
		case 1:
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "slow_down"})
		default:
			_ = json.NewEncoder(w).Encode(map[string]string{
				"access_token": "slm_after_slow",
				"token_type":   "bearer",
			})
		}
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	tmp := t.TempDir()
	tokenFile := filepath.Join(tmp, "token")

	var sleeps []time.Duration

	err := auth.DeviceCodeLogin(auth.DeviceCodeConfig{
		BaseURL:     srv.URL,
		ClientName:  "test-client",
		TokenFile:   tokenFile,
		OpenBrowser: func(string) error { return nil },
		Sleep: func(d time.Duration) {
			sleeps = append(sleeps, d)
		},
	}, testhelper.NewReturner())
	if err != nil {
		t.Fatalf("DeviceCodeLogin: %v", err)
	}

	// After slow_down, the CLI must add 5s to its next sleep.
	foundBump := false
	for _, s := range sleeps {
		if s >= 5*time.Second {
			foundBump = true
		}
	}

	if !foundBump {
		t.Fatalf("expected a sleep >= 5s after slow_down; got %v", sleeps)
	}
}
```

- [ ] **Step 2: Run the tests and confirm they fail to build.**

Run: `go test ./slowmo/auth/... -run TestDeviceCodeLogin`
Expected: build failure (`undefined: DeviceCodeLogin`, etc.).

- [ ] **Step 3: Implement `DeviceCodeLogin`.**

Create `slowmo/auth/devicecode.go`:

```go
package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

// DeviceCodeConfig is the surface DeviceCodeLogin needs. All callers
// supply a real *http.Client via Client (or accept the default
// http.DefaultClient); tests inject fakes for OpenBrowser and Sleep so
// they don't block.
type DeviceCodeConfig struct {
	BaseURL     string
	ClientName  string
	TokenFile   string
	Client      *http.Client
	OpenBrowser func(string) error
	Sleep       func(time.Duration)
	Ctx         context.Context
}

type deviceCodeResp struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete"`
	ExpiresIn               int    `json:"expires_in"`
	Interval                int    `json:"interval"`
}

type tokenResp struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	Error       string `json:"error"`
}

const grantTypeDeviceCode = "urn:ietf:params:oauth:grant-type:device_code"

// DeviceCodeLogin runs the full RFC 8628 flow.
func DeviceCodeLogin(cfg DeviceCodeConfig, u ui.Interactor) error {
	if cfg.Client == nil {
		cfg.Client = http.DefaultClient
	}

	if cfg.OpenBrowser == nil {
		cfg.OpenBrowser = func(string) error { return nil }
	}

	if cfg.Sleep == nil {
		cfg.Sleep = time.Sleep
	}

	if cfg.Ctx == nil {
		cfg.Ctx = context.Background()
	}

	dc, err := requestDeviceCode(cfg)
	if err != nil {
		return err
	}

	u.Displayf("Visit %s to log in.\n", dc.VerificationURIComplete)
	u.Displayf("(Or enter the code manually at %s — code: %s)\n", dc.VerificationURI, dc.UserCode)

	_ = cfg.OpenBrowser(dc.VerificationURIComplete)

	u.Displayln("Waiting for approval...")

	interval := time.Duration(dc.Interval) * time.Second

	deadline := time.Now().Add(time.Duration(dc.ExpiresIn) * time.Second)

	for time.Now().Before(deadline) {
		if interval > 0 {
			cfg.Sleep(interval)
		}

		tr, pollErr := pollToken(cfg, dc.DeviceCode)
		if pollErr != nil {
			return pollErr
		}

		if tr.AccessToken != "" {
			if writeErr := writeToken(cfg.TokenFile, tr.AccessToken); writeErr != nil {
				return fmt.Errorf("writing token: %w", writeErr)
			}

			u.Displayf("Token saved to %s.\n", cfg.TokenFile)

			return nil
		}

		switch tr.Error {
		case "authorization_pending":
			// keep polling
		case "slow_down":
			interval += 5 * time.Second
		case "access_denied":
			return errors.New("device approval denied")
		case "expired_token":
			return errors.New("device code expired before approval")
		default:
			return fmt.Errorf("oauth token error: %s", tr.Error) //nolint:err113 // upstream error string
		}
	}

	return errors.New("device code flow timed out")
}

func requestDeviceCode(cfg DeviceCodeConfig) (*deviceCodeResp, error) {
	body, _ := json.Marshal(map[string]string{"client_name": cfg.ClientName})

	req, err := http.NewRequestWithContext(cfg.Ctx, http.MethodPost,
		cfg.BaseURL+"/oauth/device/code", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("device code request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := cfg.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("device code POST: %w", err)
	}
	defer resp.Body.Close()

	raw, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		return nil, fmt.Errorf("device code read: %w", readErr)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("device code status %d: %s", resp.StatusCode, raw) //nolint:err113 // upstream error
	}

	var dc deviceCodeResp
	if jsonErr := json.Unmarshal(raw, &dc); jsonErr != nil {
		return nil, fmt.Errorf("device code parse: %w", jsonErr)
	}

	return &dc, nil
}

func pollToken(cfg DeviceCodeConfig, deviceCode string) (*tokenResp, error) {
	body, _ := json.Marshal(map[string]string{
		"grant_type":  grantTypeDeviceCode,
		"device_code": deviceCode,
	})

	req, err := http.NewRequestWithContext(cfg.Ctx, http.MethodPost,
		cfg.BaseURL+"/oauth/token", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("token request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := cfg.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("token POST: %w", err)
	}
	defer resp.Body.Close()

	raw, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		return nil, fmt.Errorf("token read: %w", readErr)
	}

	var tr tokenResp
	if jsonErr := json.Unmarshal(raw, &tr); jsonErr != nil {
		return nil, fmt.Errorf("token parse: %w", jsonErr)
	}

	return &tr, nil
}
```

- [ ] **Step 4: Run the tests and confirm they pass.**

Run: `go test ./slowmo/auth/... -run TestDeviceCodeLogin -v`
Expected: three PASS lines.

- [ ] **Step 5: Commit.**

```bash
git add slowmo/auth/devicecode.go slowmo/auth/devicecode_test.go
git commit -m "feat(slowmo): add device-code HTTP login flow"
```

---

## Task 23: CLI `login` command — default to device-code, keep `--password`

**Files:**
- Modify: `slowmo/cmd/login.go`
- Modify: `slowmo/cmd/root.go` (to read `http_base_url` config)

Default `slowmo login` runs `DeviceCodeLogin`. `slowmo login --password` runs the legacy `auth.Login`. `--username` continues to be respected by both branches.

- [ ] **Step 1: Replace `slowmo/cmd/login.go`.**

```go
package cmd

import (
	"errors"
	"fmt"
	"os"

	"github.com/cli/browser"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/auth"
)

// ErrHTTPBaseURLRequired is returned when device-code login is invoked
// without http_base_url set.
var ErrHTTPBaseURLRequired = errors.New("http_base_url is required for device-code login (set in config or use --password)")

func newLoginCmd() *cobra.Command {
	var username, password string
	var passwordMode bool

	cmd := &cobra.Command{
		Use:   "login",
		Short: "Log in to slowmonster",
		Long: `Log in to slowmonster.

By default, login uses the device-code (browser handoff) flow, which
never asks the CLI for your password. Pass --password to use the
legacy username + password login instead (useful for local dev).`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			if passwordMode {
				return auth.Login(app.Client, app.UI, username, password)
			}

			baseURL := viper.GetString("http_base_url")
			if baseURL == "" {
				return ErrHTTPBaseURLRequired
			}

			host, _ := os.Hostname()

			return auth.DeviceCodeLogin(auth.DeviceCodeConfig{
				BaseURL:     baseURL,
				ClientName:  host,
				TokenFile:   app.Client.GetTokenFile(),
				OpenBrowser: browser.OpenURL,
			}, app.UI)
		},
	}

	cmd.Flags().StringVar(&username, "username", "", "the username to log in as (used with --password)")
	cmd.Flags().BoolVar(&passwordMode, "password", false, "log in with username and password instead of the device-code flow")

	if err := viper.BindPFlag("login_password_mode", cmd.Flags().Lookup("password")); err == nil {
		_ = err
	}

	_ = fmt.Sprintf // keep import set stable

	return cmd
}
```

- [ ] **Step 2: Add `github.com/cli/browser` to `go.mod`.**

Run: `go get github.com/cli/browser`

- [ ] **Step 3: Verify it compiles.**

Run: `go build ./...`
Expected: no output.

- [ ] **Step 4: Commit.**

```bash
git add slowmo/cmd/login.go go.mod go.sum
git commit -m "feat(slowmo): login defaults to device-code flow, --password preserves legacy path"
```

---

## Task 24: CLI `logout` — best-effort revoke, then file delete

**Files:**
- Modify: `slowmo/cmd/logout.go`
- Modify: `slowmo/auth/logout.go`

`slowmo logout` calls `AuthServ.RevokeCurrentToken` first; on success or any error, deletes the token file.

- [ ] **Step 1: Update `slowmo/auth/logout.go` to accept an `AuthClient`.**

```go
package auth

import (
	"fmt"
	"log/slog"
	"os"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

// Logout best-effort revokes the current CLI token server-side, then
// removes the local token file regardless.
func Logout(c client.SessionClient, a client.AuthClient, u ui.Interactor) error {
	if a != nil {
		if err := a.RevokeCurrentToken(); err != nil {
			slog.Warn("revoke current token failed", "error", err)
			u.Displayln("Warning: could not revoke token server-side; remove it manually if needed.")
		}
	}

	if err := os.Remove(c.GetTokenFile()); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to remove token file: %w", err)
	}

	u.Displayln("Logged out")

	return nil
}
```

- [ ] **Step 2: Update `slowmo/cmd/logout.go` to pass the AuthClient.**

```go
package cmd

import (
	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/auth"
)

func newLogoutCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "logout",
		Short: "Log out of slowmonster",
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			return auth.Logout(app.Client, app.Client, app.UI)
		},
	}

	return cmd
}
```

(`app.Client` is the `*client.Session` which implements both `SessionClient` and `AuthClient` interfaces.)

- [ ] **Step 3: Update `slowmo/auth/login_test.go` to match the new `Logout` signature.**

Inspect `slowmo/auth/login_test.go`. If it references `auth.Logout`, update it to also pass a fake `AuthClient` (likely a small struct with `RevokeCurrentToken() error` returning nil). If the existing tests only exercise `Login`, nothing changes.

- [ ] **Step 4: Verify it compiles and tests pass.**

Run: `go test ./slowmo/...`
Expected: PASS.

- [ ] **Step 5: Commit.**

```bash
git add slowmo/auth/logout.go slowmo/cmd/logout.go slowmo/auth/login_test.go
git commit -m "feat(slowmo): logout revokes current token server-side"
```

---

## Task 25: CLI `slowmo auth` subcommand tree

**Files:**
- Create: `slowmo/cmd/auth.go`
- Modify: `slowmo/cmd/root.go` (register the new command)

Subcommands: `status` (Whoami), `list` (ListTokens), `revoke <name-or-id>` (RevokeToken).

- [ ] **Step 1: Create `slowmo/cmd/auth.go`.**

```go
package cmd

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

func newAuthCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "auth",
		Short: "Manage CLI authentication state",
	}

	cmd.AddCommand(
		newAuthStatusCmd(),
		newAuthListCmd(),
		newAuthRevokeCmd(),
	)

	return cmd
}

func newAuthStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show the currently authenticated user and token",
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			resp, err := app.Client.Whoami()
			if err != nil {
				return fmt.Errorf("whoami: %w", err)
			}

			app.UI.Displayf("Logged in as: %s\n", resp.GetUsername())

			if name := resp.GetCurrentTokenName(); name != "" {
				app.UI.Displayf("Current token: %s (id=%s)\n", name, resp.GetCurrentTokenId())
				app.UI.Displayf("  created:   %s\n", time.Unix(0, resp.GetCurrentTokenCreatedAt()))
				app.UI.Displayf("  last used: %s\n", time.Unix(0, resp.GetCurrentTokenLastUsedAt()))
			} else {
				app.UI.Displayln("Current token: (none — authenticated via web JWT)")
			}

			return nil
		},
	}
}

func newAuthListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List all CLI tokens issued to your account",
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			resp, err := app.Client.ListTokens()
			if err != nil {
				return fmt.Errorf("list tokens: %w", err)
			}

			tokens := resp.GetTokens()
			if len(tokens) == 0 {
				app.UI.Displayln("No CLI tokens.")
				return nil
			}

			for _, t := range tokens {
				marker := "  "
				if t.GetIsCurrent() {
					marker = "* "
				}

				state := "active"
				if t.GetRevoked() {
					state = "revoked"
				}

				app.UI.Displayf("%s%s\t%s\tlast_used=%s\tcreated=%s\t[%s]\n",
					marker,
					t.GetId(),
					t.GetName(),
					time.Unix(0, t.GetLastUsedAt()).Format(time.RFC3339),
					time.Unix(0, t.GetCreatedAt()).Format(time.RFC3339),
					state,
				)
			}

			return nil
		},
	}
}

func newAuthRevokeCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "revoke <name-or-id>",
		Short: "Revoke a CLI token by name or id",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app := appFromCmd(cmd)
			arg := args[0]

			req := &api.RevokeTokenRequest{}
			if _, err := uuid.Parse(arg); err == nil {
				req.Id = arg
			} else {
				req.Name = arg
			}

			if err := app.Client.RevokeToken(req); err != nil {
				return fmt.Errorf("revoke: %w", err)
			}

			app.UI.Displayln("Revoked.")

			return nil
		},
	}
}
```

- [ ] **Step 2: Register the command in `slowmo/cmd/root.go`.**

In the `cmd.AddCommand(...)` call, add `newAuthCmd()` (alphabetically, after `newAddCmd`).

- [ ] **Step 3: Verify it compiles.**

Run: `go build ./...`
Expected: no output.

- [ ] **Step 4: Commit.**

```bash
git add slowmo/cmd/auth.go slowmo/cmd/root.go
git commit -m "feat(slowmo): add auth status/list/revoke subcommands"
```

---

## Task 26: Add `http_base_url` to dev config + document

**Files:**
- Modify: `dev/seed.sql` is unrelated — instead, modify the example config (if one exists). Check `dev/` and the README.

- [ ] **Step 1: Locate the example slowmo config.**

Run: `find . -name 'config.yaml' -o -name 'config.yaml.example' -o -name 'slowmo*example*' 2>/dev/null | head`

If an example exists, add `http_base_url: http://localhost:8080` to it. If not, skip this step — the README should mention the new key.

- [ ] **Step 2: Update `README.md` (or `slowmo/README.md` if separate) to document the new key.**

Search for an existing slowmo config section. If found, append the bullet:

```
- `http_base_url` (string) — base URL for the HTTP server (used only for
  `slowmo login`'s device-code flow). Example: `https://slowmonster.com`
  or `http://localhost:8080`.
```

If no such section exists, this step is informational only — no edit needed.

- [ ] **Step 3: Commit (only if files changed).**

```bash
git add README.md  # or whatever changed
git commit -m "docs: document http_base_url config key"
```

If nothing changed, skip the commit and proceed to Task 27.

---

## Task 27: Add `public_http_base_url` and `poll_interval_seconds` to server env config

**Files:**
- Modify: `/home/matt/repos/infra/trees/main/scripts/setup-host-for-slowmonster` (lives outside this repo)

This step lives in the infra repo, not slowmonster. Document it so the human deploying knows to set:

- `SLOWMOSRV_PUBLIC_HTTP_BASE_URL` — `https://slowmonster.com`, `https://staging.slowmonster.com`, or `http://localhost:8080`.
- `SLOWMOSRV_POLL_INTERVAL_SECONDS` — optional; defaults to 5.

- [ ] **Step 1: Add a note to the spec or to a new `docs/deployment-notes.md` (whichever the repo uses).**

Search for any existing deployment doc:

```bash
find docs -name 'deploy*' -o -name 'infra*' 2>/dev/null
```

If one exists, append:

```markdown
## PR 3 (device code) env vars

The server reads two new keys via viper:

- `SLOWMOSRV_PUBLIC_HTTP_BASE_URL` — public base URL the CLI hits for
  `/oauth/*` and that we embed in `verification_uri_complete`. Examples:
  `https://slowmonster.com`, `https://staging.slowmonster.com`,
  `http://localhost:8080`.
- `SLOWMOSRV_POLL_INTERVAL_SECONDS` — default 5. Lower in dev if useful.

Update `infra/scripts/setup-host-for-slowmonster` to emit both lines per
environment (alongside the existing `SLOWMOSRV_RP_*` block) before
deploying PR 3.
```

If no such doc exists, create `docs/deployment-notes.md` with the above content.

- [ ] **Step 2: Commit.**

```bash
git add docs/deployment-notes.md
git commit -m "docs: note PR 3 env vars for infra setup"
```

---

## Task 28: Lint + test gate

**Files:** none — verification gate.

- [ ] **Step 1: Format.**

Run: `just format`
Expected: idempotent on rerun.

- [ ] **Step 2: Lint.**

Run: `just lint`
Expected: no errors. If `nilaway` flags anything in new code, address with an explicit nil-check (do not blanket-`//nolint`).

- [ ] **Step 3: Unit tests.**

Run: `just test`
Expected: all green.

- [ ] **Step 4: Integration tests (requires the dev stack — `just dev` in another shell).**

Run: `just test-integration`
Expected: all green. If new integration tests aren't written yet, that's OK — none are mandatory for this PR.

- [ ] **Step 5: Do NOT commit until all three are green.**

Address failures by going back to the relevant task. Do not paper over with `//nolint`.

---

## Task 29: End-to-end manual verification

**Files:** none — manual gate.

- [ ] **Step 1: Bring up dev.**

```bash
just clear-dev
just dev
```

In another terminal:

```bash
just seed
just install
```

Set in `~/.config/slowmo/config.yaml`:

```yaml
api_url: localhost
api_port: 50051
api_skip_tls: true
http_base_url: http://localhost:8080
```

- [ ] **Step 2: Password sign-up + web sign-in still works.**

`slowmo signup` (per existing behavior) → web `/login` → password → / loads. (Confirms PR 1/2 didn't regress.)

- [ ] **Step 3: Enroll a passkey at `/passkeys`.** (PR 2 sanity.)

- [ ] **Step 4: Device-code login.**

```bash
slowmo logout                  # delete any existing token
slowmo login                   # default device-code path
```

Expected:
- Prints `Visit http://localhost:8080/activate?code=XXXX-XXXX to log in.`
- Opens the browser automatically.
- Browser asks for login if not signed in, otherwise lands on `/activate?code=XXXX-XXXX`.
- Approve, with a token name like `system9-mbp`.
- CLI returns `Token saved to ...`.

- [ ] **Step 5: Inspect the token file.**

```bash
cat ~/.local/state/slowmo/token
```

Expected: starts with `slm_`.

- [ ] **Step 6: Run a normal CLI command to exercise the dual-path interceptor.**

```bash
slowmo list
```

Expected: works without re-auth.

- [ ] **Step 7: `slowmo auth status` shows the user + current token.**

```bash
slowmo auth status
```

Expected: prints `Logged in as: <user>`, `Current token: <token-name>`, timestamps.

- [ ] **Step 8: `slowmo auth list` shows the token with `*` marker.**

```bash
slowmo auth list
```

- [ ] **Step 9: Deny path.**

```bash
slowmo logout
slowmo login &
# In the browser, click "Deny" on /activate.
```

Expected: CLI exits with `device approval denied`.

- [ ] **Step 10: Password-mode login still works.**

```bash
slowmo login --password --username alice
# enter password
```

Expected: writes a JWT (not `slm_`-prefixed) to the token file. `slowmo list` works.

- [ ] **Step 11: `slowmo signup` still works.**

```bash
slowmo signup
# enter new username + password
```

Expected: new user created via `UserServ.CreateUser`. (Same behavior as before PR 3.)

- [ ] **Step 12: Revoke via auth list.**

```bash
slowmo login                # back to device-code mode
TOK_ID=$(slowmo auth list | grep '^\*' | awk '{print $2}')
slowmo auth revoke "$TOK_ID"
slowmo list                 # should fail with Unauthenticated
```

- [ ] **Step 13: Confirm CSRF still works elsewhere.**

In dev tools on `/passkeys`, tamper with the `_csrf` value on a passkey form → 403. Confirm `/oauth/*` does NOT require CSRF (`curl -X POST ${BASE}/oauth/device/code -H 'Content-Type: application/json' -d '{}'` returns 200 from outside any browser session).

- [ ] **Step 14: Activation lockout.**

In the browser, submit `/activate` five times with garbage codes. Sixth attempt: "Too many attempts. Try again in an hour."

- [ ] **Step 15: Re-run lint + test.**

```bash
just lint
just test
```

Expected: green.

---

## Task 30: Push branch + open PR

**Files:** none.

- [ ] **Step 1: Push.**

```bash
git push -u origin <branch>
```

- [ ] **Step 2: Open the PR.**

```bash
gh pr create --title "feat: device code flow + CLI rewrite (passkeys PR 3)" --body "$(cat <<'EOF'
## Summary
- `/oauth/device/code` + `/oauth/token` implement the RFC 8628 device authorization grant. CLI uses it for `slowmo login` by default; `--password` preserves the legacy username+password path.
- `/activate` GET/POST is the user-facing approve/deny page. Per-`user_code` failed-lookup lockout (5/hr). Per-`device_code` poll-rate guard with `slow_down` bumping.
- New `internal/devicecodes` and `internal/clitokens` packages.
- New `AuthServ` gRPC service: Whoami, ListTokens, RevokeToken, RevokeCurrentToken.
- gRPC interceptor dispatches `slm_`-prefixed tokens to `clitokens.LookupByHash`; JWTs keep working unchanged. `last_used_at` advanced fire-and-forget.
- `slowmo auth status|list|revoke`. `slowmo logout` now best-effort revokes server-side. `slowmo signup` unchanged (PR 4 abandoned — passwords stay).
- `?next=` plumbed through `/login` so unauthenticated visits to `/activate?code=...` round-trip cleanly.

## Spec
- docs/superpowers/specs/2026-05-06-passkeys-and-cli-device-code-design.md (PR 3 section)

## Test plan
- [x] go test -race ./...
- [x] just lint (golangci-lint + nilaway)
- [x] Device-code login happy path (browser approval)
- [x] Deny path (`access_denied` from CLI)
- [x] `slow_down` adds 5s to next sleep
- [x] `slowmo login --password` still works
- [x] `slowmo signup` still works
- [x] `slowmo auth list`/`revoke`/`status`
- [x] /activate lockout after 5 failed code lookups
- [x] CSRF still enforced on non-/oauth routes; /oauth exempt
- [x] Web cookie sign-in unchanged (JWT path)

🤖 Generated with [Claude Code](https://claude.com/claude-code)
EOF
)"
```

- [ ] **Step 3: Return the PR URL to the user.**

---

## Summary

After this lands, the CLI gets browser-handoff sign-in (no password on the wire) while keeping every existing path intact: password web login, `slowmo login --password`, and `slowmo signup` all work as before. New server-side: opaque `slm_`-prefixed CLI tokens stored hashed in `cli_tokens`; gRPC interceptor branches on prefix; `AuthServ` lets the CLI introspect and revoke its own tokens. PR 4 (drop passwords) is abandoned per current product direction — passwords remain available for local dev, signup, and emergencies.

## Spec

- docs/superpowers/specs/2026-05-06-passkeys-and-cli-device-code-design.md

## Test plan

- Unit: `internal/clitokens` (Generate prefix/uniqueness/alphabet); `internal/devicecodes` (code generators, normalize/format, PollGuard, UserCodeLockout).
- Unit: `slowmo/auth/devicecode` (happy path, denied, slow_down via `httptest`).
- Unit: `web` (safeNext helper).
- Manual/browser: full Task 29 checklist.

## End of plan

After all tasks are committed and verified, this completes the passkeys rollout (PRs 1-3). PR 4 has been removed from scope — passwords remain in the system indefinitely.
