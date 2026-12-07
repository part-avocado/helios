# Remote sessions

Agents that run somewhere other than your own computer need a little more setup. Which kind is yours?

| Where the agent runs | What to do |
| --- | --- |
| A machine you keep, such as an SSH box | [Connect it like any computer](#a-machine-you-keep). |
| Claude Code on the web | [Claude Code on the web](claude-code.md#claude-code-web) has its own steps. |
| A machine that goes away: Codex cloud, a Codespace, a dev container, or OpenCode or Antigravity on a temporary VM | [Set up cloud mode](#claude-code-in-the-cloud-codespaces-and-remote-machines). |
| The Amp app or ampcode.com | [Amp cloud threads](amp.md#amp-cloud) has its own plugin. |
| claude.ai, ChatGPT, or another chat app | [Connectors](connectors.md). |

<a id="a-machine-you-keep"></a>
## A machine you keep

Install helios there and connect it like any computer. It syncs in the background and shows as its own computer. Without a browser, use one of:

- **A code.** `helios login -server https://your-site -no-open` prints a code to type on the site from another device.
- **A sync key.** Make one under Settings, Setup, Sync keys, then run `helios sync -server https://your-site -key tdk_…`.
- **Environment variables.** Set `HELIOS_SERVER` and `HELIOS_KEY`. No login needed.

<a id="claude-code-in-the-cloud-codespaces-and-remote-machines"></a>
## A machine that goes away

Cloud sessions, Codespaces, and dev containers lose their transcripts and journal when they stop. So helios sends each hook event straight to your site instead. This is cloud mode.

Cloud mode is on when both:

- `HELIOS_SERVER` and `HELIOS_KEY` are set;
- one of `HELIOS_CLOUD`, `CLAUDE_CODE_REMOTE`, or `CODESPACES` is `1` or `true`. Claude Code on the web sets `CLAUDE_CODE_REMOTE`, and GitHub Codespaces sets `CODESPACES`. Elsewhere, set `HELIOS_CLOUD=1` yourself.

### Set it up

1. **Make a key.** On your site, under Settings, Setup, Sync keys, name it after the environment and choose **New sync key**. Copy it: it's shown once.
2. **Add the variables.** In the environment's settings, set `HELIOS_SERVER` to your site and `HELIOS_KEY` to the key, and `HELIOS_CLOUD=1` if needed (above). For Codespaces, use Codespaces secrets on your account or the repository.
3. **Allow the network.** Allow your site, `github.com`, `raw.githubusercontent.com`, and `objects.githubusercontent.com`. For Claude Code on the web, choose Limited network access and add your site under Allowed domains.
4. **Install helios in the environment.** Either [commit hooks to the repository](#or-commit-the-hooks-to-the-repository) with `helios setup -project`, or add the line below to the environment's setup script. For a Codespace or dev container, that's `postCreateCommand` in `devcontainer.json`. The line installs helios, creates `~/.claude` if there's no Claude Code folder, and adds hooks for every tool found, without asking.

```sh
curl -fsSL https://raw.githubusercontent.com/part-avocado/helios/main/install.sh | HELIOS_CLOUD=1 sh
```

Then ask the agent in the environment to run `~/.local/bin/helios ping`. It checks the variables, the key, and that the agent's hooks ran, and says how to fix each problem. Settings, Setup on your site walks through these steps and notices the ping.

> [!WARNING]
> Anyone who can use the environment can read its variables. A sync key can only upload stats. Revoke it any time under Settings, Setup.

<a id="or-commit-the-hooks-to-the-repository"></a>
### Commit the hooks

Run this once in the repository, on your own computer, then commit and push what it writes:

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

Your own settings in those files are kept. The hooks:

- **Install helios at session start** if it's missing, using the installer, which checks checksums.
- **Do nothing without `HELIOS_KEY`**, so teammates without helios aren't affected.
- **Don't double count on your own computers.** The Codex, Antigravity, and OpenCode hooks only run in cloud mode. The Claude Code hooks skip themselves where helios's own hook already runs.

Claude Code hooks that don't end in `-project` are from an older helios and can double count. Rerun `helios setup claude -project` and commit.

To remove them: `helios setup -project -remove-hooks`.

### Tool notes

| Tool | Note |
| --- | --- |
| Claude Code on the web | Set up once per environment with the setup script: see [Claude Code on the web](claude-code.md#claude-code-web). |
| Codex cloud | Runs a repository's hooks once trusted, and a setup script can't trust them: run `/hooks` once in each new container. Untrusted hooks earn no time. |
| Copilot and Cursor | The setup script sets them up if `~/.copilot` or `~/.cursor` exists. If Copilot hasn't made its folder yet, run `helios setup -yes copilot`. |
| OpenCode on a server | The plugin runs in the `opencode serve` process. Set the variables where it starts. |
| Antigravity, remote | The workspace's `.agents/hooks.json` runs on the machine the agent works on. |

### What cloud mode sends

Each event goes to your site as it happens, with what a journal line holds: time, tool, session, and the prompt's word counts and fingerprint. Never its text.

It also sends, since the site can't look them up later:

- the repository, from its `origin` remote, with any credentials removed;
- the folder's path in the container, such as `/home/user/repo`.

At the end of a reply, it also sends that turn's tokens and lines from the transcript, and your new commits in the repository. There is no sync and no account key in cloud mode.

### How cloud time counts

- **One computer.** All cloud sessions count as one computer, "cloud".
- **No clock correction.** Records use the container's clock.
- **Your time zone.** Days use the UTC offset your own computers set for your account.
- **No subagents.** Subagent activity isn't counted.
