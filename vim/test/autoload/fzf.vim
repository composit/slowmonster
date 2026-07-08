" Test stub for fzf.vim. Autoload functions must live in autoload/fzf.vim (Vim
" rejects defining fzf#* from any other script with E746). SlowmoStubFzf() puts
" this file's directory on the runtimepath so :SlowmoTickets resolves these
" instead of launching a real, interactive fzf. fzf#run captures the run spec
" into g:captured so tests can assert on the source list and drive the sink.

function! fzf#wrap(name, spec) abort
  return a:spec
endfunction

function! fzf#run(spec) abort
  let g:captured = a:spec
endfunction
