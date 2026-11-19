#!/usr/bin/env bash
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
VIM="${VIM:-vim}"
NVIM="${NVIM:-nvim}"
vim_common=(-N -u NONE -i NONE -n -es)
nvim_common=(--headless -u NONE -i NONE -n -es)

echo "== [vim] test_picker.vim =="
"$VIM" "${vim_common[@]}" -S "$here/test_picker.vim"
echo "== [vim] test_no_backend.vim =="
"$VIM" "${vim_common[@]}" -S "$here/test_no_backend.vim"
echo "== [vim] test_resolve.vim =="
"$VIM" "${vim_common[@]}" -S "$here/test_resolve.vim"
echo "== [vim] test_mappings.vim =="
"$VIM" "${vim_common[@]}" -S "$here/test_mappings.vim"
echo "== [vim] test_push_errors.vim =="
"$VIM" "${vim_common[@]}" -S "$here/test_push_errors.vim"
echo "== [vim] test_optout.vim =="
"$VIM" "${vim_common[@]}" --cmd 'let g:slowmo_no_mappings=1' -S "$here/test_optout.vim"

if command -v "$NVIM" >/dev/null 2>&1; then
  echo "== [nvim] test_fzflua.vim =="
  "$NVIM" "${nvim_common[@]}" -S "$here/test_fzflua.vim"
else
  echo "== [nvim] SKIPPED (nvim not found) — fzf-lua backend tests not run =="
fi

echo "ALL PASS"
