# Tokens

**In** counts uncached input only. `helios -json` and `helios sync` report cache reads and writes separately as `tokens_cached`. These can be high because each tool call resends the conversation.

| Tool | What counts |
| --- | --- |
| Claude Code | Each response counts once, even if saved twice or copied into a resumed session. |
| Codex | The increase in running totals per response. helios moves cached input out of **In**. |
| Amp | Usage the plugin receives at the end of each turn. Turns recorded before helios v0.6.0 have no token counts. |
