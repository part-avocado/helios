# Files and folders

helios keeps its files in one folder, the journal folder:

| System | Journal folder |
| --- | --- |
| macOS | `~/Library/Application Support/helios` |
| Windows | `%LOCALAPPDATA%\helios` |
| Other | `~/.local/share/helios` |

`HELIOS_DATA_DIR` sets another folder.

| Item | Location |
| --- | --- |
| Hook journal | The journal folder. |
| Server and sync key | `server` and `key` in the journal folder. `HELIOS_SERVER` and `HELIOS_KEY` override them. |
| Account key | `account.key` in the journal folder. Keep it private. Deleting it starts a new account. |
| Project words | `vocab` in the journal folder: the identifiers in each project you worked on in the past week, so hooks count your project's own names as words. A background sync saves it once a day. Never leaves your computer. |
| Claude Code hooks | The `hooks` setting in Claude Code's `settings.json`. |
| Amp plugin | `~/.config/amp/plugins/helios.ts` |
| Settings backups | `settings.json.helios-backup`, next to the original. |
