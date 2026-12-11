# Mistral Vibe

`helios setup` (or `helios setup vibe`) adds hooks to Mistral Vibe's hooks file, `~/.vibe/hooks.toml`, or `$VIBE_HOME/hooks.toml` if set. The `vibe` CLI, the desktop app, and `vibe-acp` in an editor all run them. helios's hooks sit between two `# helios:` lines, and the rest of the file is kept as it was.

## Events

Each hook runs `helios hook vibe`:

| Vibe hook | Recorded as |
| --- | --- |
| `pre_agent`, for the main agent | Your prompt, read on your computer, then discarded. |
| `notification`, when a turn completes or fails | Turn end. |
| `session_end` | Session end. |
| `post_tool`, for `edit` and `write_file` | Lines the edit changed. |

- A turn Vibe starts on its own, such as when a background task finishes, counts as the agent's work, not your prompt.
- Subagents run no prompt hook. Their edits count toward the session that started them.
- An interrupted turn runs no hook, so it ends at your next prompt.
- Other tool calls start no helios, so the hooks stay cheap on slow computers.
- The hooks report no tokens, so turns have no token counts.
- A session in one of Vibe's worktrees counts toward the repository it came from.
- Time counts from setup on. helios doesn't read Vibe's saved sessions, so past sessions don't count.

## Editors and T3 Code

`vibe-acp` runs the same hooks, so a Vibe session in Zed, a JetBrains IDE, or T3 Code counts once. `helios acp` passes Vibe through without recording it.

## Check

`helios doctor` lists **Mistral Vibe hooks** and says whether they run this helios.

If your `hooks.toml` keeps its hooks in a `hooks = [...]` array, setup can't add to it. Write them as `[[hooks]]` tables, then rerun `helios setup vibe`.

## Remove

```
helios setup -remove-hooks vibe
```
