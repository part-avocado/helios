# Claude Code

helios reads Claude Code's saved transcripts, and its hooks record each event as it happens.

## Transcripts

Read from `$CLAUDE_CONFIG_DIR` (may list several folders), `~/.claude`, and `~/.config/claude`.

Only your own prompts count, not tool results, compaction summaries, or background notices. Subagents are ignored: their time, tokens, and edits don't count.

## Hooks

Claude Code runs `helios hook claude-code` at session start and end, at each prompt, and when Claude finishes.

Each run adds a line to the local journal: time, session, folder, and the prompt's word counts and fingerprint. Never its text. If Claude Code deletes a transcript, the journal still has the session.

<a id="claude-code-in-the-cloud-codespaces-and-remote-machines"></a>
## Cloud, Codespaces, and remote machines

### A machine you keep

Such as an SSH box: install helios and connect it like any computer. It syncs in the background and shows as its own computer. Without a browser, use one of:

- **A code.** `helios login -server https://your-site -no-open` prints a code to type on the site from another device.
- **A sync key.** Make one under Settings, Setup, Sync keys, then run `helios sync -server https://your-site -key tdk_…`.
- **Environment variables.** Set `HELIOS_SERVER` and `HELIOS_KEY`. No login needed.

### A machine that goes away

Cloud sessions, Codespaces, and dev containers lose their transcripts and journal when they stop. So helios sends each hook event straight to your site instead. This is cloud mode.

Cloud mode is on when:

- `HELIOS_SERVER` and `HELIOS_KEY` are set, and
- one of `CLAUDE_CODE_REMOTE`, `CODESPACES`, or `HELIOS_CLOUD` is `1` or `true`. Claude Code on the web sets the first; GitHub Codespaces sets the second.

To set it up:

1. Make a sync key under Settings, Setup, Sync keys. Copy it: it's shown once.
2. Add two secrets to the environment: `HELIOS_SERVER` (your site) and `HELIOS_KEY` (the key). For Codespaces, use Codespaces secrets on your account or the repository. Also set `HELIOS_CLOUD=1`, unless the environment sets `CLAUDE_CODE_REMOTE` or `CODESPACES`.
3. Add this line to the environment's setup script. For a Codespace or dev container, that's `postCreateCommand` in `devcontainer.json`:

```sh
curl -fsSL https://raw.githubusercontent.com/part-avocado/helios/main/install.sh | HELIOS_CLOUD=1 sh
```

This installs helios, creates `~/.claude` if there's no Claude Code folder, and adds hooks for every tool found without asking.

Run `helios doctor` to check. It says whether cloud mode is on and which secret is missing.

<a id="or-commit-the-hooks-to-the-repository"></a>
### Or commit the hooks

Can't edit the setup script? Run this once in the repository on your own computer, and commit the file it writes:

```sh
helios setup claude -project
```

It adds hooks to the repository's `.claude/settings.json`, keeping what's there. You still need the two secrets.

The committed hooks:

- **With `HELIOS_KEY` set:** install helios at session start if it's missing. Each prompt and reply runs `helios hook claude-code -project`, found on `PATH` or in `~/.local/bin`.
- **Without `HELIOS_KEY`:** do nothing, so teammates without helios aren't affected.
- **Where your own Claude Code settings already run helios's hooks:** do nothing, so nothing is counted twice. This covers your own computer and machines set up by the setup script.

Hooks that don't end in `-project` are from an older helios and can double count. Rerun `helios setup claude -project` and commit.

Remove them with `helios setup claude -project -remove-hooks`.

### What cloud mode sends

Each event goes to your site as it happens, with what a journal line holds: time, tool, session, and the prompt's word counts and fingerprint. Never its text.

It also sends, since the site can't look them up later:

- the repository, from its `origin` remote, with any credentials removed;
- the folder's path in the container, such as `/home/user/repo`.

At the end of a reply, it also sends that turn's tokens and lines from the transcript, and your new commits in the repository.

There is no sync and no account key in cloud mode.

### How cloud time counts

- **One computer.** All cloud sessions count as one computer, "cloud".
- **No clock correction.** Records use the container's clock.
- **Your time zone.** Days use the UTC offset your own computers set for your account.
- **No subagents.** Subagent activity isn't counted.
