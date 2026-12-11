# Add your own harness

Any tool can report to helios. Run `helios hook <tool>` with one JSON object on stdin:

```
{"session_id": "abc123", "cwd": "/home/me/project", "hook_event_name": "prompt", "prompt": "add a login page"}
```

Pick a tool name of lowercase letters, digits, and dashes.

| Field | Meaning |
| --- | --- |
| `session_id` | Required. One conversation or thread. |
| `hook_event_name` | Required, unless you pass `-event`. One of `prompt`, `turn_end`, `session_start`, `session_end`, or `edit`. |
| `cwd` | The folder. The project is named from its git remote, and only that name leaves the computer. |
| `prompt` | For `prompt` events. Read on your computer, then discarded. Never stored or sent. |
| `tokens_in`, `tokens_out`, `tokens_cached`, `lines_added`, `lines_removed` | Optional, on `turn_end` or `edit`. `tokens_cached` is input read back from the prompt cache, not counted in `tokens_in`. |

## What it does

helios writes the event to the local journal and, on a connected computer, sends it to your site at once.

It stays out of your tool's way:

- It always exits 0.
- It prints nothing to stdout for your tool. (Built-in tools get the one reply they need, such as Cursor's `{"continue":true}`.)
- If an event can't be written, it prints why to stderr.

## Test

`helios hook -check <tool>` prints the record a payload would make and writes nothing.

## Connect

- **Tools with hooks like Claude Code's:** point the prompt and stop hooks at `helios hook mytool`.
- **Agents an app runs over ACP:** run them through `helios acp`. See [ACP agents](t3-code.md#acp-agents).
- **Tools with plugins:** run the same command from the plugin, as helios's Amp plugin does with `helios hook amp`.
