# fx

helios reads the session logs [fx](https://fx.sh) already writes, in `~/.fx/sessions/v2`, or in `$FX_HOME/sessions/v2` if set. There is nothing to set up, and past sessions count too.

From each session it reads:

- Your prompts, including messages you send while fx is working. Their text is read on your computer, then discarded.
- Tokens in, out, and cached, from the running total fx keeps after each model reply.
- Lines changed by fx's `edit_file` and `write_file`.
- The project, from the session's workspace.

Some sessions count differently:

- **Subagents:** fx keeps a subagent's session in its own log. Its time and tokens count, but its messages come from the agent, so they aren't prompts. Reports a subagent sends back aren't prompts either.
- **Forks:** `fx session fork` copies the session it forks. Only what happens after the fork counts, so nothing is counted twice.
- **Older sessions:** fx's older format, in `~/.fx/sessions/<id>/events.jsonl`, isn't read.

## Hooks

`helios setup` (or `helios setup fx`) also adds hooks to `~/.fx/hooks.json`, keeping your own. They run `helios hook fx` on `SessionStart`, `UserPromptSubmit`, `Stop`, and `SessionEnd`, so a connected computer syncs each turn as it ends instead of at the next sync.

fx releases up to 0.0.18 have no hooks and don't read the file; the logs count either way. In an fx that has hooks:

1. Turn them on: `fx config set experimental.hooks true`.
2. Approve the file: `fx hook trust`. fx asks again whenever the file's hooks change.

A hook's session is the log's, so nothing counts twice. A subagent's hooks record nothing. If `"claude_settings": true` in `~/.fx/hooks.json` makes fx run your Claude Code hooks too, helios's Claude Code hook skips fx's sessions.
