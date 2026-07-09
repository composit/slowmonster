" Autoload entry points for the slowmo ticket picker. These live outside the
" plugin's script-local scope so they are reachable from Lua (fzf-lua actions,
" via vim.fn['slowmo#sink']) as well as from the fzf.vim sink.

" slowmo#sink jumps to the ticket named by the selected picker line(s). The
" selection's last tab-delimited column is the data-dir-relative path, resolved
" against the sync root and opened.
function! slowmo#sink(root, lines) abort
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
