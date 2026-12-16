# Extensions in VS Code and its forks

An AI extension counts under its own tool, in any editor it runs in: VS Code, Cursor, Windsurf (Devin Desktop), Trae, Kiro, Qoder, VSCodium, and the rest. Each extension runs the same agent as its CLI and reads the same hooks, so `helios setup` covers it once that tool is set up.

| Extension | Counts as | How |
| --- | --- | --- |
| Claude Code | Claude Code | The extension runs Claude Code itself. It runs the hooks in `~/.claude/settings.json` and writes the same transcripts. |
| Codex | Codex | The extension runs Codex itself and writes the same session logs. Its `notify` runs after each turn. Hooks run once trusted; see [Codex](codex.md). |
| GitHub Copilot | GitHub Copilot | VS Code only. VS Code runs the hooks in `~/.copilot/hooks`. Forks don't count Copilot: they can't install Microsoft's Copilot extensions from their marketplace, and the hooks run in VS Code itself, not in the extension. |
| Cline | Cline | The extension runs the hook files in `~/Documents/Cline/Hooks` in any editor. |
| Kilo Code | Kilo Code | The extension runs Kilo Code's CLI, which loads helios's plugin. |
| Augment | Augment | The extension reads `~/.augment/settings.json`. |

The project is the folder the agent works in, as with the CLI. VS Code's own Claude and Codex agents, chosen under **Session Target**, run Claude Code and Codex, so they count under those tools too.

## A turn counts once

Some editors also run the hooks in Claude Code's settings for their own agent. helios recognizes each and counts the turn under that agent, once:

| Agent | Counts as |
| --- | --- |
| Cursor's agent, in the editor and CLI | Cursor. Its own hooks record it; the copy from Claude Code's settings counts only if those hooks are missing. |
| Devin Local in Devin Desktop, and Devin CLI | Devin, in the project Devin names. |
| Trae's agent, with **Import Hook configuration in CLAUDE** on | Trae, the same way as Cursor. |
| Copilot, with a repository's `.claude/settings.json` | GitHub Copilot, the same way as Cursor. |

The Claude Code extension running in any of these editors still counts as Claude Code.

## Not counted

- Inline completions, such as Copilot's and Cursor Tab: no prompt marks a turn.
- Copilot in a fork, and Copilot in JetBrains IDEs.
