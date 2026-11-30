# Codex

## Logs

helios reads Codex's session logs from `$CODEX_HOME` or `~/.codex`, including:

- both `sessions` and `archived_sessions`;
- compressed `.jsonl.zst` files;
- both the old and current (0.147 and later) formats.

Subagent and reviewer sessions never count as your prompts.

## Hooks and notify

`helios setup` adds:

- **Hooks** in `~/.codex/hooks.json`, which send each prompt and turn end to your site as it happens.
- **A `notify` line** in `~/.codex/config.toml`, which syncs when a turn ends. If you already have a `notify` program, it's left alone.

> [!IMPORTANT]
> Codex ignores new hooks until you trust them. Open Codex, run `/hooks`, and trust helios's.

The `notify` line doesn't need trusting, so Codex syncs either way.

## Remote machines and the cloud

Set up as for [Claude Code](claude-code.md#claude-code-in-the-cloud-codespaces-and-remote-machines), with two differences:

- **Trust the hooks.** A setup script can't do it. Run `/hooks` once in each new container.
- **Untrusted hooks earn no time.** Only `notify` runs, and it reports turn ends, not prompts. Cloud mode has no sync to read the logs later.
