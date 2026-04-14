" slowmo.vim - Vim integration for slowmonster ticket management
" Provides automatic sync on save and gf navigation between tickets.
"
" Install by adding this directory to your runtimepath:
"   set runtimepath+=~/path/to/slowmonster/vim

if exists('g:loaded_slowmo')
  finish
endif
let g:loaded_slowmo = 1

augroup slowmo
  autocmd!

  " Ticket files: push on save, configure gf navigation.
  autocmd FileType slowmo_ticket setlocal suffixesadd=.slowmo.yaml,.slowmo.md
  autocmd FileType slowmo_ticket setlocal path+=.
  autocmd BufWritePost */slowmo*/tickets/*/ticket.slowmo.yaml silent !slowmo sync push --file %:p

  " Notes files: push the parent ticket on save.
  autocmd BufWritePost */slowmo*/tickets/*/notes.slowmo.md silent !slowmo sync push --file %:p:h/ticket.slowmo.yaml
augroup END
