package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/part-avocado/helios/internal/sources"
)

// A connector is a tool that helios records through hooks it writes into
// the tool's own config files. Setup, doctor, uninstall, and setup's table
// all read this list, so adding a tool whose hooks take Claude Code's shape
// is one connector here, one harness in adapters.go that maps its event
// names, and a docs page. docs/add-a-tool.md walks through it.
type connector struct {
	Name      string        // as people know it, in setup's table and doctor
	Tool      string        // its harness's Tool
	Dir       func() string // the folder setup's table shows
	Installed func() bool
	// Files are the files helios's hooks go in. A tool with no files here
	// gets none, even when installed.
	Files  func() []hookFile
	Events []string // its event names helios hooks, in order
	// Timeout is each hook's limit in the tool's own unit: seconds for most,
	// milliseconds for Gemini CLI and Augment.
	Timeout int
	Flat    bool           // hooks listed as {"hooks":{event:[{command}]}}, as Crush's are, not Claude Code's nested groups
	Entry   map[string]any // fields the tool wants on each hook besides its command and timeout
	// PowerShell: the tool runs hooks in PowerShell on Windows, where a
	// quoted program needs & before it.
	PowerShell bool
	// Own renders a file only helios writes, such as Kiro's hook file or
	// Kilo Code's plugin, in place of editing one the person owns.
	Own func(exe string) []byte
	// Exes reads the programs helios's hooks in an Own file run, for doctor.
	// Without it, doctor looks for helios's commands anywhere in the JSON.
	Exes func(path string) []string
}

// hookFile is one file a connector writes.
type hookFile struct {
	Path string
	// TopLevel: events sit at the file's top level, as in Factory Droid's
	// hooks.json, unless the file wraps them in "hooks".
	TopLevel bool
	Fresh    string // what a new file starts as, such as Trae's {"version":1}
}

// in is a file list of one path in dir.
func in(dir func() string, name string) func() []hookFile {
	return func() []hookFile { return []hookFile{{Path: filepath.Join(dir(), name)}} }
}

// onPath reports whether any of names is a program on PATH.
func onPath(names ...string) bool {
	for _, n := range names {
		if _, err := exec.LookPath(n); err == nil {
			return true
		}
	}
	return false
}

// homeDir is a folder in the home folder, or the one an environment variable names.
func homeDir(env, name string) func() string {
	return func() string {
		if d := os.Getenv(env); env != "" && d != "" {
			return d
		}
		home, _ := os.UserHomeDir()
		return filepath.Join(home, name)
	}
}

// claudeHookEvents are Claude Code's prompt, turn, and session events, which
// most tools that copied its hooks kept.
var claudeHookEvents = []string{"UserPromptSubmit", "Stop", "SessionStart", "SessionEnd"}

var (
	traeDirs   = []string{".trae", ".trae-cn"} // the international and Chinese builds
	kiroDir    = homeDir("", ".kiro")
	junieDir   = homeDir("", ".junie")
	augmentDir = func() string {
		// Auggie's agent folder: the first of these that is set.
		for _, env := range []string{"AUGGIE_CODING_AGENT_DIR", "AUGMENT_CACHE_DIR"} {
			if d := os.Getenv(env); d != "" {
				return d
			}
		}
		return homeDir("", ".augment")()
	}
	factoryDir  = homeDir("", ".factory")
	qoderDir    = homeDir("", ".qoder")
	kiloDir     = func() string { return filepath.Join(xdgConfig(), "kilo") }
	crushDirFor = func() string {
		if runtime.GOOS == "windows" && os.Getenv("LOCALAPPDATA") != "" {
			return filepath.Join(os.Getenv("LOCALAPPDATA"), "crush")
		}
		return filepath.Join(xdgConfig(), "crush")
	}
)

// xdgConfig is $XDG_CONFIG_HOME, else ~/.config, on Windows too, as Kilo
// Code and Crush read it.
func xdgConfig() string {
	if d := os.Getenv("XDG_CONFIG_HOME"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config")
}

// connectors, in the order setup lists them: roughly how many people use each.
var connectors = []connector{
	// Gemini CLI and Qwen Code (gemini.go): Claude Code-shaped hooks in settings.json.
	{Name: "Gemini CLI", Tool: "gemini", Dir: geminiCLIDir, Installed: geminiInstalled,
		Files:  func() []hookFile { return []hookFile{{Path: geminiSettingsPath()}} },
		Events: geminiEvents, Timeout: 10000, Entry: map[string]any{"name": "helios"}, PowerShell: true},
	{Name: "Qwen Code", Tool: "qwen", Dir: qwenHome, Installed: qwenInstalled,
		Files:  func() []hookFile { return []hookFile{{Path: qwenSettingsPath()}} },
		Events: qwenEvents, Timeout: 10, Entry: map[string]any{"name": "helios"}},
	// Trae runs ~/.trae/hooks.json (~/.trae-cn for its Chinese build) in
	// PowerShell on Windows. It has no session end.
	{Name: "Trae", Tool: "trae", Dir: func() string { return traeDir(traeDirs[0]) },
		Installed: func() bool { return len(traeFiles()) > 0 }, Files: traeFiles,
		Events: []string{"UserPromptSubmit", "Stop", "SessionStart"}, Timeout: 10, PowerShell: true},
	// Kiro, its IDE and CLI V3, runs every hook file in ~/.kiro/hooks, so
	// helios keeps its own there.
	{Name: "Kiro", Tool: "kiro", Dir: kiroDir, Installed: func() bool { return exists(kiroDir()) || onPath("kiro-cli") },
		Files:  func() []hookFile { return []hookFile{{Path: filepath.Join(kiroDir(), "hooks", "helios.json")}} },
		Events: kiroEvents, Own: kiroHooks},
	// Junie CLI, which JetBrains IDEs run for Junie, reads the hooks in ~/.junie/config.json.
	{Name: "Junie", Tool: "junie", Dir: junieDir, Installed: func() bool { return exists(junieDir()) || onPath("junie") },
		Files: in(junieDir, "config.json"), Events: append([]string{"StopFailure"}, claudeHookEvents...), Timeout: 10},
	// Kilo Code's CLI, VS Code extension, and JetBrains plugin all load
	// plugins from ~/.config/kilo/plugin, in OpenCode's format.
	{Name: "Kilo Code", Tool: "kilo", Dir: kiloDir, Installed: func() bool { return exists(kiloDir()) || onPath("kilo") || kiloInVSCode() },
		Files: in(func() string { return filepath.Join(kiloDir(), "plugin") }, "helios.ts"),
		Own:   func(exe string) []byte { return renderPluginFor("kilo", exe) },
		Exes:  func(path string) []string { b, _ := os.ReadFile(path); return ampPluginExes(b) }},
	// Augment's CLI and its VS Code and JetBrains extensions read hooks from
	// ~/.augment/settings.json. Its timeouts are in milliseconds.
	{Name: "Augment", Tool: "augment", Dir: augmentDir, Installed: func() bool { return exists(augmentDir()) || onPath("auggie") },
		Files: in(augmentDir, "settings.json"), Events: []string{"PromptSubmit", "Stop", "SessionStart", "SessionEnd"}, Timeout: 10000},
	// Factory's Droid reads ~/.factory/hooks.json, else the hooks in its settings.json.
	{Name: "Factory Droid", Tool: "droid", Dir: factoryDir, Installed: func() bool { return exists(factoryDir()) || onPath("droid") },
		Files: droidFiles, Events: claudeHookEvents, Timeout: 10},
	// Qoder, its IDE and CLI, reads hooks from ~/.qoder/settings.json.
	{Name: "Qoder", Tool: "qoder", Dir: qoderDir, Installed: func() bool { return exists(qoderDir()) || onPath("qodercli") },
		Files: in(qoderDir, "settings.json"), Events: append([]string{"StopFailure"}, claudeHookEvents...), Timeout: 10},
	// Crush lists hooks flat under "hooks" in crush.json.
	{Name: "Crush", Tool: "crush", Dir: crushDirFor, Installed: func() bool { return exists(crushDirFor()) || onPath("crush") },
		Files: in(crushDirFor, "crush.json"), Events: []string{"TurnStart", "TurnEnd", "Interrupt", "StopFailure", "SessionStart", "SessionEnd"},
		Timeout: 10, Flat: true, Entry: map[string]any{"name": "helios"}},
}

func traeDir(name string) string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, name)
}

// traeFiles are the hooks files of the Trae builds on this machine.
func traeFiles() []hookFile {
	var out []hookFile
	for _, d := range traeDirs {
		if exists(traeDir(d)) {
			out = append(out, hookFile{Path: filepath.Join(traeDir(d), "hooks.json"), Fresh: `{"version":1}`})
		}
	}
	return out
}

// droidFiles is the one file Droid reads hooks from: hooks.json, or its
// older hooks/hooks.json, when there is one, else settings.json, which a
// hooks.json would hide.
func droidFiles() []hookFile {
	for _, name := range []string{"hooks.json", filepath.Join("hooks", "hooks.json")} {
		if p := filepath.Join(factoryDir(), name); fileExists(p) {
			return []hookFile{{Path: p, TopLevel: true}}
		}
	}
	return []hookFile{{Path: filepath.Join(factoryDir(), "settings.json")}}
}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

// kiloInVSCode reports whether Kilo Code's VS Code extension has run.
func kiloInVSCode() bool {
	for _, d := range vscodeUserDirs() {
		if exists(filepath.Join(d, "globalStorage", "kilocode.kilo-code")) {
			return true
		}
	}
	return false
}

var kiroEvents = []string{"UserPromptSubmit", "Stop", "SessionStart"}

// kiroHooks is ~/.kiro/hooks/helios.json, a Kiro hook file of version v1.
func kiroHooks(exe string) []byte {
	type action struct {
		Type    string `json:"type"`
		Command string `json:"command"`
	}
	type hook struct {
		Name    string `json:"name"`
		Trigger string `json:"trigger"`
		Action  action `json:"action"`
		Timeout int    `json:"timeout"`
	}
	doc := struct {
		Version string `json:"version"`
		Hooks   []hook `json:"hooks"`
	}{Version: "v1"}
	for _, ev := range kiroEvents {
		doc.Hooks = append(doc.Hooks, hook{"helios-" + strings.ToLower(ev), ev, action{"command", hookProgram(exe) + " hook kiro"}, 10})
	}
	b, _ := json.MarshalIndent(doc, "", "  ")
	return append(b, '\n')
}

func connectorFor(tool string) *connector {
	for i := range connectors {
		if connectors[i].Tool == tool {
			return &connectors[i]
		}
	}
	return nil
}

// command is the hook command c's files run.
func (c connector) command(exe string) string {
	if c.PowerShell {
		return hookProgramPS(exe) + " hook " + c.Tool
	}
	return hookProgram(exe) + " hook " + c.Tool
}

// entries are helios's hooks for c, one per event, each running command.
func (c connector) entries(command string) map[string]map[string]any {
	add := map[string]map[string]any{}
	for _, ev := range c.Events {
		h := maps.Clone(c.Entry)
		if h == nil {
			h = map[string]any{}
		}
		if !c.Flat {
			h["type"] = "command"
		}
		h["command"] = command
		h["timeout"] = c.Timeout
		add[ev] = h
	}
	return add
}

// editHooks returns file with c's hooks for command in it, or none when
// command is "", keeping everything else. It reports whether that changes
// the file and whether the file held helios's hooks before.
func (c connector) editHooks(f hookFile, file []byte, command string) (next []byte, changed, hadOurs bool, err error) {
	if len(bytes.TrimSpace(file)) == 0 {
		if command == "" {
			return file, false, false, nil
		}
		file = []byte(f.Fresh)
	}
	doc := map[string]json.RawMessage{}
	if len(bytes.TrimSpace(file)) > 0 {
		if err := json.Unmarshal(file, &doc); err != nil || doc == nil {
			return nil, false, false, errors.New(txtNotJSON)
		}
	}
	_, wrapped := doc["hooks"]
	top := f.TopLevel && !wrapped
	settings := doc
	if top {
		events, _ := json.Marshal(doc)
		settings = map[string]json.RawMessage{"hooks": events}
	}
	var add map[string]map[string]any
	if command != "" {
		add = c.entries(command)
	}
	hadOurs = len(jsonHookExes(file, c.Tool)) > 0
	if c.Flat {
		in, _ := json.Marshal(settings)
		out, _, err := setListHooks(in, c.Tool, add, nil)
		if err != nil {
			return nil, false, false, err
		}
		settings = map[string]json.RawMessage{}
		json.Unmarshal(out, &settings)
	} else if _, err := setHookEntries(settings, c.Tool, add); err != nil {
		return nil, false, false, err
	}
	if top {
		doc = map[string]json.RawMessage{}
		json.Unmarshal(settings["hooks"], &doc)
		settings = doc
	}
	next, err = json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return nil, false, false, err
	}
	next = append(next, '\n')
	return next, !sameJSON(file, next), hadOurs, nil
}

// check installs, updates, or removes c's hooks, saying what it did.
func (c connector) check(yes, remove bool) {
	installed := c.Installed()
	exe := ""
	if !remove && installed {
		var err error
		if exe, err = heliosPath(); err != nil {
			fmt.Printf(txtHooksSkipped, c.Name, err)
			return
		}
	}
	for _, f := range c.Files() {
		old, err := os.ReadFile(f.Path)
		switch {
		case err != nil && !errors.Is(err, os.ErrNotExist):
			fmt.Printf(txtHooksSetupFailed, c.Name, f.Path, err)
			continue
		case err != nil && (remove || !installed):
			continue
		}
		if c.Own != nil {
			c.checkOwn(f.Path, old, err == nil, exe, yes, remove)
			continue
		}
		command := ""
		if !remove {
			command = c.command(exe)
		}
		next, changed, hadOurs, err := c.editHooks(f, old, command)
		switch {
		case err != nil:
			fmt.Printf(txtHooksSetupFailed, c.Name, f.Path, err)
		case !changed && !remove:
			fmt.Printf(txtHooksInstalled, c.Name, f.Path)
		case !changed:
		case remove || hadOurs || yes || confirm(fmt.Sprintf(txtHooksConfirm, c.Name, f.Path)):
			m := map[string]json.RawMessage{}
			json.Unmarshal(next, &m)
			os.MkdirAll(filepath.Dir(f.Path), 0o700)
			if err := writeSettings(f.Path, m); err != nil {
				fmt.Printf(txtCouldNotUpdate, f.Path, err)
			} else if remove {
				fmt.Printf(txtRemovedHooksFromNL, f.Path)
			} else if hadOurs {
				fmt.Printf(txtUpdatedHookPath, f.Path)
			} else {
				fmt.Print(txtHooksAdded)
			}
		default:
			fmt.Print(txtSkippedRerun)
		}
	}
}

// checkOwn writes, updates, or removes a file only helios writes. A file
// there that helios didn't write is left alone.
func (c connector) checkOwn(path string, old []byte, there bool, exe string, yes, remove bool) {
	if there && len(c.exes(path)) == 0 {
		fmt.Printf(txtNotOurs, path)
		return
	}
	if remove {
		if !there {
			return
		}
		if err := os.Remove(path); err != nil {
			fmt.Printf(txtCouldNotRemove, path, err)
		} else {
			fmt.Printf(txtRemovedHooksFromNL, path)
		}
		return
	}
	next := c.Own(exe)
	switch {
	case bytes.Equal(old, next):
		fmt.Printf(txtHooksInstalled, c.Name, path)
		return
	case !there && !yes && !confirm(fmt.Sprintf(txtOwnConfirm, c.Name, path)):
		fmt.Print(txtSkippedRerun)
		return
	}
	if err := writeFileAtomic(path, next); err != nil {
		fmt.Printf(txtCouldNotWriteNL, path, err)
	} else if there {
		fmt.Printf(txtUpdatedHookPath, path)
	} else {
		fmt.Print(txtHooksAdded)
	}
}

// exes returns the programs helios's hooks for c in the file at path run.
func (c connector) exes(path string) []string {
	if c.Exes != nil {
		return c.Exes(path)
	}
	b, _ := os.ReadFile(path)
	return jsonHookExes(b, c.Tool)
}

// hookExes returns the programs of all of c's helios hooks, for doctor.
func (c connector) hookExes() []string {
	var out []string
	for _, f := range c.Files() {
		out = append(out, c.exes(f.Path)...)
	}
	return out
}

func (c connector) status(journal []sources.Raw) string {
	return hookStatus(journal, c.Tool, len(c.hookExes()) > 0, c.Installed())
}

// setupName is what `helios setup` calls c.
func (c connector) setupName() string {
	if h := harnessFor(c.Tool); h != nil && len(h.Names) > 0 {
		return h.Names[0]
	}
	return c.Tool
}

// jsonHookExes returns the program of every command in a JSON file that runs
// helios's hook for tool, wherever in the file it is.
func jsonHookExes(file []byte, tool string) []string {
	var doc any
	if json.Unmarshal(file, &doc) != nil {
		return nil
	}
	var out []string
	var walk func(any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			for _, x := range v {
				walk(x)
			}
		case []any:
			for _, x := range v {
				walk(x)
			}
		case string:
			if ourCommand(v, tool) {
				out = append(out, commandExe(v))
			}
		}
	}
	walk(doc)
	return out
}
