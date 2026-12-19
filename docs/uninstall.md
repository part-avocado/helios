# Uninstall

```
helios uninstall
```

After one confirmation, it:

1. Removes helios's hooks from Claude Code, Codex, Antigravity, Cursor, Copilot, Gemini CLI, Qwen Code, Windsurf, Cline, Trae, Kiro, Junie, Augment, Factory Droid, Qoder, Crush, fx, and Mistral Vibe, and its Amp, OpenCode, and Kilo Code plugins. Takes its two entries out of Zed's settings. Puts T3 Code's and Paseo's ACP agents back to their own commands.
2. Removes the installer's line from your shell profile, or its folder from your Path on Windows.
3. Asks whether to keep the data folder, which holds this computer's account key and unsent records.
4. Deletes the binary. On Windows, it tells you to delete `helios.exe` after the window closes.

`-yes` answers yes to everything, including deleting the data folder. Add `-keep-data` to keep it.

## What's left

- **Your account on the site.** Remove the source under Settings, Sources.
- **Claude Code's longer history setting.**
- **`.helios-backup` copies** of settings files.

## Remove only the hooks

```
helios setup -remove-hooks
```
