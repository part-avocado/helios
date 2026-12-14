# Remote sessions

Setup depends on where the agent runs:

| Where the agent runs | What to do |
| --- | --- |
| A machine you keep (such as an SSH box) | [Connect it like any computer](#a-machine-you-keep). |
| Claude Code on the web | [Claude Code on the web](claude-code.md#claude-code-web). |
| A machine that goes away (Codex cloud, Codespaces, dev containers, remote OpenCode or Antigravity) | [Set up cloud mode](#claude-code-in-the-cloud-codespaces-and-remote-machines). |
| The Amp app or ampcode.com | [Amp cloud threads](amp.md#amp-cloud). |
| claude.ai, ChatGPT, or another chat app | [Connectors](connectors.md). |

<a id="a-machine-you-keep"></a>
## A machine you keep

Install and connect helios as usual. It syncs in the background as its own source. Without a browser:

- **Code:** run `helios login -server https://your-site -no-open` and enter the code on another device.
- **Sync key:** create one under Settings, Setup, Sync keys, then run `helios sync -server https://your-site -key tdk_…`.
- **Environment variables:** set `HELIOS_SERVER` and `HELIOS_KEY` (no login needed).

<a id="claude-code-in-the-cloud-codespaces-and-remote-machines"></a>
## A machine that goes away

Temporary environments lose local files when they stop, so cloud mode sends each hook event straight to your site.

Cloud mode turns on when both are true:

- `HELIOS_SERVER` and `HELIOS_KEY` are set.
- `HELIOS_CLOUD`, `CLAUDE_CODE_REMOTE` (Claude Code on the web), or `CODESPACES` (GitHub Codespaces) is `1` or `true`. Elsewhere, set `HELIOS_CLOUD=1`.

### Set it up

1. **Create a sync key.** Under Settings, Setup, Sync keys, name it and choose **New sync key**. Copy it now; it's shown once.
2. **Set variables.** Set `HELIOS_SERVER`, `HELIOS_KEY`, and `HELIOS_CLOUD=1` if needed. In Codespaces, use Codespaces secrets.
3. **Allow network access.** Allow your site, `github.com`, `raw.githubusercontent.com`, and `objects.githubusercontent.com`. On Claude Code on the web, choose Limited network access and add your site under Allowed domains.
4. **Install helios.** Either [commit hooks](#or-commit-the-hooks-to-the-repository) with `helios setup -project`, or add this line to the setup script (`postCreateCommand` in `devcontainer.json` for Codespaces and dev containers). It installs helios, creates `~/.claude` if missing, and adds hooks for every detected tool without asking.

```sh
curl -fsSL https://raw.githubusercontent.com/part-avocado/helios/main/install.sh | HELIOS_CLOUD=1 sh
```

Ask the agent to run `~/.local/bin/helios ping`. It checks the variables, key, and hooks, and shows up under Settings, Setup.

> [!WARNING]
> Anyone who can use the environment can read its variables. A sync key can send and read your hours and Amp cloud events. Revoke it any time under Settings, Setup.

<a id="or-commit-the-hooks-to-the-repository"></a>
### Commit the hooks

Run once in the repository, then commit and push:

```sh
helios setup -project            # Claude Code, Codex, Antigravity, and OpenCode
helios setup codex -project      # or only the tools you name
```

| File | Tool |
| --- | --- |
| `.claude/settings.json` | Claude Code on the web |
| `.codex/hooks.json` | Codex cloud |
| `.agents/hooks.json` | Antigravity on a remote machine |
| `.opencode/plugins/helios-project.ts` | OpenCode on a server |

Existing settings are kept. The hooks:

- **Install helios on session start** if missing, checking checksums.
- **Do nothing without `HELIOS_KEY`**, leaving teammates unaffected.
- **Avoid double counting locally.** Codex, Antigravity, and OpenCode hooks run only in cloud mode; Claude Code hooks skip where your local hook already runs.

Older Claude Code hooks without `-project` can double count. Rerun `helios setup claude -project` and commit.

Remove with `helios setup -project -remove-hooks`.

### Tool notes

| Tool | Note |
| --- | --- |
| Claude Code on the web | Use the environment setup script; see [Claude Code on the web](claude-code.md#claude-code-web). |
| Codex cloud | Run `/hooks` once in each new container; setup scripts can't trust repo hooks. Untrusted hooks earn no time. |
| Copilot and Cursor | Setup runs if `~/.copilot` or `~/.cursor` exists. If Copilot hasn't created its folder yet, run `helios setup -yes copilot`. |
| OpenCode on a server | Set the variables where `opencode serve` starts. |
| Antigravity, remote | `.agents/hooks.json` runs on the agent's machine. |

### What cloud mode sends

Each event is sent live with:

- time, tool, session, and the prompt's word counts and fingerprint (never its text);
- the repository from `origin` with credentials removed, and the container folder path (such as `/home/user/repo`).

When a reply finishes, it also sends that turn's tokens, lines from the transcript, and new commits. Cloud mode has no sync and no account key.

### How cloud time counts

- **One source:** all cloud sessions count as one source, "cloud".
- **No clock correction:** records use the container's clock.
- **Your time zone:** days use the UTC offset set by your own computers.
- **No subagents:** subagent activity isn't counted.
