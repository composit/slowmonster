" slowmo.vim - Vim integration for slowmonster ticket management
" Provides automatic sync on save, gf navigation between tickets, and an
" fzf picker to jump to open tickets.
"
" Install by adding this directory to your runtimepath:
"   set runtimepath+=~/path/to/slowmonster/vim
"
" The plugin runs a bare `slowmo`, so it honors SLOWMO_CONFIG (config file path)
" and other SLOWMO_* overrides from the environment vim was launched in.
"
" Commands:
"   :SlowmoTickets   Open an fzf picker of open tickets (sourced from the sync
"                    dir's priorities.md) and jump to the selected ticket.
"                    Requires fzf.vim (https://github.com/junegunn/fzf.vim).
"
" Mappings:
"   <Plug>(SlowmoTickets)   Triggers :SlowmoTickets. Mapped to <leader>st by
"                           default unless you already mapped it or set
"                           g:slowmo_no_mappings = 1.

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

" --- Ticket picker -----------------------------------------------------------

" s:SlowmoSyncRoot resolves the sync-root directory (the one containing
" priorities.md). It first walks up from the current file, then falls back to
" the XDG data dir. Returns '' if no priorities.md can be found.
function! s:SlowmoSyncRoot() abort
  let l:start = expand('%:p:h')
  if l:start !=# ''
    let l:found = findfile('priorities.md', l:start . ';')
    if l:found !=# ''
      return fnamemodify(l:found, ':p:h')
    endif
  endif

  let l:base = empty($XDG_DATA_HOME) ? expand('~/.local/share') : $XDG_DATA_HOME
  let l:dir = l:base . '/slowmo/tickets'
  if filereadable(l:dir . '/priorities.md')
    return l:dir
  endif

  return ''
endfunction

" s:SlowmoTicketEntries reads <root>/priorities.md and returns fzf display
" lines of the form "[LABEL] DESC<TAB>relative/path". Section headers set the
" label; blank lines are skipped.
function! s:SlowmoTicketEntries(root) abort
  let l:entries = []
  let l:label = ''
  for l:line in readfile(a:root . '/priorities.md')
    if l:line =~# '^# Priority '
      let l:label = '[P' . matchstr(l:line, '\d\+') . ']'
    elseif l:line =~# '^# Unprioritized'
      let l:label = '[U]'
    elseif l:line =~# '\S'
      let l:idx = stridx(l:line, ': ')
      if l:idx < 0
        continue
      endif
      let l:path = strpart(l:line, 0, l:idx)
      let l:desc = strpart(l:line, l:idx + 2)
      call add(l:entries, l:label . ' ' . l:desc . "\t" . l:path)
    endif
  endfor
  return l:entries
endfunction

" s:SlowmoTicketSink jumps to the selected ticket. The selected line's last
" tab-delimited column is the data-dir-relative path; it is resolved against
" the sync root and opened.
function! s:SlowmoTicketSink(root, lines) abort
  if empty(a:lines)
    return
  endif
  let l:parts = split(a:lines[-1], "\t")
  if len(l:parts) < 2
    return
  endif
  let l:full = fnamemodify(a:root . '/' . l:parts[-1], ':p')
  execute 'edit' fnameescape(l:full)
endfunction

" s:SlowmoTickets opens the fzf picker over open tickets.
function! s:SlowmoTickets() abort
  " Detect fzf via its autoload file rather than exists('*fzf#run'): the
  " latter is 0 until fzf#run has been autoloaded at least once, so it would
  " spuriously report fzf missing in a fresh session.
  if empty(globpath(&runtimepath, 'autoload/fzf.vim'))
    echohl WarningMsg | echomsg 'slowmo: fzf.vim is required for :SlowmoTickets' | echohl None
    return
  endif

  let l:root = s:SlowmoSyncRoot()
  if l:root ==# ''
    echohl WarningMsg | echomsg "slowmo: no priorities.md found - run 'slowmo sync pull' first" | echohl None
    return
  endif

  let l:entries = s:SlowmoTicketEntries(l:root)
  if empty(l:entries)
    echohl WarningMsg | echomsg 'slowmo: no open tickets' | echohl None
    return
  endif

  call fzf#run(fzf#wrap('slowmo-tickets', {
        \ 'source':  l:entries,
        \ 'sink*':   function('s:SlowmoTicketSink', [l:root]),
        \ 'options': ['--delimiter', "\t", '--with-nth', '1',
        \             '--prompt', 'Ticket> '],
        \ }))
endfunction

command! SlowmoTickets call s:SlowmoTickets()

nnoremap <silent> <Plug>(SlowmoTickets) :SlowmoTickets<CR>

if !get(g:, 'slowmo_no_mappings', 0) && !hasmapto('<Plug>(SlowmoTickets)', 'n')
  nmap <leader>st <Plug>(SlowmoTickets)
endif
