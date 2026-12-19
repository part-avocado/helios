# Commands and flags

## Report

| Command | Action |
| --- | --- |
| `helios` | Print your timeline and project totals. |
| `helios dashboard` | Open the live dashboard on localhost. Takes `-addr` (default `127.0.0.1:7878`) and `-no-open`. |
| `helios -version` | Print the installed version. |
| `helios help <command>` | Print a command's flags, as `helios <command> -h` does. |

Flags for `helios`:

| Flag | Default | Meaning |
| --- | --- | --- |
| `-since` | `7d` | How far back, in hours or days, such as `24h` or `30d`. |
| `-json` | | Print the report as JSON. |
| `-l`, `--live` | | Keep the timeline on screen, updating as you work. |
| `-every` | `3s` | With `-l`, how often to refresh. |
| `-verbose` | | List log files that couldn't be read. |
| `-claude-dir`, `-codex-dir` | | Read logs from these folders instead (comma-separated). |

## Setup and checks

| Command | Action |
| --- | --- |
| `helios setup` | Find your tools, keep Claude Code history, and install hooks and plugins. |
| `helios setup amp` | The same, for only the tools you name: `claude`, `codex`, `amp`, `opencode`, `antigravity`, `copilot`, `cursor`, `gemini`, `qwen`, `windsurf`, `cline`, `zed`, `trae`, `kiro`, `junie`, `kilo`, `augment`, `droid`, `qoder`, `crush`, `fx`, `vibe`, `t3`, or `paseo`. |
| `helios setup -project` | Write hooks into this repository for [cloud sessions](cloud.md): `.claude/settings.json`, `.codex/hooks.json`, `.agents/hooks.json`, and an OpenCode plugin. Name tools, as in `helios setup claude -project`, to write only theirs. |
| `helios acp -- <command>` | Run an [ACP agent](t3-code.md#acp-agents) and count it. `-tool name` sets the tool it counts as. |
| `helios status` | Show the synced account, each tool's hooks, records waiting to send, and the last sync. |
| `helios doctor` | Check everything that affects whether your time counts, and print a fix for each problem. Exits 1 if something needs fixing. Never prints your key. |
| `helios ping` | Check, end to end, that time recorded here reaches your site, and show which source it counts as. The site shows the ping on the Settings page. Exits 1 if something needs fixing. Run it from your agent in a cloud session, so the prompt's hook has just run. |
| `helios report` | Report a problem to the helios team through your site. It asks what went wrong (or takes `-m TEXT`) and sends it with a short trace: helios's version, the OS, what `helios doctor` finds, kept background errors, and the end of `sync.log`, with your home folder written as `~`. `-dry-run` prints what it would send and sends nothing. |
| `helios hook -check <tool>` | Print the record a hook payload on stdin would make. Writes nothing. |

`helios setup` signs in first, then applies every change without asking. It takes `-server URL`, the site to sign in to, `-yes=false`, which asks before each change, and `-remove-hooks`, before or after a tool name. It also takes `-auto-update on|off` and `-auto-sync on|off`, which turn automatic [updates](install.md#automatic-updates) and [sync](sync.md#auto-sync) on or off. Both are on by default.

## Sync

| Command | Action |
| --- | --- |
| `helios login` | Connect this computer by typing a code on the site. Pass `-server URL` the first time. `-no-open` prints the address instead of opening a browser. |
| `helios sync` | Send your records to your account. Pass `-server URL -key KEY` the first time; both are remembered. `-dry-run` prints the records without sending. `-force` sends the past year again and has the site [replace](sync.md#force) the records it has. Hooks sync on their own after you log in; `-auto off` stops that, `-auto on` restarts it. |

## Update and uninstall

| Command | Action |
| --- | --- |
| `helios update` | Install the latest version, checked against the release's checksums, and rerun setup. |
| `helios update -check` | Only check for a newer version. |
| `helios update v0.5.0` | Install a specific version, even an older one. |
| `helios update -auto off` | Only tell you about new releases instead of installing them, once a day. `-auto on`, the default, turns it back on. |
| `helios uninstall` | Remove hooks, plugins, and the PATH line; ask about the data folder; delete the binary. Takes `-yes` and `-keep-data`. See [Uninstall](uninstall.md). |
