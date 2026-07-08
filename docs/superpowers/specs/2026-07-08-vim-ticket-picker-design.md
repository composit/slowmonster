# Vim ticket picker (fzf)

## Goal

Add a Vim command to `vim/plugin/slowmo.vim` that opens an fzf picker listing
open ticket descriptions and jumps (`:edit`) to the selected ticket's
`ticket.slowmo.yaml`. Bind it to a default, overridable keyboard shortcut.

## Context

- The plugin (`vim/plugin/slowmo.vim`) currently has **no Vim-plugin
  dependencies**: it shells out to `slowmo` and wires autocommands for
  sync-on-save and `gf` navigation.
- On disk, tickets live under a sync root as `<shortID>/ticket.slowmo.yaml`,
  nested to mirror the ticket hierarchy. The sync root also contains
  `.state.json` and `priorities.md`.
- `priorities.md` (written by `sync.writePrioritiesPage` via
  `BuildReorderPage`) is the editable reorder page for **open tickets only**,
  regenerated on every `sync pull` — and auto-sync pulls after every mutating
  `slowmo` command, so it tracks the server closely. Its format is:

  ```
  # Priority 1
  ./aaaaaaaa/bbbbbbbb/ticket.slowmo.yaml: First description
  ./cccccccc/ticket.slowmo.yaml: Second description

  # Priority 2
  ./dddddddd/ticket.slowmo.yaml: Another description

  # Unprioritized
  ./eeeeeeee/ticket.slowmo.yaml: No priority yet
  ```

  Each ticket line is `<data-dir-relative path>: <description>`; section
  headers start with `# Priority ` or are `# Unprioritized`; groups are
  separated by blank lines.

## Approach

Source the picker from `priorities.md` rather than scanning every
`ticket.slowmo.yaml`. It is a single file, already filtered to open tickets,
already carries description + relative path + priority grouping, and matches
the on-disk model the rest of the plugin relies on. The tradeoff — it is only
as fresh as the last pull, so a ticket closed in-editor lingers until the next
sync — is acceptable given auto-sync's cadence.

(Alternative considered: grep `description:`/`closed_at:` out of every
`ticket.slowmo.yaml`. Rejected — fragile yaml-by-grep parsing, slower, and it
re-derives the open set that `priorities.md` already provides.)

## Design

### Command

`:SlowmoTickets` — opens the fzf picker; on accept, `:edit`s the selected
ticket file.

### Sync-root discovery

A helper `s:SlowmoSyncRoot()` resolves the sync root in this order:

1. Walk up from the current buffer's directory (`expand('%:p:h')`) looking for
   a directory containing `priorities.md`. (Use `findfile`/`finddir` with an
   upward range, e.g. `findfile('priorities.md', dir . ';')`.)
2. Fall back to `$XDG_DATA_HOME/slowmo/tickets` if `$XDG_DATA_HOME` is set.
3. Fall back to `~/.local/share/slowmo/tickets`.

Return the directory that actually contains `priorities.md`. If none is found,
the command echoes a clear error (`slowmo: no priorities.md found — run 'slowmo
sync pull' first`) and aborts.

### Picker source

`s:SlowmoTicketEntries(root)` reads `<root>/priorities.md` with `readfile()`
and produces a list of display strings, tracking the current priority section:

- Lines starting with `# Priority N` set the current section label to `PN`.
- `# Unprioritized` sets the label to `U`.
- Blank lines are skipped.
- A ticket line `PATH: DESC` becomes a tab-delimited display string of the
  form `[LABEL] DESC<TAB>PATH`, where:
  - `[LABEL]` is the priority prefix (e.g. `[P1]`, `[U]`) shown to the user.
  - `DESC` is the human-facing description (fuzzy-searchable).
  - `PATH` is the data-dir-relative path, carried in a trailing tab-delimited
    column that is hidden from view.

  Concretely: entries look like
  `"[P1] Fix the thing\t./aaaaaaaa/bbbbbbbb/ticket.slowmo.yaml"`, and fzf is
  given `--delimiter='\t' --with-nth=1` so only the first column
  (`[P1] Fix the thing`) renders while the path column remains available to the
  sink for the jump.

### Selection → jump

The `sink*` callback receives the selected line(s). It splits off the trailing
path column (after the tab), resolves it against `root`
(`fnamemodify(root . '/' . path, ':p')`), and runs `execute 'edit'
fnameescape(fullpath)`.

### fzf integration

```vim
function! s:SlowmoTickets() abort
  if !exists('*fzf#run')
    echohl WarningMsg | echo 'slowmo: fzf.vim is required for :SlowmoTickets' | echohl None
    return
  endif
  " ... resolve root, build entries, abort with message if empty ...
  call fzf#run(fzf#wrap('slowmo-tickets', {
        \ 'source':  l:entries,
        \ 'sink*':   function('s:SlowmoTicketSink', [l:root]),
        \ 'options': ['--delimiter', "\t", '--with-nth', '1',
        \             '--prompt', 'Ticket> '],
        \ }))
endfunction
```

Using `fzf#wrap` means the picker honors the user's `g:fzf_layout`. The sink is
a named function partial so the resolved `root` is available when translating
the selected relative path to an absolute one.

### Command & keybinding

```vim
command! SlowmoTickets call s:SlowmoTickets()

nnoremap <silent> <Plug>(SlowmoTickets) :SlowmoTickets<CR>

if !get(g:, 'slowmo_no_mappings', 0) && !hasmapto('<Plug>(SlowmoTickets)', 'n')
  nmap <leader>st <Plug>(SlowmoTickets)
endif
```

- `<Plug>(SlowmoTickets)` is the stable mapping target for users who want a
  custom key.
- Default `<leader>st` ("slowmo ticket") is installed only when the user has
  not already mapped `<Plug>(SlowmoTickets)` and has not set
  `g:slowmo_no_mappings`.
- The mapping is global (invokable from any buffer), consistent with the
  picker's cross-ticket navigation purpose.

## Error handling

- fzf.vim absent → warning, no-op.
- No sync root / `priorities.md` → warning telling the user to `slowmo sync
  pull`, no-op.
- `priorities.md` present but contains no ticket lines (only headers/blank) →
  message "slowmo: no open tickets" and no-op.

## Testing

The plugin is pure Vimscript with no existing test harness. Verification is
manual:

1. With a populated sync dir, open a ticket file, run `:SlowmoTickets`, confirm
   the picker lists open tickets prefixed by `[P1]`/`[U]` etc., select one, and
   confirm the correct `ticket.slowmo.yaml` opens.
2. Confirm `<leader>st` triggers the same picker.
3. In a directory with no `priorities.md`, confirm the friendly error.
4. With fzf.vim not loaded, confirm the friendly error.

Where feasible, add a short note to the plugin header comment documenting the
new command, the `<Plug>` mapping, `g:slowmo_no_mappings`, and the fzf.vim
requirement.

## Out of scope

- No new `slowmo` Go subcommand; the feature is entirely Vimscript reading an
  existing on-disk file.
- No live server query; freshness comes from the existing sync/auto-sync flow.
- Closed-ticket browsing.
