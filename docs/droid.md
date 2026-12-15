# Factory Droid

`helios setup` (or `helios setup droid`) adds hooks to Droid's user hooks, keeping your own: `~/.factory/hooks.json` when you have one, else the `hooks` setting in `~/.factory/settings.json`. Droid reads only one of them, the first.

## Events

| Droid hook | Recorded as |
| --- | --- |
| `UserPromptSubmit` | Your prompt, read on your computer, then discarded. |
| `Stop` | Turn end. |
| `SessionStart`, `SessionEnd` | Session start and end. |

- Droid skips its prompt hook for subagents, background task results, and your answers to its questions.
- A turn end with no prompt before it counts nothing.
- Droid runs no hook when you stop a turn, so the turn ends at your next prompt.
- No token counts.
- Only new sessions count; past ones aren't read.

## Check

`helios doctor` checks **Factory Droid hooks**.

## Remove

```
helios setup -remove-hooks droid
```
