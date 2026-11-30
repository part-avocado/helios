# helios
[![Latest Build](https://github.com/part-avocado/helios/actions/workflows/ci.yml/badge.svg)](https://github.com/part-avocado/helios/actions/workflows/ci.yml)

See how much time you actually spend working with AI coding tools, per project.

Nothing to keep running:

- **Claude Code and Codex:** helios reads the logs they already write.
- **Amp, OpenCode, Antigravity, GitHub Copilot, and Cursor:** hooks and plugins that `helios setup` adds.
- **Machines that go away** (Claude Code on the web, Codex cloud, Amp's cloud, a Codespace, OpenCode or Antigravity on a server): see [Remote sessions](docs/cloud.md).
- **Chats** in Claude on the web and other chat apps: see [Connectors](docs/connectors.md).

Full docs: [`docs/`](docs/README.md).

## Install

macOS, Linux, or Git Bash on Windows:

```sh
curl -fsSL https://raw.githubusercontent.com/part-avocado/helios/main/install.sh | sh
```

Windows (PowerShell):

```powershell
irm https://raw.githubusercontent.com/part-avocado/helios/main/install.ps1 | iex
```

The installer downloads the binary for your computer, checks its checksum, puts it on your PATH, and runs `helios setup`. No admin rights. It installs to `~/.local/bin`, or `%LOCALAPPDATA%\Programs\helios` on Windows.

With Go 1.25 or later: `go install github.com/part-avocado/helios/cmd/helios@latest`.

Details: [Install](docs/install.md).

### Setup

`helios setup` lists the tools it found and offers each change: keep Claude Code transcripts past 30 days, and add each tool's hooks or plugin. It changes nothing without a yes, keeps your own hooks, and is safe to rerun.

- **One tool:** `helios setup claude`, `codex`, `amp`, `opencode`, `antigravity`, `copilot`, or `cursor`.
- **Cloud sessions of a repository:** run `helios setup -project` in it and commit what it writes.
- **Remove hooks:** `helios setup -remove-hooks`, or `helios setup -remove-hooks amp` for one tool.

Details: [helios setup](docs/setup.md).

### Update

| Command | Action |
| --- | --- |
| `helios update` | Install the latest release, checksum checked, and rerun setup. Same as running the installer again. |
| `helios update -check` | Only report whether a newer version is out. |
| `helios update v0.5.0` | Install that version, even an older one. |
| `helios update -auto on` | Turn on automatic updates. `-auto off` stops them. |

A background sync checks for a new release once a day, and `helios` prints one line about it. Nothing installs by itself unless automatic updates are on. Then each new release is installed once it matches the release's checksums, and the old one is kept as `helios.old`.

### Uninstall

`helios uninstall` removes every hook and plugin and the installer's PATH line, then deletes the binary. It asks before deleting the data folder: `-yes` deletes it, `-keep-data` keeps it. Details: [Uninstall](docs/uninstall.md).

## Use

```sh
helios               # last 7 days
helios -since 30d
helios -json         # the same report as data
helios -l            # keep it on screen, updating as you work (also --live)
helios dashboard     # live charts in your browser, served on localhost only
helios export -o stats.json   # signed report to upload on the website, under Settings, Data
```

**ENGAGED** is the time you spend working with your AI tools. Prompt text is never stored.

The report also shows three line counts per project:

| Column | Meaning |
| --- | --- |
| **AGENT LINES** | Lines agents changed, from Claude Code's Edit, MultiEdit, and Write calls and Codex's `apply_patch`. |
| **KEPT** | Agent-added lines that later turned up in your commits. |
| **COMMITTED** | Lines your commits added in the window. |

A session that looks busy but leaves nothing in git shows up here. Lines are matched by a hash; the code is not kept.

More: [The report](docs/report.md), [Commands and flags](docs/commands.md), [Lines of code](docs/lines.md).

## Supported tools

| Tool | Source |
| --- | --- |
| Claude Code | `$CLAUDE_CONFIG_DIR` (comma-separated), `~/.claude`, `~/.config/claude` |
| Codex CLI and IDE extension | `$CODEX_HOME`, `~/.codex` (`sessions` and `archived_sessions`, including `.jsonl.zst`) |
| Amp CLI and editor extensions | The journal, written by the plugin in `~/.config/amp/plugins/helios.ts` |
| Amp cloud threads (the Amp app, ampcode.com) | Your helios site, sent by the cloud plugin, [`amp/helios-cloud.ts`](amp/helios-cloud.ts) |
| GitHub Copilot CLI and VS Code agent | The journal, written by hooks in `~/.copilot/hooks/helios.json` |
| Cursor | The journal, written by hooks in `~/.cursor/hooks.json` |
| OpenCode 1 and 2 | The journal, written by the plugin in `~/.config/opencode/plugins/helios.ts` (`$OPENCODE_CONFIG_DIR`, `$XDG_CONFIG_HOME`). Past sessions, kept in SQLite, aren't read. |
| Antigravity (App, CLI, and IDE) | The journal, written by hooks in `~/.gemini/config/hooks.json` |
| Claude Code on the web, Codex cloud, OpenCode or Antigravity on a remote VM | Your helios site, sent by hooks in cloud mode (`helios setup -project` commits them to the repository) |
| Claude on the web, the Claude apps, ChatGPT, and other MCP chat apps | Your helios site, through its connector at `/mcp` |
| Any other harness | The journal, written by `helios hook <tool>`. See [Add your own harness](docs/own-harness.md). |

Override the Claude Code and Codex folders with `-claude-dir` and `-codex-dir`.

Each tool has a page: [Claude Code](docs/claude-code.md), [Codex](docs/codex.md), [Amp](docs/amp.md), [Copilot and Cursor](docs/copilot-cursor.md), [OpenCode](docs/opencode.md), [Antigravity](docs/antigravity.md).

### The journal

Hooks and plugins run `helios hook <tool>`. Each run appends one line to a journal: time, event, session, folder, and the prompt's word counts and fingerprint. Never its text.

| System | Journal folder |
| --- | --- |
| macOS | `~/Library/Application Support/helios` |
| Windows | `%LOCALAPPDATA%\helios` |
| Other | `~/.local/share/helios` |

`HELIOS_DATA_DIR` sets another folder.

The report uses a session's transcript when it exists and the journal otherwise. History survives after Claude Code deletes transcripts.

### Amp's cloud

Threads started in the Amp app or on ampcode.com run in Amp's cloud. To count them, open Settings, Setup, **Amp cloud threads** on your helios site, make a key, and paste the prompt shown into any Amp thread. No computer of yours is needed. Steps and checks: [Amp](docs/amp.md).

## Accounts and sync

On the website, sign in with Hack Club and open the dashboard. It shows the commands that connect a computer: the installer, then

```sh
helios login -server https://your-site
```

1. It prints a code like `BCDF-GHJK` and opens `/connect` on the site.
2. Sign in, type the code, and confirm the computer ID shown.
3. helios saves the sync key and syncs.

- A code lasts 10 minutes, works once, and must be typed. A link someone sends you can't connect their computer to your account.
- `-no-open` prints the address instead of opening a browser.
- No browser at all: `helios sync -server https://your-site -key tdk_...`, with a key from Settings.

Afterwards hooks sync in the background. `sync` sends one record per prompt and turn end: time, word counts, tokens, and lines. Never text. The key can only upload.

helios credits nothing itself. Programs that pay or credit hours read time through the [Stats API](docs/run-server.md#stats-api) and decide what counts.

More: [Sync](docs/sync.md), [The dashboard](docs/dashboard.md), [Public profile](docs/dashboard.md#profile), [Verification keys](docs/dashboard.md#verification-keys).

## Privacy

Chat logs and prompt text never leave your machine.

- helios reads timestamps, token counts, line counts, and working directories.
- Prompt text is read in memory to count its words, then dropped. It is never stored, printed, or uploaded.
- Hooks send your site one record per prompt and turn end, without text. The site keeps records in R2 for good.

Details: [Privacy](docs/privacy.md).

## The website

`site/` is the website: a landing page, docs, the dashboard, and settings. `worker/` serves it on Cloudflare Workers, with D1, R2, and a Durable Object per account. There is no other backend.

- People sign in with Hack Club Auth.
- Synced stats are kept in D1.
- Every report is kept in R2 for reviewers.

The same files are built into the binary, so `helios dashboard` serves the dashboard with live data from this machine, with no account.

Hosting guide: [Running a server](docs/run-server.md). It covers:

- [Deploy to Cloudflare](docs/run-server.md#cloudflare), with every setting and limit;
- [The review app](docs/run-server.md#review-app): levels, bans, and API keys;
- [Stats API](docs/run-server.md#stats-api) and [Public API](docs/run-server.md#public-api);
- [Sign in with helios](docs/run-server.md#sign-in-with-helios);
- [Hosting cost](docs/run-server.md#hosting-cost).

### Run it locally

```sh
cd worker
npm install
cp .dev.vars.example .dev.vars   # signs you in as DEV_LOGIN, on localhost only
npm run dev
```

It runs at `http://localhost:8787`, with a local database and bucket.

To sync a test computer to it without touching your real server and key, give the command its own data folder:

```sh
HELIOS_DATA_DIR=/tmp/td helios sync -server http://localhost:8787 -key tdk_...
```

### Deploy

From `worker/`: `npx wrangler login`, then `npm run deploy`. Use `npm run deploy`, not `npx wrangler deploy` alone: it applies the D1 migrations first.

### Server notes

- **Deleted accounts.** The log stays; the reports kept in full go.
- **Limits.** Past an upload limit the site answers 429 with `Retry-After`, and helios keeps the records to send later.
- **Caps.** A record claiming more than 200 million tokens or a million lines is cut to that and flagged for review.
- **Old versions.** With `MIN_VERSION` set, the CLI API answers older helios versions with 426 and "run `helios update`".

### Migrations

| Migration | Change |
| --- | --- |
| 0008 | Adds the table of read keys. |
| 0009 | Keeps each computer's work blocks for the review graphs. |
| 0010 | Adds sign-in codes. |
| 0011 | Adds profile handles and the choice of which projects a profile names. |
| 0012 | Makes every ban last until lifted. Expired timed bans are marked lifted. Ones still in force become permanent, keeping their old end in `was_until`. |

## Developing

### Docs

The docs are the Markdown pages in [`docs/`](docs/README.md). `site/docs.html` is built from them: after editing one, run `npm run docs` in `worker` and commit both.

### Tests

`npm test`, in `worker`, runs the Worker's tests.

### Load tests

`node scripts/loadtest.ts`, with `npx wrangler dev` running, sends records from 200 accounts at a heavy honest pace, plus one first sync of a year. It prints latency percentiles and exits 1 if any upload was refused.

It makes its own accounts in the local database and talks only to localhost unless given `--remote` and `--keys`. Never point it at production.

### Releasing

Pushing a tag such as `v0.1.0` runs `.github/workflows/release.yml`. It builds every binary with `scripts/build-release.sh` and publishes them, with `checksums.txt`, as the release the installers download.

## License

GNU Affero General Public License v3.0. See [LICENSE](LICENSE).

- The bundled English word list is from SCOWL; see [internal/textscore/WORDS-LICENSE](internal/textscore/WORDS-LICENSE).
- The letter-pair table in `internal/textscore/letterpairs.bin` holds statistics computed from Hermit Dave's [FrequencyWords](https://github.com/hermitdave/FrequencyWords) lists, which are CC BY-SA 4.0. `scripts/letter-pairs.py` rebuilds it.
