# Claude Code

helios counts Claude Code two ways: saved transcripts, and hooks that record each event live.

## Transcripts

Read from `$CLAUDE_CONFIG_DIR` (may list several folders), `~/.claude`, and `~/.config/claude`.

helios separates your prompts from tool results, compaction summaries, background notices, and subagent activity. Subagent transcripts are ignored: their time, tokens, and edits don't count.

## Hooks

Claude Code runs `helios hook claude-code` at session start and end, at each prompt, and when Claude finishes.

Each run adds one line to a local journal: time, session, folder, and the prompt's word counts and fingerprint. Never its text. If Claude Code deletes a transcript, the journal still has the session.

<a id="claude-code-in-the-cloud-codespaces-and-remote-machines"></a>
## Cloud, Codespaces, and remote machines

The setup depends on whether the machine lasts.

### A machine you keep

Such as an SSH box. Install helios and connect it like any computer. Without a browser, pick one:

- **Code.** `helios login -server https://your-site -no-open` prints a code to type on the site from another device.
- **Sync key.** Make one under Settings, Setup, Sync keys, then run `helios sync -server https://your-site -key tdk_…`.
- **Environment variables.** Set `HELIOS_SERVER` and `HELIOS_KEY`. No login needed.

The box keeps its own journal, is listed as its own computer, and syncs in the background.

### A machine that goes away

Cloud sessions, Codespaces, dev containers. Transcripts and the journal vanish with the container, so helios sends each hook event straight to your site. This is cloud mode.

Cloud mode is on when both hold:

- `HELIOS_SERVER` and `HELIOS_KEY` are set.
- One of `CLAUDE_CODE_REMOTE`, `CODESPACES`, or `HELIOS_CLOUD` is `1` or `true`. Claude Code on the web sets the first; GitHub Codespaces sets the second.

Setup:

1. Make a sync key under Settings, Setup, Sync keys. Copy it: the site shows it once.
2. Add two secrets to the environment: `HELIOS_SERVER` (your site) and `HELIOS_KEY` (the key). For Codespaces, use Codespaces secrets of your account or the repository. Set `HELIOS_CLOUD=1` too, unless the environment sets `CLAUDE_CODE_REMOTE` or `CODESPACES`.
3. Add this line to the environment's setup script. For a Codespace or dev container, that is `postCreateCommand` in `devcontainer.json`:

```sh
curl -fsSL https://raw.githubusercontent.com/part-avocado/helios/main/install.sh | HELIOS_CLOUD=1 sh
```

The line installs helios, creates `~/.claude` if no Claude Code folder exists, and adds hooks for every tool found, without asking.

Check with `helios doctor`. It reports whether cloud mode is on and which secret is missing.

<a id="or-commit-the-hooks-to-the-repository"></a>
### Or commit the hooks

Can't edit the setup script? Run this once in the repository, on your own computer, and commit the file it writes:

```sh
helios setup claude -project
```

It adds hooks to the repository's `.claude/settings.json` and keeps what is there. You still add the two secrets.

Behavior of the committed hooks:

- **`HELIOS_KEY` set:** session start installs helios if missing. Each prompt and reply runs `helios hook claude-code -project`, found on `PATH` or in `~/.local/bin`.
- **`HELIOS_KEY` not set:** nothing happens. Teammates without helios are unaffected.
- **Your own Claude Code settings already have helios's hooks:** nothing happens, so each event is recorded once. True on your own computer and on machines the setup script set up.

Hooks that don't end in `-project` come from an older helios and skip that last check. Rerun `helios setup claude -project` and commit.

Remove them with `helios setup claude -project -remove-hooks`.

### Data sent in cloud mode

Each event goes to your site as it happens, with what a journal line holds: time, tool, session, and the prompt's word counts and fingerprint. Never its text.

The site can't look up the folder later, so the event also carries:

- the repository, from its `origin` remote, without any sign-in the remote holds;
- the folder's path in the container, such as `/home/user/repo`.

A reply's end also carries that turn's tokens and lines, read from the transcript, and your commits in the repository since the last one.

No sync runs there, and no account key is made.

### Counting

- **One computer.** All cloud sessions count as one computer, "cloud", across any number of containers.
- **No clock correction.** Records use the container's times.
- **No time zone.** Days use the UTC offset your own computers pinned for your account.
- **No subagents.** Subagent activity isn't counted.
