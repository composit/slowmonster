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

" SlowmoStubFzf puts the plugin root and test dir on the runtimepath (so the
" fzf.vim stub in autoload/fzf.vim and the shared autoload/slowmo.vim resolve)
" and resets the g:captured spec the stubs populate.
function! SlowmoStubFzf() abort
  call SlowmoTestRtp()
  let g:captured = {}
endfunction
