# Crush

`helios setup` (or `helios setup crush`) adds hooks to Crush's global `crush.json`, keeping your own hooks and settings: `~/.config/crush/crush.json` (or `$XDG_CONFIG_HOME/crush`), and `%LOCALAPPDATA%\crush\crush.json` on Windows.

## Events

| Crush hook | Recorded as |
| --- | --- |
| `TurnStart` | Your prompt. Crush doesn't hand hooks its text, so no words are counted. |
| `TurnEnd`, `Interrupt`, `StopFailure` | Turn end, whether it finished, you stopped it, or it failed. |
| `SessionStart`, `SessionEnd` | Session start and end. |

- Crush runs turn hooks only for its main agent, never for subagents.
- A turn end with no prompt before it counts nothing.
- No token counts.
- Only new sessions count; past ones aren't read.

## Check

`helios doctor` checks **Crush hooks**.

## Remove

```
helios setup -remove-hooks crush
```
