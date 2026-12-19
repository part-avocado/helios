# helios setup

`helios setup` signs this computer in to your helios site, then shows where it found each tool's logs and makes these changes without asking:

- **Keep Claude Code history.** Claude Code deletes transcripts after 30 days. Setup raises `cleanupPeriodDays` to 3650.
- **Hooks or plugins** for [Claude Code](claude-code.md), [Codex](codex.md), [Amp](amp.md), [OpenCode](opencode.md), [Copilot and Cursor](copilot-cursor.md), [Antigravity](antigravity.md), [Mistral Vibe](vibe.md), [Gemini CLI and Qwen Code](gemini-qwen.md), [Windsurf](windsurf.md), [Cline](cline.md), [Zed](zed.md), [Trae](trae.md), [Kiro](kiro.md), [Junie](junie.md), [Kilo Code](kilo-code.md), [Augment](augment.md), [Factory Droid](droid.md), [Qoder](qoder.md), [Crush](crush.md), [fx](fx.md), [T3 Code](t3-code.md), and [Paseo](paseo.md), to record your work as it happens.

> [!NOTE]
> Setup keeps your own hooks and settings, backs up each file before its first edit, and is safe to rerun. `-yes=false` asks before each change instead.

## Signing in

Setup needs an account and changes nothing until this computer is signed in. The first time, it takes your site from `-server https://your-site` or `HELIOS_SERVER`, else uses `https://helios.partavocado.cc`. Then it prints a code to type on the site, as [`helios login`](sync.md) does. Signing in to a site for the first time makes your account there. Once you're in, setup syncs the past year. Later runs use the remembered site and key and don't ask again. Without a terminal, or on a cloud machine, nobody is there to type the code, so setup stops at once unless `HELIOS_KEY` holds a sync key. `-remove-hooks`, `-project`, and the `-auto-update` and `-auto-sync` flags on their own don't need an account.

## Automatic updates and sync

helios [updates itself](install.md#automatic-updates) and, once signed in, [syncs by itself](sync.md#auto-sync). Both are on by default. To turn either off:

```
helios setup -auto-update off
helios setup -auto-sync off
```

`on` turns them back on. `helios doctor` shows both.

## One tool

Name it: `helios setup claude`, `codex`, `amp`, `opencode`, `antigravity`, `copilot`, `cursor`, `gemini`, `qwen`, `windsurf`, `cline`, `zed`, `trae`, `kiro`, `junie`, `kilo`, `augment`, `droid`, `qoder`, `crush`, `fx`, `vibe`, `t3`, or `paseo`. You can name several.

The Amp plugin is offered even before Amp is installed.

## Cloud sessions

Cloud sessions, such as Claude Code on the web or Codex cloud, need hooks committed to the repository: run `helios setup -project` there. See [Remote sessions](cloud.md).
