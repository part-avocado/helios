# Antigravity

`helios setup` (or `helios setup antigravity`) adds a `helios` group to Antigravity's global hooks file, `~/.gemini/config/hooks.json`, which the App, CLI, and IDE all read. Your other hook groups are kept.

## Events

The group runs `helios hook antigravity` on three events:

| Event | Recorded as |
| --- | --- |
| `SessionStart` | Session start. |
| `PreInvocation`, on the first model call of a run | Your prompt, scored for effort and repeats, then discarded. |
| `Stop` | Turn end. |

- `PreInvocation` runs before every model call, but only the first follows your prompt, so helios skips the rest.
- The hooks report no tokens, so turns have no token counts.
- Each hook prints `{}`, which Antigravity expects from a hook that changes nothing.

## Check

- **App:** agent side panel, Customizations, Hooks.
- **CLI:** `/hooks`.

## Remove

```
helios setup -remove-hooks antigravity
```

On a remote machine? See [Remote sessions](cloud.md).
