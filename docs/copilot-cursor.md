# Copilot and Cursor

`helios setup` adds hooks for both:

| Tool | Setup |
| --- | --- |
| GitHub Copilot CLI and VS Code's Copilot agent | Writes `~/.copilot/hooks/helios.json`. |
| Cursor | Adds hooks to `~/.cursor/hooks.json`, keeping your own. Restart Cursor to load them. |

helios can't read either tool's transcripts, so their time comes only from hooks. It reaches your site once this computer is connected.

Copilot CLI's hooks don't name a session, so helios names one after the folder: a hash of its path, never the path.

## Remote machines and the cloud

Set up as for [Claude Code](claude-code.md#claude-code-in-the-cloud-codespaces-and-remote-machines). The hooks then send each event straight to your site.

With `HELIOS_CLOUD=1`, the installer sets up Copilot and Cursor if `~/.copilot` or `~/.cursor` exists. If Copilot hasn't made its folder yet, run `helios setup -yes copilot` to create it.
