# Add your own harness

Any tool can report to helios via `helios hook <tool>` with one JSON object on stdin:

```
{"session_id": "abc123", "cwd": "/home/me/project", "hook_event_name": "prompt", "prompt": "add a login page"}
```

Use lowercase letters, digits, and dashes for `<tool>`.

| Field | Meaning |
| --- | --- |
| `session_id` | Required. Conversation or thread ID. |
| `hook_event_name` | Required unless `-event` is passed: `prompt`, `turn_end`, `session_start`, `session_end`, or `edit`. |
| `cwd` | Working folder. The project is named from its git remote, and only that name leaves the computer. |
| `prompt` | For `prompt` events. Read on your computer, then discarded. Never stored or sent. |
| `tokens_in`, `tokens_out`, `tokens_cached`, `lines_added`, `lines_removed` | Optional, on `turn_end` or `edit`. `tokens_cached` is prompt-cache input, excluded from `tokens_in`. |
| `skills` | Optional, on `turn_end`: the names of the [skills](skills.md) the turn loaded. A name counts only when its skill is installed on this computer. |
| `transcript_path` | Optional, on `turn_end`: the session's transcript, as JSON lines or one JSON document. helios reads the skills the turn loaded from it. |

## What it does

helios appends the event to the local journal and sends it immediately if connected.

- Always exits 0.
- Prints nothing to stdout (built-in tools still get their required reply, such as Cursor's `{"continue":true}`).
- Prints write errors to stderr.

## Test

`helios hook -check <tool>` prints the resulting record without writing anything.

## Connect

- **Tools with hooks:** point prompt and stop hooks at `helios hook mytool`.
- **ACP agents:** wrap with `helios acp`. See [ACP agents](t3-code.md#acp-agents).
- **Tools with plugins:** run `helios hook <tool>` from the plugin (as the Amp plugin runs `helios hook amp`).

To make a tool part of `helios setup`, see [Add a tool to helios](add-a-tool.md).
