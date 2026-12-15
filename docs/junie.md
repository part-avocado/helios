# Junie

`helios setup` (or `helios setup junie`) adds hooks to `~/.junie/config.json`, keeping your own hooks and settings. Junie CLI runs them, and so does Junie in JetBrains IDEs 2026.2 and later, which run Junie CLI.

## Events

| Junie hook | Recorded as |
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

`helios doctor` checks **Junie hooks**.

## Remove

```
helios setup -remove-hooks junie
```
