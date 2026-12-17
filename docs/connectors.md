# Connectors

Your site acts as a remote MCP server at `/mcp` so chat apps can log hours. Works with claude.ai, Claude desktop and mobile, ChatGPT, and any app supporting remote MCP servers with OAuth.

## Add

1. Open your app's connector settings. In Claude: Customize, Connectors, Add, Custom, Web. In ChatGPT: Plugins, +, Add custom MCP server.
2. Enter your site URL plus `/mcp` (such as `https://helios.example/mcp`).
3. The app sends you to your site. Choose **Allow**.

This creates a sync key named after the app (such as "Claude connector"). Revoke it under Settings, Setup to disconnect.

## What it records

The connector gives the model two tools:

| Tool | Action |
| --- | --- |
| `helios_log` | Logs a record on reply `start` and `end`. |
| `helios_stats` | Reads your hours per day and project. |

A record holds a hash of the conversation name, your message's word count, and the repository if named. Never your message or the reply.

## How it counts

- **Time:** stamped by the site on arrival.
- **Tool:** logged under the app's name (such as `claude-ai` or `chatgpt`), so reviewers see it separately from coding tools.
- **Project:** none unless the model passes a repository (such as `github.com/owner/name`); otherwise shown as the app's chats.

> [!NOTE]
> The model decides when to call the tools. If it doesn't, the chat adds nothing. Ask it to log the conversation with helios.
