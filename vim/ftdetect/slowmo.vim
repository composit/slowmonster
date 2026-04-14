" Filetype detection for ticket files under the slowmo data directory.
" Matches slowmo, slowmo-dev, slowmo-staging, etc.
autocmd BufRead,BufNewFile */slowmo*/*/ticket.yaml setfiletype slowmo_ticket
autocmd BufRead,BufNewFile */slowmo*/*/notes.md    setfiletype slowmo_notes
