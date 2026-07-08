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
