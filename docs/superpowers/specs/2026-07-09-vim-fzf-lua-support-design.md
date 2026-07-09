# fzf-lua support for the ticket picker

## Goal

Extend the `:SlowmoTickets` picker (in `vim/plugin/slowmo.vim`) to work with
[fzf-lua](https://github.com/ibhagwan/fzf-lua) in addition to the existing
[fzf.vim](https://github.com/junegunn/fzf.vim) backend, auto-selecting a
backend with a user override.

## Context

The current picker (merged on `main`) is a single backend:

- `s:SlowmoSyncRoot()` resolves the sync-root dir containing `priorities.md`.
- `s:SlowmoTicketEntries(root)` parses `priorities.md` into fzf display lines of
  the form `"[LABEL] DESC\t<relative/path>"` (label = `[P1]`/`[U]`/…). The path
  rides in a hidden trailing tab-delimited column.
- `s:SlowmoTicketSink(root, lines)` splits the selected line on the tab and
  `:edit`s `root/<path>`.
- `s:SlowmoTickets()` guards on fzf.vim presence
  (`globpath(&runtimepath, 'autoload/fzf.vim')`), then sync root, then non-empty
  entries, then calls `fzf#run(fzf#wrap('slowmo-tickets', {source, sink*,
  options}))` with `--delimiter '\t' --with-nth 1`.

fzf-lua is a **Neovim-only** Lua plugin. Its equivalent entry point is
`require('fzf-lua').fzf_exec(contents, opts)`, where `opts.fzf_opts` carries raw
fzf flags and `opts.actions.default` is a Lua callback that receives the
selected line(s).

## Design

### Backend resolution

`g:slowmo_picker` (default `'auto'`) selects the backend. New helper
`s:SlowmoResolvePicker()` returns `'fzf-lua'`, `'fzf.vim'`, or `''` (none):

- `'auto'` → `'fzf-lua'` if available, else `'fzf.vim'` if available, else `''`.
- `'fzf-lua'` → `'fzf-lua'` if available, else `''`.
- `'fzf.vim'` → `'fzf.vim'` if available, else `''`.

Detection helpers:

- `s:HasFzfVim()` → `!empty(globpath(&runtimepath, 'autoload/fzf.vim'))`
  (unchanged detection logic).
- `s:HasFzfLua()` → `has('nvim') && luaeval("(pcall(require, 'fzf-lua'))")`.
  fzf-lua only works under Neovim; `pcall(require, ...)` both detects and loads
  the module, and the surrounding parens truncate `pcall`'s multiple returns to
  its boolean `ok`. Returns 0 under plain Vim without calling `luaeval`.

### Dispatch

`s:SlowmoTickets()` becomes:

1. `let l:picker = s:SlowmoResolvePicker()`. If `''`, warn (see Error handling)
   and return.
2. Resolve sync root; if `''`, warn and return (unchanged).
3. Build entries; if empty, warn "no open tickets" and return (unchanged).
4. Dispatch: `if l:picker ==# 'fzf-lua' | call s:SlowmoTicketsFzfLua(l:root,
   l:entries) | else | call s:SlowmoTicketsFzfVim(l:root, l:entries) | endif`.

`s:SlowmoTicketsFzfVim(root, entries)` holds the current `fzf#run(fzf#wrap(...))`
call, with its `sink*` changed to `function('slowmo#sink', [root])` (see below).

### Shared jump (autoload)

The jump logic moves from the script-local `s:SlowmoTicketSink` into an
**autoload** function so it is callable from Lua (script-local functions are
not reachable via `vim.fn`; autoload functions are):

`vim/autoload/slowmo.vim`:

```vim
" slowmo#sink jumps to the ticket named by the selected picker line(s). The
" selection's last tab-delimited column is the data-dir-relative path, resolved
" against the sync root and opened. Shared by the fzf.vim sink and the fzf-lua
" action.
function! slowmo#sink(root, lines) abort
  if empty(a:lines)
    return
  endif
  let l:parts = split(a:lines[-1], "\t")
  if len(l:parts) < 2
    return
  endif
  let l:full = fnamemodify(a:root . '/' . l:parts[-1], ':p')
  execute 'edit' fnameescape(l:full)
endfunction
```

The fzf.vim invoker uses `'sink*': function('slowmo#sink', [a:root])`.

### fzf-lua invoker

`s:SlowmoTicketsFzfLua(root, entries)` calls a small Lua module:

```vim
function! s:SlowmoTicketsFzfLua(root, entries) abort
  call luaeval('require("slowmo.picker").pick(_A)', {
        \ 'root': a:root,
        \ 'entries': a:entries,
        \ 'prompt': 'Ticket> ',
        \ })
endfunction
```

`vim/lua/slowmo/picker.lua`:

```lua
local M = {}

-- pick launches fzf-lua over the given entries. Entries are
-- "[LABEL] DESC<TAB>relpath"; --with-nth 1 shows only the description column
-- while the hidden path column rides along for the sink. On accept, the
-- default action delegates to the shared Vimscript sink slowmo#sink.
function M.pick(a)
  require('fzf-lua').fzf_exec(a.entries, {
    prompt = a.prompt,
    fzf_opts = { ['--delimiter'] = '\t', ['--with-nth'] = '1' },
    actions = {
      ['default'] = function(selected)
        if selected and #selected > 0 then
          vim.fn['slowmo#sink'](a.root, selected)
        end
      end,
    },
  })
end

return M
```

Users install the plugin by adding the `vim/` directory to `runtimepath`, so
`vim/lua/slowmo/picker.lua` is requirable as `require('slowmo.picker')` and
`vim/autoload/slowmo.vim` autoloads `slowmo#sink`.

### Error handling

- No backend available (`s:SlowmoResolvePicker()` == `''`):
  - `g:slowmo_picker` == `'auto'` → `slowmo: fzf-lua or fzf.vim is required for
    :SlowmoTickets`.
  - Forced `'fzf-lua'` under Neovim, not installed → `slowmo:
    g:slowmo_picker='fzf-lua' but fzf-lua is not available`.
  - Forced `'fzf-lua'` under plain Vim → `slowmo: g:slowmo_picker='fzf-lua'
    requires Neovim`.
  - Forced `'fzf.vim'`, not installed → `slowmo: g:slowmo_picker='fzf.vim' but
    fzf.vim is not available`.

  All via `echohl WarningMsg | echomsg … | echohl None` then early return. The
  specific message is chosen inside `s:SlowmoTickets` (when the resolved picker
  is `''`) by inspecting `g:slowmo_picker` and `has('nvim')` — the resolver
  itself just returns `''`.
- Sync-root and empty-ticket guards unchanged.

### Header docs

Extend the plugin header comment to document `g:slowmo_picker`
(`'auto'`/`'fzf-lua'`/`'fzf.vim'`, default `'auto'`) and that fzf-lua requires
Neovim, alongside the existing command/mapping docs.

## File structure

- `vim/plugin/slowmo.vim` — modify: add `s:HasFzfVim`, `s:HasFzfLua`,
  `s:SlowmoResolvePicker`, `s:SlowmoTicketsFzfVim`, `s:SlowmoTicketsFzfLua`;
  rewrite `s:SlowmoTickets` dispatch; remove `s:SlowmoTicketSink`; update docs.
- `vim/autoload/slowmo.vim` — create: `slowmo#sink(root, lines)`.
- `vim/lua/slowmo/picker.lua` — create: fzf-lua invoker.

## Testing

fzf-lua is Neovim-only, so tests span two engines.

### Vim (existing harness, extended)

The current tests already cover the fzf.vim path via a stub `autoload/fzf.vim`
(captures the run spec into `g:captured`). Adjustments:

- The sink now autoloads from `vim/autoload/slowmo.vim`, so the test
  runtimepath must include the **plugin root** (`vim/`), not just `vim/test/`.
  A fixtures helper prepends both.
- `test_picker.vim` continues to assert the entry list and drive
  `g:captured['sink*']` to verify the jump (now routed through `slowmo#sink`).
- Resolution reachable in Vim: with `has('nvim') == 0` and a stub fzf.vim
  present, `'auto'` resolves to `'fzf.vim'`; forcing `g:slowmo_picker='fzf-lua'`
  yields the "requires Neovim" warning and does not launch anything.
- The "no backend" test (formerly `test_no_fzf.vim`): with neither stub on the
  runtimepath, `:SlowmoTickets` warns "fzf-lua or fzf.vim is required".

### Neovim (new harness)

A stub Lua module `vim/test/lua/fzf-lua.lua` captures `fzf_exec`'s arguments and
immediately fires `opts.actions.default` with a test-provided selection
(`vim.g.slowmo_test_selection`), so a test can assert both the entries passed to
fzf-lua and the resulting jump. New `vim/test/test_fzflua.vim` (run under
`nvim`) covers:

- `'auto'` resolves to `'fzf-lua'` and passes the expected entry list to
  `fzf_exec` (asserted via `luaeval` on the stub's captured contents).
- The stub firing `default` with a selected line drives `slowmo#sink` and opens
  the correct `ticket.slowmo.yaml`.
- `g:slowmo_picker='fzf.vim'` under Neovim (with the fzf.vim stub present)
  routes to the fzf.vim backend instead (captured via `g:captured`).

### Runner

`vim/test/run.sh` runs the Vim suite, then—if `nvim` is on `PATH`—the Neovim
suite; otherwise it prints a notice that the fzf-lua tests were skipped. Both
engines use the headless `-es`/`-S` invocation with `cquit!`-on-failure.

Verification for this change will provision `nvim` the same no-root way `vim`
was provisioned (`apk fetch neovim`) so the fzf-lua suite actually runs.

## Out of scope

- No change to the entry format, sync-root discovery, mappings, or the
  `sync_dir`-override gap.
- No fzf-lua-specific UI customization (previews, custom keymaps) beyond the
  prompt and the delimiter/with-nth display already used.
