# Qoder

`helios setup` (or `helios setup qoder`) adds hooks to `~/.qoder/settings.json`, keeping your own hooks and settings. Qoder's CLI and its editor run them.

In an interactive session, Qoder runs hooks only in a project you trust.

## Events

| Qoder hook | Recorded as |
| --- | --- |
| `UserPromptSubmit` | Your prompt, read on your computer, then discarded. |
| `Stop` | Turn end. |
| `StopFailure` | Turn end, when a turn ends in an error. |
| `SessionStart`, `SessionEnd` | Session start and end. |

- A turn end with no prompt before it counts nothing.
- Interrupted turns end at your next prompt.
- No token counts.
- Only new sessions count; past ones aren't read.

## Check

`helios doctor` checks **Qoder hooks**.

## Remove

```
helios setup -remove-hooks qoder
```
