# helios setup

`helios setup` shows where it found logs for each tool, then asks before each change:

- **Keep Claude Code history.** Claude Code deletes transcripts after 30 days. Setup raises `cleanupPeriodDays` to 3650.
- **Hooks or plugins** for [Claude Code](claude-code.md), [Codex](codex.md), [Amp](amp.md), [OpenCode](opencode.md), [Copilot and Cursor](copilot-cursor.md), [Antigravity](antigravity.md), and [Mistral Vibe](vibe.md). They record your work as it happens.

> [!NOTE]
> Setup changes nothing unless you say yes. It keeps your own hooks and settings, backs up each file before its first edit, and is safe to rerun. `-yes` accepts everything.

## Automatic updates and sync

helios [updates itself](install.md#automatic-updates) once a day and, once you run `helios login`, [syncs by itself](sync.md#auto-sync). Both are on by default. Setup ends by showing them. Turn either off, or back on:

```
helios setup -auto-update off
helios setup -auto-sync off
```

`helios doctor` shows both.

## One tool

Name it: `helios setup claude`, `codex`, `amp`, `opencode`, `antigravity`, `copilot`, `cursor`, `fx`, `vibe`, or `t3`. You can name several.

The Amp plugin is offered even before Amp is installed.

## Cloud sessions

Cloud sessions, such as Claude Code on the web or Codex cloud, need hooks committed to the repository. Run `helios setup -project` there. See [Remote sessions](cloud.md).
