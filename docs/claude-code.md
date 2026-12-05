# Claude Code

helios reads Claude Code's saved transcripts, and its hooks record each event as it happens.

## Transcripts

Read from `$CLAUDE_CONFIG_DIR` (may list several folders), `~/.claude`, and `~/.config/claude`.

Only your own prompts count, not tool results, compaction summaries, or background notices. Subagents are ignored: their time, tokens, and edits don't count.

## Hooks

Claude Code runs `helios hook claude-code` at session start and end, at each prompt, and when Claude finishes.

Each run adds a line to the local journal: time, session, folder, and the prompt's word counts and fingerprint. Never its text. If Claude Code deletes a transcript, the journal still has the session.

## Cloud, Codespaces, and remote machines

Claude Code on the web, Codespaces, dev containers, and SSH boxes are set up the same way as other tools there. See [Remote sessions](cloud.md).
