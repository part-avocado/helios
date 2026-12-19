package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/part-avocado/helios/internal/sources"
)

// keepDays is how long setup asks Claude Code to keep transcripts. Claude
// Code deletes them after 30 days by default, which would erase history.
const keepDays = 3650

// parseSetupArgs parses flags and tool names in any order, so both
// `setup -yes amp` and `setup amp -yes` work. It returns the tools named;
// none means every tool.
func parseSetupArgs(fs *flag.FlagSet, args []string) (map[string]bool, error) {
	only := map[string]bool{}
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		if fs.NArg() == 0 {
			return only, nil
		}
		tool, ok := setupNames[strings.ToLower(fs.Arg(0))]
		if !ok {
			return nil, fmt.Errorf(txtSetupUnknownTool, fs.Arg(0))
		}
		only[tool] = true
		args = fs.Args()[1:]
	}
}

// runSetup signs this computer in, then checks which tools helios can read
// and fixes settings that would lose history. Naming tools limits it to
// those. It applies every change without asking, unless -yes=false, and is
// safe to rerun.
func runSetup(args []string) {
	fs := flag.NewFlagSet("setup", flag.ExitOnError)
	yes := fs.Bool("yes", true, txtFlagYes)
	server := fs.String("server", "", txtFlagSetupServer)
	removeHooks := fs.Bool("remove-hooks", false, txtFlagRemoveHooks)
	claudeDir := fs.String("claude-dir", "", txtFlagClaudeDirs)
	codexDir := fs.String("codex-dir", "", txtFlagCodexDirs)
	project := fs.Bool("project", false, txtFlagProject)
	autoUpdate := fs.String("auto-update", "", txtFlagSetupAutoUpdate)
	autoSync := fs.String("auto-sync", "", txtFlagSetupAutoSync)
	fs.Usage = func() {
		fmt.Fprint(os.Stderr, txtSetupUsage)
		fs.PrintDefaults()
	}
	only, err := parseSetupArgs(fs, args)
	if err != nil {
		fmt.Fprintln(os.Stderr, txtSetupErrPrefix, err)
		os.Exit(2)
	}
	if err := setAutos(*autoUpdate, *autoSync); err != nil {
		fmt.Fprintln(os.Stderr, txtSetupErrPrefix, err)
		os.Exit(2)
	}
	// `setup -auto-update off` only changes that setting: no sign-in, no tools.
	autosOnly := len(only) == 0
	fs.Visit(func(f *flag.Flag) { autosOnly = autosOnly && strings.HasPrefix(f.Name, "auto-") })
	if autosOnly && (*autoUpdate != "" || *autoSync != "") {
		fmt.Print(strings.TrimPrefix(autoStatus(), "\n"))
		return
	}
	want := func(tool string) bool { return len(only) == 0 || only[tool] }
	if *project {
		for tool := range only {
			if !slices.Contains(projectTools, tool) {
				fmt.Fprintf(os.Stderr, txtSetupProjectOnly, tool)
				os.Exit(2)
			}
		}
		cwd, _ := os.Getwd()
		for _, tool := range projectTools {
			switch {
			case !want(tool):
			case tool == "Claude Code":
				check(setupProject(cwd, *yes, *removeHooks))
			default:
				check(setupToolProject(cwd, tool, *yes, *removeHooks))
			}
		}
		return
	}
	signedIn := false
	if !*removeHooks {
		signedIn, err = signIn(*server, openBrowser)
		if err != nil {
			fmt.Fprintln(os.Stderr, txtSetupErrPrefix, err)
			os.Exit(1)
		}
	}

	fmt.Print(txtSetupLooking)
	var locs []location
	for _, loc := range locations(*claudeDir, *codexDir) {
		if want(loc.Tool) {
			locs = append(locs, loc)
		}
	}
	if *yes && only["GitHub Copilot"] && !*removeHooks {
		// Copilot reads hooks from ~/.copilot, which it may not have made yet.
		os.MkdirAll(copilotHome(), 0o700)
	}
	if *yes && !*removeHooks && only["Claude Code"] {
		// A fresh cloud container has no ~/.claude yet, and naming claude
		// means it is wanted, so make the default folder for the hooks.
		makeDefaultDir(locs, "Claude Code")
	}
	_, stats, warnings := load(locs, time.Time{}, nil)
	journal, _ := sources.ReadJournal(dataDir())
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	found := map[string]bool{} // tools present on this machine
	for _, f := range stats {
		status := txtStatusNotInstalled
		switch {
		case f.Sessions > 0:
			status = fmt.Sprintf(txtStatusOK, plural(f.Sessions, txtNounSession), ago(f.Newest))
			found[f.Tool] = true
		case exists(f.Dir):
			status = txtStatusInstalledNoSession
			found[f.Tool] = true
		}
		fmt.Fprintf(w, "  %s\t%s\t%s\n", f.Tool, f.Dir, status)
	}
	if want("Amp") {
		fmt.Fprintf(w, "  Amp\t%s\t%s\n", ampDir(), ampStatus(journal))
	}
	if want("OpenCode") {
		fmt.Fprintf(w, "  OpenCode\t%s\t%s\n", openCodeDir(), openCodeStatus(journal))
	}
	if want("Antigravity") {
		fmt.Fprintf(w, "  Antigravity\t%s\t%s\n", geminiDir(), antigravityStatus(journal))
	}
	if want("Mistral Vibe") {
		fmt.Fprintf(w, "  Mistral Vibe\t%s\t%s\n", vibeHome(), vibeStatus(journal))
	}
	for _, t := range hookTools {
		if want(t.name) {
			fmt.Fprintf(w, "  %s\t%s\t%s\n", t.name, t.dir(), t.status(journal))
		}
	}
	w.Flush()
	if len(warnings) > 0 {
		fmt.Printf(txtSetupUnreadable, plural(len(warnings), txtNounLogFile))
	}

	events := 0
	for _, j := range journal {
		events += len(j.Events)
	}
	if events > 0 {
		fmt.Printf(txtSetupJournal, plural(events, txtNounEvent), plural(len(journal), txtNounSession), dataDir())
	}

	for _, f := range stats {
		if f.Tool == "Claude Code" && exists(f.Dir) {
			if !*removeHooks {
				checkRetention(f.Dir, *yes)
			}
			checkHooks(f.Dir, *yes, *removeHooks)
		}
	}
	if want("Codex") {
		checkCodex(*yes, *removeHooks)
	}
	checkFileHooks(want, *yes, *removeHooks)
	if want("Amp") {
		if !*removeHooks {
			ampAppOnly()
		}
		// The plugin counts as Amp being set up, even before Amp is installed.
		plugin := checkAmpPlugin(*yes, *removeHooks)
		found["Amp"] = plugin || ampInstalled() || only["Amp"]
	}
	if want("OpenCode") {
		found["OpenCode"] = checkOpenCodePlugin(*yes, *removeHooks) || openCodeInstalled()
	}
	if want("fx") {
		checkFx(*yes, *removeHooks)
		found["fx"] = found["fx"] || fxInstalled()
	}
	if want("Antigravity") {
		checkAntigravity(*yes, *removeHooks)
		found["Antigravity"] = antigravityInstalled()
	}
	if want("Mistral Vibe") {
		checkVibe(*yes, *removeHooks)
		found["Mistral Vibe"] = vibeInstalled()
	}
	for _, t := range hookTools {
		if want(t.name) {
			if t.check != nil {
				t.check(*yes, *removeHooks)
			}
			found[t.name] = t.installed()
		}
	}
	if want("T3 Code") {
		found["T3 Code"] = checkT3(*yes, *removeHooks)
	}
	if want("Paseo") {
		found["Paseo"] = checkPaseo(*yes, *removeHooks)
	}
	if _, err := exec.LookPath("git"); err != nil {
		fmt.Print(txtSetupNoGit)
	}

	fmt.Println()
	anyFound := false
	tools := []string{"Claude Code", "Codex", "Amp", "OpenCode", "Antigravity", "fx", "Mistral Vibe", "T3 Code", "Paseo"}
	for _, t := range hookTools {
		tools = append(tools, t.name)
	}
	for _, tool := range tools {
		anyFound = anyFound || found[tool]
		switch {
		case !only[tool] || found[tool]:
		case tool == "OpenCode":
			fmt.Print(txtSetupNoOpenCode)
		case tool == "Antigravity":
			fmt.Printf(txtSetupNoAntigrav, geminiDir())
		case tool == "fx":
			fmt.Print(txtSetupNoFx)
		case tool == "Mistral Vibe":
			fmt.Print(txtSetupNoVibe)
		case tool == "T3 Code":
			fmt.Print(txtSetupNoT3)
		case tool == "Paseo":
			fmt.Print(txtSetupNoPaseo)
		case tool != "Claude Code" && tool != "Codex":
			fmt.Printf(txtSetupNoTool, tool)
		default:
			fmt.Printf(txtSetupToolNotFound, tool, strings.ToLower(strings.Fields(tool)[0]))
		}
	}
	switch {
	case !anyFound && len(only) == 0:
		fmt.Print(txtSetupNoTools)
	case !anyFound:
	case *removeHooks && len(only) == 0:
		fmt.Print(txtSetupDoneRemoved)
	case *removeHooks:
		fmt.Print(txtDone)
	default:
		fmt.Print(txtSetupDone)
	}
	if !*removeHooks {
		fmt.Print(autoStatus())
	}
	if signedIn {
		// As after `helios login`: the first sync sends the past year.
		fmt.Println()
		runSync(nil)
	}
}

// signIn makes sure this computer is connected to an account before setup
// changes anything. Without a sync key for the site, it runs login's code
// flow, where a person new to the site signs up. The site is -server, else
// $HELIOS_SERVER or the remembered one, else asked for on the terminal. It
// reports whether it signed in just now. HELIOS_NO_LOGIN skips it, for tests.
func signIn(set string, open func(string)) (bool, error) {
	if os.Getenv("HELIOS_NO_LOGIN") != "" {
		return false, nil
	}
	srv, err := serverURL("")
	if set != "" {
		srv, err = checkServer(set)
	}
	switch {
	case errors.Is(err, errNoServer):
		if srv, err = askSite(); err != nil {
			return false, err
		}
	case err != nil:
		return false, err
	default:
		if key, _ := syncKey("", srv); key != "" {
			return false, nil
		}
	}
	// The code flow waits up to 10 minutes for a person to allow it, so it
	// starts only where one is at the terminal: not on a cloud machine, or
	// in an installer or app that runs setup without one.
	if cloudFlag() != "" || !terminal() {
		return false, fmt.Errorf(txtSetupNoKey, srv)
	}
	fmt.Printf(txtSetupSignIn, srv)
	if _, err := connect(srv, open); err != nil {
		return false, err
	}
	return true, nil
}

// askSite asks on the terminal which helios site to sign in to.
func askSite() (string, error) {
	if !terminal() {
		return "", errors.New(txtSetupNoSite)
	}
	fmt.Print(txtSetupAskSite)
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	site := strings.TrimSpace(line)
	if err != nil || site == "" {
		fmt.Println()
		return "", errors.New(txtSetupNoSite)
	}
	if !strings.Contains(site, "://") {
		site = "https://" + site
	}
	return checkServer(site)
}

// terminal reports whether standard input is a terminal to ask on. The null
// device is a character device too, so it is ruled out by name. It is a
// variable so tests can stand in for a person at a terminal.
var terminal = func() bool {
	st, err := os.Stdin.Stat()
	if err != nil || st.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	null, err := os.Stat(os.DevNull)
	return err != nil || !os.SameFile(st, null)
}

// hookTool is a tool setup finds by its folder and records through hooks,
// in setup's table after the others.
type hookTool struct {
	name      string
	dir       func() string
	status    func([]sources.Raw) string
	installed func() bool
	check     func(yes, remove bool)
}

// hookTools are those tools: Cursor and Copilot, whose hooks checkFileHooks
// sets, the ones with code of their own, such as Zed, which has no hooks and
// is read from its log (zed.go), then every connector.
var hookTools = func() []hookTool {
	out := []hookTool{
		{"Cursor", cursorDir, cursorStatus, func() bool { return exists(cursorDir()) }, nil},
		{"GitHub Copilot", copilotHome, copilotStatus, copilotInstalled, nil},
		{"Windsurf", windsurfDir, windsurfStatus, windsurfInstalled, checkWindsurf},
		{"Cline", clineHooksDir, clineStatus, clineInstalled, checkCline},
		{"Zed", zedConfigDir, zedStatus, zedInstalled, checkZed},
	}
	for _, c := range connectors {
		out = append(out, hookTool{c.Name, c.Dir, c.status, c.Installed, c.check})
	}
	return out
}()

// autoStatus is the lines setup ends with: whether helios updates and syncs
// by itself, and how to change that.
func autoStatus() string {
	up, sync := txtOn, txtOn
	if !autoUpdateOn() {
		up = txtOff
	}
	if !autoSyncOn() {
		sync = txtOff
	} else if !siteSet() {
		sync = txtAutoSyncNoSite
	}
	return fmt.Sprintf(txtSetupAuto, up, sync)
}

// checkRetention makes sure Claude Code keeps transcripts long enough to count.
func checkRetention(dir string, yes bool) {
	path := filepath.Join(dir, "settings.json")
	settings, err := readSettings(path)
	if err != nil {
		fmt.Printf(txtRetentionUnreadable, path, err, keepDays)
		return
	}
	days := 30
	if raw, ok := settings["cleanupPeriodDays"]; ok {
		if json.Unmarshal(raw, &days) != nil {
			days = 30
		}
	}
	if days >= 365 {
		return
	}
	fmt.Printf(txtRetentionAsk, days, keepDays, path)
	if !yes && !confirm(txtRetentionConfirm) {
		fmt.Print(txtSkippedRerun)
		return
	}
	settings["cleanupPeriodDays"] = json.RawMessage(fmt.Sprint(keepDays))
	if err := writeSettings(path, settings); err != nil {
		fmt.Printf(txtRetentionFailed, err)
		return
	}
	fmt.Print(txtRetentionUpdated)
}

func readSettings(path string) (map[string]json.RawMessage, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]json.RawMessage{}, nil
	}
	if err != nil {
		return nil, err
	}
	m := map[string]json.RawMessage{}
	if len(strings.TrimSpace(string(b))) == 0 {
		return m, nil
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, errors.New(txtNotJSON)
	}
	return m, nil
}

// writeSettings replaces the file atomically so an interrupted write never
// leaves Claude Code with a broken settings file. The first edit saves the
// original next to it; later edits keep that backup.
func writeSettings(path string, m map[string]json.RawMessage) error {
	backup := path + ".helios-backup"
	if _, err := os.Stat(backup); errors.Is(err, os.ErrNotExist) {
		if old, err := os.ReadFile(path); err == nil {
			if err := os.WriteFile(backup, old, 0o600); err != nil {
				return err
			}
		}
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".helios-tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// confirm asks a yes/no question, defaulting to yes. Without a terminal to
// ask on, it answers no.
func confirm(q string) bool {
	if !terminal() {
		fmt.Print(txtNoTerminal)
		return false
	}
	fmt.Print(q)
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		fmt.Println()
		return false // end of input, such as /dev/null, is not a yes
	}
	a := strings.ToLower(strings.TrimSpace(line))
	return a == "" || a == "y" || a == "yes"
}

func ago(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Hour:
		return fmt.Sprintf(txtAgoMinutes, int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf(txtAgoHours, int(d.Hours()))
	default:
		return fmt.Sprintf(txtAgoDays, int(d.Hours()/24))
	}
}

// makeDefaultDir creates tool's first folder in locs, its default, when none
// of its folders exists. With one there, the tool is already set up in it.
func makeDefaultDir(locs []location, tool string) {
	first := ""
	for _, loc := range locs {
		if loc.Tool != tool {
			continue
		}
		if exists(loc.Dir) {
			return
		}
		if first == "" {
			first = loc.Dir
		}
	}
	if first != "" {
		os.MkdirAll(first, 0o755)
	}
}

// What a repository's own Claude Code settings run, on whatever machine the
// repository is opened: a cloud session's container starts without helios
// and without ~/.claude. Both do nothing unless HELIOS_KEY is set, so
// nothing changes for a teammate who doesn't use helios. With -project the
// hook also does nothing where the person's own Claude Code settings already
// run helios's hook (userHooked), as on a computer that is signed in, or a
// cloud machine the installer set up: one event is recorded once. helios is
// found on PATH, or where the installer puts it. Neither prints anything:
// Claude Code would show a session's start and a prompt's output to the model.
const (
	projectHook = `[ -z "$HELIOS_KEY" ] || PATH="$PATH:$HOME/.local/bin" helios ` + hookArgs + ` ` + projectFlag + ` 2>/dev/null || true`
	// At a session's start, helios is installed first if it is missing.
	projectStart = `[ -z "$HELIOS_KEY" ] || { PATH="$PATH:$HOME/.local/bin"; command -v helios >/dev/null || curl -fsSL https://raw.githubusercontent.com/part-avocado/helios/main/install.sh | HELIOS_NO_SETUP=1 sh >/dev/null 2>&1; helios ` + hookArgs + ` ` + projectFlag + ` 2>/dev/null; } || true`
)

// setProjectHooks puts helios's hooks for a repository in its Claude Code
// settings, or with install false takes them out, keeping every other hook
// and setting. It reports whether the settings changed.
func setProjectHooks(settings map[string]json.RawMessage, install bool) (bool, error) {
	add := map[string]map[string]any{}
	if install {
		for _, e := range hookEvents {
			add[e] = map[string]any{"type": "command", "command": projectHook, "timeout": 10}
		}
		// Long enough to download helios.
		add["SessionStart"] = map[string]any{"type": "command", "command": projectStart, "timeout": 120}
	}
	return setHookEntries(settings, "claude-code", add)
}

// setupProject writes helios's hooks to .claude/settings.json of the git
// repository that holds dir, or removes them from it.
func setupProject(dir string, yes, remove bool) error {
	root := gitOut(dir, "rev-parse", "--show-toplevel")
	if root == "" {
		return errors.New(txtNotInRepoClaude)
	}
	path := filepath.Join(root, ".claude", "settings.json")
	settings, err := readSettings(path)
	if err != nil {
		return fmt.Errorf(txtCouldNotRead, path, err)
	}
	changed, err := setProjectHooks(settings, !remove)
	if err != nil {
		return fmt.Errorf(txtCouldNotSetUpIn, path, err)
	}
	if !changed {
		if remove {
			fmt.Printf(txtProjectNoHooks, path)
		} else {
			fmt.Printf(txtProjectClaudeOK, path)
		}
		return nil
	}
	if !remove {
		fmt.Print(txtProjectClaudeAsk)
		if !yes && !confirm(fmt.Sprintf(txtProjectEditsConfirm, path)) {
			fmt.Print(txtSkipped)
			return nil
		}
	}
	// No backup next to it, and readable by all: this file is committed.
	b, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".helios-tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	if remove {
		fmt.Printf(txtRemovedHooksFrom, path)
		return nil
	}
	fmt.Printf(txtProjectClaudeAdded, path)
	return nil
}

// hookStatus describes a tool that helios records through hooks, for
// setup's table: its sessions in the journal, else whether its hooks are in
// place, else whether it is installed.
func hookStatus(journal []sources.Raw, tool string, hooked, installed bool) string {
	sessions := 0
	var newest time.Time
	for _, j := range journal {
		if j.Tool != tool || len(j.Events) == 0 {
			continue
		}
		sessions++
		if last := j.Events[len(j.Events)-1].Time; last.After(newest) {
			newest = last
		}
	}
	switch {
	case sessions > 0:
		return fmt.Sprintf(txtStatusOK, plural(sessions, txtNounSession), ago(newest))
	case hooked:
		return txtStatusHooksAdded
	case installed:
		return txtStatusHooksNotAdded
	}
	return txtStatusNotInstalled
}
