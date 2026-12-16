# Claude Code

## Transcripts

helios reads transcripts from the folders in `$CLAUDE_CONFIG_DIR`, `~/.claude`, and `~/.config/claude`.

Only your prompts count. helios skips tool results, compaction summaries, background notices, and all subagent time, tokens, and edits.

## Hooks

Claude Code runs `helios hook claude-code` when a session starts or ends, when you send a prompt, and when Claude finishes.

The local journal keeps the time, session, folder, and each prompt's word counts and fingerprint, never the text. The session stays in the journal even if Claude Code deletes the transcript.

Claude Code's extension for VS Code, Cursor, Windsurf, and other forks runs Claude Code itself, so it counts here with the same hooks and transcripts. Cursor, Devin, Trae, and Copilot can run these hooks for their own agents too; their turns count under their own names, once. See [Extensions](extensions.md).

<a id="claude-code-web"></a>
## Claude Code on the web

Sessions on [claude.ai/code](https://claude.ai/code), in the Claude apps, or started with `claude --cloud` run on temporary machines. Set up each environment once. New sessions in any repository count even when your computer is off.

### How it works

Claude saves the setup script's changes for new sessions. When `CLAUDE_CODE_REMOTE=true`, hooks send events straight to `HELIOS_SERVER` with `HELIOS_KEY` instead of keeping a local journal.

### Install

Open [Settings](../site/settings.html#claude-code-web), Setup, **Claude Code on the web**. The guide fills in your site and key and checks the connection.

For manual setup:

1. In [Settings](../site/settings.html), Setup, Sync keys, enter "Claude Code on the web" and choose **New sync key**. Copy it now. It only appears once.
2. At [claude.ai/code](https://claude.ai/code), open the environment selector below the message box. Hover over your environment and choose the settings icon.
3. Under **Environment variables**, add the two lines below with your site and key.
4. Under **Network access**, choose **Limited**. Keep **Allow package managers** checked and GitHub on the default list for the installer. Add your site's host, such as `helios.example`, to **Allowed domains**.
5. Append the install command below to **Setup script** and choose **Save changes**.

```sh
HELIOS_SERVER=https://helios.example
HELIOS_KEY=tdk_...
```

```sh
curl -fsSL https://raw.githubusercontent.com/part-avocado/helios/main/install.sh | HELIOS_CLOUD=1 sh
```

> [!NOTE]
> Use an environment variable for `HELIOS_KEY`. Hooks can't read **Network secrets**.

> [!WARNING]
> Anyone who can use this environment can read its variables. The key lets them send and read your hours. Revoke it in Settings, Setup, Sync keys.

<a id="claude-code-web-commit"></a>
### Commit hooks to a repository instead

If `helios ping` says the hooks never ran, or you want to share hooks across the repository, keep the variables and network settings above. Run `helios setup claude -project` in your local repository, then commit and push `.claude/settings.json`.

These hooks install helios at session start. They skip sessions without `HELIOS_KEY` and computers where helios hooks already run.

<a id="claude-code-web-check"></a>
### Check

1. Start a **new** session in that environment and repository. Open sessions keep their old variables.
2. Ask Claude: "Run `~/.local/bin/helios ping` and show me its output." It checks the variables, key, clock, and hook for that prompt. Settings detects the ping.
3. Check the last-used time for "Claude Code on the web" under Sync keys. After Claude replies, look for `cloud` under Sources and your time on the dashboard.

| Problem | Fix |
| --- | --- |
| `helios: command not found` | Check **Setup script**, save it, and start a new session. |
| `helios ping` says hooks never ran | [Commit the hooks](#claude-code-web-commit) and start a new session. |
| `helios ping` says cloud mode is off | Check `HELIOS_SERVER` and `HELIOS_KEY` for missing values or typos. Start a new session. |
| Key says "never used" | Add the host from `HELIOS_SERVER` to **Allowed domains** without `https://`. |
| Tracking stopped | If the key was revoked, replace it in the environment. |
| Committed hooks don't run in a Claude project or a session with multiple repositories | Use the setup script. Repository hooks require a single repository outside a Claude project. |

### What it sends

Each event sends the time, session, prompt word counts and fingerprint, and repository URL from `origin` with credentials removed. helios never sends prompt text.

When Claude finishes, helios also sends token counts, lines added and removed, which skills Claude loaded, and your new commits' details. It never sends code.

### How it counts

Claude Code, Codex cloud, and Codespaces share one source, `cloud`. Days use the UTC offset your computers set for your account. Subagents don't count.

To stop tracking, revoke the key or remove the install line from the setup script. To remove committed hooks, run `helios setup claude -project -remove-hooks`.

## Codespaces and other remote machines

For Codespaces, dev containers, and SSH machines, see [Remote sessions](cloud.md).
