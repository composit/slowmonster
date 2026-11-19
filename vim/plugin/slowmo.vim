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
" Saving a ticket.slowmo.yaml, notes.slowmo.md, or priorities.md pushes it to
" the server. A failed push (e.g. the ticket changed on the server since the
" last pull) is reported as an error message, and also recorded under
" sync_errors in the ticket's ticket.slowmo.yaml.
"
" Notes conflicts: when a pull finds unpushed edits in notes.slowmo.md that
" differ from the server, it keeps your file and writes the server's notes
" beside it as notes.slowmo.server.md. Opening the notes file warns while that
" sidecar exists; :SlowmoNotesDiff shows the two side by side. Merge into
" notes.slowmo.md and :w - a successful push deletes the sidecar.
"
" Commands:
"   :SlowmoTickets    Open a fuzzy picker of open tickets (sourced from the sync
"                     dir's priorities.md) and jump to the selected ticket.
"                     Requires fzf-lua (Neovim) or fzf.vim.
"   :SlowmoNotesDiff  From a ticket's notes.slowmo.md (or ticket.slowmo.yaml),
"                     open notes.slowmo.server.md in a vertical diff split.
"
" Options:
"   g:slowmo_picker   Which backend to use: 'auto' (default), 'fzf-lua', or
"                     'fzf.vim'. 'auto' prefers fzf-lua under Neovim, else
"                     fzf.vim. fzf-lua (https://github.com/ibhagwan/fzf-lua)
"                     requires Neovim; fzf.vim is
"                     https://github.com/junegunn/fzf.vim.
"
" Mappings:
"   <Plug>(SlowmoTickets)   Triggers :SlowmoTickets. Mapped to <leader>st by
"                           default unless you already mapped it or set
"                           g:slowmo_no_mappings = 1.

if exists('g:loaded_slowmo')
  finish
endif
let g:loaded_slowmo = 1

" s:SlowmoPush runs `slowmo sync push` on path and returns '' on success, or
" the error message on failure. Cobra prints "Error: ..." followed by usage
" text, so prefer the last "Error:" line over the last line of output.
function! s:SlowmoPush(path) abort
  let l:out = system('slowmo sync push --file ' . shellescape(a:path))
  if !v:shell_error
    return ''
  endif
  let l:lines = filter(split(l:out, "\n"), 'v:val =~# ''\S''')
  let l:errors = filter(copy(l:lines), 'v:val =~# ''^Error: ''')
  if !empty(l:errors)
    return substitute(l:errors[-1], '^Error: ', '', '')
  endif
  return empty(l:lines) ? 'exit status ' . v:shell_error : l:lines[-1]
endfunction

" s:SlowmoReportPushError shows a push failure from s:SlowmoPush, if any.
function! s:SlowmoReportPushError(err) abort
  if a:err ==# ''
    return
  endif
  echohl ErrorMsg | echomsg 'slowmo: sync push failed: ' . a:err | echohl None
endfunction

function! s:SlowmoPushAndReload() abort
  let l:view = winsaveview()
  let l:err = s:SlowmoPush(expand('%:p'))
  silent! edit!
  call winrestview(l:view)
  " Report after the reload so its redraw doesn't hide the message.
  call s:SlowmoReportPushError(l:err)
endfunction

" s:SlowmoPushNotes pushes the ticket owning a saved notes.slowmo.md, then
" checktimes so other buffers (the ticket YAML, rewritten with a fresh notes
" preview or sync_errors) pick up the change.
function! s:SlowmoPushNotes(notesPath) abort
  let l:err = s:SlowmoPush(fnamemodify(a:notesPath, ':h') . '/ticket.slowmo.yaml')
  checktime
  call s:SlowmoReportPushError(l:err)
  if l:err !=# ''
    call s:SlowmoWarnNotesConflict(a:notesPath)
  endif
endfunction

" s:SlowmoNotesSidecar returns the notes.slowmo.server.md path for the ticket
" directory holding path.
function! s:SlowmoNotesSidecar(path) abort
  return fnamemodify(a:path, ':h') . '/notes.slowmo.server.md'
endfunction

" s:SlowmoWarnNotesConflict warns when a pull left the server's notes in a
" sidecar beside notesPath because the local file had unpushed edits.
function! s:SlowmoWarnNotesConflict(notesPath) abort
  if !filereadable(s:SlowmoNotesSidecar(a:notesPath))
    return
  endif
  echohl WarningMsg
  echomsg 'slowmo: server notes differ from your unpushed edits (saved to notes.slowmo.server.md); :SlowmoNotesDiff to merge, then :w'
  echohl None
endfunction

" s:SlowmoNotesDiff diffs the current ticket's notes.slowmo.md against the
" server's version in notes.slowmo.server.md, leaving the cursor in the notes
" window so :w pushes the merge.
function! s:SlowmoNotesDiff() abort
  let l:sidecar = s:SlowmoNotesSidecar(expand('%:p'))
  if !filereadable(l:sidecar)
    echohl WarningMsg | echomsg 'slowmo: no notes.slowmo.server.md next to this file' | echohl None
    return
  endif
  if expand('%:t') !=# 'notes.slowmo.md'
    execute 'edit' fnameescape(fnamemodify(l:sidecar, ':h') . '/notes.slowmo.md')
  endif
  execute 'vert diffsplit' fnameescape(l:sidecar)
  wincmd p
endfunction

command! SlowmoNotesDiff call s:SlowmoNotesDiff()

augroup slowmo
  autocmd!

  " Ticket files: push on save, reload to pick up server-assigned IDs.
  autocmd BufRead,BufNewFile *.slowmo.yaml setlocal suffixesadd=.slowmo.yaml,.slowmo.md
  autocmd BufRead,BufNewFile *.slowmo.yaml setlocal path+=.
  autocmd BufWritePost */ticket.slowmo.yaml call s:SlowmoPushAndReload()

  " Notes files: push the parent ticket on save; warn about an unmerged
  " server version left by a pull.
  autocmd BufWritePost */notes.slowmo.md call s:SlowmoPushNotes(expand('<afile>:p'))
  autocmd BufEnter */notes.slowmo.md call s:SlowmoWarnNotesConflict(expand('<afile>:p'))

  " Priorities page: apply the reorder on save. The push re-pulls, rewriting
  " priorities.md and every open ticket file, so reload this buffer and
  " checktime the rest so they don't keep stale priorities.
  autocmd BufWritePost priorities.md call s:SlowmoPushAndReload() | checktime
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

" s:HasFzfVim reports whether fzf.vim is installed (its autoload file is on the
" runtimepath). Avoids exists('*fzf#run'), which is 0 until fzf#run autoloads.
function! s:HasFzfVim() abort
  return !empty(globpath(&runtimepath, 'autoload/fzf.vim'))
endfunction

" s:HasFzfLua reports whether fzf-lua is available. fzf-lua is Neovim-only;
" pcall(require, ...) both detects and loads it, and the wrapping parens keep
" only pcall's boolean ok value.
function! s:HasFzfLua() abort
  if !has('nvim')
    return 0
  endif
  return luaeval("(pcall(require, 'fzf-lua'))") ? 1 : 0
endfunction

" s:SlowmoResolvePicker returns 'fzf-lua', 'fzf.vim', or '' based on
" g:slowmo_picker ('auto' by default; 'auto' prefers fzf-lua).
function! s:SlowmoResolvePicker() abort
  let l:choice = get(g:, 'slowmo_picker', 'auto')
  if l:choice ==# 'fzf-lua'
    return s:HasFzfLua() ? 'fzf-lua' : ''
  elseif l:choice ==# 'fzf.vim'
    return s:HasFzfVim() ? 'fzf.vim' : ''
  endif
  if s:HasFzfLua()
    return 'fzf-lua'
  endif
  if s:HasFzfVim()
    return 'fzf.vim'
  endif
  return ''
endfunction

" s:SlowmoNoBackendMessage tailors the warning shown when no backend resolves.
function! s:SlowmoNoBackendMessage() abort
  let l:choice = get(g:, 'slowmo_picker', 'auto')
  if l:choice ==# 'fzf-lua'
    return has('nvim')
          \ ? "slowmo: g:slowmo_picker='fzf-lua' but fzf-lua is not available"
          \ : "slowmo: g:slowmo_picker='fzf-lua' requires Neovim"
  elseif l:choice ==# 'fzf.vim'
    return "slowmo: g:slowmo_picker='fzf.vim' but fzf.vim is not available"
  endif
  return 'slowmo: fzf-lua or fzf.vim is required for :SlowmoTickets'
endfunction

" s:SlowmoTicketsFzfVim launches the picker through fzf.vim.
function! s:SlowmoTicketsFzfVim(root, entries) abort
  call fzf#run(fzf#wrap('slowmo-tickets', {
        \ 'source':  a:entries,
        \ 'sink*':   function('slowmo#sink', [a:root]),
        \ 'options': ['--delimiter', "\t", '--with-nth', '1',
        \             '--prompt', 'Ticket> '],
        \ }))
endfunction

" s:SlowmoTicketsFzfLua launches the picker through fzf-lua (Neovim).
function! s:SlowmoTicketsFzfLua(root, entries) abort
  call luaeval('require("slowmo.picker").pick(_A)', {
        \ 'root': a:root,
        \ 'entries': a:entries,
        \ 'prompt': 'Ticket> ',
        \ })
endfunction

" s:SlowmoTickets opens the picker over open tickets using the resolved backend.
function! s:SlowmoTickets() abort
  let l:picker = s:SlowmoResolvePicker()
  if l:picker ==# ''
    echohl WarningMsg | echomsg s:SlowmoNoBackendMessage() | echohl None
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

  if l:picker ==# 'fzf-lua'
    call s:SlowmoTicketsFzfLua(l:root, l:entries)
  else
    call s:SlowmoTicketsFzfVim(l:root, l:entries)
  endif
endfunction

command! SlowmoTickets call s:SlowmoTickets()

nnoremap <silent> <Plug>(SlowmoTickets) :SlowmoTickets<CR>

if !get(g:, 'slowmo_no_mappings', 0) && !hasmapto('<Plug>(SlowmoTickets)', 'n')
  nmap <leader>st <Plug>(SlowmoTickets)
endif
