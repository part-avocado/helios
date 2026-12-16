# Copilot and Cursor

Both tools rely on hooks because helios can't read their transcripts. Connect this computer to sync time to your site.

| Tool | What `helios setup` does |
| --- | --- |
| GitHub Copilot CLI and VS Code's Copilot agent | Writes `~/.copilot/hooks/helios.json`, or `$COPILOT_HOME/hooks/helios.json`. |
| Cursor | Adds hooks to `~/.cursor/hooks.json` and keeps yours. Restart Cursor to load them. |

setup finds Copilot when the Copilot CLI has made its folder or VS Code is installed: VS Code's Copilot agent reads the same hooks without the CLI. Copilot in Cursor, Windsurf, and other forks isn't counted: VS Code runs those hooks, not the Copilot extension.

## Claude Code's hooks

Cursor's agent also runs the hooks in Claude Code's settings, and Copilot runs those in a repository's `.claude/settings.json`. helios counts each such turn once, under Cursor or Copilot, not Claude Code. See [Extensions](extensions.md).

Copilot CLI provides no session ID. helios uses a hash of the folder path as the ID, never the path itself.

## Windows

Copilot, Cursor, Codex, and Gemini CLI run hooks in PowerShell, and Claude Code runs them in Git Bash. helios writes its path without quotes so every shell starts it. When the path has a space, as in `C:\Users\John Doe`, it uses the folder's short name. If hooks an older helios set up fail, rerun `helios setup`.

## Remote machines and the cloud

Follow [Remote sessions](cloud.md) to send hook events directly to your site.
