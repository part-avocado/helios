# Antigravity

`helios setup` (or `helios setup antigravity`) adds a `helios` group to Antigravity's global hooks file, `~/.gemini/config/hooks.json`. The App, CLI, and IDE all read it. Your other hook groups are kept.

## Events

The group runs `helios hook antigravity` on three events:

| Event | Recorded as |
| --- | --- |
| `SessionStart` | Session start. |
| `PreInvocation`, on an execution's first model call | Your prompt, scored for effort and repeats, then discarded. |
| `Stop` | Turn end. |

Notes:

- `PreInvocation` runs before every model call. Only an execution's first call follows your prompt, so helios skips the rest.
- The hooks report no tokens, so turns show no token counts.
- Each hook prints `{}`, which Antigravity expects from a hook that changes nothing.

## Check

- **App:** agent side panel, Customizations, Hooks.
- **CLI:** `/hooks`.

## Remove

```
helios setup -remove-hooks antigravity
```

Remote machine? See [Remote sessions](cloud.md).
