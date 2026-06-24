" slowmo.vim - Vim integration for slowmonster ticket management
" Provides automatic sync on save and gf navigation between tickets.
"
" Install by adding this directory to your runtimepath:
"   set runtimepath+=~/path/to/slowmonster/vim
"
" The plugin runs a bare `slowmo`, so it honors SLOWMO_CONFIG (config file path)
" and other SLOWMO_* overrides from the environment vim was launched in.

if exists('g:loaded_slowmo')
  finish
endif
let g:loaded_slowmo = 1

function! s:SlowmoPushAndReload() abort
  let l:view = winsaveview()
  execute 'silent !slowmo sync push --file ' . shellescape(expand('%:p'))
  silent! edit!
  call winrestview(l:view)
endfunction

augroup slowmo
  autocmd!

  " Ticket files: push on save, reload to pick up server-assigned IDs.
  autocmd BufRead,BufNewFile *.slowmo.yaml setlocal suffixesadd=.slowmo.yaml,.slowmo.md
  autocmd BufRead,BufNewFile *.slowmo.yaml setlocal path+=.
  autocmd BufWritePost */ticket.slowmo.yaml call s:SlowmoPushAndReload()

  " Notes files: push the parent ticket on save.
  autocmd BufWritePost */notes.slowmo.md silent !slowmo sync push --file %:p:h/ticket.slowmo.yaml

  " Priorities page: apply the reorder on save.
  autocmd BufWritePost priorities.md silent !slowmo sync push --file %:p
augroup END
