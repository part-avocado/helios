# OpenCode

`helios setup` (or `helios setup opencode`) writes a plugin to `~/.config/opencode/plugins/helios.ts`, or to the `plugins` folder in `$OPENCODE_CONFIG_DIR` if set. OpenCode 1 and 2 both load it.

The plugin runs `helios hook opencode` at each prompt and each turn end (finished, failed, or stopped). It records time and folder, never prompt text.

- Prompts in a subagent's session come from the agent and don't count.
- helios doesn't read OpenCode's history database, so time from before the plugin doesn't count.
