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
