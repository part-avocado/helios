# Antigravity

Run `helios setup` or `helios setup antigravity`. This adds a `helios` group to `~/.gemini/config/hooks.json` for the App, CLI, and IDE. It keeps your other hook groups.

## Events

| Event | What `helios hook antigravity` records |
| --- | --- |
| `SessionStart` | Session start |
| `PreInvocation` | Your prompt on the first model call only. helios reads it locally and discards the text. |
| `Stop` | Turn end |

Antigravity hooks don't report token counts. Each hook prints `{}` to leave the event unchanged.

## Check

In the App, open the agent side panel, Customizations, Hooks. In the CLI, run `/hooks`.

## Remove

```
helios setup -remove-hooks antigravity
```

For remote setup, see [Remote sessions](cloud.md).
