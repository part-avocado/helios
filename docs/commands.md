# Commands and flags

## Report

| Command | Action |
| --- | --- |
| `helios` | Print your timeline and project totals. |
| `helios dashboard` | Open the live dashboard on localhost. Takes `-addr` (default `127.0.0.1:7878`) and `-no-open`. |
| `helios -version` | Print the installed version. |

Flags for `helios`:

| Flag | Default | Meaning |
| --- | --- | --- |
| `-since` | `7d` | Range, such as `24h` or `30d`. |
| `-json` | | Print the report as JSON. |
| `-l`, `--live` | | Keep the timeline on screen, updating as you work. |
| `-every` | `3s` | With `-live`, the reread interval. |
| `-verbose` | | List log files that couldn't be read. |
| `-claude-dir`, `-codex-dir` | | Log folders to use instead (comma-separated). |

## Setup and checks

| Command | Action |
| --- | --- |
| `helios setup` | Check tools, keep history, install hooks and the Amp and OpenCode plugins. |
| `helios setup amp` | The same, for the tools you name: `claude`, `codex`, `amp`, `opencode`, `antigravity`, `copilot`, or `cursor`. |
| `helios setup -project` | Write hooks into this repository to commit, for [cloud sessions](cloud.md): `.claude/settings.json`, `.codex/hooks.json`, `.agents/hooks.json`, and an OpenCode plugin. Name tools, as in `helios setup claude -project`, to write only theirs. |
| `helios status` | Show the synced account, each tool's hooks, records waiting to send, and the last sync. |
| `helios doctor` | Check everything that decides whether your time counts, with a fix for each problem: the binary, site and key, clock, hooks, waiting records, last background error, and updates. Exits 1 if something needs fixing. Never prints your key. |
| `helios hook -check <tool>` | Print the record a hook payload on stdin would make. Writes nothing. |

`helios setup` takes `-yes` and `-remove-hooks`, before or after a tool's name.

## Sync and export

| Command | Action |
| --- | --- |
| `helios login` | Connect this computer by typing a code on the site. Pass `-server URL` the first time. `-no-open` prints the address instead of opening a browser. |
| `helios sync` | Send your records to your account. Pass `-server URL -key KEY` the first time; both are remembered. `-dry-run` prints the records and sends nothing. |
| `helios export` | Write a signed report to upload under Settings, Data. Takes `-o file` and `-since` (default `365d`). |

## Update and uninstall

| Command | Action |
| --- | --- |
| `helios update` | Download the latest helios, check it against the release's checksums, replace this one, and rerun setup. |
| `helios update -check` | Only report whether a newer version is out. |
| `helios update v0.5.0` | Install that version, even an older one. |
| `helios update -auto on` | Install new releases automatically. `-auto off` stops it. |
| `helios uninstall` | Remove hooks, the Amp and OpenCode plugins, and the PATH line; ask about the journal folder; delete the binary. Takes `-yes` and `-keep-data`. See [Uninstall](uninstall.md). |
