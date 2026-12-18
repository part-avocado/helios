# helios
[![Latest Build](https://github.com/part-avocado/helios/actions/workflows/ci.yml/badge.svg)](https://github.com/part-avocado/helios/actions/workflows/ci.yml)

See how much time you spend working with AI coding tools, per project. Nothing to keep running:

- **Claude Code, Codex, and fx:** helios reads the logs they already write.
- **T3 Code and other ACP apps:** a T3 Code thread counts under the agent it runs, and `helios acp` counts any other ACP agent.
- **Pi Durable:** the host program installs helios's extension, [`pi-durable/helios.ts`](pi-durable/helios.ts).
- **Amp, OpenCode, Antigravity, Mistral Vibe, GitHub Copilot, Cursor, Gemini CLI, Qwen Code, Windsurf, Cline, Zed, Trae, Kiro, Junie, Kilo Code, Augment, Factory Droid, Qoder, and Crush:** `helios setup` adds hooks, plugins, or settings.
- **Cloud sessions** (Claude Code on the web, Codex cloud, Amp's cloud, Codespaces, remote servers): see [Remote sessions](docs/cloud.md).
- **Chat apps** such as claude.ai: see [Connectors](docs/connectors.md).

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

The installer downloads and checks the binary, installs it to `~/.local/bin` (or `%LOCALAPPDATA%\Programs\helios` on Windows) without admin rights, adds it to your PATH, and runs `helios setup`.

With Go 1.25 or later: `go install github.com/part-avocado/helios/cmd/helios@latest`.

Details: [Install](docs/install.md).

### Setup

`helios setup` signs you in to your helios site first, making your account if you're new, and stops until you do. Then it finds your tools and configures them without asking: keep Claude Code transcripts past 30 days, and add each tool's hooks or plugin. It keeps your own hooks and is safe to rerun.

- **One tool:** `helios setup claude`, `codex`, `amp`, `opencode`, `antigravity`, `copilot`, `cursor`, `gemini`, `qwen`, `windsurf`, `cline`, `zed`, `trae`, `kiro`, `junie`, `kilo`, `augment`, `droid`, `qoder`, `crush`, `fx`, `vibe`, or `t3`.
- **Cloud sessions of a repository:** run `helios setup -project` in it and commit what it writes.
- **Remove hooks:** `helios setup -remove-hooks`, or `helios setup -remove-hooks amp` for one tool.

Details: [helios setup](docs/setup.md).

### Update

| Command | Action |
| --- | --- |
| `helios update` | Install the latest release and rerun setup. Same as running the installer again. |
| `helios update -check` | Only check for a newer version. |
| `helios update v0.5.0` | Install a specific version, even an older one. |
| `helios update -auto off` | Turn off automatic updates. `-auto on` turns them back on. |

helios checks for a new release once a day, in the background, and installs it once it matches the checksums. The old one is kept as `helios.old`. With automatic updates off, it only prints a line about the release.

### Uninstall

`helios uninstall` removes all hooks, plugins, and the installer's PATH line, then deletes the binary. It asks before deleting the data folder: `-yes` deletes it, `-keep-data` keeps it. Details: [Uninstall](docs/uninstall.md).

## Use

```sh
helios               # last 7 days
helios -since 30d
helios -json         # the same report as data
helios -l            # stay on screen, updating as you work (also --live)
helios dashboard     # live charts in your browser, on localhost only
```

**ACTIVE** is the time you spend working with your AI tools. Prompt text is never stored.

Each project also has three line counts:

| Column | Meaning |
| --- | --- |
| **AGENT LINES** | Lines agents changed, from Claude Code's Edit, MultiEdit, and Write calls and Codex's `apply_patch`. |
| **KEPT** | Lines agents added that later appeared in your commits. |
| **COMMITTED** | Lines your commits added in the period. |

So a busy-looking session that leaves nothing in git stands out. Lines are compared by hash; the code is not kept.

More: [The report](docs/report.md), [Commands and flags](docs/commands.md), [Lines of code](docs/lines.md).

## Supported tools

| Tool | Source |
| --- | --- |
| Claude Code | `$CLAUDE_CONFIG_DIR` (comma-separated), `~/.claude`, `~/.config/claude` |
| Codex CLI and IDE extension | `$CODEX_HOME`, `~/.codex` (`sessions` and `archived_sessions`, including `.jsonl.zst`) |
| Amp CLI and editor extensions | The journal, written by the plugin in `~/.config/amp/plugins/helios.ts` |
| Amp cloud threads (the Amp app, ampcode.com) | Your helios site, sent by the cloud plugin, [`amp/helios-cloud.ts`](amp/helios-cloud.ts) |
| GitHub Copilot CLI and VS Code agent | The journal, written by hooks in `~/.copilot/hooks/helios.json` (`$COPILOT_HOME`) |
| Cursor | The journal, written by hooks in `~/.cursor/hooks.json` |
| OpenCode 1 and 2 | The journal, written by the plugin in `~/.config/opencode/plugins/helios.ts` (`$OPENCODE_CONFIG_DIR`, `$XDG_CONFIG_HOME`). Past sessions, kept in SQLite, aren't read. |
| fx | `$FX_HOME/sessions/v2`, `~/.fx/sessions/v2`, plus hooks in `~/.fx/hooks.json` once fx's hooks ship |
| Pi Durable | The journal, written by the extension the host installs, [`pi-durable/helios.ts`](pi-durable/helios.ts) |
| Antigravity (App, CLI, and IDE) | The journal, written by hooks in `~/.gemini/config/hooks.json` |
| Mistral Vibe (CLI, app, and `vibe-acp`) | The journal, written by hooks in `~/.vibe/hooks.toml` (`$VIBE_HOME`) |
| Gemini CLI and Qwen Code | The journal, written by hooks in `~/.gemini/settings.json` and `~/.qwen/settings.json` |
| Windsurf (Cascade) | The journal, written by hooks in `~/.codeium/windsurf/hooks.json` |
| Cline (VS Code and CLI) | The journal, written by hook files in `~/Documents/Cline/Hooks` |
| Zed (its own agent, and external agents nothing else counts) | The journal, written by `helios zed` from Zed's log, which `helios setup zed` sets up |
| Trae and Trae CN | The journal, written by hooks in `~/.trae/hooks.json` and `~/.trae-cn/hooks.json` |
| Kiro (CLI V3 and IDE) | The journal, written by hooks in `~/.kiro/hooks/helios.json` |
| Junie (CLI and JetBrains IDEs) | The journal, written by hooks in `~/.junie/config.json` |
| Kilo Code (CLI, VS Code, JetBrains) | The journal, written by the plugin in `~/.config/kilo/plugin/helios.ts` |
| Augment (Auggie, VS Code, JetBrains) | The journal, written by hooks in `~/.augment/settings.json` |
| Factory Droid | The journal, written by hooks in `~/.factory/hooks.json` or `~/.factory/settings.json` |
| Qoder (CLI and IDE) | The journal, written by hooks in `~/.qoder/settings.json` |
| Crush | The journal, written by hooks in `~/.config/crush/crush.json` |
| Claude Code on the web, Codex cloud, OpenCode or Antigravity on a remote VM | Your helios site, sent by hooks in cloud mode (`helios setup -project` commits them to the repository) |
| Claude on the web, the Claude apps, ChatGPT, and other MCP chat apps | Your helios site, through its connector at `/mcp` |
| T3 Code | Each thread counts under its agent. Local ACP agents run through `helios acp`, which `helios setup t3` sets up. Worktree threads count toward their repository. |
| ACP agents in Zed, JetBrains, and other apps | The journal, written by `helios acp -- <agent command>` |
| Any other harness | The journal, written by `helios hook <tool>`. See [Add your own harness](docs/own-harness.md). |

Override the Claude Code and Codex folders with `-claude-dir` and `-codex-dir`.

Each tool has a page: [Claude Code](docs/claude-code.md), [Codex](docs/codex.md), [Amp](docs/amp.md), [Copilot and Cursor](docs/copilot-cursor.md), [OpenCode](docs/opencode.md), [Antigravity](docs/antigravity.md), [Mistral Vibe](docs/vibe.md), [Gemini CLI and Qwen Code](docs/gemini-qwen.md), [Windsurf](docs/windsurf.md), [Cline](docs/cline.md), [Zed](docs/zed.md), [Trae](docs/trae.md), [Kiro](docs/kiro.md), [Junie](docs/junie.md), [Kilo Code](docs/kilo-code.md), [Augment](docs/augment.md), [Factory Droid](docs/droid.md), [Qoder](docs/qoder.md), [Crush](docs/crush.md), [fx](docs/fx.md), [Pi Durable](docs/pi-durable.md), [T3 Code and ACP](docs/t3-code.md).

### The journal

Hooks and plugins run `helios hook <tool>`, which adds a line to a journal in the data folder: time, event, session, folder, and the prompt's word counts and fingerprint. Never its text.

| System | Data folder |
| --- | --- |
| macOS | `~/Library/Application Support/helios` |
| Windows | `%LOCALAPPDATA%\helios` |
| Other | `~/.local/share/helios` |

`HELIOS_DATA_DIR` sets another folder.

The report uses a session's transcript if it exists, and the journal otherwise, so history survives after Claude Code deletes transcripts.

### Amp's cloud

Threads started in the Amp app or on ampcode.com run in Amp's cloud. To count them, open Settings, Setup on your helios site, choose **Amp app or ampcode.com**, make a key, and paste the prompt shown into any Amp thread. No computer needed. Details: [Amp](docs/amp.md).

## Accounts and sync

On the site, sign in with Hack Club and open the dashboard. It shows the commands to connect a computer: the installer, then

```sh
helios login -server https://your-site
```

1. It prints a code like `BCDF-GHJK` and opens `/connect` on the site.
2. Sign in, type the code, and confirm the source ID shown.
3. helios saves the sync key and syncs.

- A code lasts 10 minutes, works once, and must be typed, so nobody can send you a link that connects their computer to your account.
- `-no-open` prints the address instead of opening a browser.
- No browser at all: `helios sync -server https://your-site -key tdk_...`, with a key from Settings.

Then hooks sync in the background: one record per prompt and turn end, with time, word counts, tokens, and lines. Never text. The key can only upload.

helios doesn't credit hours. People [submit](docs/dashboard.md#submit) a project's hours on the site, and programs that pay or credit hours read them through the [Submissions API](docs/run-server.md#submissions-api) and decide what counts.

More: [Sync](docs/sync.md), [The dashboard](docs/dashboard.md), [Public profile](docs/dashboard.md#profile), [Verification keys](docs/dashboard.md#verification-keys).

## Privacy

Chat logs and prompt text never leave your machine.

- helios reads timestamps, token counts, line counts, and working folders.
- Prompt text is read in memory to count its words, then dropped. It's never stored, printed, or uploaded.
- Hooks send your site one record per prompt and turn end, without text. The site keeps records in R2 for good.

Details: [Privacy](docs/privacy.md).

## The website

`site/` is the website: a landing page, docs, the dashboard, and settings. `server/` is the Rails app that serves it, with sign-in through Hack Club Auth, synced stats in SQLite, and every report and record in object storage for reviewers. It runs as a Docker image (`Dockerfile`), or on Cloudflare, where `worker/` runs the same image as a container and lends it D1 and R2.

The same files are built into the binary, so `helios dashboard` serves the dashboard with live data from this computer, no account needed.

Hosting guide: [Running a server](docs/run-server.md). It covers:

- [Deploy with Docker](docs/run-server.md#docker) or [to Cloudflare](docs/run-server.md#cloudflare), and [every setting and limit](docs/run-server.md#settings);
- [The review app](docs/run-server.md#review-app): levels, bans, and API keys;
- [Submissions API](docs/run-server.md#submissions-api), [Stats API](docs/run-server.md#stats-api), and [Public API](docs/run-server.md#public-api);
- [Sign in with helios](docs/run-server.md#sign-in-with-helios);
- [Hosting cost](docs/run-server.md#hosting-cost).

### Run it locally

You need Ruby 3.4 and Node.js 22 or later.

```sh
(cd server && bundle install)
cd worker
npm install
cp .dev.vars.example .dev.vars   # signs you in as DEV_LOGIN, on localhost only
npm run dev
```

It runs at `http://localhost:8787`, with its database and files under `server/storage`. `npm run seed` fills it with made-up people and records.

To sync to it without touching your real server and key, use a separate data folder:

```sh
HELIOS_DATA_DIR=/tmp/td helios sync -server http://localhost:8787 -key tdk_...
```

### Deploy with Docker

```sh
docker build -t helios .
docker run -d -p 8080:8080 -v helios:/data --env-file helios.env helios
```

`helios.env` holds the settings in [Running a server](docs/run-server.md#settings): `SESSION_SECRET`, `HCA_CLIENT_ID`, `HCA_CLIENT_SECRET`, `ADMINS`, and any others. Everything the site keeps is in `/data`: the SQLite database (`DATABASE_PATH`) and every report and record (`STORAGE_PATH`). Keep it on a volume and back it up. To keep reports and records in an S3-compatible bucket instead, such as R2, set `STORAGE_BUCKET`, `STORAGE_ENDPOINT`, `STORAGE_ACCESS_KEY_ID`, and `STORAGE_SECRET_ACCESS_KEY`.

Run one container per site: each account's records are kept in order inside that one process. Put it behind a proxy that sets `X-Forwarded-Host` and `X-Forwarded-Proto`, and serve it over HTTPS.

### Deploy to Cloudflare

From `worker/`: `npx wrangler login`, then `npm run deploy`. It needs Docker running, to build the image, and Cloudflare's Workers Paid plan, for containers. Don't use `npx wrangler deploy` alone: `npm run deploy` applies the D1 migrations, in `server/db/migrations`, first.

The Worker serves the pages that need no account straight from `site/` and passes everything else to one container running the image. The container keeps its data in the Worker's D1 database and R2 bucket, through `worker/src/bridge.ts`, so a container that sleeps or restarts loses nothing. Settings are the Worker's variables and secrets, as before; the container gets them all.

Moving a site from the TypeScript Worker: its per-account Durable Objects held each account's records for up to 10 minutes before writing them to R2, and this deploy deletes them. Deploy when no one has synced for 10 minutes, or accept losing records sent in the 10 minutes before.

### Server notes

- **Deleted accounts.** Everything the account sent stays for reviewers. Its Hack Club Auth and Slack IDs move aside, so signing in again makes a new account.
- **Limits.** Past an upload limit the site answers 429 with `Retry-After`, and helios keeps the records to send later.
- **Caps.** A record claiming over 200 million tokens or a million lines is capped there and flagged for review.
- **Old versions.** With `MIN_VERSION` set, older helios versions get a 426 telling them to run `helios update`.

### Migrations

| Migration | Change |
| --- | --- |
| 0008 | Adds the table of read keys. |
| 0009 | Keeps each computer's work blocks for the review graphs. |
| 0010 | Adds sign-in codes. |
| 0011 | Adds profile handles and the choice of which projects a profile names. |
| 0012 | Makes every ban last until lifted. Expired timed bans are marked lifted; active ones become permanent, keeping their old end in `was_until`. |

## Developing

### Docs

The docs are the Markdown pages in [`docs/`](docs/README.md). `site/docs.html` is built from them: after editing, run `npm run docs` in `worker` and commit both.

### Tests

`npm test`, in `worker`, runs the site's tests against the Rails app, including one through the Cloudflare bridge. `npm run test:rails` runs the Rails app's own tests, in `server/test`.

### Load tests

With `npm run dev` running, `node scripts/loadtest.ts` sends records from 200 accounts at a heavy honest pace, plus one year-long first sync. It prints latency percentiles and exits 1 if any upload was refused.

It makes its own accounts in the local database and only talks to localhost unless given `--remote` and `--keys`. Never point it at production.

### Releasing

Pushing a tag such as `v0.1.0` runs `.github/workflows/release.yml`, which builds every binary with `scripts/build-release.sh` and publishes them with `checksums.txt` as the release the installers download.

## License

GNU Affero General Public License v3.0. See [LICENSE](LICENSE).

- The bundled English word list is from SCOWL; see [internal/textscore/WORDS-LICENSE](internal/textscore/WORDS-LICENSE).
- The letter-pair table in `internal/textscore/letterpairs.bin` holds statistics computed from Hermit Dave's [FrequencyWords](https://github.com/hermitdave/FrequencyWords) lists, which are CC BY-SA 4.0. `scripts/letter-pairs.py` rebuilds it.
