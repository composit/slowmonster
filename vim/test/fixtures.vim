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
