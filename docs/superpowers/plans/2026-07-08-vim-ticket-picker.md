# Vim Ticket Picker Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a `:SlowmoTickets` Vim command (bound to `<leader>st`) that opens an fzf picker of open tickets and `:edit`s the selected ticket's `ticket.slowmo.yaml`.

**Architecture:** Pure Vimscript added to `vim/plugin/slowmo.vim`. The picker reads the pre-computed `priorities.md` at the sync root (open tickets only, priority-grouped, with data-dir-relative paths), builds tab-delimited fzf entries (`[P1] Description<TAB>path`), and jumps to the chosen file via a `sink*` callback. fzf is driven through `fzf#run(fzf#wrap(...))`. Automated verification uses headless Vim with fzf stubbed to capture the run spec.

**Tech Stack:** Vimscript, junegunn/fzf.vim (soft dependency), headless Vim for tests.

---

## Files

- **Modify:** `vim/plugin/slowmo.vim` — add helper functions, the `:SlowmoTickets` command, the `<Plug>(SlowmoTickets)` mapping + default `<leader>st`, and header-comment docs.
- **Create:** `vim/test/fixtures.vim` — shared test helpers (build fixture sync dirs, stub fzf).
- **Create:** `vim/test/test_picker.vim` — happy-path + guard behavior (sync-root discovery, entry parsing, jump, no-root, no-open-tickets).
- **Create:** `vim/test/test_no_fzf.vim` — asserts the friendly warning when fzf.vim is absent.
- **Create:** `vim/test/test_mappings.vim` — asserts `<Plug>(SlowmoTickets)` and the default `<leader>st` mapping exist.
- **Create:** `vim/test/test_optout.vim` — asserts `g:slowmo_no_mappings` suppresses the default mapping.
- **Create:** `vim/test/run.sh` — runs all headless Vim tests, non-zero exit on failure.

### Running the tests

Vim is not on the wrapper host. Run the suite from an environment that has Vim (the dev container via `just bash`, or `nix-shell`):

```bash
nix-shell -p vim --run 'cd /path/to/worktree && ./vim/test/run.sh'
```

Where each task below says "Run the test suite", that is the command meant.

---

## Task 1: Test scaffolding + failing happy-path test

**Files:**
- Create: `vim/test/fixtures.vim`
- Create: `vim/test/test_picker.vim`
- Create: `vim/test/run.sh`

- [ ] **Step 1: Create the shared test fixtures**

Create `vim/test/fixtures.vim`:

```vim
" Shared helpers for the :SlowmoTickets headless tests.

" SlowmoTestFixture builds a temporary sync dir with a two-ticket
" priorities.md (one prioritized child, one unprioritized root) and returns
" the sync-root path.
function! SlowmoTestFixture() abort
  let l:tmp = tempname()
  call mkdir(l:tmp . '/aaaaaaaa/bbbbbbbb', 'p')
  call mkdir(l:tmp . '/cccccccc', 'p')
  call writefile(['slowmo: true', 'description: Child ticket'],
        \ l:tmp . '/aaaaaaaa/bbbbbbbb/ticket.slowmo.yaml')
  call writefile(['slowmo: true', 'description: Root ticket'],
        \ l:tmp . '/cccccccc/ticket.slowmo.yaml')
  call writefile([
        \ '# Priority 1',
        \ './aaaaaaaa/bbbbbbbb/ticket.slowmo.yaml: Child ticket',
        \ '',
        \ '# Unprioritized',
        \ './cccccccc/ticket.slowmo.yaml: Root ticket',
        \ ], l:tmp . '/priorities.md')
  return l:tmp
endfunction

" SlowmoEmptyFixture builds a sync dir whose priorities.md has section
" headers but no ticket lines.
function! SlowmoEmptyFixture() abort
  let l:tmp = tempname()
  call mkdir(l:tmp, 'p')
  call writefile(['# Priority 1', '', '# Unprioritized'],
        \ l:tmp . '/priorities.md')
  return l:tmp
endfunction

" SlowmoStubFzf installs fzf.vim stubs that capture the run spec into
" g:captured instead of launching an interactive picker.
function! SlowmoStubFzf() abort
  let g:captured = {}
  function! fzf#wrap(name, spec) abort
    return a:spec
  endfunction
  function! fzf#run(spec) abort
    let g:captured = a:spec
  endfunction
endfunction
```

- [ ] **Step 2: Write the failing happy-path test**

Create `vim/test/test_picker.vim`:

```vim
set nocompatible
let s:here = expand('<sfile>:p:h')
let s:root = fnamemodify(s:here, ':h:h')
execute 'source' fnameescape(s:here . '/fixtures.vim')
call SlowmoStubFzf()
execute 'source' fnameescape(s:root . '/vim/plugin/slowmo.vim')

" --- happy path: source list + jump ---
let s:fix = SlowmoTestFixture()
execute 'edit' fnameescape(s:fix . '/aaaaaaaa/bbbbbbbb/ticket.slowmo.yaml')
let g:captured = {}
SlowmoTickets
call assert_equal(
      \ ["[P1] Child ticket\t./aaaaaaaa/bbbbbbbb/ticket.slowmo.yaml",
      \  "[U] Root ticket\t./cccccccc/ticket.slowmo.yaml"],
      \ get(g:captured, 'source', []))
call g:captured['sink*'](["[U] Root ticket\t./cccccccc/ticket.slowmo.yaml"])
call assert_equal(s:fix . '/cccccccc/ticket.slowmo.yaml', expand('%:p'))

if len(v:errors) > 0
  for s:e in v:errors | echomsg s:e | endfor
  cquit!
endif
qall!
```

- [ ] **Step 3: Write the test runner**

Create `vim/test/run.sh`:

```bash
#!/usr/bin/env bash
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
VIM="${VIM:-vim}"
common=(-N -u NONE -i NONE -n -es)

echo "== test_picker.vim =="
"$VIM" "${common[@]}" -S "$here/test_picker.vim"

echo "== test_no_fzf.vim =="
"$VIM" "${common[@]}" -S "$here/test_no_fzf.vim"

echo "== test_mappings.vim =="
"$VIM" "${common[@]}" -S "$here/test_mappings.vim"

echo "== test_optout.vim =="
"$VIM" "${common[@]}" --cmd 'let g:slowmo_no_mappings=1' -S "$here/test_optout.vim"

echo "ALL PASS"
```

Then make it executable:

```bash
chmod +x vim/test/run.sh
```

- [ ] **Step 4: Run the test suite to verify it fails**

Run: `nix-shell -p vim --run './vim/test/run.sh'`
Expected: FAIL on `test_picker.vim` — `:SlowmoTickets` is not a command yet (`E492: Not an editor command: SlowmoTickets`), non-zero exit. (`test_no_fzf.vim`, `test_mappings.vim`, `test_optout.vim` do not exist yet; that is fine — the run stops at the first failure.)

- [ ] **Step 5: Commit**

```bash
git add vim/test/fixtures.vim vim/test/test_picker.vim vim/test/run.sh
git commit -m "test: headless harness for :SlowmoTickets picker"
```

---

## Task 2: Core implementation (sync-root, parsing, jump, command)

**Files:**
- Modify: `vim/plugin/slowmo.vim` (append after the `augroup END` at line 35)
- Test: `vim/test/test_picker.vim`

- [ ] **Step 1: Add the core functions and command**

Append to `vim/plugin/slowmo.vim` (after `augroup END`):

```vim
" --- Ticket picker -----------------------------------------------------------

" s:SlowmoSyncRoot resolves the sync-root directory (the one containing
" priorities.md). It first walks up from the current file, then falls back to
" the XDG data dir. Returns '' if no priorities.md can be found.
function! s:SlowmoSyncRoot() abort
  let l:start = expand('%:p:h')
  if l:start !=# ''
    let l:found = findfile('priorities.md', l:start . ';')
    if l:found !=# ''
      return fnamemodify(l:found, ':p:h')
    endif
  endif

  let l:base = empty($XDG_DATA_HOME) ? expand('~/.local/share') : $XDG_DATA_HOME
  let l:dir = l:base . '/slowmo/tickets'
  if filereadable(l:dir . '/priorities.md')
    return l:dir
  endif

  return ''
endfunction

" s:SlowmoTicketEntries reads <root>/priorities.md and returns fzf display
" lines of the form "[LABEL] DESC<TAB>relative/path". Section headers set the
" label; blank lines are skipped.
function! s:SlowmoTicketEntries(root) abort
  let l:entries = []
  let l:label = ''
  for l:line in readfile(a:root . '/priorities.md')
    if l:line =~# '^# Priority '
      let l:label = '[P' . matchstr(l:line, '\d\+') . ']'
    elseif l:line =~# '^# Unprioritized'
      let l:label = '[U]'
    elseif l:line =~# '\S'
      let l:idx = stridx(l:line, ': ')
      if l:idx < 0
        continue
      endif
      let l:path = strpart(l:line, 0, l:idx)
      let l:desc = strpart(l:line, l:idx + 2)
      call add(l:entries, l:label . ' ' . l:desc . "\t" . l:path)
    endif
  endfor
  return l:entries
endfunction

" s:SlowmoTicketSink jumps to the selected ticket. The selected line's last
" tab-delimited column is the data-dir-relative path; it is resolved against
" the sync root and opened.
function! s:SlowmoTicketSink(root, lines) abort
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

" s:SlowmoTickets opens the fzf picker over open tickets.
function! s:SlowmoTickets() abort
  let l:root = s:SlowmoSyncRoot()
  let l:entries = s:SlowmoTicketEntries(l:root)
  call fzf#run(fzf#wrap('slowmo-tickets', {
        \ 'source':  l:entries,
        \ 'sink*':   function('s:SlowmoTicketSink', [l:root]),
        \ 'options': ['--delimiter', "\t", '--with-nth', '1',
        \             '--prompt', 'Ticket> '],
        \ }))
endfunction

command! SlowmoTickets call s:SlowmoTickets()
```

Note: guards (missing fzf, missing root, no open tickets) are added in Task 3. This step implements only the happy path the Task 1 test exercises.

- [ ] **Step 2: Run the test suite to verify the happy path passes**

Run: `nix-shell -p vim --run './vim/test/run.sh'`
Expected: `test_picker.vim` PASSES (prints `== test_picker.vim ==` with no assertion errors). The run then fails at `test_no_fzf.vim` because that file does not exist yet — that is expected and handled in Task 4.

To run only this file while iterating:
Run: `nix-shell -p vim --run 'vim -N -u NONE -i NONE -n -es -S vim/test/test_picker.vim && echo OK'`
Expected: prints `OK`.

- [ ] **Step 3: Commit**

```bash
git add vim/plugin/slowmo.vim
git commit -m "feat(vim): :SlowmoTickets fzf picker over open tickets"
```

---

## Task 3: Guard behavior (no root / no open tickets)

**Files:**
- Modify: `vim/test/test_picker.vim` (add assertions before the final `v:errors` block)
- Modify: `vim/plugin/slowmo.vim` (`s:SlowmoTickets`)

- [ ] **Step 1: Add failing guard assertions to the test**

In `vim/test/test_picker.vim`, insert the following **before** the closing `if len(v:errors) > 0` block:

```vim
" --- no sync root: warn, do not launch fzf ---
let s:elsewhere = tempname()
call mkdir(s:elsewhere, 'p')
execute 'edit' fnameescape(s:elsewhere . '/scratch.txt')
let $XDG_DATA_HOME = tempname()
call mkdir($XDG_DATA_HOME, 'p')
let g:captured = {}
redir => s:msg1
silent SlowmoTickets
redir END
call assert_equal({}, g:captured)
call assert_match('no priorities.md', s:msg1)

" --- sync root found but no open tickets: warn, do not launch fzf ---
let s:empty = SlowmoEmptyFixture()
execute 'edit' fnameescape(s:empty . '/scratch.txt')
let g:captured = {}
redir => s:msg2
silent SlowmoTickets
redir END
call assert_equal({}, g:captured)
call assert_match('no open tickets', s:msg2)
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `nix-shell -p vim --run 'vim -N -u NONE -i NONE -n -es -S vim/test/test_picker.vim && echo OK'`
Expected: FAIL — without guards, `s:SlowmoTickets` calls `s:SlowmoTicketEntries('')` (`readfile` errors) / launches fzf, so the new `assert_equal({}, g:captured)` and `assert_match` assertions fail (no `OK` printed, non-zero exit).

- [ ] **Step 3: Add the guards to `s:SlowmoTickets`**

Replace the `s:SlowmoTickets` function body in `vim/plugin/slowmo.vim` with:

```vim
" s:SlowmoTickets opens the fzf picker over open tickets.
function! s:SlowmoTickets() abort
  if !exists('*fzf#run')
    echohl WarningMsg | echomsg 'slowmo: fzf.vim is required for :SlowmoTickets' | echohl None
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

  call fzf#run(fzf#wrap('slowmo-tickets', {
        \ 'source':  l:entries,
        \ 'sink*':   function('s:SlowmoTicketSink', [l:root]),
        \ 'options': ['--delimiter', "\t", '--with-nth', '1',
        \             '--prompt', 'Ticket> '],
        \ }))
endfunction
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `nix-shell -p vim --run 'vim -N -u NONE -i NONE -n -es -S vim/test/test_picker.vim && echo OK'`
Expected: prints `OK`.

- [ ] **Step 5: Commit**

```bash
git add vim/plugin/slowmo.vim vim/test/test_picker.vim
git commit -m "feat(vim): guard :SlowmoTickets against missing fzf/root/tickets"
```

---

## Task 4: fzf-absent test

**Files:**
- Create: `vim/test/test_no_fzf.vim`

- [ ] **Step 1: Write the fzf-absent test**

Create `vim/test/test_no_fzf.vim`:

```vim
set nocompatible
let s:here = expand('<sfile>:p:h')
let s:root = fnamemodify(s:here, ':h:h')
execute 'source' fnameescape(s:here . '/fixtures.vim')
" NOTE: intentionally do NOT stub fzf here, so fzf#run is undefined.
execute 'source' fnameescape(s:root . '/vim/plugin/slowmo.vim')

let s:fix = SlowmoTestFixture()
execute 'edit' fnameescape(s:fix . '/aaaaaaaa/bbbbbbbb/ticket.slowmo.yaml')
redir => s:msg
silent! SlowmoTickets
redir END
call assert_match('fzf.vim is required', s:msg)

if len(v:errors) > 0
  for s:e in v:errors | echomsg s:e | endfor
  cquit!
endif
qall!
```

- [ ] **Step 2: Run the test to verify it passes**

The guard was already implemented in Task 3, so this test should pass immediately (it locks in that behavior).

Run: `nix-shell -p vim --run 'vim -N -u NONE -i NONE -n -es -S vim/test/test_no_fzf.vim && echo OK'`
Expected: prints `OK`.

- [ ] **Step 3: Commit**

```bash
git add vim/test/test_no_fzf.vim
git commit -m "test(vim): assert :SlowmoTickets warns when fzf.vim absent"
```

---

## Task 5: Keybinding + `<Plug>` mapping + opt-out

**Files:**
- Create: `vim/test/test_mappings.vim`
- Create: `vim/test/test_optout.vim`
- Modify: `vim/plugin/slowmo.vim` (append after the `command! SlowmoTickets` line)

- [ ] **Step 1: Write the mapping tests**

Create `vim/test/test_mappings.vim`:

```vim
set nocompatible
let s:here = expand('<sfile>:p:h')
let s:root = fnamemodify(s:here, ':h:h')
execute 'source' fnameescape(s:here . '/fixtures.vim')
call SlowmoStubFzf()
execute 'source' fnameescape(s:root . '/vim/plugin/slowmo.vim')

call assert_true(!empty(maparg('<Plug>(SlowmoTickets)', 'n')))
call assert_true(hasmapto('<Plug>(SlowmoTickets)', 'n'))

if len(v:errors) > 0
  for s:e in v:errors | echomsg s:e | endfor
  cquit!
endif
qall!
```

Create `vim/test/test_optout.vim` (the runner sets `g:slowmo_no_mappings=1` via `--cmd` before sourcing):

```vim
set nocompatible
let s:here = expand('<sfile>:p:h')
let s:root = fnamemodify(s:here, ':h:h')
execute 'source' fnameescape(s:here . '/fixtures.vim')
call SlowmoStubFzf()
execute 'source' fnameescape(s:root . '/vim/plugin/slowmo.vim')

call assert_true(!empty(maparg('<Plug>(SlowmoTickets)', 'n')))
call assert_false(hasmapto('<Plug>(SlowmoTickets)', 'n'))

if len(v:errors) > 0
  for s:e in v:errors | echomsg s:e | endfor
  cquit!
endif
qall!
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `nix-shell -p vim --run 'vim -N -u NONE -i NONE -n -es -S vim/test/test_mappings.vim && echo OK'`
Expected: FAIL — `<Plug>(SlowmoTickets)` is not defined yet, so both assertions fail (no `OK`).

- [ ] **Step 3: Add the mapping and opt-out logic**

Append to `vim/plugin/slowmo.vim` (after the `command! SlowmoTickets ...` line):

```vim
nnoremap <silent> <Plug>(SlowmoTickets) :SlowmoTickets<CR>

if !get(g:, 'slowmo_no_mappings', 0) && !hasmapto('<Plug>(SlowmoTickets)', 'n')
  nmap <leader>st <Plug>(SlowmoTickets)
endif
```

- [ ] **Step 4: Run both mapping tests to verify they pass**

Run: `nix-shell -p vim --run 'vim -N -u NONE -i NONE -n -es -S vim/test/test_mappings.vim && echo OK'`
Expected: prints `OK`.

Run: `nix-shell -p vim --run "vim -N -u NONE -i NONE -n -es --cmd 'let g:slowmo_no_mappings=1' -S vim/test/test_optout.vim && echo OK"`
Expected: prints `OK`.

- [ ] **Step 5: Commit**

```bash
git add vim/plugin/slowmo.vim vim/test/test_mappings.vim vim/test/test_optout.vim
git commit -m "feat(vim): <Plug>(SlowmoTickets) mapping + default <leader>st"
```

---

## Task 6: Header docs + full suite

**Files:**
- Modify: `vim/plugin/slowmo.vim` (header comment block, lines 1-8)

- [ ] **Step 1: Extend the header comment**

Replace the header comment block at the top of `vim/plugin/slowmo.vim` (the lines before `if exists('g:loaded_slowmo')`) with:

```vim
" slowmo.vim - Vim integration for slowmonster ticket management
" Provides automatic sync on save, gf navigation between tickets, and an
" fzf picker to jump to open tickets.
"
" Install by adding this directory to your runtimepath:
"   set runtimepath+=~/path/to/slowmonster/vim
"
" The plugin runs a bare `slowmo`, so it honors SLOWMO_CONFIG (config file path)
" and other SLOWMO_* overrides from the environment vim was launched in.
"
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

- [ ] **Step 2: Run the full test suite**

Run: `nix-shell -p vim --run './vim/test/run.sh'`
Expected: prints `== test_picker.vim ==`, `== test_no_fzf.vim ==`, `== test_mappings.vim ==`, `== test_optout.vim ==`, then `ALL PASS`, with exit code 0.

- [ ] **Step 3: Commit**

```bash
git add vim/plugin/slowmo.vim
git commit -m "docs(vim): document :SlowmoTickets command and mapping"
```

---

## Self-Review notes (for the implementer)

- **Spec coverage:** command (Task 2/3), `priorities.md` parsing with `[P1]`/`[U]` prefix (Task 2), sync-root discovery + fallbacks (Task 2), jump via hidden path column (Task 2), fzf#wrap/guard (Task 2/3), keybinding + `<Plug>` + `g:slowmo_no_mappings` (Task 5), all three error paths (Task 3/4), header docs (Task 6). Manual verification from the spec's testing section is superseded by the automated headless tests.
- **Type/name consistency:** function names `s:SlowmoSyncRoot`, `s:SlowmoTicketEntries`, `s:SlowmoTicketSink`, `s:SlowmoTickets`; command `SlowmoTickets`; mapping `<Plug>(SlowmoTickets)`; global `g:slowmo_no_mappings`; test globals `g:captured`, fixtures `SlowmoTestFixture`/`SlowmoEmptyFixture`/`SlowmoStubFzf` — used identically across all tasks.
- **Manual smoke (optional, real fzf):** in the dev environment with fzf.vim installed and a populated sync dir, `:SlowmoTickets` should list `[P1] ...`/`[U] ...` entries and open the chosen ticket; `<leader>st` should do the same.
```
