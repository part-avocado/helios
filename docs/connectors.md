# Connectors

Chat apps have no hooks, but they can add a connector (a remote MCP server). Your site is one, at `/mcp`. Add it, and that app's chats count toward your hours.

Works with claude.ai, the Claude desktop and mobile apps, ChatGPT, and any app that supports remote MCP servers with OAuth.

## Add

1. In Claude, open Settings, Connectors, Add custom connector. Other apps have a similar place.
2. Enter your site's address plus `/mcp`, such as `https://helios.example/mcp`.
3. The app sends you to your site, which shows what the connector will do. Choose Allow.

Your site makes the app a sync key named after it, such as "Claude connector". To disconnect, revoke that key under Settings, Setup.

## What it records

The connector gives the model two tools:

| Tool | Action |
| --- | --- |
| `helios_log` | Called with `start` when a reply begins and `end` when it finishes. Each call is one record, like the records hooks send. |
| `helios_stats` | Reads your hours per day and per project, for questions like "how much did I work this week?" |

A record holds a hash of the name the model gives the conversation, your message's word count, and the repository if you name one. Never your message or the reply.

## How it counts

- **Time.** The site timestamps each record when it arrives, so chat time is witnessed and counts like any other.
- **Tool.** Chats count under the app's name, such as `claude-ai` or `chatgpt`, so reviewers can tell chat time from coding time.
- **Project.** None, unless the model passes a repository, such as `github.com/owner/name`. Otherwise it shows as the app's chats.

> [!NOTE]
> The model decides when to call the tools. If it doesn't, the chat adds nothing. Ask it to log the conversation with helios.
