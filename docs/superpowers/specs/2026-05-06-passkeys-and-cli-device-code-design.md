# Passkeys and CLI Device Code Flow

## Goal

Replace password authentication with WebAuthn passkeys in the web UI, and add
a browser-handoff (RFC 8628 device authorization grant) flow so the `slowmo`
CLI can authenticate without ever handling a password. Land in a phased
migration: passkeys ride alongside passwords first, then passwords are
removed.

## Motivation

Passwords are the only authentication mechanism today. The CLI prompts for
them on every fresh login and stores a 24-hour JWT in
`$XDG_STATE_HOME/slowmo/token` that nothing rotates or revokes. Passkeys
remove the password from the user's path on the web; the device code flow
lets the CLI piggy-back on that same passkey ceremony via a browser handoff,
so the CLI never needs to know how the user authenticated.

A secondary motivation is gaining real session management server-side:
named, listable, revocable CLI sessions instead of opaque JWTs the server
forgets about the moment they're issued.

## Scope

**In scope:**

- WebAuthn-based registration and sign-in in the web UI (RP IDs:
  `slowmonster.com`, `staging.slowmonster.com`, `localhost`).
- Multiple passkeys per user (no enforced cap; UI allows naming and
  revoking).
- Single-use recovery codes (10 generated at first enrollment, regenerable).
- DB-backed opaque CLI tokens (`cli_tokens` table), replacing the JWT-in-a-
  file model for new CLI logins.
- RFC 8628 device authorization grant (`/oauth/device/code`,
  `/oauth/token`) plus a `/activate` web page that requires authentication
  and explicit Approve/Deny.
- New gRPC `AuthServ` exposing `Whoami`, `ListTokens`, `RevokeToken`,
  `RevokeCurrentToken`.
- New CLI surface: rewritten `slowmo login` (browser-handoff device-code
  flow), updated `slowmo logout` (revokes server-side), removed
  `slowmo signup`, new `slowmo auth status|list|revoke`.
- Phased removal of passwords: phase 1 keeps password sign-in working so
  existing users can enroll; phase 2 drops the column and code paths.
- Surrounding fixes folded in while we're in the auth code: minimal
  CSRF middleware for web POSTs, `Secure` flag on cookies driven by
  request TLS state.

**Out of scope:**

- Multi-factor authentication beyond passkeys themselves (passkey is
  inherently MFA-equivalent).
- Email-based account recovery (no email field exists on `users`).
- WebAuthn attestation verification (we trust authenticators; we don't
  enforce specific authenticators or AAGUID allowlists).
- OAuth/OIDC for third-party clients. The `/oauth/*` paths use RFC 8628
  error codes for convenience but this is not a generic authorization
  server.
- Multi-instance deployment of the web/gRPC server. Some pieces (in-memory
  WebAuthn session store, in-memory rate limiters) are single-instance
  only and would need to move to the DB or Redis if scaled out.

## Architecture

Two new subsystems share the existing `users` table:

1. **WebAuthn in the web UI.** A new `internal/webauthn` package wraps
   `github.com/go-webauthn/webauthn`. New web routes handle enrollment
   (`/passkeys/register/begin|finish`), sign-in
   (`/passkeys/login/begin|finish`), management (`GET /passkeys`), and
   recovery (`/recover`, `/recovery-codes/*`).

2. **Device code flow for the CLI.** Three new HTTP routes
   (`POST /oauth/device/code`, `POST /oauth/token`,
   `GET|POST /activate`) hang off the existing HTTP mux. The CLI talks to
   `/oauth/*` over plain HTTP; the user approves at `/activate` after a
   regular browser sign-in.

The gRPC API surface is unchanged in shape; the auth interceptor gains a
second branch that distinguishes opaque CLI tokens (prefixed `slm_`) from
JWTs and looks them up in a new `cli_tokens` table. Web cookies remain
JWT-based — they never go through the opaque-token path.

## Data Model

Four new tables in phase 1; one column drop in phase 2.

### `webauthn_credentials`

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
CREATE INDEX ON webauthn_credentials (user_id);
```

`credential_id` is the lookup key during assertion. `sign_count` is
advanced on every successful assertion; if a stored counter is ever
greater than or equal to an asserted counter, that's evidence of cloning
— `cloned_at` is set, the credential is rejected, and the user is forced
through recovery the next time they try to use it.

### `cli_tokens`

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
CREATE INDEX ON cli_tokens (user_id);
```

Token format: `slm_` prefix + 32 random bytes (base32, no padding) ≈ 56
chars total. Tokens are high-entropy and never user-chosen; SHA-256 is
sufficient for storage and lets the auth path stay O(1). The plaintext is
returned to the CLI exactly once (in the `POST /oauth/token` response)
and never persisted server-side. `last_used_at` is updated best-effort
(fire-and-forget goroutine) so it doesn't add latency to the request
path. Revoked rows are kept (not deleted) so users see history in
`auth list` until manual cleanup.

### `recovery_codes`

```sql
CREATE TABLE recovery_codes (
  id          UUID PRIMARY KEY,
  user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  code_hash   BYTEA NOT NULL,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  used_at     TIMESTAMPTZ
);
CREATE INDEX ON recovery_codes (user_id);
```

Code format: 12 chars from a 26-character alphabet (excluding `0`, `O`,
`1`, `I`, `L`), displayed as `XXXX-XXXX-XXXX`, ~57 bits of entropy per
code. Stored as bcrypt because the codes are short enough that a leaked
DB would otherwise be crackable offline. Generated in batches of 10 at
first passkey enrollment and on user-requested regeneration; regeneration
deletes all prior rows for that user.

### `device_codes`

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
CREATE INDEX ON device_codes (user_code);
CREATE INDEX ON device_codes (expires_at);
```

The CLI token plaintext is **not** stored here. When the user approves,
we record `approved_at`, `approved_user_id`, and the token name they
chose. When the CLI's polling request arrives at `/oauth/token`, we
generate the token plaintext, hash it, insert the `cli_tokens` row,
return the plaintext, and delete the `device_codes` row — all in one
transaction.

Cleanup: opportunistic `DELETE FROM device_codes WHERE expires_at < now() - interval '1 hour'`
on every `/oauth/device/code` request. No background job needed at this
scale.

### Phase 2 user-table change

```sql
ALTER TABLE users DROP COLUMN hashed_password;
```

Plus removal of `Password` and `HashedPassword` fields on `auth.User`,
the `hashPassword()` method, and all password-handling code paths.

### Migration numbering

Last existing migration is 18. Phase 1 adds 19–22 (one per new table).
Phase 2 adds 23 (drop password column). Down migrations included for all.

## Web Flows

### WebAuthn configuration

`internal/webauthn/webauthn.go` instantiates one `*webauthn.WebAuthn` at
server start, parameterized by environment via existing viper config:

| Environment | RPID                       | RPOrigins                                |
|-------------|----------------------------|------------------------------------------|
| dev         | `localhost`                | `http://localhost:<port>`                |
| staging     | `staging.slowmonster.com`  | `https://staging.slowmonster.com`        |
| prod        | `slowmonster.com`          | `https://slowmonster.com`                |

`RPDisplayName` is `slowmonster` everywhere.

### Begin/finish session state

WebAuthn ceremonies span two HTTP requests. Approach:

- An in-memory `sync.Map` keyed by random 16-byte session ID, value =
  `*webauthn.SessionData` plus extra context (the credential-name on
  register; the user ID on login if known).
- On `/begin`, generate the session ID, store the data, set a
  `wa_session` cookie (`HttpOnly`, `SameSite=Strict`, `Secure` on TLS
  requests, 5-minute `MaxAge`).
- On `/finish`, look up by cookie value, verify, delete the entry. A
  goroutine sweeps expired entries every minute.

Single-instance only by design. Documented as a constraint to revisit if
the deployment ever scales out.

### Flow A — Registration (enrolling a passkey)

User must already be authenticated (phase 1: password; phase 2: existing
passkey or recovery code).

1. `GET /passkeys` — management page listing credentials, with an "Add
   passkey" form (one input: name).
2. `POST /passkeys/register/begin` — body `{name}`. Server validates
   name, calls `BeginRegistration` with `WithExclusions` listing the
   user's existing credentials, stashes `SessionData + name + user_id`
   keyed by new session ID, sets the cookie, returns options as JSON.
3. Browser JS calls `navigator.credentials.create(options)` and POSTs
   the result to:
4. `POST /passkeys/register/finish` — server reads session ID from
   cookie, calls `FinishRegistration`, on success inserts a row in
   `webauthn_credentials` (with the name we stashed earlier — never
   trusts a name from the finish payload), clears the session entry.
5. Redirect to `/passkeys` with success flash.

If this is the user's first passkey and they have no recovery codes yet,
the redirect lands on `/recovery-codes/setup` instead — generate the 10
codes, show them once, force the user to click "I've saved these" before
continuing.

### Flow B — Sign-in with a passkey

No username needed; discoverable credentials let the OS prompt the user.

1. `GET /login` — template gets a "Sign in with passkey" button
   alongside the existing password form (phase 1) or alone (phase 2).
2. `POST /passkeys/login/begin` — empty body. Server calls `BeginLogin`
   with empty `allowCredentials`, stashes `SessionData`, returns
   options.
3. Browser JS calls `navigator.credentials.get(options)`, POSTs result
   to:
4. `POST /passkeys/login/finish` — server reads session ID, looks up
   the asserted credential by raw ID, calls `FinishLogin`, advances
   `sign_count` (rejects + sets `cloned_at` if asserted counter ≤
   stored), updates `last_used_at`, mints the existing JWT via
   `auth.Login`'s ECDSA signer, sets `slowmo_session` cookie, returns
   `{redirect: "/"}` for the JS to follow.

### Flow C — Recovery code redemption

For users locked out of all their passkeys.

1. `GET /login` — has a "Lost your passkeys?" link.
2. `GET /recover` — form with username + code fields.
3. `POST /recover` — load user, fetch unused `recovery_codes` rows,
   bcrypt-compare against each hash. On match: `UPDATE recovery_codes
   SET used_at = now() WHERE id = ?`, mint a JWT, set the session
   cookie, redirect to `/passkeys` with a banner: "Recovery code used.
   Review your passkeys and CLI tokens, then enroll a new passkey."
   Failed match increments a per-username sliding-window counter (in
   memory): 5 in 15 min returns 429 for an hour.

After redemption, the session is a normal session — no special
"limited mode". The `/passkeys` banner does the nudging.

### Frontend code

Two small JS files in `web/static/`: `passkey-register.js`,
`passkey-login.js` (~40 lines each). Each does: fetch begin endpoint,
base64url-decode buffers in options, call the navigator API,
base64url-encode buffers in the response, fetch finish endpoint, redirect
or surface error. No framework — matches the existing static/ approach.

### Phase 1 vs phase 2 visibility on `/login`

- **Phase 1:** passkey button + password form + banner: "Passwords are
  being phased out — please enroll a passkey."
- **Phase 2:** passkey button + "Lost your passkeys?" link only.

## Device Code Flow

Three new HTTP endpoints + one web page. State lives in `device_codes`.

### `POST /oauth/device/code` (unauthenticated)

Request:

```json
{ "client_name": "system9-mbp" }
```

Server:

1. Opportunistically `DELETE FROM device_codes WHERE expires_at < now() - interval '1 hour'`.
2. Generate `device_code` (`slm_dc_` + 32 random bytes base32).
3. Generate `user_code` (8 chars from unambiguous alphabet, displayed
   `XXXX-XXXX`). Retry on collision.
4. Insert row: `device_code_hash = sha256(device_code)`, `user_code`,
   `client_name`, `expires_at = now() + 10 min`.
5. Return:

```json
{
  "device_code": "slm_dc_...",
  "user_code": "WDJB-MJHT",
  "verification_uri": "https://slowmonster.com/activate",
  "verification_uri_complete": "https://slowmonster.com/activate?code=WDJB-MJHT",
  "expires_in": 600,
  "interval": 5
}
```

`client_name` is the OS hostname suggestion from the CLI — shown to the
user on `/activate` and used as the default token name. Hint, not
authoritative.

### `POST /oauth/token` (unauthenticated, polled by CLI)

Request:

```json
{
  "grant_type": "urn:ietf:params:oauth:grant-type:device_code",
  "device_code": "slm_dc_..."
}
```

Server, all in one transaction:

1. Lookup by `sha256(device_code)`.
2. Not found, or `expires_at < now()` → 400 `{"error": "expired_token"}`.
   Delete expired row.
3. `denied_at IS NOT NULL` → 400 `{"error": "access_denied"}`. Delete
   row.
4. Polled too fast (per-`device_code` last-poll timestamp in `sync.Map`,
   < `interval` seconds ago) → 400 `{"error": "slow_down"}`. Bump the
   server-enforced interval for that device_code by 5s.
5. `approved_at IS NULL` → 400 `{"error": "authorization_pending"}`.
   Update last-poll timestamp.
6. Approved → generate token plaintext (`slm_` + 32 random bytes
   base32), hash with SHA-256, `INSERT INTO cli_tokens (...)`,
   `DELETE FROM device_codes WHERE id = ?`, return:

```json
{ "access_token": "slm_...", "token_type": "bearer" }
```

Error codes match RFC 8628 verbatim.

### `GET|POST /activate` (authenticated via `requireAuth`)

**GET `/activate`** (or `GET /activate?code=WDJB-MJHT`):

- Not authenticated → 302 to `/login?next=/activate?code=...`.
- Authenticated → render activation page with code input (pre-filled if
  `?code=` present).

**POST `/activate`** is two-step via the same handler distinguishing on a
hidden `step` form field:

1. **`step=lookup`** — body has `user_code`. Normalize, lookup. Failure
   counter per `user_code` in memory: 5 failures locks for 1 hour
   (returns generic error, doesn't disclose existence). On success,
   render confirmation step.
2. **`step=decide`** — body has `user_code`, `decision`
   (`approve`/`deny`), `token_name`. Validate CSRF. Re-lookup; bail if
   state changed. On approve: `UPDATE device_codes SET approved_at = now(),
   approved_user_id = ?, approved_token_name = ? WHERE id = ?`. On deny:
   `UPDATE device_codes SET denied_at = now() WHERE id = ?`. Render
   success.

Phishing posture: user must already be authenticated (so a remote
attacker who only knows the `user_code` cannot approve), `client_name`
and `user_code` shown for verification, explicit Approve/Deny click
required.

### Polling timing

- Initial server-mandated interval: 5s.
- `slow_down` bumps the in-memory interval by 5s for that specific
  `device_code` only.
- CLI honors `slow_down` by adding 5s to its sleep. Total wait budget
  ~10 min.

### Cleanup

- Expired device codes: opportunistic on every `/oauth/device/code`
  request.
- Successful redemption: deleted in the `/oauth/token` transaction.
- Denied codes: deleted on the `/oauth/token` poll that returns
  `access_denied`.
- In-memory last-poll map: 15-minute eviction sweep for hygiene.

## CLI Changes

### `slowmo login` (rewritten)

Calls device code flow, never sees a password.

```
$ slowmo login
Visit https://slowmonster.com/activate?code=WDJB-MJHT to log in.
(or enter the code manually at https://slowmonster.com/activate
 — code: WDJB-MJHT)

Opening browser...
Waiting for approval...
Logged in as system9. Token saved to /home/system9/.local/state/slowmo/token.
```

Implementation in `slowmo/auth/devicecode.go`:

1. `POST /oauth/device/code` over HTTP with `{client_name: <hostname>}`.
2. Print `verification_uri_complete` and `verification_uri` + `user_code`.
3. Try `github.com/cli/browser` (best-effort).
4. Poll `POST /oauth/token` every `interval` seconds, honoring
   `slow_down` by adding 5s.
5. Write opaque token to existing token file via `writeToken`. Call new
   `AuthServ.Whoami` for the username, print success.
6. On `expired_token` / `access_denied`: clear message, exit non-zero.

### CLI configuration

One new key: `http_base_url` (e.g. `https://slowmonster.com` in prod,
`http://localhost:8080` in dev). Used only for `/oauth/*`.
`verification_uri{,_complete}` come from the server response.

### `slowmo logout`

Best-effort `AuthServ.RevokeCurrentToken`, then delete file regardless.
On revoke failure, print warning so user knows to follow up via the web.

### `slowmo signup` (removed)

Print "Sign up at https://slowmonster.com/signup". The
`UserServ.CreateUser` RPC stays for the web signup form to call in phase
1; phase 2 web signup ceremony is a TBD (see Open Questions).

### `slowmo auth` subcommands

New gRPC `AuthServ` service:

```protobuf
service AuthServ {
  rpc Whoami(Empty) returns (WhoamiResponse) {}
  rpc ListTokens(Empty) returns (ListTokensResponse) {}
  rpc RevokeToken(RevokeTokenRequest) returns (Empty) {}
  rpc RevokeCurrentToken(Empty) returns (Empty) {}
}

message WhoamiResponse {
  string username = 1;
  string current_token_name = 2;
  int64  current_token_created_at = 3;
  int64  current_token_last_used_at = 4;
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
  string id = 1;
  string name = 2;
}
```

The interceptor stashes the authenticating `cli_tokens.id` in the
request context (alongside `user_id`) when auth succeeds via the
opaque-token path. `Whoami`/`ListTokens` use that to mark the current
token. `RevokeToken` accepts either id or name; rejects ambiguous names.

CLI surface:

```
slowmo auth status                 # Whoami, formatted
slowmo auth list                   # ListTokens, table, current row marked *
slowmo auth revoke <name-or-id>    # RevokeToken; confirms if revoking current
```

### gRPC interceptor: dual-path auth

`internal/auth/interceptor.go` gets one new branch:

```go
const cliTokenPrefix = "slm_"

if strings.HasPrefix(rawToken, cliTokenPrefix) {
    return i.authenticateOpaque(ctx, rawToken)
}
return i.authenticateJWT(ctx, rawToken)
```

`authenticateOpaque`: hash, lookup `cli_tokens`, check
`revoked_at IS NULL`, stash `user_id` and `cli_tokens.id` in context,
fire-and-forget goroutine to update `last_used_at`. Web cookies stay
JWT-only.

## Migration Plan

Four PRs; PRs 1–3 are phase 1, PR 4 is phase 2.

### PR 1 — Foundation: schema + passkey enrollment

Adds migrations 19–22; `internal/webauthn`, `internal/credentials`,
`internal/recovery` packages; passkey enrollment + management routes;
recovery code generation; minimal CSRF middleware; `Secure` cookie flag
fix. No new login path — users still authenticate with username+password
but can now enroll a passkey.

Reversibility: trivial (down migrations + revert).

### PR 2 — Web sign-in via passkey + recovery

Adds `/passkeys/login/{begin,finish}`, `/recover`, JS, login template
update with passkey button + recovery link, sign-count clone detection,
recovery rate limiter. JWT cookie format unchanged. CLI unchanged.
Password login still works.

### PR 3 — Device code flow + CLI rewrite

Adds `/oauth/device/code`, `/oauth/token`, `/activate`;
`internal/devicecodes`, `internal/clitokens`; `AuthServ` gRPC service;
interceptor dual-path branch; rewritten `slowmo login`; new `slowmo auth`
subcommands; removed `slowmo signup`; CLI `http_base_url` config.
Existing JWTs in users' token files keep working (interceptor JWT branch
unchanged).

### PR 4 — Phase 2: drop passwords

Pre-deploy gate (manual SQL):

```sql
SELECT u.id
FROM users u
LEFT JOIN webauthn_credentials c ON c.user_id = u.id
GROUP BY u.id
HAVING count(c.id) = 0;
```

Must return zero rows.

Adds migration 23 (`ALTER TABLE users DROP COLUMN hashed_password`).
Removes the password-handling code in `internal/auth`, `slowmo/auth`,
`web/handlers.go`'s `loginSubmit`, the password input on `login.html`,
the "passwords being phased out" banner, the `SessionServ.Create` RPC
handler and its `noAuth` allowlist entry. Once deployed, users with no
passkey are locked out — the pre-deploy gate is what makes this safe.

## Error Handling

First-class error types per package, mirroring existing patterns
(`ErrCycleDetected`, `ErrUnclosedDescendants`):

- `internal/webauthn`: `ErrSessionNotFound`, `ErrSessionExpired`,
  `ErrCounterRegression`, `ErrCredentialNotOwned`.
- `internal/devicecodes`: `ErrNotFound`, `ErrExpired`,
  `ErrAlreadyApproved`, `ErrAlreadyDenied`, `ErrPolledTooFast`.
- `internal/clitokens`: `ErrTokenNotFound`, `ErrTokenRevoked`.
- `internal/recovery`: `ErrCodeNotFound`, `ErrCodeAlreadyUsed`,
  `ErrTooManyAttempts`.

Handlers map these to HTTP status codes for web/OAuth routes and gRPC
`codes.Unauthenticated`/`codes.PermissionDenied` for the interceptor and
`AuthServ`. The OAuth endpoints return RFC 8628 error strings verbatim.

Logging via `slog` (project standard): structured attributes
(`user_id`, `credential_id`, `cli_token_id`, `event=...`); failed auth
at `Warn`, success at `Info`, clone detection at `Error`. Token
plaintext, recovery codes, and device codes are never logged — only IDs
and hashes.

## Security Posture

- **Sign-count clone detection** on every assertion. Asserted counter ≤
  stored counter → reject + set `cloned_at` + force recovery on next
  attempt.
- **Per-`user_code` lockout** — 5 failed lookups → 1 hour lockout
  (in-memory). Belt-and-suspenders against the slim 38-bit entropy of an
  8-char code.
- **Per-`/recover` lockout** — 5 failed redemptions per username in 15-min
  sliding window → 429 for 1 hour.
- **Polling rate limit** — `slow_down` per RFC 8628 for fast CLI polls.
- **CSRF on all web POSTs** — minimal token-based CSRF middleware folded
  into PR 1. Currently absent in `web/middleware.go`; this is an
  existing gap we're closing while we're in the auth code.
- **`Secure` cookie flag** — driven by `r.TLS != nil` (or config), not
  hardcoded `false`. Folded into PR 1.
- **`slm_` token prefix** — documented as a feature, enabling automated
  leak scanning (Trufflehog, GitHub secret scanning) later if needed.

Phishing exposure on `/activate` is bounded by (1) authenticated session
required to reach the page and (2) explicit Approve/Deny with
`client_name` and `user_code` shown for verification.

## Testing

Unit tests adjacent to source (`*_test.go`); integration tests behind
`-tags integrationTest` per `CLAUDE.md`.

**Unit tests:**

- `internal/webauthn`: in-memory session store TTL, expiry sweep,
  exclusion-list builder.
- `internal/devicecodes`: state machine — happy path approve, deny,
  expire, redeem, slow_down, double-redeem (must error after first).
- `internal/clitokens`: token generation entropy, prefix, hash
  determinism, revoke semantics.
- `internal/recovery`: code format/alphabet, generation count,
  regenerate burns old, redemption marks used, lockout counter.
- `slowmo/auth/devicecode.go`: poll loop with mocked HTTP, slow_down
  handling, `expired_token`, `access_denied`, success → file write.
- Interceptor dual-path branch: JWT path unchanged; opaque-token path
  with valid/revoked/unknown/wrong-prefix tokens.

**Integration tests** (`integrationTest` tag, real DB):

- Full passkey enrollment + assertion happy path using `go-webauthn`'s
  virtual authenticator (no real browser needed).
- Device code flow end-to-end: HTTP `/oauth/device/code` → simulated
  `/activate` approval (call handler directly with authenticated test
  user) → CLI poll → token returned → `cli_tokens` row exists.
- Clone detection: enroll, manually decrement `sign_count`, assert
  again, expect rejection + `cloned_at` set.
- Recovery: generate codes, redeem one, attempt to redeem same code
  again, expect failure.
- AuthServ: list/revoke a token, then attempt to use it, expect
  `Unauthenticated`.

**Manual / browser verification** (per-PR in migration plan):

- Real browser passkey enrollment on macOS Safari (Touch ID) and Chrome
  at minimum.
- `localhost` dev confirmed working before staging deploy; staging
  before prod.
- Real cross-device device code flow: laptop CLI → phone browser
  approval, exercising the "any device" promise.

**Out of scope for our tests:**

- The WebAuthn protocol itself (delegated to `go-webauthn/webauthn`'s
  test suite).
- Browser autofill / OS passkey UI.

## Open Questions

- **Phase 2 web signup ceremony.** `UserServ.CreateUser` is callable
  with username+password in phase 1. Phase 2 needs either (a) removal
  in favor of an admin tool (`cmd/admin add-user`, simple for
  personal-scale) or (b) a web signup that creates a user with no
  password and immediately runs a passkey registration ceremony in the
  same browser session. To resolve before PR 4 ships; not blocking
  PRs 1–3. Working assumption: option (a), to avoid building a flow
  with ~zero anticipated invocations.
