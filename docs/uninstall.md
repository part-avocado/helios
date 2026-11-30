# Uninstall

```
helios uninstall
```

It asks once, then:

1. Removes helios's hooks from Claude Code, Codex, Cursor, and Copilot, and its Amp and OpenCode plugins.
2. Removes the installer's line from your shell profile, or its folder from your Path on Windows. Other settings stay.
3. Asks whether to keep the journal folder, which holds this computer's account key and unsent records.
4. Deletes the binary. Windows can't delete a running program, so there it tells you to delete `helios.exe` after the window closes.

`-yes` answers every question, and deletes the journal folder unless you add `-keep-data`.

## Left behind

- **Your account on the site.** Remove the computer under Settings, Computers.
- **Claude Code's longer history setting.**
- **`.helios-backup` copies** of settings files.

## Hooks only

To remove the hooks and keep helios:

```
helios setup -remove-hooks
```
