# Add your own harness

Any tool can report to helios. Run `helios hook <tool>` with one JSON object on stdin:

```
{"session_id": "abc123", "cwd": "/home/me/project", "hook_event_name": "prompt", "prompt": "add a login page"}
```

Choose the tool name: lowercase letters, digits, and dashes.

| Field | Meaning |
| --- | --- |
| `session_id` | Required. One conversation or thread. |
| `hook_event_name` | Required, unless you pass `-event`. One of `prompt`, `turn_end`, `session_start`, `session_end`, or `edit`. |
| `cwd` | The folder. Names the project by its git remote. Only the project key leaves the computer. |
| `prompt` | For `prompt` events. Scored for effort and repeats on the computer, then discarded. Never stored or sent. |
| `tokens_in`, `tokens_out`, `lines_added`, `lines_removed` | Optional, on `turn_end` or `edit`. |

## Behavior

helios writes the event to the local journal. On a connected computer, it also sends the event to your site at once.

It stays out of your tool's way:

- Always exits 0.
- Prints nothing on stdout for your own tool. A built-in harness gets the one reply it needs, such as Cursor's `{"continue":true}`.
- Writes the reason to stderr if an event can't be written.

## Test

`helios hook -check <tool>` prints the record a payload would make and writes nothing.

## Connect

- **Hooks file in Claude Code's shape:** point its prompt and stop hooks at `helios hook mytool`.
- **Plugins:** run the same command from the plugin, as helios's Amp plugin does with `helios hook amp`.
