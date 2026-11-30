# OpenCode

`helios setup` (or `helios setup opencode`) writes a plugin to `~/.config/opencode/plugins/helios.ts`. With `$OPENCODE_CONFIG_DIR` set, it goes in that folder's `plugins` folder. OpenCode 1 and 2 both load it.

The plugin runs `helios hook opencode` at each prompt and each turn end: finished, failed, or stopped. It records time and folder, never prompt text.

Limits:

- Prompts in a subagent's session come from the agent and aren't counted.
- OpenCode keeps history in a database helios doesn't read. Time before the plugin doesn't count.
