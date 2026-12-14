# Mistral Vibe

`helios setup` (or `helios setup vibe`) adds hooks to `~/.vibe/hooks.toml` (or `$VIBE_HOME/hooks.toml`), keeping your own. The `vibe` CLI, desktop app, and `vibe-acp` all run them.

## Events

Each hook runs `helios hook vibe`:

| Vibe hook | Recorded as |
| --- | --- |
| `pre_agent` (main agent) | Your prompt, read on your computer, then discarded. |
| `notification` (turn complete or failed) | Turn end. |
| `session_end` | Session end. |
| `post_tool` (`edit`, `write_file`) | Lines changed. |

- Turns Vibe starts on its own (such as when a background task finishes) count as agent work, not your prompt.
- Subagents don't log prompts. Their edits count toward the parent session.
- Interrupted turns end at your next prompt.
- No token counts (Vibe hooks don't report them).
- Vibe worktrees count toward their repository.
- Only new sessions count; past sessions aren't read.

## Editors and T3 Code

`vibe-acp` runs the same hooks in Zed, JetBrains IDEs, and T3 Code. `helios acp` skips Vibe so sessions count once.

## Check

`helios doctor` checks **Mistral Vibe hooks**.

If `hooks.toml` uses a `hooks = [...]` array, setup can't edit it. Rewrite them as `[[hooks]]` tables and rerun `helios setup vibe`.

## Remove

```
helios setup -remove-hooks vibe
```
