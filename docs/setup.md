# helios setup

`helios setup` shows where it found each tool's logs, then asks before each change:

- **Keep Claude Code history.** Claude Code deletes transcripts after 30 days. Setup raises `cleanupPeriodDays` to 3650.
- **Hooks or plugins** for [Claude Code](claude-code.md), [Codex](codex.md), [Amp](amp.md), [OpenCode](opencode.md), [Copilot and Cursor](copilot-cursor.md), [Antigravity](antigravity.md), [Mistral Vibe](vibe.md), [Gemini CLI and Qwen Code](gemini-qwen.md), [Windsurf](windsurf.md), [Cline](cline.md), [Zed](zed.md), [Trae](trae.md), [Kiro](kiro.md), [Junie](junie.md), [Kilo Code](kilo-code.md), [Augment](augment.md), [Factory Droid](droid.md), [Qoder](qoder.md), [Crush](crush.md), [fx](fx.md), and [T3 Code](t3-code.md), to record your work as it happens.

> [!NOTE]
> Setup changes nothing unless you say yes. It keeps your own hooks and settings, backs up each file before its first edit, and is safe to rerun. `-yes` accepts everything.

## Automatic updates and sync

helios [updates itself](install.md#automatic-updates) and, after `helios login`, [syncs by itself](sync.md#auto-sync). Both are on by default. To turn either off:

```
helios setup -auto-update off
helios setup -auto-sync off
```

`on` turns them back on. `helios doctor` shows both.

## One tool

Name it: `helios setup claude`, `codex`, `amp`, `opencode`, `antigravity`, `copilot`, `cursor`, `gemini`, `qwen`, `windsurf`, `cline`, `zed`, `trae`, `kiro`, `junie`, `kilo`, `augment`, `droid`, `qoder`, `crush`, `fx`, `vibe`, or `t3`. You can name several.

The Amp plugin is offered even before Amp is installed.

## Cloud sessions

Cloud sessions, such as Claude Code on the web or Codex cloud, need hooks committed to the repository: run `helios setup -project` there. See [Remote sessions](cloud.md).
