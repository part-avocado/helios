# T3 Code

[T3 Code](https://t3.codes) runs your coding agents and gives them one window on desktop, web, and phone. A T3 Code thread is a session of the agent it runs, so its time counts under that agent, in the thread's project.

| Agent in T3 Code | How it counts |
| --- | --- |
| Claude Code | helios's Claude Code hooks and transcripts, as in a terminal. A provider with its own `CLAUDE_CONFIG_DIR` is read there too. |
| Codex | Codex's session logs, in `CODEX_HOME` or the provider's own Codex home. |
| OpenCode, fx, Antigravity, Mistral Vibe | Their own logs, hooks, or plugin, set up by `helios setup`. |
| Any other ACP agent | `helios acp`, which `helios setup t3` puts in front of the agent's command. See [ACP agents](#acp-agents). |

T3 Code's own chores, such as thread titles, commit messages, and pull request text, aren't prompts and don't count.

## Worktrees

T3 Code can give each thread its own git worktree, in `~/.t3/worktrees/<repo>/<branch>`. Time in a worktree counts toward its repository, named after the main checkout or its remote, not after the worktree's folder.

helios remembers each worktree it sees, so a thread still counts toward its repository after T3 Code deletes the worktree. The same goes for worktrees you make yourself with `git worktree add`, with any tool.

## Set up

Run `helios setup`, or `helios setup t3` for T3 Code alone. It finds T3 Code in `~/.t3`, or in `$T3CODE_HOME`, and asks before it changes anything.

Its only change is to ACP agents you added as a local command, in T3 Code's **Settings, Providers, Local ACP command**. It edits each one in `~/.t3/userdata/settings.json` so T3 Code starts it through helios: the command becomes helios, and its arguments `acp -- <your command> <your arguments>`. T3 Code picks up the change by itself. `helios setup -remove-hooks t3` puts each command back as it was.

An agent added from the ACP Registry can't be counted: T3 Code starts it itself, with no command to put helios in front of. To count one, add it as a local command instead.

<a id="acp-agents"></a>
## ACP agents

The [Agent Client Protocol](https://agentclientprotocol.com) is how apps such as T3 Code, Zed, and JetBrains IDEs drive a coding agent. To count an agent in any of them, put `helios acp --` in front of the agent's command in the app's settings:

```
helios acp -- dsh --profile acp
```

helios starts the agent and passes everything between it and the app through unchanged. Along the way it records:

| What it sees | Recorded as |
| --- | --- |
| A message you send (`session/prompt`) | Your prompt, read on your computer, then discarded. |
| The end of the work it started | Turn end, with tokens in, out, and cached when the agent reports them. |
| A finished tool call with a diff | Lines changed. |

- An open session that nobody prompts records nothing, so idle time doesn't count.
- The tool name is the agent's program, or the package `npx`, `uvx`, and the like start. `-tool name` sets another.
- Agents whose logs or hooks helios already reads, such as `claude-agent-acp`, `codex-acp`, `fx`, `opencode`, and `vibe-acp`, pass through without recording, so nothing counts twice.
- If helios can't record an event, the agent runs on as usual.
