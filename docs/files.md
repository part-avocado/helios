# Files and folders

helios keeps its files in one data folder:

| System | Data folder |
| --- | --- |
| macOS | `~/Library/Application Support/helios` |
| Windows | `%LOCALAPPDATA%\helios` |
| Other | `~/.local/share/helios` |

`HELIOS_DATA_DIR` sets another folder.

| Item | Location |
| --- | --- |
| Journal | The data folder. Hooks write a line here for each event. |
| Server and sync key | `server` and `key` in the data folder. `HELIOS_SERVER` and `HELIOS_KEY` override them. |
| Account key | `account.key` in the data folder. Keep it private. Deleting it starts a new account. |
| Project words | `vocab` in the data folder: names used in your projects from the past week, so hooks count them as words. Updated once a day. Never leaves your computer. |
| Claude Code hooks | The `hooks` setting in Claude Code's `settings.json`. |
| Amp plugin | `~/.config/amp/plugins/helios.ts` |
| Settings backups | `settings.json.helios-backup`, next to the original. |
