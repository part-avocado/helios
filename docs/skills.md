# Skills

The dashboard's **Skills** table lists each agent skill your tools loaded, where it's installed, and how many times it was loaded. helios finds skills on your computer and sends only each one's name and where it's from.

## Where a skill is from

| From | Its `SKILL.md` is in |
| --- | --- |
| Personal | A skills folder in a dot folder of your home folder, such as `~/.claude/skills`, `~/.copilot/skills`, `~/.agents/skills`, `~/.config/amp/skills`, or `~/.codeium/windsurf/skills`. |
| Project | A skills folder in a project's dot folder, such as `.claude/skills`, `.github/skills`, or `.agents/skills`. |
| Plugin | A skills folder that a plugin or extension brought. |

Skills built into a tool and skills not on this computer count nothing, nor do skills a Claude Code or Codex subagent loads.

## How each tool counts

| Tool | Read from |
| --- | --- |
| Claude Code | Its logs, at each sync. Each load counts. |
| Codex | Its logs, at each sync: a skill you pick, a command that reads its `SKILL.md` or runs a script in its `scripts` folder, and the `skills.read` tool. Once per turn. Logs in another Codex home, such as one a T3 Code or Paseo provider sets, count that home's skills as personal. |
| GitHub Copilot, Cursor | The transcript its turn-end hook names. Once per turn. Cursor names one only while its transcripts are on. |
| Windsurf | The transcript Cascade writes for helios's `post_cascade_response_with_transcript` hook. Once per turn. |
| Amp, OpenCode 1, Kilo Code | helios's plugin, which names each skill the agent called for. Once per turn. |
| Other tools | The transcript their turn-end hook names, if it names one, as Gemini CLI's does. Once per turn. |

In a transcript, a skill counts when a tool call reads its `SKILL.md` or calls the skill tool with its name. Text you or the agent wrote, a tool's output, and the list of skills a tool gives its agent count nothing.

Only turns after you set up or update helios count skills, apart from Claude Code's and Codex's, which a [forced sync](sync.md#force) reads back.

## What's sent

Each skill's name and where it's from. Never its path, contents, arguments, or the list of skills you have installed. See [Privacy](privacy.md).
