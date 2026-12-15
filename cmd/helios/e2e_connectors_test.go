//go:build e2e

package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/part-avocado/helios/internal/sources"
)

// setup finds every connector's tool by its folder, adds hooks that start a
// helios whose path has a space, and keeps the person's own hooks and
// settings. Each tool's hooks, run as the tool runs them, record a person's
// prompt and the turn it starts, but not a turn end no prompt started. doctor
// sees them, and removal takes out only helios's.
func TestE2EConnectors(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(root, "John Doe", "helios")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", exe, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	home, data := filepath.Join(root, "home"), filepath.Join(root, "data")
	config := filepath.Join(home, ".config")
	local := filepath.Join(home, "AppData", "Local")
	// This test reads the connectors' files through the same functions helios does.
	for k, v := range map[string]string{"HOME": home, "USERPROFILE": home, "XDG_CONFIG_HOME": config, "LOCALAPPDATA": local,
		"AUGGIE_CODING_AGENT_DIR": "", "AUGMENT_CACHE_DIR": "", "GEMINI_CLI_HOME": "", "QWEN_HOME": ""} {
		t.Setenv(k, v)
	}
	for _, c := range connectors {
		if c.Tool != "trae" {
			os.MkdirAll(c.Dir(), 0o700)
		}
	}
	os.MkdirAll(filepath.Join(home, ".trae-cn"), 0o700) // only Trae's Chinese build is installed
	os.MkdirAll(filepath.Join(geminiCLIDir(), "tmp"), 0o700)

	// The person's own hooks and settings, which setup must keep.
	write := func(path, s string) {
		os.MkdirAll(filepath.Dir(path), 0o700)
		os.WriteFile(path, []byte(s), 0o600)
	}
	droidTheirs := `{"PreToolUse":[{"matcher":"Execute","hooks":[{"type":"command","command":"/usr/local/bin/audit.sh"}]}]}`
	write(filepath.Join(factoryDir(), "hooks.json"), droidTheirs)
	crushTheirs := `{"options":{"tui":{"compact_mode":true}},"hooks":{"TurnEnd":[{"name":"ding","command":"afplay /System/Library/Sounds/Glass.aiff"}]}}`
	write(filepath.Join(crushDirFor(), "crush.json"), crushTheirs)
	write(filepath.Join(augmentDir(), "settings.json"), `{"model":"sonnet"}`)
	kiroTheirs := filepath.Join(kiroDir(), "hooks", "lint.json")
	write(kiroTheirs, `{"version":"v1","hooks":[{"name":"lint","trigger":"Stop","action":{"type":"command","command":"npm run lint"}}]}`)

	env := append(os.Environ(), "HELIOS_DATA_DIR="+data, "CLAUDE_CONFIG_DIR="+filepath.Join(home, "no-claude"),
		"CODEX_HOME="+filepath.Join(home, "no-codex"), "COPILOT_HOME="+filepath.Join(home, "no-copilot"),
		"VIBE_HOME="+filepath.Join(home, "no-vibe"), "FX_HOME="+filepath.Join(home, "no-fx"),
		"HELIOS_SERVER=", "HELIOS_KEY=", "HELIOS_CLOUD=")
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(exe, args...)
		cmd.Env, cmd.Dir = env, root
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("helios %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return string(out)
	}

	out := run("setup", "-yes")
	want := filepath.ToSlash(exe)
	for _, c := range connectors {
		if !strings.Contains(out, "  "+c.Name+" ") {
			t.Errorf("setup's table has no %s:\n%s", c.Name, out)
		}
		exes := c.hookExes()
		if len(exes) == 0 || (exes[0] != want && exes[0] != strings.Trim(hookProgram(exe), `"`)) {
			t.Errorf("%s hooks run %v, want %s", c.Name, exes, want)
		}
	}
	if fileExists(filepath.Join(home, ".trae", "hooks.json")) {
		t.Error("setup made hooks for a Trae build that isn't installed")
	}
	traeHooks, _ := os.ReadFile(filepath.Join(home, ".trae-cn", "hooks.json"))
	if !strings.Contains(string(traeHooks), `"version": 1`) {
		t.Errorf("Trae's new hooks file has no version:\n%s", traeHooks)
	}
	if b, _ := os.ReadFile(filepath.Join(augmentDir(), "settings.json")); !strings.Contains(string(b), `"sonnet"`) || !strings.Contains(string(b), `"timeout": 10000`) {
		t.Errorf("Augment's settings lost the person's own, or a timeout in milliseconds:\n%s", b)
	}
	if b, _ := os.ReadFile(filepath.Join(factoryDir(), "hooks.json")); strings.Contains(string(b), `"hooks": {`) || !strings.Contains(string(b), "audit.sh") || !strings.Contains(string(b), " hook droid") {
		t.Errorf("Droid's hooks.json lost the person's hook, or wrapped its events in \"hooks\":\n%s", b)
	}
	if fileExists(filepath.Join(factoryDir(), "settings.json")) {
		t.Error("setup wrote Droid's settings.json, which its hooks.json hides")
	}

	if runtime.GOOS != "windows" {
		// Each tool's hooks, run by sh as the tool runs them, from a folder with a space in its path.
		work := filepath.Join(root, "my project")
		os.MkdirAll(work, 0o700)
		hook := func(command, payload string) {
			t.Helper()
			cmd := exec.Command("sh", "-c", command)
			cmd.Env, cmd.Dir, cmd.Stdin = env, work, strings.NewReader(payload)
			if out, err := cmd.CombinedOutput(); err != nil || len(out) > 0 {
				t.Fatalf("%s: %v, printed %q", command, err, out)
			}
		}
		w, _ := json.Marshal(work)
		for _, c := range []struct{ tool, start, end, payload string }{
			{"trae", "UserPromptSubmit", "Stop", `{"session_id":"t1","cwd":%W,"hook_event_name":"%E","workspace_roots":[%W],"prompt":"add a login page"}`},
			{"kiro", "UserPromptSubmit", "Stop", `{"hook_event_name":"%E","cwd":%W,"session_id":"k1","prompt":"add a login page"}`},
			{"junie", "UserPromptSubmit", "StopFailure", `{"hook_event_name":"%E","session_id":"j1","cwd":%W,"project_path":%W,"prompt":"add a login page"}`},
			{"augment", "PromptSubmit", "Stop", `{"hook_event_name":"%E","hook_type":"%E","conversation_id":"a1","workspace_roots":[%W],"cwd":%W,"user_prompt":"add a login page","agent_stop_cause":"interrupted"}`},
			{"droid", "UserPromptSubmit", "Stop", `{"session_id":"d1","transcript_path":"/x.jsonl","cwd":%W,"permission_mode":"off","hook_event_name":"%E","prompt":"add a login page"}`},
			{"qoder", "UserPromptSubmit", "Stop", `{"session_id":"q1","cwd":%W,"hook_event_name":"%E","prompt":"add a login page"}`},
			{"crush", "TurnStart", "Interrupt", `{"event":"%E","hook_event_name":"%E","session_id":"c1","cwd":%W}`},
		} {
			for _, ev := range []string{c.start, c.end} {
				payload := strings.ReplaceAll(strings.ReplaceAll(c.payload, "%W", string(w)), "%E", ev)
				hook(hookCommandIn(t, *connectorFor(c.tool), ev), payload)
			}
		}
		// Droid's background task result ends a turn no person started.
		hook(hookCommandIn(t, *connectorFor("droid"), "Stop"), `{"session_id":"d2","cwd":`+string(w)+`,"hook_event_name":"Stop"}`)

		wantEvents := []string{
			"trae UserPromptSubmit human", "trae Stop agent", "kiro UserPromptSubmit human", "kiro Stop agent",
			"junie UserPromptSubmit human", "junie StopFailure agent", "augment PromptSubmit human", "augment Stop agent",
			"droid UserPromptSubmit human", "droid Stop agent", "qoder UserPromptSubmit human", "qoder Stop agent",
			"crush TurnStart human", "crush Interrupt agent",
		}
		// Kilo Code loads helios's plugin as it loads OpenCode 1's; bun runs it the same way.
		if bun, err := exec.LookPath("bun"); err == nil {
			script := `const p = (await import(process.argv[1])).default
const hooks = await p.server({ directory: process.argv[2], client: { session: { get: async () => ({ data: { directory: process.argv[2] } }) } } })
await hooks['chat.message']({ sessionID: 'ses_k' }, { parts: [{ type: 'text', text: 'add a login page' }, { type: 'text', text: 'reminder', synthetic: true }] })
await hooks.event({ event: { type: 'session.idle', properties: { sessionID: 'ses_k' } } })`
			cmd := exec.Command(bun, "-e", script, filepath.Join(kiloDir(), "plugin", "helios.ts"), work)
			cmd.Env, cmd.Dir = env, work
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("bun running the Kilo Code plugin: %v\n%s", err, out)
			}
			wantEvents = append(wantEvents, "kilo prompt human", "kilo turn_end agent")
		} else {
			t.Log("no bun; the Kilo Code plugin isn't run")
		}

		var got []string
		for _, ev := range sources.ReadJournalEvents(data, time.Now().Add(-time.Hour)) {
			if filepath.Base(ev.Cwd) != "my project" {
				t.Errorf("%s %s ran in %q, want my project", ev.Tool, ev.Event, ev.Cwd)
			}
			got = append(got, ev.Tool+" "+ev.Event+" "+map[bool]string{true: "human", false: "agent"}[ev.Human])
		}
		if strings.Join(got, "\n") != strings.Join(wantEvents, "\n") {
			t.Errorf("journal:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(wantEvents, "\n"))
		}
	}

	doctor := exec.Command(exe, "doctor")
	doctor.Env = env
	report, _ := doctor.CombinedOutput()
	for _, c := range connectors {
		if !strings.Contains(string(report), c.Name+" hooks: installed") {
			t.Errorf("doctor does not say %s hooks are installed:\n%s", c.Name, report)
		}
	}

	run("setup", "-yes", "-remove-hooks")
	for _, c := range connectors {
		if exes := c.hookExes(); len(exes) > 0 {
			t.Errorf("removal left %s hooks running %v", c.Name, exes)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(factoryDir(), "hooks.json")); !sameJSON(b, []byte(droidTheirs)) {
		t.Errorf("removal left Droid's hooks as:\n%s", b)
	}
	if b, _ := os.ReadFile(filepath.Join(crushDirFor(), "crush.json")); !sameJSON(b, []byte(crushTheirs)) {
		t.Errorf("removal left Crush's config as:\n%s", b)
	}
	if !fileExists(kiroTheirs) {
		t.Error("removal deleted the person's own Kiro hook file")
	}
	if fileExists(filepath.Join(kiroDir(), "hooks", "helios.json")) {
		t.Error("removal left helios's Kiro hook file")
	}
	if fileExists(filepath.Join(kiloDir(), "plugin", "helios.ts")) {
		t.Error("removal left the Kilo Code plugin")
	}
}

// hookCommandIn is the command of helios's hook for event in c's file, in
// whatever shape that file has.
func hookCommandIn(t *testing.T, c connector, event string) string {
	t.Helper()
	for _, f := range c.Files() {
		b, _ := os.ReadFile(f.Path)
		var doc map[string]any
		json.Unmarshal(b, &doc)
		var groups []any
		switch hooks := doc["hooks"].(type) {
		case []any: // Kiro's: a list of hooks, each with its trigger
			for _, h := range hooks {
				h := h.(map[string]any)
				if h["trigger"] == event {
					return h["action"].(map[string]any)["command"].(string)
				}
			}
		case map[string]any:
			groups, _ = hooks[event].([]any)
		default: // events at the top level, as in Droid's hooks.json
			groups, _ = doc[event].([]any)
		}
		for _, g := range groups {
			g := g.(map[string]any)
			entries := []any{g}
			if inner, ok := g["hooks"].([]any); ok {
				entries = inner
			}
			for _, e := range entries {
				if command, _ := e.(map[string]any)["command"].(string); ourCommand(command, c.Tool) {
					return command
				}
			}
		}
	}
	t.Fatalf("no %s hook for %s", c.Name, event)
	return ""
}
