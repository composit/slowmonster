# MCP server for slowmonster — design

Status: draft for review
Date: 2026-06-03
Branch: `mcp-server`

## Goal

Let users drive slowmonster from natural-language prompts to an AI by exposing a Model Context Protocol (MCP) server over the slowmonster gRPC API. The motivating example: *"add 4 hours to the 'exercise' ticket starting at 8 this morning"* should resolve to a `Time` row created on the correct ticket with the right start/end.

v1 covers full CRUD over tickets, times, and amounts. Reports and invoices are out of scope.

## 1. Architecture overview

Two binaries: one new (the MCP server), one extended (the existing slowmonster server, which gains an OAuth 2.1 Authorization Server).

```
                ┌─────────────────────────┐
   AI client ──▶│  cmd/mcp (NEW)          │
   (Claude, …)  │  MCP Streamable HTTP    │──┐
                │  Resource Server (OAuth)│  │  gRPC, JWT in "token" metadata
                │  Calls slowmo/client    │  │  (verbatim forward of OAuth token)
                └────────────┬────────────┘  │
                             │ OAuth         │
                             │ token verify  │
                             ▼               │
                ┌─────────────────────────┐  │
                │  cmd/server (EXTENDED)  │  │
                │  ┌───────────────────┐  │  │
                │  │ HTTP web (today)  │  │  │
                │  ├───────────────────┤  │  │
                │  │ OAuth 2.1 AS (NEW)│  │  │
                │  │   /.well-known/…  │◀─┘  │
                │  │   /oauth/authorize│     │
                │  │   /oauth/token    │     │
                │  │   /oauth/register │     │
                │  │   /oauth/jwks     │     │
                │  ├───────────────────┤     │
                │  │ gRPC API (today)  │◀────┘
                │  └───────────────────┘
                └─────────────────────────┘
```

Key invariants:

- The **same ECDSA P-521 key** signs gRPC JWTs *and* OAuth access tokens. They are the same token format; the gRPC interceptor does not care which endpoint minted a given token.
- `cmd/mcp` is a stateless proxy: validate the incoming bearer, forward it verbatim to gRPC, translate gRPC errors into MCP errors.
- The OAuth login + consent UI lives in `cmd/server`'s existing web frontend and reuses its cookie/JWT login flow.

## 2. OAuth 2.1 Authorization Server in `cmd/server`

MCP's auth spec (rev 2025-06-18) requires OAuth 2.1 with PKCE plus discovery documents on both the AS and the Resource Server, and recommends Dynamic Client Registration.

### 2.1 New HTTP endpoints on `cmd/server`

| Endpoint | Purpose |
|---|---|
| `GET /.well-known/oauth-authorization-server` | AS Metadata (RFC 8414) |
| `GET /oauth/authorize` | Code flow start; if no auth cookie, redirect into existing login; render consent screen |
| `POST /oauth/token` | Code → access+refresh, and refresh → access. PKCE required (S256 only). |
| `POST /oauth/register` | Dynamic Client Registration (RFC 7591) |
| `GET /oauth/jwks` | JWKS containing the existing ECDSA P-521 public key |

### 2.2 Token shape

OAuth access tokens are the existing slowmonster JWT (ES512), with three claim additions:

```jsonc
{
  "iss": "https://slowmonster.example/",   // new
  "sub": "<user_id uuid>",                 // new, mirrors user_id
  "aud": "https://mcp.example/",           // new, resource indicator
  "scope": "slowmo.read slowmo.write",     // new
  "user_id": "<user_id uuid>",             // existing, gRPC interceptor keeps using this
  "iat": ...,
  "exp": ...
}
```

The gRPC interceptor needs no change — it continues to read `user_id`. The MCP server validates `iss`, `aud`, `exp`, and (per tool) `scope`.

Refresh tokens are opaque random strings stored server-side, rotated on use.

### 2.3 Scopes for v1

Two:

- `slowmo.read` — list/get tools
- `slowmo.write` — create/update/delete tools

Enforced *only* in the MCP server for v1. The gRPC interceptor continues to accept any valid JWT, which keeps the slowmo CLI working unchanged. Adding gRPC-side scope checks is a follow-up.

### 2.4 New persistence

Migrations under `internal/migrations/`:

- `oauth_clients(id, client_id, client_secret_hash NULLABLE, name, redirect_uris[], created_at, …)` — registered clients; public clients allowed (secret optional)
- `oauth_authz_codes(code_hash, client_id, user_id, redirect_uri, code_challenge, scope, resource, expires_at)` — single-use, ~10 min TTL
- `oauth_refresh_tokens(token_hash, client_id, user_id, scope, resource, expires_at, rotated_at)` — rotating
- `oauth_grants(user_id, client_id, scope, granted_at)` — remembered consent; `(user_id, client_id)` unique. Subsequent authorize calls at same-or-narrower scope auto-approve.

### 2.5 Where the code lives

- `internal/oauth/` — new domain package (discovery doc generation, PKCE verification, code/refresh issuance, sentinel errors)
- `web/oauth.go` + `web/templates/oauth_consent.html` — handlers + consent UI
- `web/server.go` — registers the new routes; uses the existing `requireAuth` for `/oauth/authorize`
- `internal/migrations/000X_oauth_*.{up,down}.sql` — schema
- `internal/auth/login.go` — split: keep `MintSession` for slowmo, add `MintOAuthAccess(userID, scope, audience)` next to it

### 2.6 Consent UI

A single HTML page that says "Application *<client name>* wants to access your slowmonster account with scopes: <scopes>" and an Allow/Deny pair. Approve writes back an authorization code and 302s to the client's `redirect_uri`. On first grant we persist a row keyed by `(user_id, client_id, scope)` so subsequent authorizations from that client at the same-or-narrower scope auto-approve.

### 2.7 Out of scope for OAuth v1

- `/oauth/revoke`
- `/oauth/introspect`
- Refresh token reuse detection beyond rotation
- End-user "manage authorized apps" UI

All of these add cleanly later.

## 3. MCP server (`cmd/mcp`)

A small Go binary. Stateless, horizontally trivial, reuses `slowmo/client` for the actual gRPC work.

### 3.1 Library

`github.com/modelcontextprotocol/go-sdk` (the official Go SDK). It implements Streamable HTTP transport, tool registration with JSON Schema input/output, and the Streamable HTTP auth conventions. Fallback if it is not usable enough at implementation time is `github.com/mark3labs/mcp-go`. The library choice is finalized during the writing-plans step; both have the same shape.

### 3.2 Layout

```
cmd/mcp/main.go            # flags/env, wiring, graceful shutdown
internal/mcpserver/
  server.go                # HTTP + MCP transport, JWKS cache, middleware
  auth.go                  # OAuth token validation: JWKS fetch, iss/aud/exp/scope
  resource_meta.go         # serves /.well-known/oauth-protected-resource
  ctx.go                   # per-request gRPC session, userID, scopes
  tools/
    tickets.go             # ticket CRUD tools
    times.go               # time CRUD tools
    amounts.go             # amount CRUD tools
    user.go                # get_current_user tool
    register.go            # one function that registers all tools on the server
  errors.go                # gRPC status → MCP error mapping
```

### 3.3 Request flow (one tool call)

1. AI client opens MCP Streamable HTTP connection with `Authorization: Bearer <token>` and the MCP `MCP-Protocol-Version` / `Mcp-Session-Id` headers.
2. `auth.go` validates the bearer against JWKS (cached, refreshed on `kid` miss). Rejects with `WWW-Authenticate: Bearer error="invalid_token", resource_metadata="https://mcp.example/.well-known/oauth-protected-resource"` so the client can discover the AS and re-auth.
3. For each tool invocation the handler:
   - Pulls the user ID and scopes from the validated token.
   - Builds a per-request `client.Session` whose `setRequestMetadata` injects the same bearer token into the `token` gRPC metadata — no token re-minting. A single long-lived `grpc.ClientConn` is shared by the process; only the auth context is per-request.
   - Calls the relevant gRPC method, translates errors.

### 3.4 Token forwarding detail

The existing `client.Session` reads its token from a file. For MCP we need an in-memory equivalent. Smallest sane change: add a `TokenProvider func() (string, error)` field on `Session` and use it instead of `os.ReadFile` when set. The CLI keeps its file-backed behavior unchanged.

### 3.5 Configuration

`SLOWMCP_*` env, Viper, mirroring the existing `SLOWMOSRV_*`:

| Var | Purpose |
|---|---|
| `SLOWMCP_LISTEN` | bind addr, default `:9090` |
| `SLOWMCP_PUBLIC_URL` | external URL — used in resource metadata + `aud` validation |
| `SLOWMCP_AS_ISSUER` | OAuth AS issuer URL (e.g., `https://slowmonster.example/`) |
| `SLOWMCP_GRPC_HOST` / `SLOWMCP_GRPC_PORT` | upstream gRPC API |
| `SLOWMCP_GRPC_SKIP_TLS` | dev knob |
| `SLOWMCP_TLS_CERT` / `SLOWMCP_TLS_KEY` | optional terminate-here TLS |

### 3.6 Discovery doc

`cmd/mcp` serves `GET /.well-known/oauth-protected-resource` returning:

```json
{
  "resource": "https://mcp.example/",
  "authorization_servers": ["https://slowmonster.example/"],
  "scopes_supported": ["slowmo.read", "slowmo.write"],
  "bearer_methods_supported": ["header"]
}
```

### 3.7 Logging

`slog` with the existing context handler; every request log carries `request_id` (generated if missing), `user_id` (after auth), tool name, and outcome.

### 3.8 Graceful shutdown

`http.Server.Shutdown` driven by `signal.NotifyContext`; pending tool calls get the shutdown deadline.

## 4. Tool catalog

Annotation key: `R` = `readOnlyHint`, `D` = `destructiveHint`, `I` = `idempotentHint`. The AI client uses these to decide whether to confirm with the user. The MCP server does not enforce server-side confirmation.

### 4.1 User

| Tool | Hints | Purpose |
|---|---|---|
| `get_current_user` | R | Returns `{user_id, timezone, locale}`. AI calls this once at session start to resolve relative times like "8 this morning" against the user's timezone. |

### 4.2 Tickets

| Tool | Hints | Purpose |
|---|---|---|
| `list_tickets` | R | All tickets for the user. Optional input `{include_completed?: bool, include_closed?: bool}`; defaults to open + uncompleted. |
| `find_tickets` | R | `{query: string, limit?: int}` — server-side case-insensitive substring match on `description` + `notes`. Saves the AI from pulling the full list. |
| `get_ticket` | R | `{id: string}` → full Ticket. |
| `create_ticket` | — | `{description, parent_id?, priority?, days_in_week?, start_time?, due_date?, notes?, recurrence_count?, recurrence_unit?, start_time_anchor?, due_date_anchor?}` → Ticket. |
| `update_ticket` | — | Same shape as `create_ticket` plus `id`; only present fields are updated (the MCP server fetches, merges, and sends a fully-populated Ticket to gRPC). |
| `close_ticket` | I | `{id}` — sets `closed_at = now`. Distinct from delete so the AI cannot conflate "I'm done with this" with "destroy it". |
| `complete_ticket` | I | `{id}` — sets `completed_at = now`. |
| `reorder_tickets` | I | `{orders: [{ticket_id, priority, order}], clear_ids?: [string]}` — mirrors `ReorderTickets` exactly. |
| `delete_ticket` | D | `{id}`. **Known limitation:** the upstream gRPC `DeleteTicket` handler is unimplemented today; the tool returns `unimplemented` with a message naming the upstream RPC until that lands. |

### 4.3 Times

| Tool | Hints | Purpose |
|---|---|---|
| `list_times` | R | `{ticket_ids?: [string], started_after?: ts, started_before?: ts, omit_ended?: bool}` → stream materialized into array. |
| `get_time` | R | `{id}` → Time. Implemented via list + filter (no `GetTime` RPC today); fine given typical volumes. |
| `create_time` | — | `{ticket_id, started_at, ended_at?, description?}`. **This is the tool from the motivating example.** Timestamps are RFC 3339; MCP server converts to UnixNano at the gRPC boundary. Omitting `ended_at` creates an open interval (matches the `start` CLI behavior). |
| `update_time` | — | `{id, ticket_id?, started_at?, ended_at?, description?}` — partial. |
| `delete_time` | D | `{id}`. |

### 4.4 Amounts

| Tool | Hints | Purpose |
|---|---|---|
| `list_amounts` | R | `{ticket_ids?, amounted_after?, amounted_before?}`. |
| `get_amount` | R | `{id}` → Amount. List-and-filter, same as `get_time`. |
| `create_amount` | — | `{ticket_id, amount: float, amounted_at?: ts, description?}`. `amounted_at` defaults to now. |
| `update_amount` | — | `{id, ticket_id?, amount?, amounted_at?, description?}` — partial. |
| `delete_amount` | D | `{id}`. |

### 4.5 Conventions across all tools

- **Timestamps.** All inputs/outputs use RFC 3339 with explicit offset. MCP server converts to/from `int64` UnixNano at the gRPC boundary.
- **IDs.** UUID strings, exactly as gRPC uses them.
- **Output schemas.** Every tool has a declared `outputSchema` matching the proto shape. Generated once at startup from the proto types via a small reflection helper, not hand-written.
- **Scopes.** `R` tools require `slowmo.read`. Non-`R` tools require `slowmo.write`.

## 5. Example walkthrough

*"add 4 hours to the 'exercise' ticket starting at 8 this morning"*:

1. AI client (already authenticated; bearer in hand) calls `get_current_user` → `{user_id, timezone: "America/New_York"}`.
2. AI resolves "8 this morning" against `America/New_York` on 2026-06-03 → `2026-06-03T08:00:00-04:00`, and "+4 hours" → `2026-06-03T12:00:00-04:00`.
3. AI calls `find_tickets {query: "exercise", limit: 5}` → MCP `list_tickets` + substring filter → one match `{id: "abc-…", description: "exercise"}`.
4. AI calls `create_time {ticket_id: "abc-…", started_at: "2026-06-03T08:00:00-04:00", ended_at: "2026-06-03T12:00:00-04:00"}`.
5. MCP handler: validate bearer → build per-request `client.Session` whose token provider returns the bearer → `CreateTime` over gRPC → translate response → tool returns the new `Time` JSON.

If the AI says "add 4 hours of exercise" with no time qualifier, step 4 still works — `started_at: now`, `ended_at: now+4h`. If "exercise" matches multiple tickets, the AI gets the list back and asks the user which.

## 6. Error handling

Beyond the per-tool error mapping in §4.5:

- **gRPC `NotFound`** → MCP tool error `not_found`
- **gRPC `InvalidArgument`** → MCP tool error `invalid_input`
- **gRPC `Unauthenticated` / `PermissionDenied`** → HTTP 401 / 403 at the MCP transport (forcing the client to re-auth)
- Everything else → MCP tool error `internal`

Error mapping lives in `internal/mcpserver/errors.go`.

**No silent retries.** Idempotency on the gRPC API is not formally guaranteed (creating a Time twice creates two rows). Retries belong to the human via the AI client.

For unimplemented upstream RPCs (`delete_ticket` today), the tool returns `unimplemented` with a message naming the upstream RPC.

## 7. Testing

- **Unit:** OAuth code/refresh flows, PKCE verification, scope mapping, JWT issuance with new claims, JWKS handler. In `internal/oauth/` and `internal/auth/`.
- **Unit:** MCP token validation (good/bad iss/aud/exp/scope, JWKS cache eviction), error mapping, timestamp conversion. In `internal/mcpserver/`.
- **Unit per tool:** input schema validation, gRPC call shape, output shape. A fake `client.Session` interface so tools do not need a live server.
- **Integration (`-tags integrationTest`):** spin up the real `cmd/server` (Postgres + migrate + server, the way `just dev` already does it) and `cmd/mcp` in-process, drive the MCP HTTP transport from a small Go test client that runs an OAuth code flow and then calls each tool. One golden-path test per resource (ticket / time / amount CRUD round-trip), plus one auth-failure test (missing / expired / wrong-`aud`).
- **Manual:** wire the deployed MCP server into Claude Desktop or Claude Code and run the motivating example end-to-end before declaring v1 done.

## 8. Out of scope for v1

Named explicitly so they do not get scope-crept in:

- `cmd/server`'s gRPC `DeleteTicket` implementation. The MCP tool exposes it but returns `unimplemented` until the upstream lands.
- gRPC-side scope enforcement. MCP enforces; gRPC continues to accept any valid JWT.
- OAuth token revocation / introspection endpoints.
- End-user "manage authorized apps" UI.
- MCP resources (`resources/list`, `resources/read`). Tools-only v1.
- Reports / invoices CRUD via MCP.
- Notes-only convenience tools (`append_note` etc.). `update_ticket` covers it.
- Anything multi-tenant beyond what slowmonster already does (single user per JWT).
