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

if len(v:errors) > 0
  for s:e in v:errors | echomsg s:e | endfor
  cquit!
endif
qall!
