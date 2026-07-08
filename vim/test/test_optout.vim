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
