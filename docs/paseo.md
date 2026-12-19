# Paseo

[Paseo](https://paseo.sh) agents count under the agent they run, in that agent's project.

| Agent | How it counts |
| --- | --- |
| Claude Code | Claude Code hooks and transcripts, including a provider's own `CLAUDE_CONFIG_DIR`. |
| Codex | Codex session logs in `CODEX_HOME` or a provider's own `CODEX_HOME`. |
| OpenCode, fx, Antigravity, Gemini CLI, Qwen Code | Their own logs, hooks, or plugin via `helios setup`. |
| Any other ACP agent | `helios acp`, added by `helios setup paseo`. |

**Pi and Oh My Pi agents don't count.** helios doesn't read their logs.

Messages one agent sends another, a child agent's notices, and scheduled prompts aren't your prompts and don't count. Neither do Paseo's own tasks, such as branch names and commit messages.

## Worktrees

Worktrees under `~/.paseo/worktrees`, or the folder `worktrees.root` sets in `~/.paseo/config.json`, count toward their repository, like [T3 Code's](t3-code.md). helios remembers seen worktrees, so deleted ones still count.

## Set up

Run `helios setup` (or `helios setup paseo`). It checks `~/.paseo` (or `$PASEO_HOME`) and asks before editing.

Setup wraps the command of each ACP agent added in **Settings, Host, Providers** in `~/.paseo/config.json` to run through `helios acp -- <command> <args>`. Then run `paseo reload`, or restart Paseo. Run setup again after adding an agent. `helios setup -remove-hooks paseo` restores them.
