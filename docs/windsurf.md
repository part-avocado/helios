# Windsurf

`helios setup` (or `helios setup windsurf`) adds hooks to `~/.codeium/windsurf/hooks.json`, keeping your own. Cascade runs them.

## Events

Each hook runs `helios hook windsurf`:

| Cascade hook | Recorded as |
| --- | --- |
| `pre_user_prompt` | Your prompt, read on your computer, then discarded. |
| `post_cascade_response` | Turn end. |
| `post_write_code` | Lines changed. |
| `post_cascade_response_with_transcript` | The [skills](skills.md) the turn loaded. |

- The session is the Cascade conversation. Its project is the workspace the hook runs in.
- A response with no prompt before it counts nothing.
- No token counts.
- For the last hook, Cascade writes each conversation's transcript to `~/.windsurf/transcripts`, which it keeps to 100 files. helios reads only which skills a turn loaded from it.
- Only new conversations count; past ones aren't read.

## Devin Desktop

Windsurf is now Devin Desktop, which runs these hooks only for Cascade, its legacy agent. Its new agent, Devin Local, runs your [Claude Code](claude-code.md) hooks, as Devin CLI does. helios counts that time under Devin, in the project Devin names, not under Claude Code. Set up Claude Code's hooks (`helios setup claude`) for it to count.

The Claude Code and Codex extensions in Devin Desktop count as Claude Code and Codex. See [Extensions](extensions.md).

## Check

`helios doctor` checks **Windsurf hooks**.

## Remove

```
helios setup -remove-hooks windsurf
```
