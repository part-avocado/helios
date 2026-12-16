# Trae

`helios setup` (or `helios setup trae`) adds hooks to Trae's global `hooks.json`, keeping your own:

| Build | Hooks file |
| --- | --- |
| Trae | `~/.trae/hooks.json` |
| Trae CN | `~/.trae-cn/hooks.json` |

Setup writes only the files of the builds it finds.

## Turn them on

Trae runs hooks only once you allow them. In Trae, open **Settings**, **Hooks**, choose **Global**, and turn the hooks on. Set hook commands to **Run Automatically Locally**: in the sandbox, helios can't write its journal.

## Events

| Trae hook | Recorded as |
| --- | --- |
| `UserPromptSubmit` | Your prompt, read on your computer, then discarded. |
| `Stop` | Turn end. |
| `SessionStart` | Session start. |

- A turn end with no prompt before it counts nothing.
- No token counts.
- Only new sessions count; past ones aren't read.
- With **Import Hook configuration in CLAUDE** on, Trae also runs Claude Code's hooks. helios counts those turns under Trae, once.

## Check

`helios doctor` checks **Trae hooks**.

## Remove

```
helios setup -remove-hooks trae
```
