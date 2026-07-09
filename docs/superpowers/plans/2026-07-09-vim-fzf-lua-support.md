# fzf-lua Support Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make the `:SlowmoTickets` picker work with fzf-lua (Neovim) in addition to fzf.vim, auto-selecting the backend with a `g:slowmo_picker` override.

**Architecture:** Refactor the single fzf.vim call into a backend-agnostic flow: resolve a backend (`s:SlowmoResolvePicker`), then dispatch to `s:SlowmoTicketsFzfVim` or `s:SlowmoTicketsFzfLua`. The jump logic moves to an autoload function `slowmo#sink` so it is reachable from both the fzf.vim `sink*` and a Lua action. fzf-lua is driven by a small Lua module `vim/lua/slowmo/picker.lua`.

**Tech Stack:** Vimscript, Lua (Neovim), fzf.vim, fzf-lua. Tests are headless Vim + headless Neovim with both backends stubbed.

---

## Environment / running tests

Vim and Neovim are not installed system-wide on this Alpine host; they are provisioned into the session scratchpad (see the `provision-vim-without-root` memory). Both are exposed as `vim` and `nvim` wrappers on a scratchpad `bin/` directory. All verification commands below are:

```
PATH="<scratchpad>/bin:$PATH" ./vim/test/run.sh
```

`run.sh` runs the Vim suite always and the Neovim suite only if `nvim` is on `PATH`. To iterate on a single file:

```
PATH="<scratchpad>/bin:$PATH" vim  -N -u NONE -i NONE -n -es -S vim/test/<file>.vim && echo OK
PATH="<scratchpad>/bin:$PATH" nvim --headless -u NONE -i NONE -n -es -S vim/test/<file>.vim && echo OK
```

Note: `nvim` does **not** accept `-N` (it is always nocompatible); the Vim flag set includes `-N`, the Neovim set does not.

In `-es` mode these builds suppress `echomsg` to the terminal, so a failing assertion prints nothing — rely on the exit code (`cquit!` = nonzero, `qall!` = 0). `redir => var` still captures messages into a variable for `assert_match`.

---

## File Structure

- **Modify** `vim/plugin/slowmo.vim` — add detection (`s:HasFzfVim`, `s:HasFzfLua`), resolution (`s:SlowmoResolvePicker`), no-backend message (`s:SlowmoNoBackendMessage`), dispatch in `s:SlowmoTickets`, and the two invokers (`s:SlowmoTicketsFzfVim`, `s:SlowmoTicketsFzfLua`); remove `s:SlowmoTicketSink`; update header docs.
- **Create** `vim/autoload/slowmo.vim` — `slowmo#sink(root, lines)` shared jump.
- **Create** `vim/lua/slowmo/picker.lua` — fzf-lua invoker.
- **Modify** `vim/test/fixtures.vim` — put the plugin root (for `autoload/`, `lua/`) plus the test dir (for stubs) on the runtimepath.
- **Modify** `vim/test/test_picker.vim` — unchanged assertions; still green after the sink moves to autoload.
- **Rename+modify** `vim/test/test_no_fzf.vim` → `vim/test/test_no_backend.vim` — assert the new "fzf-lua or fzf.vim is required" message.
- **Create** `vim/test/test_resolve.vim` — Vim-reachable resolution cases.
- **Create** `vim/test/lua/fzf-lua.lua` — Neovim fzf-lua stub capturing `fzf_exec`.
- **Create** `vim/test/test_fzflua.vim` — Neovim fzf-lua backend tests.
- **Modify** `vim/test/run.sh` — split Vim/Neovim flag sets; run Neovim suite when available.

---

## Task 1: Extract the shared jump into an autoload function

Pure refactor — no behavior change. The existing Vim suite must stay green.

**Files:**
- Create: `vim/autoload/slowmo.vim`
- Modify: `vim/plugin/slowmo.vim`
- Modify: `vim/test/fixtures.vim`

- [ ] **Step 1: Create the autoload sink**

Create `vim/autoload/slowmo.vim`:

```vim
" Autoload entry points for the slowmo ticket picker. These live outside the
" plugin's script-local scope so they are reachable from Lua (fzf-lua actions,
" via vim.fn['slowmo#sink']) as well as from the fzf.vim sink.

" slowmo#sink jumps to the ticket named by the selected picker line(s). The
" selection's last tab-delimited column is the data-dir-relative path, resolved
" against the sync root and opened.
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

- [ ] **Step 2: Remove the script-local sink and point the fzf.vim call at the autoload function**

In `vim/plugin/slowmo.vim`, delete the entire `s:SlowmoTicketSink` function (the comment block + function from `" s:SlowmoTicketSink jumps ...` through its `endfunction`).

Then in `s:SlowmoTickets`, change the sink reference in the `fzf#run(fzf#wrap(...))` call from:

```vim
        \ 'sink*':   function('s:SlowmoTicketSink', [l:root]),
```

to:

```vim
        \ 'sink*':   function('slowmo#sink', [l:root]),
```

- [ ] **Step 3: Put the plugin root on the test runtimepath so slowmo#sink autoloads**

In `vim/test/fixtures.vim`, replace the header + `SlowmoStubFzf` region. The current top is:

```vim
" Shared helpers for the :SlowmoTickets headless tests.

" Directory of this script, captured at source time (expand('<sfile>') is only
" reliable at the top level, not inside a function).
let s:testdir = expand('<sfile>:p:h')
```

Change it to also capture the plugin root and add a runtimepath helper:

```vim
" Shared helpers for the :SlowmoTickets headless tests.

" Directory of this script, captured at source time (expand('<sfile>') is only
" reliable at the top level, not inside a function). The plugin root is its
" parent (…/vim), holding autoload/ and lua/.
let s:testdir = expand('<sfile>:p:h')
let s:pluginroot = fnamemodify(s:testdir, ':h')

" SlowmoTestRtp puts the plugin root (autoload/slowmo.vim, lua/slowmo/) and this
" test dir (the fzf / fzf-lua stubs under autoload/ and lua/) on the runtimepath.
function! SlowmoTestRtp() abort
  execute 'set runtimepath^=' . fnameescape(s:pluginroot)
  execute 'set runtimepath^=' . fnameescape(s:testdir)
endfunction
```

Then replace the existing `SlowmoStubFzf` function:

```vim
" SlowmoStubFzf puts this test directory (which holds autoload/fzf.vim) at the
" front of the runtimepath so fzf#wrap/fzf#run resolve to the capturing stubs,
" and resets the g:captured spec the stubs populate.
function! SlowmoStubFzf() abort
  execute 'set runtimepath^=' . fnameescape(s:testdir)
  let g:captured = {}
endfunction
```

with:

```vim
" SlowmoStubFzf puts the plugin root and test dir on the runtimepath (so the
" fzf.vim stub in autoload/fzf.vim and the shared autoload/slowmo.vim resolve)
" and resets the g:captured spec the stubs populate.
function! SlowmoStubFzf() abort
  call SlowmoTestRtp()
  let g:captured = {}
endfunction
```

- [ ] **Step 4: Run the Vim suite — still green**

Run: `PATH="<scratchpad>/bin:$PATH" ./vim/test/run.sh`
Expected: the Vim tests print and `ALL PASS` (Neovim suite may run or skip; no Neovim files changed yet). In particular `test_picker.vim` still drives `g:captured['sink*']` and lands on the right ticket, now through `slowmo#sink`.

- [ ] **Step 5: Commit**

```bash
git add vim/autoload/slowmo.vim vim/plugin/slowmo.vim vim/test/fixtures.vim
git commit -m "refactor(vim): move ticket-picker jump into autoload slowmo#sink"
```

---

## Task 2: Backend resolution, dispatch, and the fzf-lua invoker

**Files:**
- Modify: `vim/plugin/slowmo.vim`
- Create: `vim/lua/slowmo/picker.lua`
- Rename+modify: `vim/test/test_no_fzf.vim` → `vim/test/test_no_backend.vim`
- Create: `vim/test/test_resolve.vim`

- [ ] **Step 1: Update the no-backend test (Vim) to the new message**

Rename the file and update its assertion:

```bash
git mv vim/test/test_no_fzf.vim vim/test/test_no_backend.vim
```

In `vim/test/test_no_backend.vim`, change the assertion line:

```vim
call assert_match('fzf.vim is required', s:msg)
```

to:

```vim
call assert_match('fzf-lua or fzf.vim is required', s:msg)
```

(The rest of the file — sourcing fixtures without `SlowmoStubFzf`, editing a fixture ticket, `redir`/`silent! SlowmoTickets`, and the `v:errors` epilogue — stays as-is. With no stub on the runtimepath and `has('nvim') == 0`, resolution returns `''` and emits the auto-mode message.)

- [ ] **Step 2: Write the Vim resolution test**

Create `vim/test/test_resolve.vim`:

```vim
set nocompatible
let s:here = expand('<sfile>:p:h')
let s:root = fnamemodify(s:here, ':h:h')
execute 'source' fnameescape(s:here . '/fixtures.vim')
call SlowmoStubFzf()
execute 'source' fnameescape(s:root . '/vim/plugin/slowmo.vim')

let s:fix = SlowmoTestFixture()
execute 'edit' fnameescape(s:fix . '/aaaaaaaa/bbbbbbbb/ticket.slowmo.yaml')

" Forcing fzf-lua under plain Vim: warn 'requires Neovim', launch nothing.
let g:slowmo_picker = 'fzf-lua'
let g:captured = {}
redir => s:m1
silent SlowmoTickets
redir END
call assert_equal({}, g:captured)
call assert_match('requires Neovim', s:m1)

" Forcing fzf.vim: routes to the fzf.vim backend (stub captures the spec).
let g:slowmo_picker = 'fzf.vim'
let g:captured = {}
silent SlowmoTickets
call assert_equal(2, len(get(g:captured, 'source', [])))

" auto (default) under Vim with only fzf.vim available: also fzf.vim.
unlet g:slowmo_picker
let g:captured = {}
silent SlowmoTickets
call assert_equal(2, len(get(g:captured, 'source', [])))

if len(v:errors) > 0
  for s:e in v:errors | echomsg s:e | endfor
  cquit!
endif
qall!
```

- [ ] **Step 3: Run the two tests to verify they FAIL**

Run: `PATH="<scratchpad>/bin:$PATH" vim -N -u NONE -i NONE -n -es -S vim/test/test_resolve.vim && echo OK`
Expected: FAIL (no `OK`) — `g:slowmo_picker` and the new resolution/messages don't exist yet, so `:SlowmoTickets` still runs the old single-backend path (launches fzf.vim regardless of `g:slowmo_picker`, so the "requires Neovim" assertion fails).

Run: `PATH="<scratchpad>/bin:$PATH" vim -N -u NONE -i NONE -n -es -S vim/test/test_no_backend.vim && echo OK`
Expected: FAIL — the old code emits "fzf.vim is required", not "fzf-lua or fzf.vim is required".

- [ ] **Step 4: Create the fzf-lua Lua invoker module**

Create `vim/lua/slowmo/picker.lua`:

```lua
local M = {}

-- pick launches fzf-lua over the given entries. Entries are
-- "[LABEL] DESC<TAB>relpath"; --with-nth 1 shows only the description column
-- while the hidden path column rides along for the sink. On accept, the default
-- action delegates to the shared Vimscript sink slowmo#sink.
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

- [ ] **Step 5: Add detection, resolution, messages, dispatch, and both invokers to the plugin**

In `vim/plugin/slowmo.vim`, replace the current `s:SlowmoTickets` function (the version whose body starts with the `globpath(&runtimepath, 'autoload/fzf.vim')` guard and ends with the inline `fzf#run(fzf#wrap(...))` call) with the following block of functions:

```vim
" s:HasFzfVim reports whether fzf.vim is installed (its autoload file is on the
" runtimepath). Avoids exists('*fzf#run'), which is 0 until fzf#run autoloads.
function! s:HasFzfVim() abort
  return !empty(globpath(&runtimepath, 'autoload/fzf.vim'))
endfunction

" s:HasFzfLua reports whether fzf-lua is available. fzf-lua is Neovim-only;
" pcall(require, ...) both detects and loads it, and the wrapping parens keep
" only pcall's boolean ok value.
function! s:HasFzfLua() abort
  if !has('nvim')
    return 0
  endif
  return luaeval("(pcall(require, 'fzf-lua'))") ? 1 : 0
endfunction

" s:SlowmoResolvePicker returns 'fzf-lua', 'fzf.vim', or '' based on
" g:slowmo_picker ('auto' by default; 'auto' prefers fzf-lua).
function! s:SlowmoResolvePicker() abort
  let l:choice = get(g:, 'slowmo_picker', 'auto')
  if l:choice ==# 'fzf-lua'
    return s:HasFzfLua() ? 'fzf-lua' : ''
  elseif l:choice ==# 'fzf.vim'
    return s:HasFzfVim() ? 'fzf.vim' : ''
  endif
  if s:HasFzfLua()
    return 'fzf-lua'
  endif
  if s:HasFzfVim()
    return 'fzf.vim'
  endif
  return ''
endfunction

" s:SlowmoNoBackendMessage tailors the warning shown when no backend resolves.
function! s:SlowmoNoBackendMessage() abort
  let l:choice = get(g:, 'slowmo_picker', 'auto')
  if l:choice ==# 'fzf-lua'
    return has('nvim')
          \ ? "slowmo: g:slowmo_picker='fzf-lua' but fzf-lua is not available"
          \ : "slowmo: g:slowmo_picker='fzf-lua' requires Neovim"
  elseif l:choice ==# 'fzf.vim'
    return "slowmo: g:slowmo_picker='fzf.vim' but fzf.vim is not available"
  endif
  return 'slowmo: fzf-lua or fzf.vim is required for :SlowmoTickets'
endfunction

" s:SlowmoTicketsFzfVim launches the picker through fzf.vim.
function! s:SlowmoTicketsFzfVim(root, entries) abort
  call fzf#run(fzf#wrap('slowmo-tickets', {
        \ 'source':  a:entries,
        \ 'sink*':   function('slowmo#sink', [a:root]),
        \ 'options': ['--delimiter', "\t", '--with-nth', '1',
        \             '--prompt', 'Ticket> '],
        \ }))
endfunction

" s:SlowmoTicketsFzfLua launches the picker through fzf-lua (Neovim).
function! s:SlowmoTicketsFzfLua(root, entries) abort
  call luaeval('require("slowmo.picker").pick(_A)', {
        \ 'root': a:root,
        \ 'entries': a:entries,
        \ 'prompt': 'Ticket> ',
        \ })
endfunction

" s:SlowmoTickets opens the picker over open tickets using the resolved backend.
function! s:SlowmoTickets() abort
  let l:picker = s:SlowmoResolvePicker()
  if l:picker ==# ''
    echohl WarningMsg | echomsg s:SlowmoNoBackendMessage() | echohl None
    return
  endif

  let l:root = s:SlowmoSyncRoot()
  if l:root ==# ''
    echohl WarningMsg | echomsg "slowmo: no priorities.md found - run 'slowmo sync pull' first" | echohl None
    return
  endif

  let l:entries = s:SlowmoTicketEntries(l:root)
  if empty(l:entries)
    echohl WarningMsg | echomsg 'slowmo: no open tickets' | echohl None
    return
  endif

  if l:picker ==# 'fzf-lua'
    call s:SlowmoTicketsFzfLua(l:root, l:entries)
  else
    call s:SlowmoTicketsFzfVim(l:root, l:entries)
  endif
endfunction
```

- [ ] **Step 6: Run the Vim suite to verify it passes**

Run: `PATH="<scratchpad>/bin:$PATH" ./vim/test/run.sh`
Expected: all Vim tests pass, including `test_resolve.vim` and `test_no_backend.vim`. (`test_picker.vim`, `test_mappings.vim`, `test_optout.vim` unaffected — under Vim, `auto` resolves to fzf.vim exactly as before.)

- [ ] **Step 7: Commit**

```bash
git add vim/plugin/slowmo.vim vim/lua/slowmo/picker.lua vim/test/test_no_backend.vim vim/test/test_resolve.vim
git commit -m "feat(vim): backend resolution + fzf-lua invoker for :SlowmoTickets"
```

---

## Task 3: Neovim test harness, runner integration, and docs

**Files:**
- Create: `vim/test/lua/fzf-lua.lua`
- Create: `vim/test/test_fzflua.vim`
- Modify: `vim/test/run.sh`
- Modify: `vim/plugin/slowmo.vim` (header comment)

- [ ] **Step 1: Create the fzf-lua stub module**

Create `vim/test/lua/fzf-lua.lua`:

```lua
-- Test stub for fzf-lua. Placed on the runtimepath so require('fzf-lua')
-- resolves here instead of a real, interactive fzf-lua. fzf_exec records its
-- arguments and immediately fires the default action with a test-provided
-- selection (vim.g.slowmo_test_selection), so tests can assert both the entries
-- passed in and the resulting jump.
local M = {}
M.captured = nil
function M.fzf_exec(contents, opts)
  M.captured = { contents = contents, opts = opts }
  local sel = vim.g.slowmo_test_selection
  if sel and opts and opts.actions and opts.actions.default then
    opts.actions.default(sel)
  end
end
return M
```

- [ ] **Step 2: Write the Neovim fzf-lua test**

Create `vim/test/test_fzflua.vim`:

```vim
set nocompatible
let s:here = expand('<sfile>:p:h')
let s:root = fnamemodify(s:here, ':h:h')
execute 'source' fnameescape(s:here . '/fixtures.vim')
call SlowmoStubFzf()
execute 'source' fnameescape(s:root . '/vim/plugin/slowmo.vim')

" auto resolves to fzf-lua under Neovim: entries reach fzf_exec, sink jumps.
let s:fix = SlowmoTestFixture()
execute 'edit' fnameescape(s:fix . '/aaaaaaaa/bbbbbbbb/ticket.slowmo.yaml')
let g:slowmo_test_selection = ["[U] Root ticket\t./cccccccc/ticket.slowmo.yaml"]
SlowmoTickets
call assert_equal(
      \ ["[P1] Child ticket\t./aaaaaaaa/bbbbbbbb/ticket.slowmo.yaml",
      \  "[U] Root ticket\t./cccccccc/ticket.slowmo.yaml"],
      \ luaeval("require('fzf-lua').captured.contents"))
call assert_equal(s:fix . '/cccccccc/ticket.slowmo.yaml', expand('%:p'))

" Forcing fzf.vim under Neovim routes to the fzf.vim backend instead.
execute 'edit' fnameescape(s:fix . '/aaaaaaaa/bbbbbbbb/ticket.slowmo.yaml')
let g:slowmo_picker = 'fzf.vim'
let g:captured = {}
SlowmoTickets
call assert_equal(2, len(get(g:captured, 'source', [])))
unlet g:slowmo_picker

if len(v:errors) > 0
  for s:e in v:errors | echomsg s:e | endfor
  cquit!
endif
qall!
```

- [ ] **Step 3: Update the runner to run the Neovim suite when available**

Replace `vim/test/run.sh` with:

```bash
#!/usr/bin/env bash
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
VIM="${VIM:-vim}"
NVIM="${NVIM:-nvim}"
vim_common=(-N -u NONE -i NONE -n -es)
nvim_common=(--headless -u NONE -i NONE -n -es)

echo "== [vim] test_picker.vim =="
"$VIM" "${vim_common[@]}" -S "$here/test_picker.vim"
echo "== [vim] test_no_backend.vim =="
"$VIM" "${vim_common[@]}" -S "$here/test_no_backend.vim"
echo "== [vim] test_resolve.vim =="
"$VIM" "${vim_common[@]}" -S "$here/test_resolve.vim"
echo "== [vim] test_mappings.vim =="
"$VIM" "${vim_common[@]}" -S "$here/test_mappings.vim"
echo "== [vim] test_optout.vim =="
"$VIM" "${vim_common[@]}" --cmd 'let g:slowmo_no_mappings=1' -S "$here/test_optout.vim"

if command -v "$NVIM" >/dev/null 2>&1; then
  echo "== [nvim] test_fzflua.vim =="
  "$NVIM" "${nvim_common[@]}" -S "$here/test_fzflua.vim"
else
  echo "== [nvim] SKIPPED (nvim not found) — fzf-lua backend tests not run =="
fi

echo "ALL PASS"
```

- [ ] **Step 4: Update the plugin header docs**

In `vim/plugin/slowmo.vim`, replace the `Commands:` / `Mappings:` doc block in the header comment with one that also documents `g:slowmo_picker`. The current block is:

```vim
" Commands:
"   :SlowmoTickets   Open an fzf picker of open tickets (sourced from the sync
"                    dir's priorities.md) and jump to the selected ticket.
"                    Requires fzf.vim (https://github.com/junegunn/fzf.vim).
"
" Mappings:
"   <Plug>(SlowmoTickets)   Triggers :SlowmoTickets. Mapped to <leader>st by
"                           default unless you already mapped it or set
"                           g:slowmo_no_mappings = 1.
```

Replace it with:

```vim
" Commands:
"   :SlowmoTickets   Open a fuzzy picker of open tickets (sourced from the sync
"                    dir's priorities.md) and jump to the selected ticket.
"                    Requires fzf-lua (Neovim) or fzf.vim.
"
" Options:
"   g:slowmo_picker   Which backend to use: 'auto' (default), 'fzf-lua', or
"                     'fzf.vim'. 'auto' prefers fzf-lua under Neovim, else
"                     fzf.vim. fzf-lua (https://github.com/ibhagwan/fzf-lua)
"                     requires Neovim; fzf.vim is
"                     https://github.com/junegunn/fzf.vim.
"
" Mappings:
"   <Plug>(SlowmoTickets)   Triggers :SlowmoTickets. Mapped to <leader>st by
"                           default unless you already mapped it or set
"                           g:slowmo_no_mappings = 1.
```

- [ ] **Step 5: Run the full suite (Vim + Neovim)**

Run: `PATH="<scratchpad>/bin:$PATH" ./vim/test/run.sh`
Expected: every `[vim]` line, then `[nvim] test_fzflua.vim`, then `ALL PASS`, exit 0.

- [ ] **Step 6: Commit**

```bash
git add vim/test/lua/fzf-lua.lua vim/test/test_fzflua.vim vim/test/run.sh vim/plugin/slowmo.vim
git commit -m "test(vim): fzf-lua backend tests + Neovim runner; document g:slowmo_picker"
```

---

## Self-Review notes (for the implementer)

- **Spec coverage:** resolution + `g:slowmo_picker` (Task 2), detection helpers (Task 2), dispatch (Task 2), shared autoload sink (Task 1), fzf-lua invoker + Lua module (Task 2), tailored error messages (Task 2, tested in `test_resolve.vim`/`test_no_backend.vim`), header docs (Task 3), Vim tests (Tasks 1–2), Neovim tests + runner (Task 3). The one assumption validated by fzf-lua docs rather than headless execution is that real fzf-lua's `default` action receives the full original line (including the hidden tab column); the stub encodes that contract and it matches fzf-lua's documented `fzf_exec` behavior.
- **Name consistency:** `s:HasFzfVim`, `s:HasFzfLua`, `s:SlowmoResolvePicker`, `s:SlowmoNoBackendMessage`, `s:SlowmoTicketsFzfVim`, `s:SlowmoTicketsFzfLua`, `s:SlowmoTickets`; autoload `slowmo#sink`; Lua `require('slowmo.picker').pick`; global `g:slowmo_picker`; test globals `g:captured`, `g:slowmo_test_selection`; fixtures `SlowmoTestRtp`/`SlowmoStubFzf`/`SlowmoTestFixture`/`SlowmoEmptyFixture` — used identically across tasks.
- **Unchanged:** entry format, `s:SlowmoSyncRoot`, `s:SlowmoTicketEntries`, mappings, and `test_mappings.vim`/`test_optout.vim`.
```
