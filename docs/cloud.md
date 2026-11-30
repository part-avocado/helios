# Remote sessions

Some agents run on a computer that goes away: Claude Code on the web, Codex cloud, a Codespace, or OpenCode or Antigravity on a remote VM. There, helios sends each event straight to your site. This is cloud mode.

- All cloud machines count as one computer, "cloud".
- Cloud mode is on when `HELIOS_SERVER` and `HELIOS_KEY` are set, plus one of `HELIOS_CLOUD=1`, `CLAUDE_CODE_REMOTE=true` (set by Claude Code on the web), or `CODESPACES=true`.

Details: [Claude Code in the cloud](claude-code.md#claude-code-in-the-cloud-codespaces-and-remote-machines).

## Set up an environment

1. In the repository, run `helios setup -project`. Commit and push what it writes (below).
2. On your site, under Settings, Setup, Sync keys, make a key named after the environment. Copy it: it's shown once.
3. In the environment's settings, set `HELIOS_SERVER` to your site and `HELIOS_KEY` to the key. Outside Claude Code on the web and Codespaces, also set `HELIOS_CLOUD=1`.
4. Allow network access to your site, `github.com`, `raw.githubusercontent.com`, and `objects.githubusercontent.com`. For Claude Code on the web, choose Limited network access and add your site under Allowed domains.

> [!WARNING]
> Anyone who can use the environment can read its variables. A sync key can only upload stats. Revoke it any time under Settings, Setup.

## What `-project` writes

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

## Tool notes

| Tool | Note |
| --- | --- |
| Claude Code on the web | Runs a repository's hooks when the session has one repository. |
| Codex cloud | Runs a repository's hooks once trusted. A cloud task may not run them, so check your dashboard after the first task. |
| OpenCode on a server | The plugin runs in the `opencode serve` process. Set the variables where it starts. |
| Antigravity, remote | The workspace's `.agents/hooks.json` runs on the machine the agent works on. |
| Amp's cloud | Has its own plugin: see [Amp cloud threads](amp.md#amp-cloud). |

## A computer you keep

Install helios and run `helios login` there, like on any computer.

## Remove

```
helios setup -project -remove-hooks
```
