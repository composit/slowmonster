# Auto-`sync pull` after login

## Summary

After `slowmo login` succeeds, the CLI automatically runs a full `sync.Pull`
so the local filesystem mirror reflects the server — but only when the user
has already opted into the filesystem sync workflow. A pull failure is a
warning, never a login failure.

## Requirements

1. On a **successful** login, run `sync.Pull(app.Client, app.UI.Location(), syncDir)`.
2. Run it for **both** login flows: the default device-code (browser handoff)
   flow and the legacy `--password` flow.
3. Gate the pull on the sync dir already being initialized
   (`sync.IsInitialized(syncDir)` — i.e. `.state.json` exists). Users who have
   never run `slowmo sync pull` are left untouched; login does **not** create
   or initialize a sync dir.
4. On pull failure, print a warning and let `slowmo login` exit 0. The token is
   already written and auth genuinely succeeded; a sync hiccup must not mask it.
5. On a **failed** login, do not attempt a pull.

## Design

### Where the pull runs

The post-login pull lives in `slowmo/cmd/login.go`'s `RunE`, executed after a
successful login and before returning `nil`. It does **not** live in the `auth`
package: `auth` stays focused on authentication and token writing and gains no
dependency on `slowmo/sync`. Sync is a CLI-layer concern.

### Reusing the existing auto-sync core

`cmd/autosync.go` already implements "pull if initialized, warn on failure" for
ticket-mutating commands. Extract that core into a small shared helper so login
reuses it rather than duplicating the initialized-check + warn logic:

```go
// pullIfInitialized runs a full sync pull when the local sync directory has
// already been initialized, reporting any failure as a warning (never an
// error). It is a no-op when the sync dir is uninitialized.
func pullIfInitialized(app *App, syncDir, warnLabel string) {
    initialized, err := slowmosync.IsInitialized(syncDir)
    if err != nil {
        app.UI.Displayln("warning: could not check sync state:", err)
        return
    }
    if !initialized {
        return
    }
    if err := slowmosync.Pull(app.Client, app.UI.Location(), syncDir); err != nil {
        app.UI.Displayln("warning: "+warnLabel+" failed:", err)
    }
}
```

- `autoSync` keeps its `mutatesTicketsAnnotation` gate, then delegates to
  `pullIfInitialized(app, syncDir, "auto-sync")`.
- Login calls `pullIfInitialized(app, viper.GetString("sync_dir"), "post-login sync")`.

The distinct `warnLabel` makes the source of a warning clear
(`warning: post-login sync failed:` vs `warning: auto-sync failed:`).

### login.go control flow

```go
RunE: func(cmd *cobra.Command, _ []string) error {
    app := appFromCmd(cmd)

    if err := doLogin(...); err != nil { // existing password / device-code branches
        return err
    }

    pullIfInitialized(app, viper.GetString("sync_dir"), "post-login sync")
    return nil
},
```

## Correctness notes (verified against current code)

- The client reads the auth token **per-request from the token file**
  (`client/session.go` `setRequestMetadata`, ~line 177). Both login flows write
  that file before returning (`auth/login.go` `writeToken`; `auth/devicecode.go`
  `processPollResult`), so a `sync.Pull` in the same process picks up the fresh
  token with no client/connection reload.
- The `login` command is **not** marked `withTicketSync`, so the existing
  `PersistentPostRunE → autoSync` path is a no-op for it. There is no risk of a
  double pull.
- `sync.Pull` is a plain exported function (`sync/pull.go`) with no cobra
  coupling; `app.Client` (`*client.Session`) satisfies its `PullClient`
  interface.

## Testing

Unit-test the extracted `pullIfInitialized` helper (mirroring
`cmd/autosync_test.go`), using a fake client and a temp sync dir:

1. **Initialized** dir → `Pull` is invoked.
2. **Uninitialized** dir → `Pull` is not invoked (no-op).
3. **Pull returns an error** → swallowed as a warning; helper returns normally
   (no panic, no propagated error).

The device-code/browser handoff path itself remains untested (network + browser
interaction), matching the current test boundary. Existing `autosync_test.go`
behavior must remain green after the refactor.

## Out of scope

- Initializing a sync dir on login for users who never opted in.
- Any change to `sync push`, the TUI, or the device-code protocol.
- Retrying or backing off failed pulls.
