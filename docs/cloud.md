# Remote sessions

Some agents run on a machine that goes away: Claude Code on the web, Codex cloud tasks, a Codespace, or OpenCode or Antigravity on a remote VM. There helios runs in cloud mode.

## Cloud mode

- Each hook event goes straight to your site.
- Every cloud machine counts as one computer, "cloud".
- On when `HELIOS_SERVER` and `HELIOS_KEY` are set, plus one of `HELIOS_CLOUD=1`, `CLAUDE_CODE_REMOTE=true` (set by Claude Code on the web), or `CODESPACES=true`.

Full details: [Claude Code in the cloud](claude-code.md#claude-code-in-the-cloud-codespaces-and-remote-machines).

## Commit the hooks

A cloud machine starts from your repository without helios. Commit hooks that install it:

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

Your own settings in those files are kept.

Behavior:

- **No `HELIOS_KEY`: nothing happens.** Teammates without helios are unaffected.
- **Session start: installs helios if missing**, with the installer, which checks the release's checksums.
- **Your own computers: no double records.** The Codex, Antigravity, and OpenCode hooks record only in cloud mode. Claude Code's stand down where your own settings already run helios's hook.

## Set up an environment

1. Run `helios setup -project` in the repository. Commit and push.
2. On your site, under Settings, Setup, Sync keys, make a key named after the environment. Copy it: the site shows it once.
3. In the environment's settings, set `HELIOS_SERVER` to your site and `HELIOS_KEY` to the key. Outside Claude Code on the web and Codespaces, also set `HELIOS_CLOUD=1`.
4. Allow network access to your site, `github.com`, `raw.githubusercontent.com`, and `objects.githubusercontent.com`. For Claude Code on the web, use Limited network access and add your site under Allowed domains.

> [!WARNING]
> Anyone who can use the environment can read its variables. A sync key can only upload stats. Revoke it any time under Settings, Setup.

## Tool notes

| Tool | Note |
| --- | --- |
| Claude Code on the web | Runs a repository's hooks in a session with one repository. |
| Codex cloud | Runs a repository's hooks once trusted. A cloud task may not run them, so check your dashboard after the first task. |
| OpenCode on a server | The plugin runs in the `opencode serve` process. Set the variables where it starts. |
| Antigravity, remote | The workspace's `.agents/hooks.json` runs on the machine the agent works on. |
| Amp's cloud | Has its own plugin: see [Amp cloud threads](amp.md#amp-cloud). |

## A machine you keep

Run the installer and `helios login` there, like any computer.

## Remove

```
helios setup -project -remove-hooks
```
