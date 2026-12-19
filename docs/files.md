# Files and folders

helios keeps its files in one data folder:

| System | Data folder |
| --- | --- |
| macOS | `~/Library/Application Support/helios` |
| Windows | `%LOCALAPPDATA%\helios` |
| Other | `~/.local/share/helios`, or `$XDG_DATA_HOME/helios` |

`HELIOS_DATA_DIR` sets another folder.

| Item | Location |
| --- | --- |
| Journal | `events-YYYY-MM.jsonl` in the data folder. Hooks write a line here for each event. |
| Server and sync key | `server` and `key` in the data folder. `HELIOS_SERVER` and `HELIOS_KEY` override them. |
| Account key | `account.key` in the data folder. Keep it private. Deleting it starts a new account. |
| Project words | `vocab`: names used in your projects from the past week, so hooks count them as words. Updated once a day. Never leaves your computer. |
| Claude Code hooks | The `hooks` setting in Claude Code's `settings.json`. |
| Codex hooks | `~/.codex/hooks.json`, plus a `notify` line in `~/.codex/config.toml`. |
| Copilot hooks | `~/.copilot/hooks/helios.json`, or `$COPILOT_HOME/hooks/helios.json`. |
| Cursor hooks | `~/.cursor/hooks.json` |
| Antigravity hooks | The `helios` group in `~/.gemini/config/hooks.json`. |
| fx hooks | `~/.fx/hooks.json`, or `$FX_HOME/hooks.json`. |
| Mistral Vibe hooks | The block between the `# helios:` lines in `~/.vibe/hooks.toml`, or `$VIBE_HOME/hooks.toml`. |
| Gemini CLI hooks | The `hooks` setting in `~/.gemini/settings.json`, or `$GEMINI_CLI_HOME/.gemini/settings.json`. |
| Qwen Code hooks | The `hooks` setting in `~/.qwen/settings.json`, or `$QWEN_HOME/settings.json`. |
| Windsurf hooks | `~/.codeium/windsurf/hooks.json` |
| Cline hooks | The files in `~/Documents/Cline/Hooks` that start with a `# helios:` line. |
| Zed settings | The `helios` entry of `context_servers` and the `client` entry of `log` in `~/.config/zed/settings.json`, or `%APPDATA%\Zed\settings.json` on Windows. |
| Zed's log, read so far | `zed-log.json` in the data folder: how far into Zed's log helios has read. `zed-watch-*` files name the folder of each open Zed window. |
| Trae hooks | `~/.trae/hooks.json` and `~/.trae-cn/hooks.json`. |
| Kiro hooks | `~/.kiro/hooks/helios.json` |
| Junie hooks | The `hooks` setting in `~/.junie/config.json`. |
| Kilo Code plugin | `~/.config/kilo/plugin/helios.ts` |
| Augment hooks | The `hooks` setting in `~/.augment/settings.json`. |
| Factory Droid hooks | `~/.factory/hooks.json`, or the `hooks` setting in `~/.factory/settings.json` when there is no `hooks.json`. |
| Qoder hooks | The `hooks` setting in `~/.qoder/settings.json`. |
| Crush hooks | The `hooks` setting in `~/.config/crush/crush.json`, or `%LOCALAPPDATA%\crush\crush.json` on Windows. |
| T3 Code's ACP agents | `~/.t3/userdata/settings.json`, or `$T3CODE_HOME/userdata/settings.json`. |
| Paseo's ACP agents | `~/.paseo/config.json`, or `$PASEO_HOME/config.json`. |
| Worktrees seen | `worktrees`: each worktree's folder and project, so a deleted one still counts toward its repository. |
| Folder projects | `hook-projects.json`: the project of each folder hooks ran in, so they don't ask git each time. Looked up again when the repository's git config changes. |
| Amp plugin | `~/.config/amp/plugins/helios.ts` |
| OpenCode plugin | `~/.config/opencode/plugins/helios.ts` |
| Settings backups | `settings.json.helios-backup`, next to the original. |
