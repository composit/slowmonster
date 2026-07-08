" Shared helpers for the :SlowmoTickets headless tests.

" Directory of this script, captured at source time (expand('<sfile>') is only
" reliable at the top level, not inside a function).
let s:testdir = expand('<sfile>:p:h')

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

" SlowmoStubFzf puts this test directory (which holds autoload/fzf.vim) at the
" front of the runtimepath so fzf#wrap/fzf#run resolve to the capturing stubs,
" and resets the g:captured spec the stubs populate.
function! SlowmoStubFzf() abort
  execute 'set runtimepath^=' . fnameescape(s:testdir)
  let g:captured = {}
endfunction
