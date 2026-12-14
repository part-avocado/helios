# fx

helios reads [fx](https://fx.sh) session logs from `~/.fx/sessions/v2` (or `$FX_HOME/sessions/v2`). Nothing to set up; past sessions count too.

From each session, it records:

- Your prompts, including messages sent while fx is working. Their text is read on your computer, then discarded.
- Tokens in, out, and cached.
- Lines changed by `edit_file` and `write_file`.
- The project, from the workspace.

Exceptions:

- **Subagents:** time and tokens count, but agent messages and subagent reports aren't prompts.
- **Forks:** only activity after `fx session fork` counts, so nothing counts twice.
- **Older sessions:** `~/.fx/sessions/<id>/events.jsonl` isn't read.

## Hooks

`helios setup` (or `helios setup fx`) adds hooks to `~/.fx/hooks.json`, keeping your own. They run `helios hook fx` on `SessionStart`, `UserPromptSubmit`, `Stop`, and `SessionEnd` so turns sync as they finish.

fx 0.0.18 and earlier don't support hooks; logs still count. In newer versions:

1. Enable hooks: `fx config set experimental.hooks true`
2. Trust the file: `fx hook trust` (rerun after any hook change)

Hooks share sessions with logs, so nothing counts twice. Subagent hooks record nothing, and helios's Claude Code hook skips fx sessions when `"claude_settings": true` is set.
