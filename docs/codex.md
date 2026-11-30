# Codex

## Logs

helios reads Codex's session logs (rollouts) from `$CODEX_HOME` or `~/.codex`:

- both `sessions` and `archived_sessions`;
- compressed `.jsonl.zst` files;
- the older and the current (0.147 and later) formats.

Subagent and reviewer sessions never count as your prompts.

## Hooks and notify

`helios setup` adds:

- **Hooks**, in `~/.codex/hooks.json`. Each prompt and turn end reaches your site as it happens.
- **A `notify` line**, in `~/.codex/config.toml`. It syncs when a turn ends. An existing `notify` program is left alone.

> [!IMPORTANT]
> Codex skips new hooks until you trust them. Open Codex, run `/hooks`, and trust helios's.

The `notify` line needs no trust step, so Codex syncs either way.

## Remote machines and the cloud

Set up as for [Claude Code](claude-code.md#claude-code-in-the-cloud-codespaces-and-remote-machines). Two differences:

- **Trust step.** A setup script can't trust hooks. Run `/hooks` once in each new container, or they are skipped.
- **Untrusted hooks earn no time.** Only `notify` runs, and it reports turn ends, not prompts. Cloud mode has no sync to read the rollouts later.
