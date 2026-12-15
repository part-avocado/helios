# Add a tool to helios

Most AI coding tools now run hooks shaped like Claude Code's: a settings file maps each event to a command, which gets JSON on stdin. Such a tool needs three small changes in `cmd/helios` and a docs page. Anything else can report through [your own harness](own-harness.md) or [ACP](t3-code.md#acp-agents).

## 1. Map its events

Add a harness to `harnesses` in `adapters.go`. It names the tool, the names `helios setup` accepts, and which of its events are which kind:

```
{Tool: "mytool", Name: "My Tool", Names: []string{"mytool"}, Kinds: map[string]string{
	"UserPromptSubmit": "prompt", "Stop": "turn_end", "SessionStart": "session_start", "SessionEnd": "session_end",
}},
```

Map only events a person causes, and the ends of turns. Never map tool calls, notifications, or idle events: helios counts the time from a prompt to its turn's end, so an event that fires on its own would count time nobody spent.

If the payload names the session, folder, or prompt in a field helios doesn't read yet, add it to `hookInput` in `hooks.go`.

## 2. Add a connector

Add one entry to `connectors` in `connectors.go`. Setup, doctor, uninstall, and setup's table all read that list.

```
{Name: "My Tool", Tool: "mytool", Dir: homeDir("", ".mytool"),
	Installed: func() bool { return exists(homeDir("", ".mytool")()) || onPath("mytool") },
	Files: in(homeDir("", ".mytool"), "settings.json"),
	Events: claudeHookEvents, Timeout: 10},
```

| Field | Use it for |
| --- | --- |
| `Files` | The files the hooks go in. A hook keeps every other setting and hook there. |
| `Events` | The events to hook, by the tool's names. |
| `Timeout` | Each hook's limit, in the tool's unit. Check whether it counts seconds or milliseconds. |
| `Flat` | Hooks listed as `{"hooks":{"Event":[{"command":...}]}}`, without Claude Code's groups. |
| `PowerShell` | The tool runs hooks in PowerShell on Windows. |
| `Own`, `Exes` | A file only helios writes, such as a plugin, in place of editing one of yours. |

Every connector's turn ends are gated: a turn end that follows no prompt counts nothing.

## 3. Test it

- Add the tool's real payloads to `TestHookRecord` in `adapters_test.go`, a prompt and a turn end, with fields copied from its docs.
- `TestE2EConnectors` sets up every connector and checks doctor and removal. Add your tool's payloads to its list of hooks to run, then run `go test -tags e2e -run E2EConnectors ./cmd/helios`.
- `helios hook -check mytool` prints what a payload on stdin records.

## 4. Document it

Add a page in `docs/`, a line for it in `docs/README.md`, and a color and name for it in `site/base.css`, `site/reports.js`, and `site/themes/product/product.js`. Then run `npm run docs` in `worker`.
