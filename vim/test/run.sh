#!/usr/bin/env bash
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
VIM="${VIM:-vim}"
common=(-N -u NONE -i NONE -n -es)

echo "== test_picker.vim =="
"$VIM" "${common[@]}" -S "$here/test_picker.vim"

echo "== test_no_fzf.vim =="
"$VIM" "${common[@]}" -S "$here/test_no_fzf.vim"

echo "== test_mappings.vim =="
"$VIM" "${common[@]}" -S "$here/test_mappings.vim"

echo "== test_optout.vim =="
"$VIM" "${common[@]}" --cmd 'let g:slowmo_no_mappings=1' -S "$here/test_optout.vim"

echo "ALL PASS"
