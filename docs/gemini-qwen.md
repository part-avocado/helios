# Gemini CLI and Qwen Code

`helios setup` (or `helios setup gemini`, `helios setup qwen`) adds hooks to each tool's `settings.json`, keeping your own hooks and settings. Neither tool asks you to trust them.

| Tool | Settings file |
| --- | --- |
| Gemini CLI | `~/.gemini/settings.json`, or `$GEMINI_CLI_HOME/.gemini/settings.json` |
| Qwen Code | `~/.qwen/settings.json`, or `$QWEN_HOME/settings.json` |

Gemini CLI shares `~/.gemini` with [Antigravity](antigravity.md). Each tool gets its own hooks, so time counts once under whichever one you used.

## Events

| Gemini CLI hook | Qwen Code hook | Recorded as |
| --- | --- | --- |
| `BeforeAgent` | `UserPromptSubmit` | Your prompt, read on your computer, then discarded. |
| `AfterAgent` | `Stop` | Turn end. |
| `SessionStart`, `SessionEnd` | `SessionStart`, `SessionEnd` | Session start and end. |

- Only prompts you type count. Gemini CLI's own nudges to the model (text that starts with `[System`) count as agent work.
- Qwen Code skips its prompt hook for scheduled tasks, retries, and messages from other sessions. A turn end with no prompt before it counts nothing.
- Interrupted turns end at your next prompt.
- No token counts.
- Only new sessions count; past sessions aren't read.

## Editors

`gemini --experimental-acp` and `qwen --acp` run the same hooks in Zed and T3 Code. `helios acp` skips both so sessions count once.

## Check

`helios doctor` checks **Gemini CLI hooks** and **Qwen Code hooks**. In Gemini CLI, run `/hooks`. If you turned hooks off (`hooksConfig.enabled` in Gemini CLI, `disableAllHooks` in Qwen Code), helios records nothing.

## Remove

```
helios setup -remove-hooks gemini qwen
```
