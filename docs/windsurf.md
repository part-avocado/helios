# Windsurf

`helios setup` (or `helios setup windsurf`) adds hooks to `~/.codeium/windsurf/hooks.json`, keeping your own. Cascade runs them.

## Events

Each hook runs `helios hook windsurf`:

| Cascade hook | Recorded as |
| --- | --- |
| `pre_user_prompt` | Your prompt, read on your computer, then discarded. |
| `post_cascade_response` | Turn end. |
| `post_write_code` | Lines changed. |

- The session is the Cascade conversation. Its project is the workspace the hook runs in.
- A response with no prompt before it counts nothing.
- No token counts.
- Only new conversations count; past ones aren't read.

## Devin Desktop

Windsurf is now Devin Desktop, which runs these hooks only for Cascade, its legacy agent. Its new agent, Devin Local, runs your [Claude Code](claude-code.md) hooks, so its time counts under Claude Code.

## Check

`helios doctor` checks **Windsurf hooks**.

## Remove

```
helios setup -remove-hooks windsurf
```
