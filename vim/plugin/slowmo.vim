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

  " Filetype detection for ticket files under the slowmo data directory.
  " Matches slowmo, slowmo-dev, slowmo-staging, etc.
  autocmd BufRead,BufNewFile */slowmo*/tickets/*/ticket.yaml setfiletype slowmo_ticket
  autocmd BufRead,BufNewFile */slowmo*/tickets/*/notes.md    setfiletype slowmo_notes

  " Ticket files: push on save, configure gf navigation.
  autocmd FileType slowmo_ticket setlocal suffixesadd=.yaml,.md
  autocmd FileType slowmo_ticket setlocal path+=.
  autocmd BufWritePost */slowmo*/tickets/*/ticket.yaml silent !slowmo sync push --file %:p

  " Notes files: push the parent ticket on save.
  autocmd BufWritePost */slowmo*/tickets/*/notes.md silent !slowmo sync push --file %:p:h/ticket.yaml
augroup END
