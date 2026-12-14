# Cline

`helios setup` (or `helios setup cline`) adds hook files to `~/Documents/Cline/Hooks`, which Cline's VS Code extension and CLI both run. Each file runs `helios hook cline` for one event. On Windows the files are PowerShell scripts (`.ps1`).

## Events

| Cline hook | Recorded as |
| --- | --- |
| `UserPromptSubmit` | Your prompt, read on your computer, then discarded. |
| `TaskComplete`, `TaskCancel`, `TaskError` | Turn end. |

- Subagents' prompts and Cline's own reminders to the model (text that starts with `[SYSTEM]`) count as agent work.
- A turn end with no prompt before it counts nothing.
- No token counts.
- Only new tasks count; past tasks aren't read.

If you already have a hook file for one of these events, setup leaves it alone and says so. That event then isn't recorded.

## Check

`helios doctor` checks **Cline hooks**. In the extension, the hooks show under Cline's Hooks settings, where each can be turned off.

## Remove

```
helios setup -remove-hooks cline
```

This deletes only helios's hook files.
