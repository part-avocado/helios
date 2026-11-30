# Connectors

Chat apps have no hooks, but they can add a connector: a remote MCP server. Your site is one, at `/mcp`. Add it, and that app's chats add to your hours.

Works with Claude on the web (claude.ai), the Claude desktop and mobile apps, ChatGPT, and any app that takes a remote MCP server with OAuth.

## Add

1. In Claude, open Settings, Connectors, Add custom connector. Other apps have a similar place.
2. Enter your site's address plus `/mcp`, such as `https://helios.example/mcp`.
3. The app sends you to your site, which shows what the connector will do. Choose Allow.

Your site makes the app a sync key named after it, such as "Claude connector". To disconnect, revoke that key under Settings, Setup.

## Records

The connector gives the model two tools:

| Tool | Action |
| --- | --- |
| `helios_log` | Called with `start` when a reply begins and `end` when it finishes. Each call is one record, a prompt or a turn end, like a harness's hooks send. |
| `helios_stats` | Reads your hours per day and per project, for questions such as "how much did I work this week?" |

A record carries:

- the conversation, as a digest of the name the model gives it;
- your message's word count;
- the repository, if you name one.

Never your message or the reply.

## Counting

- **Time.** The site stamps each record on arrival, so chat time is witnessed. The usual rules credit it.
- **Tool.** A chat counts under the app's name, such as `claude-ai` or `chatgpt`. Reviewers can tell chat time from coding time.
- **Project.** None, unless the model passes a repository, such as `github.com/owner/name`. Otherwise it shows as the app's chats.

> [!NOTE]
> The model decides when to call the tools. A chat where it doesn't adds nothing. If yours skips them, ask it to log the conversation with helios.
