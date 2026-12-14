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

// setup finds Copilot, Cursor, Gemini CLI, Qwen Code, Windsurf, and Cline,
// adds hooks that start a helios whose path has a space, keeps the person's
// own hooks, and takes only its own out again. The hooks it writes record a
// person's prompts and the turns they start, and nothing else.
func TestE2ESetupHookTools(t *testing.T) {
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
	copilot := filepath.Join(root, "copilot-home") // $COPILOT_HOME, which the CLI never made
	gemini, qwen := filepath.Join(home, ".gemini"), filepath.Join(home, ".qwen")
	windsurf, cline := filepath.Join(home, ".codeium", "windsurf"), filepath.Join(home, "Documents", "Cline", "Hooks")
	vscode := filepath.Join(home, ".config", "Code", "User") // VS Code alone, whose Copilot agent reads $COPILOT_HOME/hooks
	switch runtime.GOOS {
	case "darwin":
		vscode = filepath.Join(home, "Library", "Application Support", "Code", "User")
	case "windows":
		vscode = filepath.Join(home, "AppData", "Roaming", "Code", "User")
	}
	for _, d := range []string{filepath.Join(home, ".cursor"), filepath.Join(gemini, "tmp"), qwen, windsurf, cline, vscode} {
		os.MkdirAll(d, 0o700)
	}
	os.WriteFile(filepath.Join(gemini, "settings.json"), []byte(`{"theme":"Dracula"}`), 0o600)
	theirs := `{"hooks":{"post_cascade_response":[{"command":"say done"}]}}`
	os.WriteFile(filepath.Join(windsurf, "hooks.json"), []byte(theirs), 0o600)
	ownHook, _ := clineHookFile(cline, "", "TaskError", runtime.GOOS)
	os.WriteFile(ownHook, []byte("#!/bin/sh\necho mine\n"), 0o755)

	env := append(os.Environ(), "HOME="+home, "USERPROFILE="+home,
		"APPDATA="+filepath.Join(home, "AppData", "Roaming"), "LOCALAPPDATA="+filepath.Join(home, "AppData", "Local"),
		"XDG_CONFIG_HOME="+filepath.Join(home, ".config"), "HELIOS_DATA_DIR="+data, "COPILOT_HOME="+copilot,
		"CLAUDE_CONFIG_DIR="+filepath.Join(home, "no-claude"), "CODEX_HOME="+filepath.Join(home, "no-codex"),
		"GEMINI_CLI_HOME=", "QWEN_HOME=", "CLINE_DIR=", "VIBE_HOME="+filepath.Join(home, "no-vibe"),
		"FX_HOME="+filepath.Join(home, "no-fx"), "HELIOS_SERVER=", "HELIOS_KEY=", "HELIOS_CLOUD=", "PATH="+os.Getenv("PATH"))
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
	for _, tool := range []string{"Cursor", "GitHub Copilot", "Gemini CLI", "Qwen Code", "Windsurf", "Cline"} {
		if !strings.Contains(out, "  "+tool+" ") {
			t.Errorf("setup's table has no %s:\n%s", tool, out)
		}
	}
	want := filepath.ToSlash(exe)
	for name, exes := range map[string][]string{
		"Copilot":    fileHookExes(filepath.Join(copilot, "hooks", "helios.json"), "bash", "copilot"),
		"Cursor":     fileHookExes(filepath.Join(home, ".cursor", "hooks.json"), "command", "cursor"),
		"Gemini CLI": claudeShapeExes(filepath.Join(gemini, "settings.json"), "gemini"),
		"Qwen Code":  claudeShapeExes(filepath.Join(qwen, "settings.json"), "qwen"),
		"Windsurf":   fileHookExes(filepath.Join(windsurf, "hooks.json"), "command", "windsurf"),
	} {
		if len(exes) == 0 || (exes[0] != want && exes[0] != strings.Trim(hookProgram(exe), `"`)) {
			t.Errorf("%s hooks run %v, want %s", name, exes, want)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(gemini, "settings.json")); !strings.Contains(string(b), "Dracula") || !strings.Contains(string(b), `"timeout": 10000`) {
		t.Errorf("Gemini CLI's settings lost the person's own, or a timeout in milliseconds:\n%s", b)
	}
	if b, _ := os.ReadFile(ownHook); string(b) != "#!/bin/sh\necho mine\n" {
		t.Errorf("setup changed the person's own Cline hook:\n%s", b)
	}
	for _, ev := range []string{"UserPromptSubmit", "TaskComplete", "TaskCancel"} {
		path, _ := clineHookFile(cline, "", ev, runtime.GOOS)
		info, err := os.Stat(path)
		if err != nil || runtime.GOOS != "windows" && info.Mode()&0o100 == 0 {
			t.Errorf("Cline hook %s: %v", ev, err)
		}
	}

	if runtime.GOOS != "windows" {
		// Each hook, run by sh as the tool runs it, from a folder with a space in its path.
		work := filepath.Join(root, "my project")
		os.MkdirAll(work, 0o700)
		hook := func(command, payload string) {
			t.Helper()
			cmd := exec.Command("sh", "-c", command)
			cmd.Env, cmd.Dir, cmd.Stdin = env, work, strings.NewReader(payload)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%s: %v\n%s", command, err, out)
			}
		}
		settingsCommand := func(path, event string) string {
			settings, _ := readSettings(path)
			var hooks map[string][]struct {
				Hooks []struct{ Command string } `json:"hooks"`
			}
			json.Unmarshal(settings["hooks"], &hooks)
			return hooks[event][0].Hooks[0].Command
		}
		gs := filepath.Join(gemini, "settings.json")
		hook(settingsCommand(gs, "BeforeAgent"), `{"session_id":"g1","cwd":"`+work+`","hook_event_name":"BeforeAgent","prompt":"add a login page"}`)
		hook(settingsCommand(gs, "AfterAgent"), `{"session_id":"g1","cwd":"`+work+`","hook_event_name":"AfterAgent"}`)
		qs := filepath.Join(qwen, "settings.json")
		// A scheduled task's turn: Stop with no prompt before it.
		hook(settingsCommand(qs, "Stop"), `{"session_id":"q1","cwd":"`+work+`","hook_event_name":"Stop"}`)
		var ws struct {
			Hooks map[string][]struct{ Command string } `json:"hooks"`
		}
		b, _ := os.ReadFile(filepath.Join(windsurf, "hooks.json"))
		json.Unmarshal(b, &ws)
		hook(ws.Hooks["pre_user_prompt"][0].Command, `{"agent_action_name":"pre_user_prompt","trajectory_id":"w1","tool_info":{"user_prompt":"fix the test"}}`)
		prompt, _ := clineHookFile(cline, "", "UserPromptSubmit", runtime.GOOS)
		hook(prompt, `{"taskId":"c1","workspaceRoots":["`+work+`"],"userPromptSubmit":{"prompt":"add a page"}}`)

		var got []string
		for _, ev := range sources.ReadJournalEvents(data, time.Now().Add(-time.Hour)) {
			got = append(got, ev.Tool+" "+ev.Event+" "+map[bool]string{true: "human", false: "agent"}[ev.Human]+" "+filepath.Base(ev.Cwd))
		}
		wantEvents := []string{"gemini BeforeAgent human my project", "gemini AfterAgent agent my project", "windsurf pre_user_prompt human my project", "cline UserPromptSubmit human my project"}
		if strings.Join(got, "\n") != strings.Join(wantEvents, "\n") {
			t.Errorf("journal:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(wantEvents, "\n"))
		}
	}

	doctor := exec.Command(exe, "doctor")
	doctor.Env = env
	report, _ := doctor.CombinedOutput()
	for _, check := range []string{"Copilot hooks", "Gemini CLI hooks", "Qwen Code hooks", "Windsurf hooks", "Cline hooks"} {
		if !strings.Contains(string(report), check+": installed") {
			t.Errorf("doctor does not say %s are installed:\n%s", check, report)
		}
	}

	run("setup", "-yes", "-remove-hooks")
	if b, _ := os.ReadFile(filepath.Join(windsurf, "hooks.json")); !sameJSON(b, []byte(theirs)) {
		t.Errorf("removal left Windsurf's hooks as:\n%s", b)
	}
	for _, path := range []string{filepath.Join(gemini, "settings.json"), filepath.Join(qwen, "settings.json")} {
		if b, _ := os.ReadFile(path); strings.Contains(string(b), " hook ") {
			t.Errorf("removal left hooks in %s:\n%s", path, b)
		}
	}
	if _, err := os.Stat(filepath.Join(copilot, "hooks", "helios.json")); !os.IsNotExist(err) {
		t.Error("removal left Copilot's hooks")
	}
	entries, _ := os.ReadDir(cline)
	if len(entries) != 1 {
		t.Errorf("removal left %d files in Cline's hooks, want only the person's own", len(entries))
	}
}
