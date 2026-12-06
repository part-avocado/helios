# Tokens

| Tool | Source |
| --- | --- |
| Claude Code | The usage saved with each response. A response saved more than once, or copied into a resumed session, counts once. |
| Codex | The usage saved with each response, from the increase in its running totals. |
| Amp | The usage Amp gives the helios plugin at each turn end. Needs helios v0.6.0 or later; older Amp turns have no tokens. |

**In** counts the input the model read fresh: uncached input plus tokens written to the prompt cache. Each tool call in a turn sends the whole conversation again, and most of it comes back from the cache, so cache reads alone often run to tens of millions of tokens a day. They are kept apart as `tokens_cached`, in `helios -json` and in what `helios sync` sends the site, rather than added to **In**. For Codex, whose input count includes its cached input, the cached part is moved to `tokens_cached` the same way.
