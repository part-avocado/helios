# T3 Code

[T3 Code](https://t3.codes) threads count under the agent they run, in that thread's project.

| Agent | How it counts |
| --- | --- |
| Claude Code | Claude Code hooks and transcripts, including a provider's own `CLAUDE_CONFIG_DIR`. |
| Codex | Codex session logs in `CODEX_HOME` or the provider's own Codex home. |
| OpenCode, fx, Antigravity, Mistral Vibe | Their own logs, hooks, or plugin via `helios setup`. |
| Any other ACP agent | `helios acp`, added by `helios setup t3`. See [ACP agents](#acp-agents). |

T3 Code's own tasks (thread titles, commit messages, pull request text) aren't prompts and don't count.

## Worktrees

Worktrees under `~/.t3/worktrees/<repo>/<branch>` count toward their repository (by main checkout or remote), not the worktree folder.

helios remembers seen worktrees, so deleted ones still count toward their repository. The same applies to `git worktree add` worktrees from any tool.

## Set up

Run `helios setup` (or `helios setup t3`). It checks `~/.t3` (or `$T3CODE_HOME`) and asks before editing.

Setup wraps each local ACP agent (**Settings, Providers, Local ACP command**) in `~/.t3/userdata/settings.json` to run through `helios acp -- <command> <args>`. `helios setup -remove-hooks t3` restores them.

Agents from the ACP Registry can't be counted because they have no local command. Add them as a local command instead.

<a id="acp-agents"></a>
## ACP agents

To count an [Agent Client Protocol](https://agentclientprotocol.com) agent in T3 Code, Zed, or JetBrains IDEs, prefix its command with `helios acp --`. In [Zed](zed.md), `helios setup zed` counts every agent's time without it; the prefix adds the prompt's words, tokens, and lines changed.

```
helios acp -- dsh --profile acp
```

helios passes everything through unchanged and records:

| Event | Recorded as |
| --- | --- |
| Message sent (`session/prompt`) | Your prompt, read on your computer, then discarded. |
| Turn finished | Turn end, with tokens in, out, and cached when reported. |
| Tool call with a diff | Lines changed. |

- Idle sessions with no prompts don't count.
- Tool name defaults to the agent binary, or the package launched by `npx` or `uvx`. Override with `-tool name`.
- Agents helios already tracks (`claude-agent-acp`, `codex-acp`, `fx`, `opencode`, `vibe-acp`) pass through unrecorded so nothing counts twice.
- Recording errors don't interrupt the agent.
