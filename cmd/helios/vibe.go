package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/part-avocado/helios/internal/sources"
)

// Mistral Vibe (the `vibe` CLI, its desktop app, and `vibe-acp`) runs every
// turn through one harness, which runs the hooks in ~/.vibe/hooks.toml
// ($VIBE_HOME/hooks.toml), with no trust step. helios writes its own block of
// [[hooks]] entries there, between two marker lines, and leaves the rest of
// the file as it was. Each hook passes its kind with -event:
//
//   - pre_agent, matched to "main", is the prompt. Subagents' turns don't run
//     it, and a turn Vibe starts on its own context (input_kind "context",
//     such as a finished background task) is its work, not a person's.
//   - notification, on turn_completed or turn_failed, is the turn's end.
//     post_agent would miss a failed turn. An interrupted turn runs neither,
//     so it ends at the next prompt, as Claude Code's does.
//   - session_end ends the session.
//   - post_tool, matched to edit and write_file only, counts the lines an
//     edit changed. Other tool calls start no helios.
//
// Vibe's session store (~/.vibe/logs/session) is not read: its format is
// private and changes between releases, and the hooks see every prompt.

// vibeHome is where Vibe keeps its settings, hooks, and sessions.
func vibeHome() string {
	if d := os.Getenv("VIBE_HOME"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".vibe")
}

func vibeHooksPath() string { return filepath.Join(vibeHome(), "hooks.toml") }

// vibeInstalled reports whether Vibe is on this machine.
func vibeInstalled() bool {
	_, err := exec.LookPath("vibe")
	return err == nil || exists(vibeHome())
}

const (
	vibeBegin = "# helios: counts Mistral Vibe time (helios setup -remove-hooks vibe takes this out)"
	vibeEnd   = "# helios: end"
)

// vibeHookEntries are helios's hooks: name, Vibe's hook type, match, and the
// contract kind each passes with -event.
var vibeHookEntries = []struct{ name, typ, match, kind string }{
	{"helios-prompt", "pre_agent", "main", "prompt"},
	{"helios-turn-end", "notification", "re:turn_completed|turn_failed", "turn_end"},
	{"helios-session-end", "session_end", "", "session_end"},
	{"helios-edit", "post_tool", "re:edit|write_file", "edit"},
}

// vibeHookBlock is helios's block of hooks.toml, each hook running exe.
func vibeHookBlock(exe string) string {
	lines := []string{vibeBegin}
	for _, h := range vibeHookEntries {
		command, _ := json.Marshal(vibeProgram(exe) + " hook vibe -event " + h.kind) // a JSON string is a TOML basic string
		lines = append(lines, "", "[[hooks]]", `name = "`+h.name+`"`, `type = "`+h.typ+`"`)
		if h.match != "" {
			lines = append(lines, `match = "`+h.match+`"`)
		}
		lines = append(lines, "command = "+string(command), "timeout = 10.0")
	}
	return strings.Join(append(lines, vibeEnd), "\n") + "\n"
}

// shellPlain is a path every shell Vibe may run a hook in reads as one word:
// sh, cmd, Git Bash, and PowerShell.
var shellPlain = regexp.MustCompile(`^[A-Za-z0-9_./:\\~+-]+$`)

// vibeProgram is exe as a hook command's program. Vibe runs a hook in sh, or
// on Windows in cmd, Git Bash, or PowerShell, and PowerShell reads a quoted
// path as a string, not a program. So the path goes unquoted, in its short
// form on Windows when it has a space, and quoted only as a last resort.
func vibeProgram(exe string) string {
	if !shellPlain.MatchString(exe) {
		exe = shortPath(exe)
	}
	exe = filepath.ToSlash(exe)
	if shellPlain.MatchString(exe) {
		return exe
	}
	return `"` + exe + `"`
}

// vibeHooksDefined matches a hooks.toml that keeps its hooks in an inline
// array, which [[hooks]] tables can't be added to.
var vibeHooksDefined = regexp.MustCompile(`(?m)^\s*hooks\s*=`)

// setVibeHooks returns hooks.toml with helios's block replaced by block, or
// taken out when block is "", and whether that changed it.
func setVibeHooks(file, block string) (string, bool, error) {
	var kept []string
	ours := false
	for _, l := range strings.SplitAfter(file, "\n") {
		switch strings.TrimRight(l, "\r\n") {
		case vibeBegin:
			ours = true
			continue
		case vibeEnd:
			if ours {
				ours = false
				continue
			}
		}
		if !ours {
			kept = append(kept, l)
		}
	}
	rest := strings.Join(kept, "")
	next := strings.TrimRight(rest, "\n")
	if block != "" {
		if vibeHooksDefined.MatchString(rest) {
			return file, false, errors.New(txtVibeInlineHooks)
		}
		if next != "" {
			next += "\n\n"
		}
		next += block
	} else if next != "" {
		next += "\n"
	}
	return next, next != file, nil
}

// checkVibe installs, updates, or removes helios's Vibe hooks.
func checkVibe(yes, remove bool) {
	path := vibeHooksPath()
	old, err := os.ReadFile(path)
	switch {
	case err != nil && !errors.Is(err, os.ErrNotExist):
		fmt.Printf(txtVibeSetupFailed, path, err)
		return
	case err != nil && (remove || !vibeInstalled()):
		return
	}
	block := ""
	if !remove {
		exe, err := heliosPath()
		if err != nil {
			fmt.Printf(txtVibeSkipped, err)
			return
		}
		block = vibeHookBlock(exe)
	}
	next, changed, err := setVibeHooks(string(old), block)
	switch {
	case err != nil:
		fmt.Printf(txtVibeSetupFailed, path, err)
	case !changed && !remove:
		fmt.Printf(txtVibeInstalled, path)
	case !changed:
	case remove || yes || confirm(fmt.Sprintf(txtVibeConfirm, path)):
		if err := writeFileAtomic(path, []byte(next)); err != nil {
			fmt.Printf(txtCouldNotUpdate, path, err)
		} else if remove {
			fmt.Printf(txtRemovedHooksFromNL, path)
		} else {
			fmt.Print(txtVibeAdded)
		}
	}
}

// vibeHookExes returns the programs of helios's Vibe hooks, for doctor.
func vibeHookExes() []string {
	b, _ := os.ReadFile(vibeHooksPath())
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		var c string
		lit, ok := strings.CutPrefix(strings.TrimSpace(l), "command = ")
		if !ok || json.Unmarshal([]byte(lit), &c) != nil || !ourCommand(c, "vibe") {
			continue
		}
		exe, _, _ := strings.Cut(c, " hook vibe")
		out = append(out, strings.Trim(exe, `"`))
	}
	return out
}

// vibeEdit reads the lines a Vibe post_tool hook's edit changed into
// in.Edits. A subagent's edit goes to the session that started it, the one
// with the prompts. It reports false for anything but a finished edit.
func vibeEdit(in *hookInput) bool {
	var args struct {
		Old     string `json:"old_string"`
		New     string `json:"new_string"`
		Content string `json:"content"`
	}
	if in.ToolStatus != "success" || json.Unmarshal(in.ToolInput, &args) != nil {
		return false
	}
	switch in.ToolName {
	case "file_system.edit":
	case "file_system.write_file":
		args.Old, args.New = "", args.Content
	default:
		return false
	}
	in.Edits = append(in.Edits, struct {
		Old string `json:"old_string"`
		New string `json:"new_string"`
	}{args.Old, args.New})
	if strings.HasPrefix(in.SessionID, "child-") && in.Parent != "" {
		in.SessionID = in.Parent
	}
	return true
}

// vibeStatus describes Vibe for setup's table.
func vibeStatus(journal []sources.Raw) string {
	sessions := 0
	var newest time.Time
	for _, j := range journal {
		if j.Tool != "vibe" || len(j.Events) == 0 {
			continue
		}
		sessions++
		if last := j.Events[len(j.Events)-1].Time; last.After(newest) {
			newest = last
		}
	}
	b, _ := os.ReadFile(vibeHooksPath())
	switch {
	case sessions > 0:
		return fmt.Sprintf(txtStatusOK, plural(sessions, txtNounSession), ago(newest))
	case strings.Contains(string(b), vibeBegin):
		return txtStatusHooksAdded
	case vibeInstalled():
		return txtStatusHooksNotAdded
	}
	return txtStatusNotInstalled
}
