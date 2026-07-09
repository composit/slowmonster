-- Test stub for fzf-lua. Placed on the runtimepath so require('fzf-lua')
-- resolves here instead of a real, interactive fzf-lua. fzf_exec records its
-- arguments and immediately fires the default action with a test-provided
-- selection (vim.g.slowmo_test_selection), so tests can assert both the entries
-- passed in and the resulting jump.
local M = {}
M.captured = nil
function M.fzf_exec(contents, opts)
  M.captured = { contents = contents, opts = opts }
  local sel = vim.g.slowmo_test_selection
  if sel and opts and opts.actions and opts.actions.default then
    opts.actions.default(sel)
  end
end
return M
