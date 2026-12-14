# Copilot and Cursor

Both tools rely on hooks because helios can't read their transcripts. Connect this computer to sync time to your site.

| Tool | What `helios setup` does |
| --- | --- |
| GitHub Copilot CLI and VS Code's Copilot agent | Writes `~/.copilot/hooks/helios.json`. |
| Cursor | Adds hooks to `~/.cursor/hooks.json` and keeps yours. Restart Cursor to load them. |

Copilot CLI provides no session ID. helios uses a hash of the folder path as the ID, never the path itself.

## Remote machines and the cloud

Follow [Remote sessions](cloud.md) to send hook events directly to your site.
