# helios setup

`helios setup` first lists each place it looks for logs, the sessions found, and the newest session's date.

Then it offers each change, one at a time:

- **Keep Claude Code history.** Claude Code deletes transcripts after 30 days. Setup raises `cleanupPeriodDays` to 3650.
- **Claude Code hooks.** Record work as it happens. See [Claude Code](claude-code.md).
- **Codex hooks.** See [Codex](codex.md).
- **Amp plugin.** See [Amp](amp.md).
- **OpenCode plugin.** See [OpenCode](opencode.md).
- **Copilot and Cursor hooks.** See [Copilot and Cursor](copilot-cursor.md).
- **Antigravity hooks.** See [Antigravity](antigravity.md).

> [!NOTE]
> Setup changes nothing without a yes. It keeps your own hooks and settings, backs up each file before its first edit, and is safe to rerun. `-yes` accepts everything.

## One tool

Name it: `helios setup claude`, `codex`, `amp`, `opencode`, `antigravity`, `copilot`, or `cursor`. Several names work too.

Setup offers the Amp plugin even before Amp is installed.

## Cloud sessions

Cloud sessions, such as Claude Code on the web or Codex cloud, need hooks in the repository. Run `helios setup -project` there. See [Remote sessions](cloud.md).
