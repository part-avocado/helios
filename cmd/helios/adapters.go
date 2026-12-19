package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/part-avocado/helios/internal/sources"
)

// The harness contract, version 1. A harness reports an event by running
//
//	helios hook <tool> [-event <kind>]
//
// with JSON on stdin: session_id, cwd, the event (hook_event_name, or the
// -event flag), and optionally prompt, time, tokens_in, tokens_out,
// tokens_cached, lines_added, and lines_removed. The kinds are prompt, turn_end,
// session_start, session_end, and edit. Any tool name that matches toolName
// is accepted. helios exits 0, prints only the reply its adapter declares,
// and keeps no prompt text. The harnesses below are built in: each maps its
// own event names and payload onto the contract.

// toolName is what a harness may call itself.
var toolName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// kinds are the contract's events.
var hookKinds = map[string]bool{"prompt": true, "turn_end": true, "session_start": true, "session_end": true, "edit": true}

// harness is one AI coding tool that helios records through its hooks.
type harness struct {
	Tool  string            // the name in journal lines and records
	Name  string            // as people know it
	Names []string          // what `helios setup` accepts for it
	Kinds map[string]string // its event names, mapped to the contract's kinds
	Reply map[string]string // what it needs printed on stdout, per kind
	Ack   string            // what it needs printed on stdout on every run, even one helios doesn't record
}

// claudeEvents are Claude Code's hook events, which Codex and VS Code's Copilot agent use too.
var claudeEvents = map[string]string{"UserPromptSubmit": "prompt", "Stop": "turn_end", "SessionStart": "session_start", "SessionEnd": "session_end"}

var harnesses = []harness{
	{Tool: "claude-code", Name: "Claude Code", Names: []string{"claude", "claude-code", "claudecode"}, Kinds: claudeEvents},
	{Tool: "codex", Name: "Codex", Names: []string{"codex"}, Kinds: merged(claudeEvents, map[string]string{
		"agent-turn-complete": "turn_end", // from `notify` in config.toml, which needs no trust step
	})},
	{Tool: "amp", Name: "Amp", Names: []string{"amp", "ampcode"}, Kinds: map[string]string{"agent.start": "prompt", "agent.end": "turn_end"}},
	// helios's OpenCode plugin names the contract's kinds itself.
	{Tool: "opencode", Name: "OpenCode", Names: []string{"opencode"}, Kinds: map[string]string{"prompt": "prompt", "turn_end": "turn_end"}},
	{Tool: "copilot", Name: "GitHub Copilot", Names: []string{"copilot", "github-copilot"}, Kinds: merged(claudeEvents, map[string]string{
		"userPromptSubmitted": "prompt", "agentStop": "turn_end", "sessionStart": "session_start", "sessionEnd": "session_end",
	})},
	// Cursor also runs Claude Code's hooks, named either way (claudeHost in hooks.go).
	{Tool: "cursor", Name: "Cursor", Names: []string{"cursor"}, Kinds: merged(claudeEvents, map[string]string{
		"beforeSubmitPrompt": "prompt", "stop": "turn_end", "sessionStart": "session_start", "sessionEnd": "session_end", "afterFileEdit": "edit",
	}), Reply: map[string]string{"prompt": `{"continue":true}`}},
	// Devin Local, Devin Desktop's agent, and Devin CLI run the person's Claude
	// Code hooks, which record them under Devin (claudeHost in hooks.go).
	{Tool: "devin", Name: "Devin", Kinds: claudeEvents},
	// Antigravity's hooks name no event, so each passes -event (antigravity.go).
	{Tool: "antigravity", Name: "Antigravity", Names: []string{"antigravity", "agy"}, Kinds: map[string]string{
		"SessionStart": "session_start", "PreInvocation": "prompt", "Stop": "turn_end",
	}, Ack: "{}"},
	// fx's hooks are Claude Code's (fx.go); its session logs are read too.
	{Tool: "fx", Name: "fx", Names: []string{"fx"}, Kinds: claudeEvents},
	// Pi Durable is a library: the program hosting it installs helios's
	// extension (pi-durable/helios.ts), which names the contract's kinds. There
	// is nothing for `helios setup` to change.
	{Tool: "pi-durable", Name: "Pi Durable", Kinds: map[string]string{"prompt": "prompt", "turn_end": "turn_end", "edit": "edit"}},
	// Mistral Vibe's hooks each pass the contract's kind with -event (vibe.go).
	{Tool: "vibe", Name: "Mistral Vibe", Names: []string{"vibe", "mistral-vibe", "mistral"}, Kinds: map[string]string{
		"prompt": "prompt", "turn_end": "turn_end", "session_end": "session_end", "edit": "edit",
	}},
	// Gemini CLI and Qwen Code keep Claude Code-shaped hooks in their settings.json (gemini.go).
	{Tool: "gemini", Name: "Gemini CLI", Names: []string{"gemini", "gemini-cli"}, Kinds: map[string]string{
		"BeforeAgent": "prompt", "AfterAgent": "turn_end", "SessionStart": "session_start", "SessionEnd": "session_end",
	}},
	{Tool: "qwen", Name: "Qwen Code", Names: []string{"qwen", "qwen-code", "qwencode"}, Kinds: claudeEvents},
	// Windsurf's Cascade names its event in agent_action_name (windsurf.go).
	// Its turn's transcript comes after the turn's end, for the skills the
	// turn loaded, a kind of helios's own.
	{Tool: "windsurf", Name: "Windsurf", Names: []string{"windsurf", "cascade"}, Kinds: map[string]string{
		"pre_user_prompt": "prompt", "post_cascade_response": "turn_end", "post_write_code": "edit",
		"post_cascade_response_with_transcript": "skills",
	}},
	// Cline runs a hook file per event, which passes the event with -event
	// (cline.go). Its VS Code extension reads a hook's stdout as JSON.
	{Tool: "cline", Name: "Cline", Names: []string{"cline"}, Kinds: map[string]string{
		"UserPromptSubmit": "prompt", "TaskComplete": "turn_end", "TaskCancel": "turn_end", "TaskError": "turn_end",
	}, Ack: `{"cancel":false}`},
	// Zed runs no hooks: helios reads these two telemetry events from its log (zed.go).
	{Tool: "zed", Name: "Zed", Names: []string{"zed"}, Kinds: map[string]string{
		"Agent Message Sent": "prompt", "Agent Turn Completed": "turn_end",
	}},
	// The tools below write their hooks through a connector (connectors.go).
	{Tool: "trae", Name: "Trae", Names: []string{"trae", "trae-cn"}, Kinds: claudeEvents},
	// Kiro CLI 2.x named its events in camelCase, which V3 still accepts.
	{Tool: "kiro", Name: "Kiro", Names: []string{"kiro", "kiro-cli"}, Kinds: merged(claudeEvents, map[string]string{
		"userPromptSubmit": "prompt", "stop": "turn_end", "agentSpawn": "session_start", "AgentSpawn": "session_start",
	})},
	// Junie runs StopFailure, not Stop, when a turn ends in an error.
	{Tool: "junie", Name: "Junie", Names: []string{"junie"}, Kinds: merged(claudeEvents, map[string]string{"StopFailure": "turn_end"})},
	// helios's plugin for Kilo Code is its OpenCode plugin, which names the contract's kinds.
	{Tool: "kilo", Name: "Kilo Code", Names: []string{"kilo", "kilocode", "kilo-code"}, Kinds: map[string]string{"prompt": "prompt", "turn_end": "turn_end"}},
	{Tool: "augment", Name: "Augment", Names: []string{"augment", "auggie"}, Kinds: map[string]string{
		"PromptSubmit": "prompt", "Stop": "turn_end", "SessionStart": "session_start", "SessionEnd": "session_end",
	}},
	{Tool: "droid", Name: "Factory Droid", Names: []string{"droid", "factory"}, Kinds: claudeEvents},
	{Tool: "qoder", Name: "Qoder", Names: []string{"qoder", "qodercli"}, Kinds: merged(claudeEvents, map[string]string{"StopFailure": "turn_end"})},
	// Crush's TurnStart carries no prompt text, and Interrupt ends a turn the person stopped.
	{Tool: "crush", Name: "Crush", Names: []string{"crush"}, Kinds: map[string]string{
		"TurnStart": "prompt", "TurnEnd": "turn_end", "Interrupt": "turn_end", "StopFailure": "turn_end",
		"SessionStart": "session_start", "SessionEnd": "session_end",
	}},
}

func merged(a, b map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}

func harnessFor(tool string) *harness {
	for i := range harnesses {
		if harnesses[i].Tool == tool {
			return &harnesses[i]
		}
	}
	return nil
}

// kindOf returns the contract kind of a tool's event, or "" for an event that
// isn't one. A built-in harness may also name a kind directly.
func kindOf(tool, event string) string {
	if h := harnessFor(tool); h != nil && h.Kinds[event] != "" {
		return h.Kinds[event]
	}
	if hookKinds[event] {
		return event
	}
	return ""
}

// turnEnds names, per built-in tool, the hook events after which no more of a
// turn is coming: the reply finished, or was interrupted, or the session
// closed. Amp reports an interrupted turn as agent.end. Claude Code runs no
// hook when a reply is interrupted or fails, so there runHook notices it at
// the next prompt (see turnLeftOpen).
var turnEnds = func() map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for _, h := range harnesses {
		out[h.Tool] = map[string]bool{}
		for ev, k := range h.Kinds {
			if k == "turn_end" || k == "session_end" {
				out[h.Tool][ev] = true
			}
		}
	}
	return out
}()

// setupNames maps the names `helios setup` accepts to the tool they mean.
// T3 Code and Paseo run other tools, whose events are theirs, so neither is a harness.
var setupNames = func() map[string]string {
	out := map[string]string{"t3": "T3 Code", "t3code": "T3 Code", "t3-code": "T3 Code", "paseo": "Paseo"}
	for _, h := range harnesses {
		for _, n := range h.Names {
			out[n] = h.Name
		}
	}
	return out
}()

// shellPlain is a path every shell a harness may run a hook in reads as one
// word: sh, cmd, Git Bash, and PowerShell.
var shellPlain = regexp.MustCompile(`^[A-Za-z0-9_./:\\~+-]+$`)

// hookProgram is exe as the program of a hook command that a shell runs. On
// Windows that shell may be cmd, Git Bash, or PowerShell, and PowerShell
// reads a quoted path as a string, not a program. So the path goes unquoted,
// in its short form on Windows when it has a space, and quoted only as a
// last resort, as for a path with a space on macOS or Linux.
func hookProgram(exe string) string {
	if !shellPlain.MatchString(exe) {
		exe = shortPath(exe)
	}
	exe = filepath.ToSlash(exe)
	if shellPlain.MatchString(exe) {
		return exe
	}
	return `"` + exe + `"`
}

// powershellProgram is hookProgram for a command only PowerShell runs, such
// as Windsurf's powershell field, where a quoted path needs & before it.
func powershellProgram(exe string) string {
	p := hookProgram(exe)
	if strings.HasPrefix(p, `"`) {
		return "& " + p
	}
	return p
}

// hookProgramPS is hookProgram for a hook command that runs in sh on macOS
// and Linux and in PowerShell on Windows, as Codex's, Cursor's, and Gemini
// CLI's do.
func hookProgramPS(exe string) string {
	if runtime.GOOS == "windows" {
		return powershellProgram(exe)
	}
	return hookProgram(exe)
}

// ourCommand reports whether command runs helios's hook for tool.
func ourCommand(command, tool string) bool {
	return strings.Contains(command, "helios") && strings.Contains(command, " hook "+tool)
}

// hookCommandFor is the command a harness runs for tool's event, with
// -event when its payload doesn't name the event.
func hookCommandFor(tool, event string) (string, error) {
	exe, err := heliosPath()
	if err != nil {
		return "", err
	}
	c := hookProgram(exe) + " hook " + tool
	if event != "" {
		c += " -event " + event
	}
	return c, nil
}

// codexHome is where Codex keeps its settings.
func codexHome() string {
	if d := os.Getenv("CODEX_HOME"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".codex")
}

// checkCodex installs or removes helios's Codex hooks (~/.codex/hooks.json,
// which Codex runs once the person trusts them in /hooks) and its `notify`
// program in config.toml, which syncs at every turn end with no trust step.
func checkCodex(yes, remove bool) {
	dir := codexHome()
	if !exists(dir) {
		return
	}
	path := filepath.Join(dir, "hooks.json")
	settings, err := readSettings(path)
	if err != nil {
		fmt.Printf(txtCodexUnreadable, path, err)
		return
	}
	command := ""
	if !remove {
		exe, err := heliosPath()
		if err != nil {
			fmt.Printf(txtCodexSkipped, err)
			return
		}
		// Codex runs hooks in PowerShell on Windows.
		command = hookProgramPS(exe) + " hook codex"
	}
	changed, err := setHooksFor(settings, command, "codex", hookEvents, !remove)
	if err != nil {
		fmt.Printf(txtCodexSetupFailed, path, err)
		return
	}
	if changed && (remove || yes || confirm(fmt.Sprintf(txtCodexConfirm, path))) {
		if err := writeSettings(path, settings); err != nil {
			fmt.Printf(txtCouldNotUpdate, path, err)
			return
		}
		if !remove {
			fmt.Print(txtCodexAdded)
		}
	} else if !changed && !remove {
		fmt.Printf(txtCodexInstalled, path)
	}
	toml := filepath.Join(dir, "config.toml")
	old, _ := os.ReadFile(toml)
	exe, err := heliosPath()
	if err != nil {
		return
	}
	next, note := setNotify(string(old), filepath.ToSlash(exe), !remove)
	if note != "" {
		fmt.Println("  " + note)
	}
	if next != string(old) {
		if err := os.WriteFile(toml, []byte(next), 0o600); err != nil {
			fmt.Printf(txtCouldNotUpdate, toml, err)
		} else if !remove {
			fmt.Printf(txtCodexNotifyAdded, toml)
		}
	}
}

const notifyMark = "# helios: syncs when a Codex turn ends"

// setNotify adds helios's `notify` line to a Codex config.toml, above its
// first table so it is a top-level key, when the file has no notify of its
// own; or removes it. It returns the new file and anything to tell the person.
func setNotify(toml, exe string, install bool) (string, string) {
	lines := strings.Split(toml, "\n")
	var kept []string
	theirs := false
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		if l == notifyMark {
			i++ // the notify line under the mark
			continue
		}
		if t := strings.TrimSpace(l); strings.HasPrefix(t, "notify") && strings.Contains(t, "=") && strings.TrimSpace(strings.SplitN(t, "=", 2)[0]) == "notify" {
			theirs = true
		}
		kept = append(kept, l)
	}
	if !install {
		return strings.Join(kept, "\n"), ""
	}
	if theirs {
		return toml, txtCodexNotifyTheirs
	}
	lit, _ := json.Marshal(exe)
	add := []string{notifyMark, "notify = [" + string(lit) + `, "hook", "codex", "-notify"]`}
	at := len(kept)
	for i, l := range kept {
		if strings.HasPrefix(strings.TrimSpace(l), "[") {
			at = i
			break
		}
	}
	for at > 0 && kept[at-1] == "" {
		at--
	}
	out := append(append(append([]string{}, kept[:at]...), add...), kept[at:]...)
	return strings.Join(out, "\n"), ""
}

// cursorEvents are the Cursor hooks helios installs.
var cursorEvents = []string{"beforeSubmitPrompt", "stop", "sessionStart", "sessionEnd", "afterFileEdit"}

// setCursorHooks updates a Cursor hooks.json, {"version":1,"hooks":{event:[{"command":...}]}},
// so it holds helios's hooks when install is true or none when it is false,
// keeping every other hook. It returns the new file and whether it changed.
func setCursorHooks(file []byte, command string, install bool) ([]byte, bool, error) {
	var add map[string]map[string]any
	if install {
		add = map[string]map[string]any{}
		for _, ev := range cursorEvents {
			add[ev] = map[string]any{"command": command}
		}
	}
	return setListHooks(file, "cursor", add, map[string]json.RawMessage{"version": json.RawMessage("1")})
}

// setListHooks updates a hooks file that lists each event's hooks under
// "hooks", as Cursor's and Windsurf's do, so it holds add's hooks for tool,
// or none when add is nil, keeping every other hook. A new file starts as
// fresh. It returns the new file and whether it changed.
func setListHooks(file []byte, tool string, add map[string]map[string]any, fresh map[string]json.RawMessage) ([]byte, bool, error) {
	var doc map[string]json.RawMessage
	if len(strings.TrimSpace(string(file))) == 0 && add == nil {
		return file, false, nil // no hooks to remove, and no file to make
	}
	if len(strings.TrimSpace(string(file))) == 0 {
		doc = maps.Clone(fresh)
		if doc == nil {
			doc = map[string]json.RawMessage{}
		}
	} else if err := json.Unmarshal(file, &doc); err != nil || doc == nil {
		return nil, false, errors.New(txtUnknownShape)
	}
	hooks := map[string][]map[string]json.RawMessage{}
	if raw, ok := doc["hooks"]; ok && string(raw) != "null" {
		if err := json.Unmarshal(raw, &hooks); err != nil {
			return nil, false, errors.New(txtUnknownHooksShape)
		}
	}
	for ev, hs := range hooks {
		var kept []map[string]json.RawMessage
		for _, h := range hs {
			var c string
			json.Unmarshal(h["command"], &c)
			if !ourCommand(c, tool) {
				kept = append(kept, h)
			}
		}
		if len(kept) > 0 {
			hooks[ev] = kept
		} else {
			delete(hooks, ev)
		}
	}
	for ev, h := range add {
		entry := map[string]json.RawMessage{}
		for k, v := range h {
			entry[k], _ = json.Marshal(v)
		}
		hooks[ev] = append(hooks[ev], entry)
	}
	doc["hooks"], _ = json.Marshal(hooks)
	next, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, false, err
	}
	return append(next, '\n'), !sameJSON(file, next), nil
}

// copilotEvents are the Copilot CLI hooks helios installs. Their payload
// doesn't name the event, so each command does.
var copilotEvents = []string{"userPromptSubmitted", "agentStop", "sessionStart", "sessionEnd"}

// copilotHooks is the whole of ~/.copilot/hooks/helios.json, which only helios writes.
func copilotHooks(exe string) []byte {
	hooks := map[string][]map[string]any{}
	for _, ev := range copilotEvents {
		args := " hook copilot -event " + ev
		hooks[ev] = []map[string]any{{"type": "command", "bash": hookProgram(exe) + args, "powershell": powershellProgram(exe) + args, "timeoutSec": 10}}
	}
	b, _ := json.MarshalIndent(map[string]any{"version": 1, "hooks": hooks}, "", "  ")
	return append(b, '\n')
}

// checkFileHooks installs or removes helios's hooks for Cursor and Copilot,
// for each that is installed here.
func checkFileHooks(only func(string) bool, yes, remove bool) {
	exe, err := heliosPath()
	if err != nil && !remove {
		return
	}
	if dir := cursorDir(); only("Cursor") && exists(dir) {
		path := filepath.Join(dir, "hooks.json")
		old, _ := os.ReadFile(path)
		next, changed, err := setCursorHooks(old, hookProgramPS(exe)+" hook cursor", !remove)
		switch {
		case err != nil:
			fmt.Printf(txtCursorSetupFailed, path, err)
		case !changed && !remove:
			fmt.Printf(txtCursorInstalled, path)
		case changed && (remove || yes || confirm(fmt.Sprintf(txtCursorConfirm, path))):
			if err := os.WriteFile(path, next, 0o600); err != nil {
				fmt.Printf(txtCouldNotUpdate, path, err)
			} else if !remove {
				fmt.Print(txtCursorAdded)
			}
		}
	}
	if only("GitHub Copilot") && (copilotInstalled() || remove) {
		checkCopilot(copilotHome(), exe, yes, remove)
	}
}

func cursorDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".cursor")
}

// copilotHome is where the Copilot CLI, and VS Code's Copilot agent, read
// user hooks from: $COPILOT_HOME/hooks, else ~/.copilot/hooks.
func copilotHome() string {
	if d := os.Getenv("COPILOT_HOME"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".copilot")
}

// vscodeUserDirs are VS Code's user data folders, stable and Insiders, on
// this system.
func vscodeUserDirs() []string {
	home, _ := os.UserHomeDir()
	base := filepath.Join(home, ".config")
	switch runtime.GOOS {
	case "windows":
		base = os.Getenv("APPDATA")
	case "darwin":
		base = filepath.Join(home, "Library", "Application Support")
	}
	if base == "" {
		return nil
	}
	return []string{filepath.Join(base, "Code", "User"), filepath.Join(base, "Code - Insiders", "User")}
}

// copilotInstalled reports whether Copilot can run helios's hooks here: the
// Copilot CLI has made its folder, or VS Code, whose Copilot agent reads the
// same hooks without the CLI, is installed.
func copilotInstalled() bool {
	if exists(copilotHome()) {
		return true
	}
	for _, d := range vscodeUserDirs() {
		if exists(d) {
			return true
		}
	}
	return false
}

func copilotHooksPath() string { return filepath.Join(copilotHome(), "hooks", "helios.json") }

func copilotStatus(journal []sources.Raw) string {
	_, err := os.Stat(copilotHooksPath())
	return hookStatus(journal, "copilot", err == nil, copilotInstalled())
}

func cursorStatus(journal []sources.Raw) string {
	hooked := len(fileHookExes(filepath.Join(cursorDir(), "hooks.json"), "command", "cursor")) > 0
	return hookStatus(journal, "cursor", hooked, exists(cursorDir()))
}

// checkCopilot installs, updates, or removes helios's hooks file in
// Copilot's folder, and says which it did.
func checkCopilot(dir, exe string, yes, remove bool) {
	path := filepath.Join(dir, "hooks", "helios.json")
	if remove {
		switch err := os.Remove(path); {
		case err == nil:
			fmt.Printf(txtCopilotRemoved, path)
		case !errors.Is(err, os.ErrNotExist):
			fmt.Printf(txtCouldNotRemove, path, err)
		}
		return
	}
	want := copilotHooks(exe)
	old, err := os.ReadFile(path)
	had := err == nil
	if string(old) == string(want) {
		fmt.Printf(txtCopilotInstalled, path)
		return
	}
	if !had && !yes && !confirm(fmt.Sprintf(txtCopilotConfirm, path)) {
		fmt.Print(txtSkippedRerun)
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		fmt.Printf(txtCouldNotWriteNL, path, err)
		return
	}
	switch err := os.WriteFile(path, want, 0o600); {
	case err != nil:
		fmt.Printf(txtCouldNotWriteNL, path, err)
	case had:
		fmt.Printf(txtUpdatedHookPath, path)
	default:
		fmt.Print(txtCopilotAdded)
	}
}
