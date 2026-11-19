set nocompatible
let s:here = expand('<sfile>:p:h')
let s:root = fnamemodify(s:here, ':h:h')
execute 'source' fnameescape(s:here . '/fixtures.vim')
execute 'source' fnameescape(s:root . '/vim/plugin/slowmo.vim')

" Stub `slowmo` on $PATH: it logs its arguments to $STUB_LOG and, when
" $STUB_FAIL is 1, fails the way cobra does (slog line, "Error: ...", usage).
let s:bin = tempname()
call mkdir(s:bin, 'p')
call writefile([
      \ '#!/bin/sh',
      \ 'printf ''%s\n'' "$*" >> "$STUB_LOG"',
      \ 'if [ "$STUB_FAIL" = 1 ]; then',
      \ '  echo "time=now level=INFO msg=pushing" >&2',
      \ '  echo "Error: ticket cccccccc has been updated on the server since last pull" >&2',
      \ '  echo "Usage:" >&2',
      \ '  echo "  slowmo sync push [flags]" >&2',
      \ '  exit 1',
      \ 'fi',
      \ ], s:bin . '/slowmo')
call setfperm(s:bin . '/slowmo', 'rwx------')
let $PATH = s:bin . ':' . $PATH
let $STUB_LOG = tempname()

let s:fix = SlowmoTestFixture()
let s:dir = s:fix . '/cccccccc'
let s:notes = s:dir . '/notes.slowmo.md'
let s:sidecar = s:dir . '/notes.slowmo.server.md'
call writefile(['local notes'], s:notes)

" s:Run executes cmd and returns the messages it produced.
function! s:Run(cmd) abort
  redir => l:msg
  silent! execute a:cmd
  redir END
  return l:msg
endfunction

" A failed notes push shows cobra's error line (not the usage text) and pushes
" the owning ticket file.
let $STUB_FAIL = '1'
execute 'edit' fnameescape(s:notes)
call setline(1, 'edited notes')
let s:msg = s:Run('write')
call assert_match('slowmo: sync push failed: ticket cccccccc has been updated on the server', s:msg)
call assert_notmatch('Usage', s:msg)
call assert_equal(['sync push --file ' . s:dir . '/ticket.slowmo.yaml'], readfile($STUB_LOG))

" A successful notes push is quiet.
let $STUB_FAIL = '0'
let s:msg = s:Run('write')
call assert_notmatch('sync push failed', s:msg)

" A failed ticket YAML push is reported too.
let $STUB_FAIL = '1'
execute 'edit' fnameescape(s:dir . '/ticket.slowmo.yaml')
let s:msg = s:Run('write')
call assert_match('slowmo: sync push failed: ticket cccccccc', s:msg)

" Without a sidecar, entering the notes buffer doesn't warn and
" :SlowmoNotesDiff refuses.
let $STUB_FAIL = '0'
let s:msg = s:Run('edit ' . fnameescape(s:notes))
call assert_notmatch('notes.slowmo.server.md', s:msg)
let s:msg = s:Run('SlowmoNotesDiff')
call assert_match('no notes.slowmo.server.md next to this file', s:msg)
call assert_equal(1, winnr('$'))

" With a sidecar left by a pull, entering the notes buffer warns.
call writefile(['server notes'], s:sidecar)
enew
let s:msg = s:Run('edit ' . fnameescape(s:notes))
call assert_match('server notes differ from your unpushed edits', s:msg)

" :SlowmoNotesDiff from the ticket YAML opens notes vs. sidecar in diff mode,
" leaving the cursor on the notes file.
execute 'edit' fnameescape(s:dir . '/ticket.slowmo.yaml')
SlowmoNotesDiff
call assert_equal(2, winnr('$'))
call assert_equal('notes.slowmo.md', expand('%:t'))
call assert_true(&diff)
call assert_true(getwinvar(winnr('#'), '&diff'))
call assert_equal('notes.slowmo.server.md', fnamemodify(bufname(winbufnr(winnr('#'))), ':t'))

if len(v:errors) > 0
  for s:e in v:errors | echomsg s:e | endfor
  cquit!
endif
qall!
