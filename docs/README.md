# helios docs

Install helios, read your stats, and sync them to your site. New here? Start with the [Quick start](quick-start.md). Something not counting? See [Troubleshooting](troubleshooting.md).

## Getting started

- [Quick start](quick-start.md)
- [Install](install.md)
- [Desktop app](desktop-app.md)
- [helios setup](setup.md)

## Using helios

- [The report](report.md)
- [How time is counted](time.md)
- [The dashboard](dashboard.md)
- [Your account](dashboard.md#account)
- [Public profile](dashboard.md#profile)
- [Verification keys](dashboard.md#verification-keys)
- [Sync](sync.md)
- [Lines of code](lines.md)
- [Tokens](tokens.md)
- [Skills](skills.md)

## Editors & agents

- [Claude Code](claude-code.md)
- [Claude Code on the web](claude-code.md#claude-code-web)
- [Codex](codex.md)
- [Amp](amp.md)
- [Amp cloud threads](amp.md#amp-cloud)
- [Copilot and Cursor](copilot-cursor.md)
- [Extensions in VS Code and its forks](extensions.md)
- [OpenCode](opencode.md)
- [Antigravity](antigravity.md)
- [Mistral Vibe](vibe.md)
- [Gemini CLI and Qwen Code](gemini-qwen.md)
- [Windsurf](windsurf.md)
- [Cline](cline.md)
- [Zed](zed.md)
- [Trae](trae.md)
- [Kiro](kiro.md)
- [Junie](junie.md)
- [Kilo Code](kilo-code.md)
- [Augment](augment.md)
- [Factory Droid](droid.md)
- [Qoder](qoder.md)
- [Crush](crush.md)
- [fx](fx.md)
- [Pi Durable](pi-durable.md)
- [T3 Code and ACP agents](t3-code.md)
- [Paseo](paseo.md)
- [Remote sessions](cloud.md)
- [Connectors](connectors.md)
- [Add your own harness](own-harness.md)
- [Add a tool to helios](add-a-tool.md)

## Reference

- [Commands and flags](commands.md)
- [Files and folders](files.md)
- [Privacy](privacy.md)
- [Bounty evidence](bounty.md)
- [Troubleshooting](troubleshooting.md)
- [Uninstall](uninstall.md)

## Running a server

- [Overview](run-server.md)
- [Deploy to Cloudflare](run-server.md#cloudflare)
- [The review app](run-server.md#review-app)
- [Submissions API](run-server.md#submissions-api)
- [Stats API](run-server.md#stats-api)
- [Public API](run-server.md#public-api)
- [ConnectionKit](connectionkit.md)

## Editing these pages

Each file here is one section of the site's docs page. This file sets their order and groups.

After changing a page:

1. Run `npm run docs` in `worker`. It needs only Node.js, no `npm install`.
2. Commit `site/docs.html` with your change. It is built from these files, and the tests fail when it is out of date.

To add a page, add a file and a line for it above.

### Markdown

The build script, `worker/scripts/docs.ts`, reads only the Markdown below. At anything else it stops and names the file and line.

- A page starts with its title, a `#` heading. `##` and `###` headings go under it.
- Paragraphs, `-` and `1.` lists (not nested), tables, and code between lines of three backticks.
- `code`, `**bold**`, `*emphasis*`, and `[links](install.md)`. Write `\` before a literal `*`, `[`, `<`, or backtick, and `\|` for a `|` in a table.
- `> [!NOTE]`, `> [!IMPORTANT]`, and `> [!WARNING]` boxes, in any case.

### Links

- Another page: its file, `[Install](install.md)`.
- A heading: its name, `[flags](sync.md#server)`.
- A page of the site: its file in `site`, `[Settings](../site/settings.html)`.

A heading has a name only if the line before it gives one, as `<a id="stats-api"></a>` does. A page's title is otherwise named after its file. Other pages and sites link to these names, so keep the existing ones.
