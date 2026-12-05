# Uninstall

```
helios uninstall
```

After one confirmation, it:

1. Removes helios's hooks from Claude Code, Codex, Antigravity, Cursor, and Copilot, and its Amp and OpenCode plugins.
2. Removes the installer's line from your shell profile, or its folder from your Path on Windows.
3. Asks whether to keep the data folder, which holds this computer's account key and unsent records.
4. Deletes the binary. On Windows, it tells you to delete `helios.exe` after the window closes.

`-yes` answers yes to everything, including deleting the data folder. Add `-keep-data` to keep it.

## What's left

- **Your account on the site.** Remove the computer under Settings, Computers.
- **Claude Code's longer history setting.**
- **`.helios-backup` copies** of settings files.

## Remove only the hooks

```
helios setup -remove-hooks
```
