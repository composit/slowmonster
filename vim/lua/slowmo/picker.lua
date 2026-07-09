local M = {}

-- pick launches fzf-lua over the given entries. Entries are
-- "[LABEL] DESC<TAB>relpath"; --with-nth 1 shows only the description column
-- while the hidden path column rides along for the sink. On accept, the default
-- action delegates to the shared Vimscript sink slowmo#sink.
function M.pick(a)
  require('fzf-lua').fzf_exec(a.entries, {
    prompt = a.prompt,
    fzf_opts = { ['--delimiter'] = '\t', ['--with-nth'] = '1' },
    actions = {
      ['default'] = function(selected)
        if selected and #selected > 0 then
          vim.fn['slowmo#sink'](a.root, selected)
        end
      end,
    },
  })
end

return M
