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
