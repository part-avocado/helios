# OpenCode

Run `helios setup` or `helios setup opencode`. OpenCode 1 and 2 load the plugin from `~/.config/opencode/plugins/helios.ts` or, if set, `$OPENCODE_CONFIG_DIR/plugins/helios.ts`.

The plugin runs `helios hook opencode` at each prompt and when a turn finishes, fails, or stops. It records time and folder, never prompt text.

Subagent prompts don't count. helios doesn't read OpenCode's history database, so it can't count time from before installation.
