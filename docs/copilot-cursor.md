# Copilot and Cursor

`helios setup` adds hooks for both:

| Tool | Setup |
| --- | --- |
| GitHub Copilot CLI and VS Code's Copilot agent | Writes `~/.copilot/hooks/helios.json`. |
| Cursor | Adds hooks to `~/.cursor/hooks.json`, keeping your own. Restart Cursor to load them. |

Neither tool keeps transcripts helios can read. Their time comes from hooks alone, and reaches your site only once this computer is connected with `helios sync`.

Copilot CLI's hooks name no session. helios names one after the folder: a hash of its path, never the path.

## Remote machines and the cloud

Set up as for [Claude Code](claude-code.md#claude-code-in-the-cloud-codespaces-and-remote-machines).

With `HELIOS_CLOUD=1`, the installer sets up Copilot and Cursor where `~/.copilot` or `~/.cursor` exists. If Copilot hasn't made its folder yet, run `helios setup -yes copilot`, which makes it.

The hooks then send each event straight to your site.
