# Augment

`helios setup` (or `helios setup augment`) adds hooks to `~/.augment/settings.json` (or `$AUGGIE_CODING_AGENT_DIR`, `$AUGMENT_CACHE_DIR`), keeping your own hooks and settings. Auggie, Augment's CLI, runs them, and so do its VS Code and JetBrains extensions.

## Events

| Augment hook | Recorded as |
| --- | --- |
| `PromptSubmit` | Your prompt, read on your computer, then discarded. |
| `Stop` | Turn end, whether it finished or you stopped it. |
| `SessionStart`, `SessionEnd` | Session start and end. |

- A turn end with no prompt before it counts nothing.
- No token counts.
- Only new conversations count; past ones aren't read.

`auggie --acp` runs the same hooks, so `helios acp` skips it and each prompt counts once.

## Check

`helios doctor` checks **Augment hooks**.

## Remove

```
helios setup -remove-hooks augment
```
