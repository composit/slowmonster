# Passkeys PR 1 — Foundation Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Lay the foundation for WebAuthn passkeys: schema for all four new tables, internal packages that wrap `go-webauthn` and persist credentials/recovery codes, web routes that let an authenticated user enroll and manage passkeys, and two cross-cutting fixes (CSRF middleware and `Secure` cookie flag). After this PR, users can enroll a passkey while signed in with a password — but no new sign-in path exists yet (that's PR 2).

**Architecture:** Three new internal packages (`internal/webauthn`, `internal/credentials`, `internal/recovery`) compose with new web handlers under `web/passkeys.go` and `web/recovery.go`. The WebAuthn library handles protocol details; we own RP config, in-memory begin/finish session state, DB persistence, and request/response wiring. CSRF protection lands as a small in-house middleware (double-submit cookie pattern) because gorilla/csrf isn't currently a dependency and our needs are minimal.

**Tech Stack:** Go 1.26, `github.com/go-webauthn/webauthn` (new), `github.com/jackc/pgx/v5`, `golang-migrate/migrate/v4`, `golang.org/x/crypto/bcrypt`, vanilla JS (no framework — matches `web/static/drag.js` precedent).

**Spec:** `docs/superpowers/specs/2026-05-06-passkeys-and-cli-device-code-design.md`

**Testing posture:** Mirrors the codebase: pure-logic packages get table-driven unit tests with `t.Parallel()`; DB-touching code gets no dedicated tests and is verified via `just lint` + `just test` + manual browser exercise (called out explicitly at the end of the plan). Integration tests behind `-tags integrationTest` are not added in this PR — none of the existing internal packages have them and a passkey integration test against `go-webauthn`'s virtual authenticator is meaningful follow-up work, not foundation work.

---

## File Structure

### New files

- `internal/migrations/19_create_webauthn_credentials.up.sql`
- `internal/migrations/19_create_webauthn_credentials.down.sql`
- `internal/migrations/20_create_cli_tokens.up.sql`
- `internal/migrations/20_create_cli_tokens.down.sql`
- `internal/migrations/21_create_recovery_codes.up.sql`
- `internal/migrations/21_create_recovery_codes.down.sql`
- `internal/migrations/22_create_device_codes.up.sql`
- `internal/migrations/22_create_device_codes.down.sql`
- `internal/credentials/credentials.go` — `Credential` struct + DB CRUD (List/Insert/DeleteByID/ExclusionList).
- `internal/recovery/recovery.go` — code generation, hashing, persistence, redemption.
- `internal/recovery/recovery_test.go` — pure-logic unit tests.
- `internal/recovery/errors.go` — sentinel errors.
- `internal/webauthn/webauthn.go` — `Config`, `New`, RP-config loader.
- `internal/webauthn/session.go` — in-memory session store with TTL sweep.
- `internal/webauthn/session_test.go` — TTL behavior tests.
- `internal/webauthn/user.go` — `waUser` implementing `webauthn.User`.
- `internal/webauthn/errors.go` — sentinel errors.
- `web/csrf.go` — CSRF middleware + `csrfTokenFromRequest` helper.
- `web/passkeys.go` — `/passkeys` handlers (page, register/begin, register/finish, delete).
- `web/recovery.go` — `/recovery-codes/*` handlers (setup, status, regenerate).
- `web/static/passkey-register.js` — browser-side registration ceremony.
- `web/templates/passkeys.html` — management page template.
- `web/templates/recovery_codes_setup.html` — first-time codes display.
- `web/templates/recovery_codes.html` — codes status (count + regenerate button).

### Modified files

- `go.mod` / `go.sum` — add `github.com/go-webauthn/webauthn`.
- `web/middleware.go` — change `setSessionCookie` to honor `Secure` from config.
- `web/server.go` — load WebAuthn config; instantiate session store; wire CSRF middleware; register new routes.
- `web/handlers.go` — add `pageData` fields needed by new templates (`Credentials`, `RecoveryCodes`, `RecoveryCodeCount`, `CSRFToken`).
- `web/funcs.go` — possibly add a helper for rendering recovery codes if needed (decide at task time).
- `cmd/server/main.go` — pass new viper config (`cookies_secure`, `rp_id`, `rp_origins`, `rp_display_name`) into `web.NewServer`.
- `dev/config.yml` — set `cookies_secure: false`, `rp_id: localhost`, `rp_origins: http://localhost:8080`, `rp_display_name: slowmonster`.

---

## Task 1: Migration 19 — `webauthn_credentials`

**Files:**
- Create: `internal/migrations/19_create_webauthn_credentials.up.sql`
- Create: `internal/migrations/19_create_webauthn_credentials.down.sql`

- [ ] **Step 1: Write the up migration**

Create `internal/migrations/19_create_webauthn_credentials.up.sql`:

```sql
CREATE TABLE webauthn_credentials (
    id              UUID PRIMARY KEY,
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    credential_id   BYTEA NOT NULL UNIQUE,
    public_key      BYTEA NOT NULL,
    aaguid          UUID,
    sign_count      BIGINT NOT NULL DEFAULT 0,
    transports      TEXT[],
    name            TEXT NOT NULL,
    cloned_at       TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at    TIMESTAMPTZ
);

CREATE INDEX idx_webauthn_credentials_user_id ON webauthn_credentials (user_id);
```

- [ ] **Step 2: Write the down migration**

Create `internal/migrations/19_create_webauthn_credentials.down.sql`:

```sql
DROP TABLE IF EXISTS webauthn_credentials;
```

- [ ] **Step 3: Commit**

```bash
git add internal/migrations/19_create_webauthn_credentials.up.sql internal/migrations/19_create_webauthn_credentials.down.sql
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "$(cat <<'EOF'
feat(migrations): add webauthn_credentials table

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude Code <noreply@anthropic.com>
EOF
)"
```

---

## Task 2: Migration 20 — `cli_tokens`

**Files:**
- Create: `internal/migrations/20_create_cli_tokens.up.sql`
- Create: `internal/migrations/20_create_cli_tokens.down.sql`

- [ ] **Step 1: Write the up migration**

Create `internal/migrations/20_create_cli_tokens.up.sql`:

```sql
CREATE TABLE cli_tokens (
    id            UUID PRIMARY KEY,
    user_id       UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash    BYTEA NOT NULL UNIQUE,
    name          TEXT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at    TIMESTAMPTZ
);

CREATE INDEX idx_cli_tokens_user_id ON cli_tokens (user_id);
```

- [ ] **Step 2: Write the down migration**

Create `internal/migrations/20_create_cli_tokens.down.sql`:

```sql
DROP TABLE IF EXISTS cli_tokens;
```

- [ ] **Step 3: Commit**

```bash
git add internal/migrations/20_create_cli_tokens.up.sql internal/migrations/20_create_cli_tokens.down.sql
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "$(cat <<'EOF'
feat(migrations): add cli_tokens table

Used in PR 3 (device code flow). Created here so the full schema
lands together.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude Code <noreply@anthropic.com>
EOF
)"
```

---

## Task 3: Migration 21 — `recovery_codes`

**Files:**
- Create: `internal/migrations/21_create_recovery_codes.up.sql`
- Create: `internal/migrations/21_create_recovery_codes.down.sql`

- [ ] **Step 1: Write the up migration**

Create `internal/migrations/21_create_recovery_codes.up.sql`:

```sql
CREATE TABLE recovery_codes (
    id          UUID PRIMARY KEY,
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    code_hash   BYTEA NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    used_at     TIMESTAMPTZ
);

CREATE INDEX idx_recovery_codes_user_id ON recovery_codes (user_id);
```

- [ ] **Step 2: Write the down migration**

Create `internal/migrations/21_create_recovery_codes.down.sql`:

```sql
DROP TABLE IF EXISTS recovery_codes;
```

- [ ] **Step 3: Commit**

```bash
git add internal/migrations/21_create_recovery_codes.up.sql internal/migrations/21_create_recovery_codes.down.sql
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "$(cat <<'EOF'
feat(migrations): add recovery_codes table

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude Code <noreply@anthropic.com>
EOF
)"
```

---

## Task 4: Migration 22 — `device_codes`

**Files:**
- Create: `internal/migrations/22_create_device_codes.up.sql`
- Create: `internal/migrations/22_create_device_codes.down.sql`

- [ ] **Step 1: Write the up migration**

Create `internal/migrations/22_create_device_codes.up.sql`:

```sql
CREATE TABLE device_codes (
    id                    UUID PRIMARY KEY,
    device_code_hash      BYTEA NOT NULL UNIQUE,
    user_code             TEXT NOT NULL UNIQUE,
    client_name           TEXT,
    expires_at            TIMESTAMPTZ NOT NULL,
    approved_at           TIMESTAMPTZ,
    approved_user_id      UUID REFERENCES users(id),
    approved_token_name   TEXT,
    denied_at             TIMESTAMPTZ
);

CREATE INDEX idx_device_codes_user_code ON device_codes (user_code);
CREATE INDEX idx_device_codes_expires_at ON device_codes (expires_at);
```

- [ ] **Step 2: Write the down migration**

Create `internal/migrations/22_create_device_codes.down.sql`:

```sql
DROP TABLE IF EXISTS device_codes;
```

- [ ] **Step 3: Commit**

```bash
git add internal/migrations/22_create_device_codes.up.sql internal/migrations/22_create_device_codes.down.sql
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "$(cat <<'EOF'
feat(migrations): add device_codes table

Used in PR 3 (device code flow).

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude Code <noreply@anthropic.com>
EOF
)"
```

---

## Task 5: Run migrations and verify schema

**Files:** none — verification only.

- [ ] **Step 1: Bring up the dev stack and apply migrations**

Run: `just dev`

This brings up postgres, generates keys if missing, and runs `cmd/migrate`. Expected: server starts on `:8080` and gRPC on the configured port, no migration errors logged.

If `just dev` is already running, just re-run the migrate step:

```bash
podman compose --file dev/docker-compose.yml up migrate
```

- [ ] **Step 2: Connect to the dev database and inspect**

```bash
podman compose --file dev/docker-compose.yml exec db psql -U slowmonster -d slowmonster -c '\d webauthn_credentials' -c '\d cli_tokens' -c '\d recovery_codes' -c '\d device_codes'
```

Expected: all four tables exist with the columns and indexes from Tasks 1–4.

- [ ] **Step 3: Verify schema_migrations row**

```bash
podman compose --file dev/docker-compose.yml exec db psql -U slowmonster -d slowmonster -c 'SELECT version FROM schema_migrations;'
```

Expected: `version = 22`.

No commit for this task — verification only. If anything is wrong, fix the offending migration in its task above and re-run.

---

## Task 6: Add `go-webauthn` dependency

**Files:**
- Modify: `go.mod`, `go.sum`

- [ ] **Step 1: Add the dependency**

Run: `go get github.com/go-webauthn/webauthn@latest`

Then run: `go mod tidy`

Expected: `go.mod` gains a `github.com/go-webauthn/webauthn vX.Y.Z` line in the `require` block; `go.sum` updates accordingly.

- [ ] **Step 2: Verify build still works**

Run: `go build ./...`

Expected: succeeds with no output.

- [ ] **Step 3: Commit**

```bash
git add go.mod go.sum
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "$(cat <<'EOF'
chore(deps): add github.com/go-webauthn/webauthn

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude Code <noreply@anthropic.com>
EOF
)"
```

---

## Task 7: `Secure` cookie flag — config-driven

**Files:**
- Modify: `web/middleware.go` (the `setSessionCookie` function)
- Modify: `web/server.go` (`Config` struct + plumbing)
- Modify: `cmd/server/main.go` (read viper key, pass through)
- Modify: `dev/config.yml` (set `cookies_secure: false`)

The current `setSessionCookie` hardcodes `Secure: false` with a comment to flip it in production. We make it driven by `Config.CookiesSecure` so dev stays insecure-on-`localhost` and prod/staging set it via viper.

- [ ] **Step 1: Extend the web `Config` struct**

In `web/server.go`, find the existing `Config` struct (around the top of the file):

```go
type Config struct {
	PublicKeyFile  string
	PrivateKeyFile string
}
```

Replace with:

```go
type Config struct {
	PublicKeyFile  string
	PrivateKeyFile string
	CookiesSecure  bool
}
```

- [ ] **Step 2: Carry the flag onto `handlers`**

In `web/handlers.go`, find the existing `handlers` struct:

```go
type handlers struct {
	tmpl           *template.Template
	publicKey      *ecdsa.PublicKey
	privateKeyFile string
}
```

Replace with:

```go
type handlers struct {
	tmpl           *template.Template
	publicKey      *ecdsa.PublicKey
	privateKeyFile string
	cookiesSecure  bool
}
```

In `web/server.go`, find where the handlers struct literal is built (in `NewServer`):

```go
h := &handlers{
    tmpl:           tmpl,
    publicKey:      publicKey,
    privateKeyFile: cfg.PrivateKeyFile,
}
```

Replace with:

```go
h := &handlers{
    tmpl:           tmpl,
    publicKey:      publicKey,
    privateKeyFile: cfg.PrivateKeyFile,
    cookiesSecure:  cfg.CookiesSecure,
}
```

- [ ] **Step 3: Make `setSessionCookie` a method that reads the flag**

In `web/middleware.go`, find `setSessionCookie` and `clearSessionCookie`:

```go
func setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   false, // set to true behind TLS in production
	})
}

func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		MaxAge:   -1,
	})
}
```

Replace with:

```go
func (h *handlers) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   h.cookiesSecure,
	})
}

func (h *handlers) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   h.cookiesSecure,
		MaxAge:   -1,
	})
}
```

- [ ] **Step 4: Update existing call sites**

The two call sites are in `web/handlers.go`:

```go
setSessionCookie(w, session.Token)
```
→
```go
h.setSessionCookie(w, session.Token)
```

and:

```go
clearSessionCookie(w)
```
→
```go
h.clearSessionCookie(w)
```

(`clearSessionCookie` is also called from `requireAuth` in `web/middleware.go` — change that to `h.clearSessionCookie` too. The middleware is already a method on `*handlers`.)

Run: `grep -rn 'setSessionCookie\|clearSessionCookie' web/` — every reference should now have an `h.` prefix.

- [ ] **Step 5: Plumb the new config through `cmd/server/main.go`**

In `cmd/server/main.go`, find the call to `web.NewServer`:

```go
httpServer, err := web.NewServer(httpPort, web.Config{
    PublicKeyFile:  publicKeyFile,
    PrivateKeyFile: privateKeyFile,
})
```

Update the call site to take a new boolean parameter — the simplest path is to extend the `serve` function's signature with a `cookiesSecure bool` and read it from viper in `main`:

In the existing `serve` signature:

```go
func serve(ctx context.Context, grpcPort, httpPort int, privateKeyFile, publicKeyFile string) error {
```

change to:

```go
func serve(ctx context.Context, grpcPort, httpPort int, privateKeyFile, publicKeyFile string, cookiesSecure bool) error {
```

Update the `web.NewServer` call inside `serve`:

```go
httpServer, err := web.NewServer(httpPort, web.Config{
    PublicKeyFile:  publicKeyFile,
    PrivateKeyFile: privateKeyFile,
    CookiesSecure:  cookiesSecure,
})
```

In `main()`, find the existing `serve(...)` call:

```go
if errServe := serve(ctx, viper.GetInt("grpc_port"), viper.GetInt("http_port"), viper.GetString("private_key_file"), viper.GetString("public_key_file")); errServe != nil {
```

Replace with:

```go
if errServe := serve(ctx, viper.GetInt("grpc_port"), viper.GetInt("http_port"), viper.GetString("private_key_file"), viper.GetString("public_key_file"), viper.GetBool("cookies_secure")); errServe != nil {
```

- [ ] **Step 6: Add the dev config key**

In `dev/config.yml`, add at top level:

```yaml
cookies_secure: false
```

(Append at the bottom of the file; the existing file is YAML and other top-level keys are siblings.)

- [ ] **Step 7: Lint and build**

Run: `go build ./...`

Expected: succeeds.

Run: `just lint`

Expected: passes. If a lint error appears about `clearSessionCookie` being a method that doesn't use `h`, suppress with `//nolint:revive` only if the receiver is genuinely needed to thread the flag — in Step 3 above the receiver is needed for `Secure: h.cookiesSecure`, so this should pass cleanly.

- [ ] **Step 8: Commit**

```bash
git add web/server.go web/handlers.go web/middleware.go cmd/server/main.go dev/config.yml
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "$(cat <<'EOF'
fix(web): drive Secure cookie flag from config

Replaces the hardcoded Secure:false on session cookies with a
config-driven flag (cookies_secure). Dev defaults to false; staging
and prod will set it true.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude Code <noreply@anthropic.com>
EOF
)"
```

---

## Task 8: CSRF middleware — token generation and verification

**Files:**
- Create: `web/csrf.go`
- Create: `web/csrf_test.go`

We implement the double-submit cookie pattern. Server generates a per-session random token, sets it in a `csrf_token` cookie that is **not** HttpOnly (so JS can read it). Mutating requests (POST/PUT/DELETE/PATCH) must include the token either in form field `_csrf` or header `X-CSRF-Token`. Server compares using `crypto/subtle.ConstantTimeCompare`.

- [ ] **Step 1: Write the failing test for token generation**

Create `web/csrf_test.go`:

```go
package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCSRFTokenGeneration(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	tok := ensureCSRFToken(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if len(tok) < 32 {
		t.Fatalf("CSRF token too short: %d", len(tok))
	}

	if !strings.Contains(rec.Header().Get("Set-Cookie"), csrfCookieName+"=") {
		t.Fatalf("expected Set-Cookie for %s, got %s", csrfCookieName, rec.Header().Get("Set-Cookie"))
	}
}

func TestCSRFTokenReusedFromCookie(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: csrfCookieName, Value: "abc123def456ghi789jkl012mno345pq"})

	rec := httptest.NewRecorder()
	tok := ensureCSRFToken(rec, req)

	if tok != "abc123def456ghi789jkl012mno345pq" {
		t.Fatalf("expected existing cookie reused, got %s", tok)
	}

	if rec.Header().Get("Set-Cookie") != "" {
		t.Fatalf("did not expect new Set-Cookie when cookie already present")
	}
}

func TestCSRFVerifyAcceptsHeader(t *testing.T) {
	t.Parallel()

	const token = "abc123def456ghi789jkl012mno345pq"

	req := httptest.NewRequest(http.MethodPost, "/x", nil)
	req.AddCookie(&http.Cookie{Name: csrfCookieName, Value: token})
	req.Header.Set("X-CSRF-Token", token)

	if !verifyCSRF(req) {
		t.Fatal("expected verifyCSRF to accept matching header")
	}
}

func TestCSRFVerifyAcceptsFormField(t *testing.T) {
	t.Parallel()

	const token = "abc123def456ghi789jkl012mno345pq"

	body := strings.NewReader("_csrf=" + token)
	req := httptest.NewRequest(http.MethodPost, "/x", body)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: csrfCookieName, Value: token})

	if !verifyCSRF(req) {
		t.Fatal("expected verifyCSRF to accept matching form field")
	}
}

func TestCSRFVerifyRejectsMismatch(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodPost, "/x", nil)
	req.AddCookie(&http.Cookie{Name: csrfCookieName, Value: "expected"})
	req.Header.Set("X-CSRF-Token", "wrong")

	if verifyCSRF(req) {
		t.Fatal("expected verifyCSRF to reject mismatched token")
	}
}

func TestCSRFVerifyRejectsMissingCookie(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodPost, "/x", nil)
	req.Header.Set("X-CSRF-Token", "anything")

	if verifyCSRF(req) {
		t.Fatal("expected verifyCSRF to reject when cookie missing")
	}
}
```

- [ ] **Step 2: Run the tests to confirm they fail**

Run: `go test ./web/ -run TestCSRF`

Expected: build error — `ensureCSRFToken`, `verifyCSRF`, `csrfCookieName` not defined.

- [ ] **Step 3: Implement the CSRF helpers and middleware**

Create `web/csrf.go`:

```go
package web

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
)

const (
	csrfCookieName = "csrf_token"
	csrfHeaderName = "X-CSRF-Token"
	csrfFormField  = "_csrf"
	csrfTokenBytes = 32
)

// ensureCSRFToken returns the CSRF token for this request, generating
// and setting a new one if no cookie is present. The cookie is *not*
// HttpOnly so the value can be read by client JS for the X-CSRF-Token
// header.
func (h *handlers) ensureCSRFTokenForReq(w http.ResponseWriter, r *http.Request) string {
	return ensureCSRFTokenWithCookie(w, r, h.cookiesSecure)
}

func ensureCSRFToken(w http.ResponseWriter, r *http.Request) string {
	return ensureCSRFTokenWithCookie(w, r, false)
}

func ensureCSRFTokenWithCookie(w http.ResponseWriter, r *http.Request, secure bool) string {
	if c, err := r.Cookie(csrfCookieName); err == nil && c.Value != "" {
		return c.Value
	}

	buf := make([]byte, csrfTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		// rand.Read failure on Linux is effectively unrecoverable; panic
		// matches stdlib precedent in similar paths.
		panic(err)
	}

	tok := base64.RawURLEncoding.EncodeToString(buf)

	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookieName,
		Value:    tok,
		Path:     "/",
		HttpOnly: false,
		SameSite: http.SameSiteStrictMode,
		Secure:   secure,
	})

	return tok
}

// verifyCSRF returns true if the request's CSRF token (from header or
// form field) matches the cookie value. Constant-time comparison.
func verifyCSRF(r *http.Request) bool {
	c, err := r.Cookie(csrfCookieName)
	if err != nil || c.Value == "" {
		return false
	}

	supplied := r.Header.Get(csrfHeaderName)
	if supplied == "" {
		// Try form value. Calling FormValue parses the body, which is
		// fine for form-encoded POSTs. JSON POSTs MUST use the header.
		supplied = r.FormValue(csrfFormField)
	}

	if supplied == "" {
		return false
	}

	return subtle.ConstantTimeCompare([]byte(c.Value), []byte(supplied)) == 1
}

// csrfMiddleware verifies CSRF tokens on mutating methods. Safe methods
// (GET/HEAD/OPTIONS) pass through. The middleware does NOT mint tokens
// — handlers that render templates are responsible for calling
// ensureCSRFTokenForReq before rendering.
func csrfMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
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

- [ ] **Step 4: Run the tests to confirm they pass**

Run: `go test ./web/ -run TestCSRF`

Expected: PASS for all five tests.

- [ ] **Step 5: Commit**

```bash
git add web/csrf.go web/csrf_test.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "$(cat <<'EOF'
feat(web): add CSRF middleware with double-submit cookie

Adds in-house CSRF protection for the web mux: a non-HttpOnly cookie
plus required X-CSRF-Token header (or _csrf form field) on mutating
methods. Constant-time comparison.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude Code <noreply@anthropic.com>
EOF
)"
```

---

## Task 9: Wire CSRF middleware into the web mux and templates

**Files:**
- Modify: `web/server.go` (apply middleware to mutating routes)
- Modify: `web/handlers.go` (add `CSRFToken` to `pageData`, populate in `render`)
- Modify: `web/templates/login.html` (include hidden `_csrf` input on the form)
- Modify: any other template that has a `<form method="POST">` (verify with grep)

- [ ] **Step 1: Add `CSRFToken` to `pageData`**

In `web/handlers.go`, locate the `pageData` struct and add:

```go
CSRFToken string
```

It can go anywhere in the struct; convention here is alphabetical-ish but the codebase mixes — put it next to `Error`.

- [ ] **Step 2: Populate `CSRFToken` in the render path**

Find the `render` method on `*handlers` (in `web/handlers.go`). Locate where `pageData` is being prepared for execution. The simplest approach: have `render` ensure the token by calling `h.ensureCSRFTokenForReq(w, r)` and assigning to `data.CSRFToken` before executing the template.

Locate the existing `render` method (use `grep -n 'func.*render' web/handlers.go`). Add at the start of the method body, before any template execution:

```go
if data.CSRFToken == "" {
    data.CSRFToken = h.ensureCSRFTokenForReq(w, r)
}
```

(The `if` ensures we don't double-set if the caller already populated it.)

- [ ] **Step 3: Add the hidden field to `login.html`**

In `web/templates/login.html`, find the `<form method="POST" action="/login">` line. Add a hidden input as the first child of the form:

```html
<input type="hidden" name="_csrf" value="{{.CSRFToken}}">
```

So the form becomes:

```html
<form method="POST" action="/login">
  <input type="hidden" name="_csrf" value="{{.CSRFToken}}">
  <label for="username">Username</label>
  ...
```

- [ ] **Step 4: Find and update all other forms**

Run: `grep -rn 'method="POST"\|method="post"' web/templates/`

For each match, add the hidden `_csrf` field as the first child of the `<form>` element. Existing templates with forms (based on the file listing) are likely:
- `ticket_form.html`
- `time_row.html` (if it submits inline)
- `amount_row.html`
- `running_banner.html`
- any others discovered by the grep

For HTMX-driven forms, the same hidden field works because HTMX submits all inputs by default. For HTMX requests that are not form-encoded but are issued as `hx-post` on non-form elements, add `hx-headers='{"X-CSRF-Token": "{{.CSRFToken}}"}'` instead. (Check `web/static/drag.js` and any inline HTMX directives in templates for non-form POSTs.)

- [ ] **Step 5: Apply the CSRF middleware to the mux**

In `web/server.go`, locate the mux setup. After all `mux.Handle` / `mux.HandleFunc` calls and before the final `requestLogger(mux)` wrapping, change:

```go
loggedMux := requestLogger(mux)
```

to:

```go
loggedMux := requestLogger(csrfMiddleware(mux))
```

This guards every route. GET/HEAD/OPTIONS pass through; mutating methods are checked.

- [ ] **Step 6: Bring up dev and verify the existing forms still work**

Run: `just dev` (or `podman compose --file dev/docker-compose.yml restart server` if already running).

In a browser:
1. Visit `http://localhost:8080/login`. View source: confirm `<input type="hidden" name="_csrf" value="..."/>` is present.
2. Log in with seeded credentials. Confirm redirect to `/`.
3. Create a ticket. Confirm it works (form submission with CSRF token).

If any form fails with 403 "CSRF token invalid or missing", that form is missing the hidden field — go back to Step 4.

- [ ] **Step 7: Commit**

```bash
git add web/server.go web/handlers.go web/templates/
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "$(cat <<'EOF'
feat(web): apply CSRF middleware to mux and templates

Hidden _csrf field in every POST form; middleware enforces on
mutating methods. Passes through GET/HEAD/OPTIONS unchanged.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude Code <noreply@anthropic.com>
EOF
)"
```

---

## Task 10: `internal/recovery` — code generation and format (TDD)

**Files:**
- Create: `internal/recovery/recovery.go`
- Create: `internal/recovery/recovery_test.go`
- Create: `internal/recovery/errors.go`

This task adds the pure-logic core: the alphabet, the code shape, the generator. Persistence is added in Task 11.

- [ ] **Step 1: Write the failing tests**

Create `internal/recovery/recovery_test.go`:

```go
package recovery

import (
	"strings"
	"testing"
)

func TestGenerateCodeFormat(t *testing.T) {
	t.Parallel()

	for i := 0; i < 20; i++ {
		code, err := generateCode()
		if err != nil {
			t.Fatalf("generateCode: %v", err)
		}

		if len(code) != codeLength+2 {
			t.Fatalf("code length %d, want %d (got %q)", len(code), codeLength+2, code)
		}

		if code[4] != '-' || code[9] != '-' {
			t.Fatalf("expected dashes at positions 4 and 9, got %q", code)
		}

		for i, r := range code {
			if i == 4 || i == 9 {
				continue
			}

			if !strings.ContainsRune(codeAlphabet, r) {
				t.Fatalf("char %q not in alphabet (code %q)", r, code)
			}
		}
	}
}

func TestGenerateBatchUnique(t *testing.T) {
	t.Parallel()

	codes, err := GenerateBatch()
	if err != nil {
		t.Fatalf("GenerateBatch: %v", err)
	}

	if len(codes) != batchSize {
		t.Fatalf("batch size %d, want %d", len(codes), batchSize)
	}

	seen := make(map[string]struct{})

	for _, c := range codes {
		if _, dup := seen[c]; dup {
			t.Fatalf("duplicate code in batch: %s", c)
		}

		seen[c] = struct{}{}
	}
}

func TestNormalizeCode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in   string
		want string
	}{
		{"abcd-efgh-jkmn", "ABCDEFGHJKMN"},
		{"ABCD-EFGH-JKMN", "ABCDEFGHJKMN"},
		{"  ABCD EFGH JKMN  ", "ABCDEFGHJKMN"},
		{"abcd--efgh--jkmn", "ABCDEFGHJKMN"},
	}

	for _, tc := range tests {
		got := normalizeCode(tc.in)
		if got != tc.want {
			t.Fatalf("normalizeCode(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestAlphabetExcludesAmbiguous(t *testing.T) {
	t.Parallel()

	for _, ch := range "01ILO" {
		if strings.ContainsRune(codeAlphabet, ch) {
			t.Fatalf("alphabet must exclude %q", ch)
		}
	}
}
```

- [ ] **Step 2: Run tests to confirm they fail**

Run: `go test ./internal/recovery/`

Expected: build errors — `generateCode`, `GenerateBatch`, `normalizeCode`, `codeAlphabet`, `codeLength`, `batchSize` not defined.

- [ ] **Step 3: Implement the package**

Create `internal/recovery/recovery.go`:

```go
// Package recovery provides single-use account recovery codes.
package recovery

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"strings"
)

const (
	// codeAlphabet excludes 0/O, 1/I/L for unambiguous reading.
	codeAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ"
	codeLength   = 12 // raw alphabet chars; displayed with two dashes (length 14).
	batchSize    = 10
)

// GenerateBatch returns batchSize fresh recovery codes in display
// format (XXXX-XXXX-XXXX).
func GenerateBatch() ([]string, error) {
	out := make([]string, 0, batchSize)
	seen := make(map[string]struct{}, batchSize)

	for len(out) < batchSize {
		c, err := generateCode()
		if err != nil {
			return nil, err
		}

		if _, dup := seen[c]; dup {
			continue
		}

		seen[c] = struct{}{}
		out = append(out, c)
	}

	return out, nil
}

// generateCode returns one code in display format (XXXX-XXXX-XXXX).
func generateCode() (string, error) {
	raw := make([]byte, codeLength)

	for i := range raw {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(codeAlphabet))))
		if err != nil {
			return "", fmt.Errorf("recovery: rand: %w", err)
		}

		raw[i] = codeAlphabet[n.Int64()]
	}

	return fmt.Sprintf("%s-%s-%s", raw[0:4], raw[4:8], raw[8:12]), nil
}

// normalizeCode returns the canonical form for hashing/comparison:
// uppercased, all whitespace and dashes stripped.
func normalizeCode(s string) string {
	s = strings.ToUpper(s)

	var b strings.Builder

	b.Grow(len(s))

	for _, r := range s {
		if r == '-' || r == ' ' || r == '\t' || r == '\n' {
			continue
		}

		b.WriteRune(r)
	}

	return b.String()
}
```

Create `internal/recovery/errors.go`:

```go
package recovery

import "errors"

var (
	// ErrCodeNotFound is returned when no matching unused code exists for the user.
	ErrCodeNotFound = errors.New("recovery code not found")
	// ErrCodeAlreadyUsed is returned when a code is presented after redemption.
	ErrCodeAlreadyUsed = errors.New("recovery code already used")
	// ErrTooManyAttempts is returned when redemption is rate-limited.
	ErrTooManyAttempts = errors.New("too many recovery attempts")
)
```

- [ ] **Step 4: Run tests to confirm they pass**

Run: `go test ./internal/recovery/`

Expected: PASS.

- [ ] **Step 5: Lint**

Run: `just lint`

Expected: passes. If `errcheck` complains about unused vars, ensure each declared exported identifier is used (the errors package will be referenced from Task 11).

- [ ] **Step 6: Commit**

```bash
git add internal/recovery/
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "$(cat <<'EOF'
feat(recovery): add code generation, alphabet, and normalization

Pure-logic core for the recovery codes feature. Persistence and
redemption land in a follow-up commit.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude Code <noreply@anthropic.com>
EOF
)"
```

---

## Task 11: `internal/recovery` — persistence and redemption

**Files:**
- Modify: `internal/recovery/recovery.go`

DB-touching code; following the project pattern, no dedicated tests. Verified by `go build` + `just lint` + manual exercise via the web flow in Task 19.

- [ ] **Step 1: Append persistence functions to `recovery.go`**

Open `internal/recovery/recovery.go`. Add to the imports:

```go
"context"
"time"

"github.com/google/uuid"
"github.com/jackc/pgx/v5"
"golang.org/x/crypto/bcrypt"

"git.sr.ht/~mr_mattr/slowmonster/internal/database"
```

Append below the existing functions:

```go
const bcryptCost = 12

// Persist generates a fresh batch, persists hashed copies, deletes any
// prior codes for the user, and returns the plaintext codes (caller
// must show them once and discard).
func Persist(ctx context.Context, userID uuid.UUID) ([]string, error) {
	codes, err := GenerateBatch()
	if err != nil {
		return nil, err
	}

	tx, err := database.Pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("recovery: begin tx: %w", err)
	}

	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx,
		"DELETE FROM recovery_codes WHERE user_id = @user_id",
		pgx.NamedArgs{"user_id": userID},
	); err != nil {
		return nil, fmt.Errorf("recovery: clear prior codes: %w", err)
	}

	for _, c := range codes {
		hash, hashErr := bcrypt.GenerateFromPassword([]byte(normalizeCode(c)), bcryptCost)
		if hashErr != nil {
			return nil, fmt.Errorf("recovery: hash: %w", hashErr)
		}

		if _, err := tx.Exec(ctx,
			"INSERT INTO recovery_codes (id, user_id, code_hash) VALUES (@id, @user_id, @code_hash)",
			pgx.NamedArgs{
				"id":        uuid.Must(uuid.NewV7()),
				"user_id":   userID,
				"code_hash": hash,
			},
		); err != nil {
			return nil, fmt.Errorf("recovery: insert: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("recovery: commit: %w", err)
	}

	return codes, nil
}

// CountUnused returns how many unredeemed codes the user has.
func CountUnused(ctx context.Context, userID uuid.UUID) (int, error) {
	var n int

	if err := database.Pool.QueryRow(ctx,
		"SELECT count(*) FROM recovery_codes WHERE user_id = @user_id AND used_at IS NULL",
		pgx.NamedArgs{"user_id": userID},
	).Scan(&n); err != nil {
		return 0, fmt.Errorf("recovery: count: %w", err)
	}

	return n, nil
}

// Redeem checks the supplied code (in any case/with any dashes) against
// the user's unused recovery codes. On match, marks it used and returns
// nil. On no match returns ErrCodeNotFound. Caller is responsible for
// rate limiting.
func Redeem(ctx context.Context, userID uuid.UUID, supplied string) error {
	canonical := normalizeCode(supplied)
	if canonical == "" {
		return ErrCodeNotFound
	}

	rows, err := database.Pool.Query(ctx,
		"SELECT id, code_hash FROM recovery_codes WHERE user_id = @user_id AND used_at IS NULL",
		pgx.NamedArgs{"user_id": userID},
	)
	if err != nil {
		return fmt.Errorf("recovery: query unused: %w", err)
	}

	type row struct {
		Hash []byte    `db:"code_hash"`
		ID   uuid.UUID `db:"id"`
	}

	candidates, err := pgx.CollectRows(rows, pgx.RowToStructByName[row])
	if err != nil {
		return fmt.Errorf("recovery: collect rows: %w", err)
	}

	for _, c := range candidates {
		if cmpErr := bcrypt.CompareHashAndPassword(c.Hash, []byte(canonical)); cmpErr == nil {
			if _, err := database.Pool.Exec(ctx,
				"UPDATE recovery_codes SET used_at = @ts WHERE id = @id",
				pgx.NamedArgs{"id": c.ID, "ts": time.Now().UTC()},
			); err != nil {
				return fmt.Errorf("recovery: mark used: %w", err)
			}

			return nil
		}
	}

	return ErrCodeNotFound
}
```

- [ ] **Step 2: Build to verify**

Run: `go build ./internal/recovery/`

Expected: succeeds.

- [ ] **Step 3: Lint**

Run: `just lint`

Expected: passes. If nilaway flags `database.Pool` access without nil-check, follow the existing pattern in `internal/auth/user.go` (which uses `database.Pool` the same way) — no nil-check.

- [ ] **Step 4: Commit**

```bash
git add internal/recovery/recovery.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "$(cat <<'EOF'
feat(recovery): add Persist, CountUnused, and Redeem

Bcrypt-hashed codes; Persist runs in a transaction and replaces any
prior codes for the user. Redeem is constant-time per candidate
(bcrypt) and walks the user's unused codes.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude Code <noreply@anthropic.com>
EOF
)"
```

---

## Task 12: `internal/credentials` — Credential struct and CRUD

**Files:**
- Create: `internal/credentials/credentials.go`

DB-touching; no dedicated tests, matching project pattern.

- [ ] **Step 1: Write the package**

Create `internal/credentials/credentials.go`:

```go
// Package credentials persists WebAuthn credentials.
package credentials

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
)

// ErrNotOwned is returned when a credential exists but belongs to a
// different user than the caller asserted.
var ErrNotOwned = errors.New("credential not owned by user")

// Credential is the persistent shape of a passkey.
type Credential struct {
	ID           uuid.UUID  `db:"id"`
	UserID       uuid.UUID  `db:"user_id"`
	CredentialID []byte     `db:"credential_id"`
	PublicKey    []byte     `db:"public_key"`
	AAGUID       *uuid.UUID `db:"aaguid"`
	SignCount    int64      `db:"sign_count"`
	Transports   []string   `db:"transports"`
	Name         string     `db:"name"`
	ClonedAt     *time.Time `db:"cloned_at"`
	CreatedAt    time.Time  `db:"created_at"`
	LastUsedAt   *time.Time `db:"last_used_at"`
}

// List returns the user's credentials in creation order.
func List(ctx context.Context, userID uuid.UUID) ([]Credential, error) {
	rows, err := database.Pool.Query(ctx,
		`SELECT id, user_id, credential_id, public_key, aaguid, sign_count,
		        transports, name, cloned_at, created_at, last_used_at
		 FROM webauthn_credentials WHERE user_id = @user_id
		 ORDER BY created_at`,
		pgx.NamedArgs{"user_id": userID})
	if err != nil {
		return nil, fmt.Errorf("credentials: list: %w", err)
	}

	out, err := pgx.CollectRows(rows, pgx.RowToStructByName[Credential])
	if err != nil {
		return nil, fmt.Errorf("credentials: collect: %w", err)
	}

	return out, nil
}

// Insert persists a fresh credential as part of registration finish.
func Insert(ctx context.Context, userID uuid.UUID, name string, c *webauthn.Credential) (Credential, error) {
	id := uuid.Must(uuid.NewV7())

	var aaguid *uuid.UUID

	if len(c.Authenticator.AAGUID) == 16 {
		parsed, parseErr := uuid.FromBytes(c.Authenticator.AAGUID)
		if parseErr == nil && parsed != uuid.Nil {
			aaguid = &parsed
		}
	}

	transports := make([]string, 0, len(c.Transport))
	for _, t := range c.Transport {
		transports = append(transports, string(t))
	}

	row := Credential{
		ID:           id,
		UserID:       userID,
		CredentialID: c.ID,
		PublicKey:    c.PublicKey,
		AAGUID:       aaguid,
		SignCount:    int64(c.Authenticator.SignCount),
		Transports:   transports,
		Name:         name,
	}

	if err := database.Pool.QueryRow(ctx,
		`INSERT INTO webauthn_credentials
		   (id, user_id, credential_id, public_key, aaguid, sign_count, transports, name)
		 VALUES (@id, @user_id, @credential_id, @public_key, @aaguid, @sign_count, @transports, @name)
		 RETURNING created_at`,
		pgx.NamedArgs{
			"id":            id,
			"user_id":       userID,
			"credential_id": c.ID,
			"public_key":    c.PublicKey,
			"aaguid":        aaguid,
			"sign_count":    int64(c.Authenticator.SignCount),
			"transports":    transports,
			"name":          name,
		},
	).Scan(&row.CreatedAt); err != nil {
		return Credential{}, fmt.Errorf("credentials: insert: %w", err)
	}

	return row, nil
}

// DeleteByID removes a credential, scoped to the asserting user.
// Returns ErrNotOwned if the row exists but belongs to someone else;
// returns nil with no rows affected if the row is already gone.
func DeleteByID(ctx context.Context, userID, id uuid.UUID) error {
	tag, err := database.Pool.Exec(ctx,
		"DELETE FROM webauthn_credentials WHERE id = @id AND user_id = @user_id",
		pgx.NamedArgs{"id": id, "user_id": userID})
	if err != nil {
		return fmt.Errorf("credentials: delete: %w", err)
	}

	if tag.RowsAffected() == 0 {
		// Distinguish "not yours" vs "already gone" by checking existence.
		var exists bool

		if err := database.Pool.QueryRow(ctx,
			"SELECT EXISTS(SELECT 1 FROM webauthn_credentials WHERE id = @id)",
			pgx.NamedArgs{"id": id},
		).Scan(&exists); err != nil {
			return fmt.Errorf("credentials: existence check: %w", err)
		}

		if exists {
			return ErrNotOwned
		}
	}

	return nil
}

```

Callers that need an exclusion list call `List` directly and convert
the slice to `[]protocol.CredentialDescriptor` at the WebAuthn call
site (see Task 18). This keeps `internal/credentials` library-agnostic.

- [ ] **Step 2: Build**

Run: `go build ./internal/credentials/`

Expected: succeeds.

- [ ] **Step 3: Lint**

Run: `just lint`

Expected: passes.

- [ ] **Step 4: Commit**

```bash
git add internal/credentials/credentials.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "$(cat <<'EOF'
feat(credentials): add Credential struct and CRUD

List/Insert/DeleteByID for webauthn_credentials, plus an
ExclusionList helper used at BeginRegistration time.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude Code <noreply@anthropic.com>
EOF
)"
```

---

## Task 13: `internal/webauthn` — config and constructor

**Files:**
- Create: `internal/webauthn/webauthn.go`
- Create: `internal/webauthn/errors.go`

- [ ] **Step 1: Write the errors file**

Create `internal/webauthn/errors.go`:

```go
package webauthn

import "errors"

var (
	// ErrSessionNotFound is returned when /finish receives no matching session ID.
	ErrSessionNotFound = errors.New("webauthn session not found")
	// ErrSessionExpired is returned when a session ID is found but past TTL.
	ErrSessionExpired = errors.New("webauthn session expired")
	// ErrCounterRegression indicates the asserted sign_count is less than or
	// equal to the stored value, suggesting credential cloning.
	ErrCounterRegression = errors.New("webauthn sign-count regression (possible clone)")
)
```

- [ ] **Step 2: Write the constructor**

Create `internal/webauthn/webauthn.go`:

```go
// Package webauthn wraps github.com/go-webauthn/webauthn for the
// slowmonster app: RP configuration, in-memory begin/finish session
// state, and a webauthn.User implementation that loads credentials
// from internal/credentials.
package webauthn

import (
	"fmt"

	"github.com/go-webauthn/webauthn/webauthn"
)

// Config carries the per-environment RP settings.
type Config struct {
	RPDisplayName string
	RPID          string
	RPOrigins     []string
}

// New returns an initialized *webauthn.WebAuthn.
func New(cfg Config) (*webauthn.WebAuthn, error) {
	w, err := webauthn.New(&webauthn.Config{
		RPDisplayName: cfg.RPDisplayName,
		RPID:          cfg.RPID,
		RPOrigins:     cfg.RPOrigins,
	})
	if err != nil {
		return nil, fmt.Errorf("webauthn: configure: %w", err)
	}

	return w, nil
}
```

- [ ] **Step 3: Build**

Run: `go build ./internal/webauthn/`

Expected: succeeds.

- [ ] **Step 4: Commit**

```bash
git add internal/webauthn/webauthn.go internal/webauthn/errors.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "$(cat <<'EOF'
feat(webauthn): add Config and constructor

Wraps go-webauthn with the project's per-environment RP settings.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude Code <noreply@anthropic.com>
EOF
)"
```

---

## Task 14: `internal/webauthn` — in-memory session store with TTL

**Files:**
- Create: `internal/webauthn/session.go`
- Create: `internal/webauthn/session_test.go`

- [ ] **Step 1: Write the failing tests**

Create `internal/webauthn/session_test.go`:

```go
package webauthn

import (
	"errors"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
)

func TestSessionStorePutGet(t *testing.T) {
	t.Parallel()

	s := NewSessions(time.Minute)
	defer s.Stop()

	uid := uuid.Must(uuid.NewV7())
	data := &webauthn.SessionData{Challenge: "abc"}

	id := s.Put(Entry{UserID: uid, Name: "MacBook", Data: data})

	got, err := s.Take(id)
	if err != nil {
		t.Fatalf("Take: %v", err)
	}

	if got.UserID != uid {
		t.Fatalf("UserID mismatch: got %s want %s", got.UserID, uid)
	}

	if got.Name != "MacBook" {
		t.Fatalf("Name mismatch: got %s", got.Name)
	}

	if got.Data == nil || got.Data.Challenge != "abc" {
		t.Fatalf("data mismatch: %+v", got.Data)
	}
}

func TestSessionStoreTakeIsOneShot(t *testing.T) {
	t.Parallel()

	s := NewSessions(time.Minute)
	defer s.Stop()

	id := s.Put(Entry{Data: &webauthn.SessionData{}})

	if _, err := s.Take(id); err != nil {
		t.Fatalf("first Take should succeed: %v", err)
	}

	_, err := s.Take(id)
	if !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("second Take should be ErrSessionNotFound, got %v", err)
	}
}

func TestSessionStoreUnknownID(t *testing.T) {
	t.Parallel()

	s := NewSessions(time.Minute)
	defer s.Stop()

	_, err := s.Take("not-a-real-id")
	if !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("Take unknown ID: got %v want ErrSessionNotFound", err)
	}
}

func TestSessionStoreTTLExpiry(t *testing.T) {
	t.Parallel()

	s := NewSessions(20 * time.Millisecond)
	defer s.Stop()

	id := s.Put(Entry{Data: &webauthn.SessionData{}})

	time.Sleep(50 * time.Millisecond)

	_, err := s.Take(id)
	if !errors.Is(err, ErrSessionExpired) && !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("expired Take: got %v want ErrSessionExpired or ErrSessionNotFound (after sweep)", err)
	}
}
```

- [ ] **Step 2: Run tests to confirm they fail**

Run: `go test ./internal/webauthn/`

Expected: build errors — `Sessions`, `NewSessions`, `Entry`, `Put`, `Take`, `Stop` not defined.

- [ ] **Step 3: Implement the session store**

Create `internal/webauthn/session.go`:

```go
package webauthn

import (
	"crypto/rand"
	"encoding/base64"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
)

// Entry is what we stash between begin and finish.
type Entry struct {
	UserID    uuid.UUID
	Name      string                // pending credential name (registration only)
	Data      *webauthn.SessionData // protocol-level state
	expiresAt time.Time
}

// Sessions is a TTL-keyed in-memory store for begin/finish state.
// Single-instance only.
type Sessions struct {
	mu      sync.Mutex
	entries map[string]Entry
	ttl     time.Duration
	stop    chan struct{}
}

// NewSessions returns a store and starts a background sweeper that
// clears expired entries every minute (or twice the TTL, whichever is
// shorter). Call Stop on shutdown.
func NewSessions(ttl time.Duration) *Sessions {
	s := &Sessions{
		entries: make(map[string]Entry),
		ttl:     ttl,
		stop:    make(chan struct{}),
	}

	sweepEvery := time.Minute
	if 2*ttl < sweepEvery {
		sweepEvery = 2 * ttl
	}

	go s.sweep(sweepEvery)

	return s
}

// Stop terminates the background sweeper. Safe to call once.
func (s *Sessions) Stop() {
	close(s.stop)
}

// Put stores e under a fresh random ID and returns the ID.
func (s *Sessions) Put(e Entry) string {
	id := newSessionID()
	e.expiresAt = time.Now().Add(s.ttl)

	s.mu.Lock()
	s.entries[id] = e
	s.mu.Unlock()

	return id
}

// Take atomically retrieves and removes an entry by ID. Returns
// ErrSessionNotFound if absent; ErrSessionExpired if past TTL (and
// removes it).
func (s *Sessions) Take(id string) (Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	e, ok := s.entries[id]
	if !ok {
		return Entry{}, ErrSessionNotFound
	}

	delete(s.entries, id)

	if time.Now().After(e.expiresAt) {
		return Entry{}, ErrSessionExpired
	}

	return e, nil
}

func (s *Sessions) sweep(interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()

	for {
		select {
		case <-s.stop:
			return
		case <-t.C:
			now := time.Now()

			s.mu.Lock()
			for id, e := range s.entries {
				if now.After(e.expiresAt) {
					delete(s.entries, id)
				}
			}
			s.mu.Unlock()
		}
	}
}

func newSessionID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}

	return base64.RawURLEncoding.EncodeToString(buf)
}
```

- [ ] **Step 4: Run tests to confirm they pass**

Run: `go test ./internal/webauthn/`

Expected: PASS for all four tests. (The TTL test allows either `ErrSessionExpired` or `ErrSessionNotFound` because the sweeper might delete the entry before `Take` runs.)

- [ ] **Step 5: Lint**

Run: `just lint`

Expected: passes. If a lint complains about `expiresAt` being unexported but used externally, it isn't — it's only set in `Put` and read in `sweep`/`Take`.

- [ ] **Step 6: Commit**

```bash
git add internal/webauthn/session.go internal/webauthn/session_test.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "$(cat <<'EOF'
feat(webauthn): add in-memory session store with TTL

One-shot Put/Take, background sweeper for expired entries, panics on
rand failure (matches stdlib precedent for unrecoverable RNG errors).

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude Code <noreply@anthropic.com>
EOF
)"
```

---

## Task 15: `internal/webauthn` — `waUser` adapter

**Files:**
- Create: `internal/webauthn/user.go`

The `webauthn.User` interface needs `WebAuthnID`, `WebAuthnName`, `WebAuthnDisplayName`, `WebAuthnCredentials`. We adapt our `auth.User` + `[]credentials.Credential`.

- [ ] **Step 1: Write the user adapter**

Create `internal/webauthn/user.go`:

```go
package webauthn

import (
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/credentials"
)

// User is a webauthn.User adapter for our domain user + credentials.
type User struct {
	id          uuid.UUID
	username    string
	credentials []credentials.Credential
}

// NewUser builds a User. Caller fetches credentials via the credentials
// package; passing them in keeps this package free of DB calls.
func NewUser(id uuid.UUID, username string, creds []credentials.Credential) User {
	return User{id: id, username: username, credentials: creds}
}

// WebAuthnID returns the user handle. We use the UUID's raw bytes.
func (u User) WebAuthnID() []byte {
	b, _ := u.id.MarshalBinary()
	return b
}

// WebAuthnName returns the username.
func (u User) WebAuthnName() string {
	return u.username
}

// WebAuthnDisplayName returns the username (no separate display name on
// users today; revisit if profile data is added).
func (u User) WebAuthnDisplayName() string {
	return u.username
}

// WebAuthnCredentials returns this user's credentials in
// webauthn.Credential form for ceremony input.
func (u User) WebAuthnCredentials() []webauthn.Credential {
	out := make([]webauthn.Credential, 0, len(u.credentials))

	for _, c := range u.credentials {
		var aaguid []byte
		if c.AAGUID != nil {
			b, _ := c.AAGUID.MarshalBinary()
			aaguid = b
		}

		out = append(out, webauthn.Credential{
			ID:        c.CredentialID,
			PublicKey: c.PublicKey,
			Authenticator: webauthn.Authenticator{
				AAGUID:    aaguid,
				SignCount: uint32(c.SignCount), //nolint:gosec // sign_count is bigint but bounded by webauthn protocol
			},
		})
	}

	return out
}
```

- [ ] **Step 2: Build**

Run: `go build ./internal/webauthn/`

Expected: succeeds.

- [ ] **Step 3: Verify the adapter satisfies the interface**

Add a compile-time interface check. Append to `internal/webauthn/user.go`:

```go
// Compile-time interface check.
var _ webauthn.User = User{}
```

Run: `go build ./internal/webauthn/` again. Expected: succeeds.

- [ ] **Step 4: Lint**

Run: `just lint`

Expected: passes. The `_, _ = u.id.MarshalBinary()` pattern is intentional (UUID MarshalBinary never returns an error in practice, per the docs).

- [ ] **Step 5: Commit**

```bash
git add internal/webauthn/user.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "$(cat <<'EOF'
feat(webauthn): add User adapter implementing webauthn.User

Maps our domain user and credential rows into the shape the
webauthn library expects. Compile-time interface check included.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude Code <noreply@anthropic.com>
EOF
)"
```

---

## Task 16: Wire WebAuthn config into the server

**Files:**
- Modify: `web/server.go`
- Modify: `web/handlers.go`
- Modify: `cmd/server/main.go`
- Modify: `dev/config.yml`

- [ ] **Step 1: Extend `web.Config` and `handlers`**

In `web/server.go`, expand `Config`:

```go
type Config struct {
	PublicKeyFile  string
	PrivateKeyFile string
	CookiesSecure  bool
	RPDisplayName  string
	RPID           string
	RPOrigins      []string
}
```

In `web/handlers.go`, expand `handlers`:

```go
type handlers struct {
	tmpl           *template.Template
	publicKey      *ecdsa.PublicKey
	wa             *webauthn.WebAuthn
	sessions       *internalwa.Sessions
	privateKeyFile string
	cookiesSecure  bool
}
```

Add imports at the top of `web/handlers.go`:

```go
"github.com/go-webauthn/webauthn/webauthn"

internalwa "git.sr.ht/~mr_mattr/slowmonster/internal/webauthn"
```

- [ ] **Step 2: Build the WebAuthn instance and session store in `NewServer`**

In `web/server.go`'s `NewServer`, after the public-key parse and before the `handlers` literal:

```go
wa, err := internalwa.New(internalwa.Config{
    RPDisplayName: cfg.RPDisplayName,
    RPID:          cfg.RPID,
    RPOrigins:     cfg.RPOrigins,
})
if err != nil {
    return nil, fmt.Errorf("configuring webauthn: %w", err)
}

sessions := internalwa.NewSessions(5 * time.Minute)
```

Add the import:

```go
internalwa "git.sr.ht/~mr_mattr/slowmonster/internal/webauthn"
```

(time is already imported at `web/server.go`'s top.)

Update the handlers literal:

```go
h := &handlers{
    tmpl:           tmpl,
    publicKey:      publicKey,
    wa:             wa,
    sessions:       sessions,
    privateKeyFile: cfg.PrivateKeyFile,
    cookiesSecure:  cfg.CookiesSecure,
}
```

- [ ] **Step 3: Plumb config through `cmd/server/main.go`**

In `serve` (signature update):

```go
func serve(ctx context.Context, grpcPort, httpPort int, privateKeyFile, publicKeyFile string, cookiesSecure bool, rpDisplayName, rpID string, rpOrigins []string) error {
```

Update the `web.NewServer` call:

```go
httpServer, err := web.NewServer(httpPort, web.Config{
    PublicKeyFile:  publicKeyFile,
    PrivateKeyFile: privateKeyFile,
    CookiesSecure:  cookiesSecure,
    RPDisplayName:  rpDisplayName,
    RPID:           rpID,
    RPOrigins:      rpOrigins,
})
```

In `main()`, update the `serve(...)` call:

```go
if errServe := serve(
    ctx,
    viper.GetInt("grpc_port"),
    viper.GetInt("http_port"),
    viper.GetString("private_key_file"),
    viper.GetString("public_key_file"),
    viper.GetBool("cookies_secure"),
    viper.GetString("rp_display_name"),
    viper.GetString("rp_id"),
    viper.GetStringSlice("rp_origins"),
); errServe != nil {
```

- [ ] **Step 4: Add dev config keys**

Append to `dev/config.yml`:

```yaml
rp_display_name: slowmonster
rp_id: localhost
rp_origins:
  - http://localhost:8080
```

- [ ] **Step 5: Build and bring dev up**

Run: `go build ./...`

Expected: succeeds.

Run: `podman compose --file dev/docker-compose.yml restart server` (or `just dev` if not already running).

Expected: server logs `HTTP server configured port=8080`, no panic about missing RP config.

- [ ] **Step 6: Commit**

```bash
git add web/server.go web/handlers.go cmd/server/main.go dev/config.yml
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "$(cat <<'EOF'
feat(web): wire WebAuthn config and session store into server

NewServer now constructs *webauthn.WebAuthn and the in-memory session
store; cmd/server pulls rp_display_name, rp_id, and rp_origins from
viper. Dev defaults to localhost.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude Code <noreply@anthropic.com>
EOF
)"
```

---

## Task 17: Web handler — `GET /passkeys` management page

**Files:**
- Create: `web/passkeys.go`
- Create: `web/templates/passkeys.html`
- Modify: `web/handlers.go` (add `Credentials`, `RecoveryCodeCount` to `pageData`)

- [ ] **Step 1: Extend `pageData`**

In `web/handlers.go`, add to the `pageData` struct:

```go
Credentials      []credentials.Credential
RecoveryCodeCount int
```

Add the import at the top:

```go
"git.sr.ht/~mr_mattr/slowmonster/internal/credentials"
```

- [ ] **Step 2: Create the management page handler**

Create `web/passkeys.go`:

```go
package web

import (
	"log/slog"
	"net/http"

	"git.sr.ht/~mr_mattr/slowmonster/internal/credentials"
	"git.sr.ht/~mr_mattr/slowmonster/internal/recovery"
)

func (h *handlers) passkeysPage(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	creds, err := credentials.List(r.Context(), userID)
	if err != nil {
		h.serverError(w, "loading credentials", err)
		return
	}

	count, err := recovery.CountUnused(r.Context(), userID)
	if err != nil {
		slog.WarnContext(r.Context(), "loading recovery code count", "error", err)

		count = 0
	}

	h.render(w, r, "passkeys.html", pageData{
		Title:             "Passkeys",
		Credentials:       creds,
		RecoveryCodeCount: count,
	})
}
```

- [ ] **Step 3: Create the template**

Create `web/templates/passkeys.html`:

```html
{{define "passkeys.html"}}
<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>Passkeys - slowmonster</title>
  <link rel="stylesheet" href="/static/style.css">
  <meta name="csrf-token" content="{{.CSRFToken}}">
</head>
<body>
  {{template "layout" .}}
  <main>
    <h1>Passkeys</h1>

    <section>
      <h2>Your passkeys</h2>
      {{if .Credentials}}
        <table>
          <thead><tr><th>Name</th><th>Added</th><th>Last used</th><th></th></tr></thead>
          <tbody>
            {{range .Credentials}}
              <tr>
                <td>{{.Name}}</td>
                <td>{{.CreatedAt.Format "Jan 2, 2006"}}</td>
                <td>{{if .LastUsedAt}}{{.LastUsedAt.Format "Jan 2, 2006"}}{{else}}never{{end}}</td>
                <td>
                  <form method="POST" action="/passkeys/{{.ID}}/delete" onsubmit="return confirm('Delete this passkey?');">
                    <input type="hidden" name="_csrf" value="{{$.CSRFToken}}">
                    <button type="submit">Delete</button>
                  </form>
                </td>
              </tr>
            {{end}}
          </tbody>
        </table>
      {{else}}
        <p>You haven't enrolled any passkeys yet.</p>
      {{end}}

      <h3>Add a passkey</h3>
      <form id="register-form">
        <label for="passkey-name">Name</label>
        <input type="text" id="passkey-name" name="name" required maxlength="64" placeholder="MacBook">
        <button type="submit">Add passkey</button>
      </form>
      <p id="register-error" class="error" hidden></p>
    </section>

    <section>
      <h2>Recovery codes</h2>
      <p>You have <strong>{{.RecoveryCodeCount}}</strong> unused recovery codes.</p>
      <form method="POST" action="/recovery-codes/regenerate" onsubmit="return confirm('Regenerate recovery codes? This invalidates all existing codes.');">
        <input type="hidden" name="_csrf" value="{{.CSRFToken}}">
        <button type="submit">Regenerate codes</button>
      </form>
    </section>
  </main>

  <script src="/static/passkey-register.js"></script>
</body>
</html>
{{end}}
```

**Before saving, verify the layout pattern.** Run `Read web/templates/layout.html` and `Read web/templates/ticket_list_page.html`. Match the structural pattern they use (e.g. `{{template "layout" .}}` placement, inclusion of header/footer partials, and where `<main>` lives). If `layout.html` defines a wrapping template that takes `.` as data, the `{{template "layout" .}}` line above is correct; otherwise adapt to whatever pattern the existing page uses verbatim.

- [ ] **Step 4: Skip frontend wiring for now**

`passkey-register.js` is added in Task 19. The form will fail to register passkeys until then — but the page renders.

- [ ] **Step 5: Build**

Run: `go build ./...`

Expected: succeeds. (Templates aren't compiled; they're parsed at runtime when `NewServer` calls `template.ParseFS`.)

- [ ] **Step 6: Commit**

```bash
git add web/passkeys.go web/handlers.go web/templates/passkeys.html
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "$(cat <<'EOF'
feat(web): add /passkeys management page

Renders the user's enrolled passkeys plus an add-passkey form. The
JS wiring for navigator.credentials lands in a follow-up commit.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude Code <noreply@anthropic.com>
EOF
)"
```

---

## Task 18: Web handlers — passkey register begin/finish + delete

**Files:**
- Modify: `web/passkeys.go`

- [ ] **Step 1: Add the JSON helper if not already present**

Inspect `web/handlers.go` for an existing JSON-write helper. If none, add to `web/passkeys.go`:

```go
func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Warn("encoding json response", "error", err)
	}
}
```

Update imports as needed.

- [ ] **Step 2: Implement `registerBegin`**

Append to `web/passkeys.go`:

```go
type registerBeginRequest struct {
	Name string `json:"name"`
}

func (h *handlers) passkeyRegisterBegin(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	var body registerBeginRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	body.Name = strings.TrimSpace(body.Name)
	if body.Name == "" || len(body.Name) > 64 {
		http.Error(w, "name required (max 64 chars)", http.StatusBadRequest)
		return
	}

	user, err := auth.GetUserByID(r.Context(), userID)
	if err != nil {
		h.serverError(w, "loading user", err)
		return
	}

	creds, err := credentials.List(r.Context(), userID)
	if err != nil {
		h.serverError(w, "loading credentials", err)
		return
	}

	waUser := internalwa.NewUser(user.ID, user.Username, creds)

	exclusions := make([]protocol.CredentialDescriptor, 0, len(creds))
	for _, c := range creds {
		transports := make([]protocol.AuthenticatorTransport, 0, len(c.Transports))
		for _, t := range c.Transports {
			transports = append(transports, protocol.AuthenticatorTransport(t))
		}

		exclusions = append(exclusions, protocol.CredentialDescriptor{
			Type:            protocol.PublicKeyCredentialType,
			CredentialID:    c.CredentialID,
			Transport:       transports,
		})
	}

	options, sessionData, err := h.wa.BeginRegistration(waUser, webauthn.WithExclusions(exclusions))
	if err != nil {
		h.serverError(w, "begin registration", err)
		return
	}

	sessID := h.sessions.Put(internalwa.Entry{
		UserID: userID,
		Name:   body.Name,
		Data:   sessionData,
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

const waSessionCookie = "wa_session"
```

Add imports:

```go
"encoding/json"
"strings"
"time"

"github.com/go-webauthn/webauthn/protocol"
"github.com/go-webauthn/webauthn/webauthn"

"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
internalwa "git.sr.ht/~mr_mattr/slowmonster/internal/webauthn"
```

- [ ] **Step 3: Implement `registerFinish`**

Append to `web/passkeys.go`:

```go
func (h *handlers) passkeyRegisterFinish(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	cookie, err := r.Cookie(waSessionCookie)
	if err != nil {
		http.Error(w, "missing session cookie", http.StatusBadRequest)
		return
	}

	entry, err := h.sessions.Take(cookie.Value)
	if err != nil {
		slog.WarnContext(r.Context(), "webauthn session take failed", "error", err)
		http.Error(w, "session not found or expired", http.StatusBadRequest)

		return
	}

	if entry.UserID != userID {
		http.Error(w, "session does not match user", http.StatusForbidden)
		return
	}

	user, err := auth.GetUserByID(r.Context(), userID)
	if err != nil {
		h.serverError(w, "loading user", err)
		return
	}

	creds, err := credentials.List(r.Context(), userID)
	if err != nil {
		h.serverError(w, "loading credentials", err)
		return
	}

	waUser := internalwa.NewUser(user.ID, user.Username, creds)

	cred, err := h.wa.FinishRegistration(waUser, *entry.Data, r)
	if err != nil {
		slog.WarnContext(r.Context(), "webauthn finish registration", "error", err)
		http.Error(w, "registration verification failed", http.StatusBadRequest)

		return
	}

	if _, err := credentials.Insert(r.Context(), userID, entry.Name, cred); err != nil {
		h.serverError(w, "persisting credential", err)
		return
	}

	// First-credential? Redirect to recovery-codes/setup; else to /passkeys.
	redirect := "/passkeys"
	if len(creds) == 0 {
		redirect = "/recovery-codes/setup"
	}

	writeJSON(w, http.StatusOK, map[string]string{"redirect": redirect})
}
```

- [ ] **Step 4: Implement passkey delete**

Append to `web/passkeys.go`:

```go
func (h *handlers) passkeyDelete(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	idStr := r.PathValue("id")

	id, err := uuid.Parse(idStr)
	if err != nil {
		http.Error(w, "invalid credential id", http.StatusBadRequest)
		return
	}

	if err := credentials.DeleteByID(r.Context(), userID, id); err != nil {
		if errors.Is(err, credentials.ErrNotOwned) {
			http.Error(w, "not your credential", http.StatusForbidden)
			return
		}

		h.serverError(w, "deleting credential", err)

		return
	}

	http.Redirect(w, r, "/passkeys", http.StatusSeeOther)
}
```

Add imports:

```go
"errors"

"github.com/google/uuid"
```

- [ ] **Step 5: Build**

Run: `go build ./...`

Expected: succeeds.

- [ ] **Step 6: Commit**

```bash
git add web/passkeys.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "$(cat <<'EOF'
feat(web): add passkey register-begin/finish/delete handlers

Begin issues a wa_session cookie; finish verifies and persists a
new credential row, redirecting to /recovery-codes/setup if it's
the user's first passkey. Delete is form-based, scoped to user.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude Code <noreply@anthropic.com>
EOF
)"
```

---

## Task 19: Frontend JS — `passkey-register.js`

**Files:**
- Create: `web/static/passkey-register.js`

- [ ] **Step 1: Write the JS**

Create `web/static/passkey-register.js`:

```js
(function () {
  const form = document.getElementById('register-form');
  if (!form) return;

  const errEl = document.getElementById('register-error');
  const csrfMeta = document.querySelector('meta[name="csrf-token"]');
  const csrfToken = csrfMeta ? csrfMeta.getAttribute('content') : '';

  function showError(msg) {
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
    pk.user.id = b64uDecode(pk.user.id);
    if (Array.isArray(pk.excludeCredentials)) {
      pk.excludeCredentials = pk.excludeCredentials.map(c => ({
        ...c,
        id: b64uDecode(c.id),
      }));
    }
    return pk;
  }

  function encodeCredential(c) {
    return {
      id: c.id,
      rawId: b64uEncode(c.rawId),
      type: c.type,
      response: {
        clientDataJSON: b64uEncode(c.response.clientDataJSON),
        attestationObject: b64uEncode(c.response.attestationObject),
        transports: typeof c.response.getTransports === 'function' ? c.response.getTransports() : [],
      },
    };
  }

  form.addEventListener('submit', async (e) => {
    e.preventDefault();
    errEl.hidden = true;

    const name = document.getElementById('passkey-name').value.trim();
    if (!name) {
      showError('Name is required.');
      return;
    }

    try {
      const beginRes = await fetch('/passkeys/register/begin', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'X-CSRF-Token': csrfToken,
        },
        body: JSON.stringify({ name }),
      });
      if (!beginRes.ok) throw new Error(await beginRes.text());

      const opts = await beginRes.json();
      const pk = decodeOptions(opts);

      const cred = await navigator.credentials.create({ publicKey: pk });

      const finishRes = await fetch('/passkeys/register/finish', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'X-CSRF-Token': csrfToken,
        },
        body: JSON.stringify(encodeCredential(cred)),
      });
      if (!finishRes.ok) throw new Error(await finishRes.text());

      const out = await finishRes.json();
      window.location.assign(out.redirect || '/passkeys');
    } catch (err) {
      showError(err.message || 'Passkey registration failed');
    }
  });
})();
```

- [ ] **Step 2: Commit**

```bash
git add web/static/passkey-register.js
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "$(cat <<'EOF'
feat(web): add passkey-register.js

Browser-side wiring for navigator.credentials.create. Reads CSRF
token from a meta tag; base64url-encodes/decodes ArrayBuffer fields.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude Code <noreply@anthropic.com>
EOF
)"
```

---

## Task 20: Recovery codes web handlers + templates

**Files:**
- Create: `web/recovery.go`
- Create: `web/templates/recovery_codes_setup.html`
- Create: `web/templates/recovery_codes.html`
- Modify: `web/handlers.go` (add `RecoveryCodes []string` to `pageData`)

- [ ] **Step 1: Extend `pageData`**

In `web/handlers.go`, add to `pageData`:

```go
RecoveryCodes []string
```

- [ ] **Step 2: Write the handlers**

Create `web/recovery.go`:

```go
package web

import (
	"net/http"

	"git.sr.ht/~mr_mattr/slowmonster/internal/recovery"
)

// recoveryCodesSetup renders newly-generated codes the first time a
// user enrolls a passkey. Generates fresh codes only if the user has
// none; otherwise redirects to the status page.
func (h *handlers) recoveryCodesSetup(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	count, err := recovery.CountUnused(r.Context(), userID)
	if err != nil {
		h.serverError(w, "checking recovery codes", err)
		return
	}

	if count > 0 {
		http.Redirect(w, r, "/recovery-codes", http.StatusSeeOther)
		return
	}

	codes, err := recovery.Persist(r.Context(), userID)
	if err != nil {
		h.serverError(w, "generating recovery codes", err)
		return
	}

	h.render(w, r, "recovery_codes_setup.html", pageData{
		Title:         "Recovery codes",
		RecoveryCodes: codes,
	})
}

// recoveryCodesStatus renders the count + regenerate button.
func (h *handlers) recoveryCodesStatus(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	count, err := recovery.CountUnused(r.Context(), userID)
	if err != nil {
		h.serverError(w, "loading recovery code count", err)
		return
	}

	h.render(w, r, "recovery_codes.html", pageData{
		Title:             "Recovery codes",
		RecoveryCodeCount: count,
	})
}

// recoveryCodesRegenerate generates a fresh batch and shows them once.
func (h *handlers) recoveryCodesRegenerate(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	codes, err := recovery.Persist(r.Context(), userID)
	if err != nil {
		h.serverError(w, "regenerating recovery codes", err)
		return
	}

	h.render(w, r, "recovery_codes_setup.html", pageData{
		Title:         "Recovery codes",
		RecoveryCodes: codes,
	})
}
```

- [ ] **Step 3: Create the setup template (one-time codes display)**

Create `web/templates/recovery_codes_setup.html`:

```html
{{define "recovery_codes_setup.html"}}
<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>Recovery codes - slowmonster</title>
  <link rel="stylesheet" href="/static/style.css">
</head>
<body>
  <main>
    <h1>Save your recovery codes</h1>
    <p>
      You'll need one of these codes if you ever lose access to all
      your passkeys. Save them somewhere safe — they will <strong>not be shown again</strong>.
      Each code works once.
    </p>
    <pre id="codes">
{{range .RecoveryCodes}}{{.}}
{{end}}
    </pre>
    <p>
      <a href="/passkeys">I've saved them — return to passkeys</a>
    </p>
  </main>
</body>
</html>
{{end}}
```

- [ ] **Step 4: Create the status template**

Create `web/templates/recovery_codes.html`:

```html
{{define "recovery_codes.html"}}
<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>Recovery codes - slowmonster</title>
  <link rel="stylesheet" href="/static/style.css">
</head>
<body>
  <main>
    <h1>Recovery codes</h1>
    <p>You have <strong>{{.RecoveryCodeCount}}</strong> unused recovery codes.</p>
    <form method="POST" action="/recovery-codes/regenerate" onsubmit="return confirm('Regenerate? This invalidates all existing codes.');">
      <input type="hidden" name="_csrf" value="{{.CSRFToken}}">
      <button type="submit">Regenerate codes</button>
    </form>
    <p><a href="/passkeys">Back to passkeys</a></p>
  </main>
</body>
</html>
{{end}}
```

- [ ] **Step 5: Build**

Run: `go build ./...`

Expected: succeeds.

- [ ] **Step 6: Commit**

```bash
git add web/recovery.go web/handlers.go web/templates/recovery_codes_setup.html web/templates/recovery_codes.html
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "$(cat <<'EOF'
feat(web): add recovery codes setup, status, and regenerate

Setup is shown once after first passkey enrollment (or on
regenerate); status shows the unused count plus a regenerate
button. Codes are bcrypt-hashed in DB and only ever displayed
in the setup template.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude Code <noreply@anthropic.com>
EOF
)"
```

---

## Task 21: Wire all new routes into the mux

**Files:**
- Modify: `web/server.go`

- [ ] **Step 1: Register the new routes**

In `web/server.go`, find the protected-routes block (after the `mux.HandleFunc("POST /logout", h.logout)` line). Add:

```go
// Passkeys
mux.Handle("GET /passkeys", h.requireAuth(http.HandlerFunc(h.passkeysPage)))
mux.Handle("POST /passkeys/register/begin", h.requireAuth(http.HandlerFunc(h.passkeyRegisterBegin)))
mux.Handle("POST /passkeys/register/finish", h.requireAuth(http.HandlerFunc(h.passkeyRegisterFinish)))
mux.Handle("POST /passkeys/{id}/delete", h.requireAuth(http.HandlerFunc(h.passkeyDelete)))

// Recovery codes
mux.Handle("GET /recovery-codes/setup", h.requireAuth(http.HandlerFunc(h.recoveryCodesSetup)))
mux.Handle("GET /recovery-codes", h.requireAuth(http.HandlerFunc(h.recoveryCodesStatus)))
mux.Handle("POST /recovery-codes/regenerate", h.requireAuth(http.HandlerFunc(h.recoveryCodesRegenerate)))
```

- [ ] **Step 2: Build**

Run: `go build ./...`

Expected: succeeds.

- [ ] **Step 3: Lint**

Run: `just lint`

Expected: passes.

- [ ] **Step 4: Restart the dev server**

Run: `podman compose --file dev/docker-compose.yml restart server`

- [ ] **Step 5: Commit**

```bash
git add web/server.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "$(cat <<'EOF'
feat(web): register passkey and recovery-codes routes

Wires the new authenticated handlers into the mux.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude Code <noreply@anthropic.com>
EOF
)"
```

---

## Task 22: End-to-end browser verification

**Files:** none — manual verification only.

This is the verification gate before the PR is considered complete. No commit; document any issues by going back to the relevant task.

- [ ] **Step 1: Bring up the dev stack fresh**

```bash
just clear-dev
just dev
```

In another terminal:

```bash
just seed
```

- [ ] **Step 2: Sign in with a seeded user**

In a browser (Chrome or Safari), open `http://localhost:8080/login`. Sign in with the seeded user.

Expected: redirect to `/`, ticket list renders.

- [ ] **Step 3: Visit `/passkeys`**

Navigate to `http://localhost:8080/passkeys`.

Expected:
- Page renders.
- "Your passkeys" section shows "You haven't enrolled any passkeys yet."
- "Recovery codes" section shows "You have 0 unused recovery codes."
- Add-passkey form is visible.

- [ ] **Step 4: Enroll the first passkey**

Type a name (e.g. "Test Laptop"), click "Add passkey".

Expected:
- Browser shows the OS passkey UI (Touch ID prompt, Windows Hello, or `chrome://settings`-style picker).
- Approve.
- Page redirects to `/recovery-codes/setup`.
- 10 codes are displayed in `XXXX-XXXX-XXXX` format.
- Click "I've saved them — return to passkeys".
- Back on `/passkeys`, the new passkey appears in the table; recovery codes count is 10.

- [ ] **Step 5: Try to enroll the same authenticator twice**

Click "Add passkey" again with a different name and approve with the same authenticator.

Expected: registration fails (the exclusion list prevents re-enrollment). The error message appears under the form.

- [ ] **Step 6: Enroll a second passkey from a different authenticator if available**

If you have a second authenticator (a hardware key, a phone), enroll it. Confirm two rows in the passkey table.

- [ ] **Step 7: Delete a passkey**

Click "Delete" on one of the rows. Confirm. Expected: row disappears.

- [ ] **Step 8: Regenerate recovery codes**

Click "Regenerate codes" on `/recovery-codes` (or `/passkeys`). Confirm. Expected: 10 fresh codes shown; old codes are invalid (`SELECT count(*) FROM recovery_codes WHERE used_at IS NULL` returns 10, not 20).

- [ ] **Step 9: Verify CSRF protection**

Open dev tools, find a form, modify the `_csrf` value to garbage, submit. Expected: 403 "CSRF token invalid or missing".

Restore by reloading the page — token regenerates from the cookie.

- [ ] **Step 10: Verify Secure cookie flag is configurable**

Inspect the `slowmo_session` cookie in dev tools. Expected: `Secure: false` (because `cookies_secure: false` in `dev/config.yml`). Toggle to `true` in the config, restart, sign in again, confirm `Secure: true` is set on the cookie. (Then revert to `false` for local dev.)

- [ ] **Step 11: Run the full test suite**

```bash
just test
just lint
```

Expected: both green.

- [ ] **Step 12: Push the branch and open the PR**

```bash
git push -u origin passkey-auth
gh pr create --title "feat: passkey foundation (PR 1 of 4)" --body "$(cat <<'EOF'
## Summary
- Schema migrations 19–22 (webauthn_credentials, cli_tokens, recovery_codes, device_codes).
- internal/webauthn (RP config, in-memory begin/finish session store, webauthn.User adapter), internal/credentials (CRUD), internal/recovery (codes generation, hashing, redemption).
- Web routes for passkey enrollment + management + recovery-codes setup/status/regenerate.
- CSRF middleware (double-submit cookie) wired to the mux + every existing form.
- Secure cookie flag now config-driven.

PRs 2–4 will add passkey sign-in (PR 2), the device code flow + CLI rewrite (PR 3), and password removal (PR 4).

## Spec
- docs/superpowers/specs/2026-05-06-passkeys-and-cli-device-code-design.md

## Test plan
- [x] go test -race ./...
- [x] just lint
- [x] Real-browser passkey enrollment, delete, and exclusion-list behavior
- [x] Recovery codes generation, regenerate, count
- [x] CSRF rejects mismatched tokens
- [x] Secure flag honors config

🤖 Generated with [Claude Code](https://claude.com/claude-code)
EOF
)"
```

---

## End of plan

After all tasks are committed and verified, hand off to PR 2's plan (which will add web sign-in via passkey + recovery code redemption). PR 2's plan is written separately when this PR is ready to merge.
