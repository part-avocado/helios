# Claude Code

helios reads Claude Code's saved transcripts, and its hooks record each event as it happens.

## Transcripts

Read from `$CLAUDE_CONFIG_DIR` (may list several folders), `~/.claude`, and `~/.config/claude`.

Only your own prompts count, not tool results, compaction summaries, or background notices. Subagents are ignored: their time, tokens, and edits don't count.

## Hooks

Claude Code runs `helios hook claude-code` at session start and end, at each prompt, and when Claude finishes.

Each run adds a line to the local journal: time, session, folder, and the prompt's word counts and fingerprint. Never its text. If Claude Code deletes a transcript, the journal still has the session.

<a id="claude-code-web"></a>
## Claude Code on the web

Sessions started at [claude.ai/code](https://claude.ai/code), in the Claude apps, or with `claude --cloud` run on a cloud machine that Anthropic deletes afterwards. helios on your computer can't see them, and a journal on that machine would be lost with it. So in the cloud, helios's hooks send each event straight to your site. No computer needs to be on.

You set it up once per Claude environment. After that, every new session in it counts, in any repository, with nothing to commit and nothing to do per session.

### How it works

1. The environment's setup script installs helios and adds its hooks. Claude runs the script once and keeps the result, so every new session starts with them.
2. At each prompt and when Claude finishes, the hook runs helios. Claude Code sets `CLAUDE_CODE_REMOTE=true` in cloud sessions, so helios knows it's in the cloud and sends the event to `HELIOS_SERVER` with `HELIOS_KEY`, instead of writing a journal.
3. Your site counts the events as one computer named “cloud”.

### Install

The site walks you through this: open [Settings](../site/settings.html#claude-code-web), Setup, and choose **Claude Code on the web**. It fills in your site and key, and its last step waits until your site hears from the environment. By hand:

1. **Make a key.** On your site, open [Settings](../site/settings.html), Setup, Sync keys. Name it “Claude Code on the web” and choose **New sync key**. Copy the key: it's shown once.
2. **Open the environment.** At [claude.ai/code](https://claude.ai/code), open the environment selector under the message box. Hover over your environment and choose its settings icon.
3. **Add the variables.** Under **Environment variables**, add the two lines below, with your site and your key.
4. **Allow your site.** Under **Network access**, choose **Limited**, keep **Allow package managers** checked, and add your site's host, such as `helios.example`, to **Allowed domains**. The default list already has GitHub, which the installer needs.
5. **Add the setup script.** Under **Setup script**, add the install line below, at the end if there's a script already. Then choose **Save changes**.

```sh
HELIOS_SERVER=https://helios.example
HELIOS_KEY=tdk_...
```

```sh
curl -fsSL https://raw.githubusercontent.com/part-avocado/helios/main/install.sh | HELIOS_CLOUD=1 sh
```

<a id="claude-code-web-commit"></a>
### Or commit the hooks to a repository

If `helios ping` says the hooks never ran, or you'd rather a repository carry them for everyone, commit them instead: on your own computer, in the repository, run `helios setup claude -project`, then commit and push `.claude/settings.json`. Keep the variables and network steps above. These hooks install helios when a session starts, do nothing where `HELIOS_KEY` isn't set, and skip themselves on computers where helios's own hooks run, so nothing counts twice.

> [!NOTE]
> Claude Code's **Network secrets** don't work for `HELIOS_KEY`: the hooks need to read the key, and a network secret is never shown to the session. Use an environment variable.

> [!WARNING]
> Anyone who can use the environment can read its variables. The key can only upload stats, and you can revoke it any time under Settings, Setup.

<a id="claude-code-web-check"></a>
### Check

1. Start a **new** session on the repository, in that environment. A session that was already open keeps its old variables.
2. Ask Claude: “Run `~/.local/bin/helios ping` and show me its output.” It checks the variables, the key, the clock, and that the hook of that very prompt ran, and says how to fix each problem. The Settings page's setup steps notice the ping.
3. Under Sync keys, the “Claude Code on the web” key has a last-used time. After Claude finishes a reply, Computers lists one named `cloud`, and the time shows on the dashboard.

If not:

| Problem | Fix |
| --- | --- |
| `helios: command not found` | The setup script didn't run or failed. Check it under **Setup script**, save, and start a new session. |
| `helios ping` says hooks never ran. | This session doesn't run the hooks the setup script added. [Commit them to the repository](#claude-code-web-commit) instead, and start a new session. |
| `helios ping` says cloud mode is off. | `HELIOS_SERVER` or `HELIOS_KEY` is missing, misspelled, or was added after the session started. Fix it in the environment and start a new session. |
| The key says “never used”. | The cloud machine can't reach your site. Add your site's host under **Allowed domains**, exactly as in `HELIOS_SERVER`, without `https://`. |
| It worked, then stopped. | The key was revoked. Make a new one and put it in the environment. |
| With hooks committed to a repository, a session in a Claude project or with several repositories isn't counted. | Claude Code runs a repository's hooks only in a session with one repository, outside a Claude project. Use the setup script instead. |

### What it sends

Each event goes to your site as it happens: time, session, and the prompt's word counts and fingerprint. Never its text. It also sends the repository, from its `origin` remote with any credentials removed, since the site can't look it up later.

When Claude finishes, it also sends that turn's tokens and the lines its edits added and removed, read from the session's transcript, and your new commits in the repository. Never the code.

### How it counts

- All cloud sessions count as one computer, “cloud”, shared with Codex cloud and Codespaces.
- Days split at the UTC offset your own computers set for your account.
- Subagent activity isn't counted.
- To stop, revoke the key, or take the line out of the setup script. Hooks committed to a repository come out with `helios setup claude -project -remove-hooks`.

## Codespaces and other remote machines

Codespaces, dev containers, and SSH boxes are set up the same way as other tools there. See [Remote sessions](cloud.md).
