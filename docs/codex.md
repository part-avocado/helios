# Codex

## Logs

helios reads `sessions` and `archived_sessions` under `$CODEX_HOME` or `~/.codex`. It supports compressed `.jsonl.zst` files and both log formats, before and since Codex 0.147.

Subagent and reviewer sessions don't count as your prompts.

## Hooks and notify

`helios setup` adds hooks to `~/.codex/hooks.json` to send prompt and turn-end events to your site as they happen.

**Run `/hooks` in Codex and trust the helios hooks.** Codex ignores them until you do.

Unless you already have a `notify` program, setup adds one to `~/.codex/config.toml`. It syncs after each turn without hook approval.

## The Codex extension

The Codex extension for VS Code and its forks runs Codex itself, with the same logs, hooks, and `notify`, so it counts as Codex. It asks you to review new hooks in its own hooks settings. Trusting them there or with `/hooks` in the CLI trusts them for both, since both save the choice in `config.toml`.

## Remote machines and the cloud

Follow [Remote sessions](cloud.md#claude-code-in-the-cloud-codespaces-and-remote-machines). Run `/hooks` in each new container and trust the helios hooks. A setup script can't do this.

**Cloud time won't count until you trust the hooks.** `notify` reports only turn ends. Cloud mode can't recover prompts from logs later.
