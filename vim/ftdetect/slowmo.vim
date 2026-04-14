" Filetype detection for slowmo ticket and notes files.
autocmd BufRead,BufNewFile *.slowmo.yaml setfiletype slowmo_ticket
autocmd BufRead,BufNewFile *.slowmo.md   setfiletype slowmo_notes
