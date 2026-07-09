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
