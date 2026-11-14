# .claude

Claude Code configuration for this repo.

| Path | Committed | Purpose |
|---|---|---|
| `settings.json` | yes | Project permissions: Go build/test/vet and read-only git run without prompts; `.env` files are never read |
| `settings.local.json` | no (gitignored) | Your personal overrides, if you create one |
| `responses/` | no (gitignored) | Claude's answers saved as Markdown by the global Stop hook |

## Saved responses

The global hook `~/.claude/hooks/save-response-md.py` (registered under `hooks.Stop` in `~/.claude/settings.json`)
runs after every Claude reply and writes:

- `responses/<date>/<time>-<prompt-slug>.md`: a metadata table (time, duration, model, tool count), your prompt,
  the final answer, a tool-usage summary with a collapsible step-by-step list, and collapsible progress notes.
- `responses/INDEX.md`: a table of all saved responses, newest first, with links.

Open them with VS Code's Markdown preview (`Cmd+Shift+V`) to see the tables and collapsible sections rendered.

Settings (environment variables):

- `CLAUDE_MD_RESPONSES=0` turns saving off.
- `CLAUDE_MD_RESPONSES_DIR=/some/path` saves everything to one folder instead of each project's `.claude/responses/`.
