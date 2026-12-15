# Kiro

`helios setup` (or `helios setup kiro`) writes a hook file of its own, `~/.kiro/hooks/helios.json`. Kiro loads every hook file in `~/.kiro/hooks` in every workspace, next to your project's `.kiro/hooks`, so your own hook files stay as they are.

## Events

| Kiro trigger | Recorded as |
| --- | --- |
| `UserPromptSubmit` | Your prompt, read on your computer, then discarded. |
| `Stop` | Turn end. |
| `SessionStart` | Session start. |

- A turn end with no prompt before it counts nothing.
- Kiro CLI 2.x's `userPromptSubmit`, `stop`, and `agentSpawn` count too, from hooks you set up yourself.
- No token counts.
- Only new sessions count; past ones aren't read.

Kiro documents `~/.kiro/hooks` for Kiro CLI V3. If your Kiro IDE doesn't run global hooks, copy `helios.json` into a project's `.kiro/hooks`.

## Check

`helios doctor` checks **Kiro hooks**.

## Remove

```
helios setup -remove-hooks kiro
```

This deletes only `helios.json`.
