# Zed

Zed runs no hooks, for its own agent or for the external agents it runs over ACP. helios counts them from Zed's log instead.

`helios setup` (or `helios setup zed`) adds two entries to Zed's `settings.json`, keeping your settings and comments: `~/.config/zed/settings.json` (or `$XDG_CONFIG_HOME/zed`), and `%APPDATA%\Zed\settings.json` on Windows.

| Setting | What it does |
| --- | --- |
| `"log": {"client": "trace"}` | Zed writes each of its telemetry events to its own log, `Zed.log`, as it happens. This doesn't turn on or change what Zed uploads. |
| `"context_servers": {"helios": ...}` | Zed starts `helios zed` with each window. It follows the log, so turns are recorded as they happen. |

`helios zed` is a context server with no tools, prompts, or resources. It adds nothing to what a model reads.

## Events

| Line in Zed's log | Recorded as |
| --- | --- |
| `Agent Message Sent` | Your prompt. The log doesn't hold its text, so no words are counted. |
| `Agent Turn Completed` | Turn end, whether it finished, you stopped it, or it failed. |
| `Agent Thread Completion Usage Updated` | Tokens in, out, and cached, for Zed's own agent. |

helios reads only these lines of the log.

- Subagents' turns count as agent work.
- A turn end with no prompt before it counts nothing.
- Inline assist and edit predictions aren't counted, only the agent panel.
- Only turns after setup count; past threads aren't read.

## Which tool a turn counts under

| Agent in Zed | Counted as |
| --- | --- |
| Zed's own agent | `zed`, with its tokens. |
| Claude Agent | Claude Code. It runs your Claude Code hooks; see [Claude Code](claude-code.md). |
| Codex, Gemini CLI, OpenCode, and other agents helios tracks | That tool, from its own logs, hooks, or plugin. Set the tool up too. |
| An agent you run through [`helios acp`](t3-code.md#acp-agents) | The agent, with its prompt's words, tokens, and lines changed. |
| Any other external agent | The agent's name, from the log: time only, no words, tokens, or lines. |

Nothing counts twice: helios skips a log line whose turn another of these already recorded.

## Projects

A thread of Zed's own agent counts toward the folder Zed keeps for it. An external agent's turn counts toward the folder of the open Zed window. With windows open on several projects, such a turn has no project.

## When the server isn't running

If you turn the helios context server off in Zed, nothing is lost at once: `helios`, `helios sync`, and the dashboard read what the log holds. Zed keeps about 2 MB of log, so turns from long ago may be gone.

## Check

`helios doctor` checks **Zed**. In Zed, the server shows as `helios` under the agent panel's settings.

## Remove

```
helios setup -remove-hooks zed
```

This takes out only the two entries helios added. The first edit keeps your original as `settings.json.helios-backup`.
