# Kilo Code

`helios setup` (or `helios setup kilo`) adds a plugin, `~/.config/kilo/plugin/helios.ts` (or `$XDG_CONFIG_HOME/kilo/plugin`). Kilo Code's CLI, VS Code extension, and JetBrains plugin all load it. Kilo Code is a fork of OpenCode, so this is helios's [OpenCode](opencode.md) plugin, recording under Kilo Code's name.

## Events

The plugin runs `helios hook kilo` at each prompt you send and when the session goes idle, whether the turn finished, failed, or was stopped.

- Subagent prompts, and text Kilo Code adds to your message itself, don't count.
- A turn end with no prompt before it counts nothing.
- No token counts.
- Only new sessions count; helios doesn't read Kilo Code's history database.

## Check

`helios doctor` checks **Kilo Code hooks**.

## Remove

```
helios setup -remove-hooks kilo
```
