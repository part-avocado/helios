package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/part-avocado/helios/internal/sources"
)

// Cline, its VS Code extension and its CLI, runs a hook file per event from
// ~/Documents/Cline/Hooks, with no trust step: a file named after the event,
// executable and with no extension on macOS and Linux, and <event>.ps1 run by
// PowerShell on Windows. helios writes a small script for each event it
// records, which runs `helios hook cline -event <event>` with the payload on
// stdin, and leaves a person's own hook files alone.
//
//   - UserPromptSubmit is the prompt. The CLI also runs it for a subagent's
//     run (parent_agent_id), which counts as the agent's work, and Cline's
//     reminders to the model ("[SYSTEM] ...") count as its work too.
//   - TaskComplete, TaskCancel, and TaskError end the turn. A turn end that
//     follows no prompt, such as a subagent's, counts nothing (strayTurnEnd).
//
// The extension reads a hook's stdout as JSON, so helios answers
// {"cancel":false} (harness.Ack).

var clineEvents = []string{"UserPromptSubmit", "TaskComplete", "TaskCancel", "TaskError"}

const clineMark = "# helios: counts Cline time (helios setup -remove-hooks cline takes this out)"

// clineHooksDir is Cline's folder of global hook files.
func clineHooksDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Documents", "Cline", "Hooks")
}

// clineInstalled reports whether Cline has run here: its folders, or its
// extension's storage in VS Code.
func clineInstalled() bool {
	home, _ := os.UserHomeDir()
	dirs := []string{filepath.Dir(clineHooksDir()), filepath.Join(home, ".cline"), os.Getenv("CLINE_DIR")}
	for _, d := range vscodeUserDirs() {
		dirs = append(dirs, filepath.Join(d, "globalStorage", "saoudrizwan.claude-dev"))
	}
	for _, d := range dirs {
		if d != "" && exists(d) {
			return true
		}
	}
	return false
}

// clineHookFile is the path of event's hook file, and what helios writes in
// it to run exe, on goos.
func clineHookFile(dir, exe, event, goos string) (path, script string) {
	if goos == "windows" {
		// PowerShell hands a script's stdin to a program only through $input.
		quoted := "'" + strings.ReplaceAll(filepath.ToSlash(exe), "'", "''") + "'"
		return filepath.Join(dir, event+".ps1"), clineMark + "\r\n$input | & " + quoted + " hook cline -event " + event + "\r\n"
	}
	return filepath.Join(dir, event), "#!/bin/sh\n" + clineMark + "\nexec " + hookProgram(exe) + " hook cline -event " + event + "\n"
}

// checkCline installs, updates, or removes helios's Cline hook files.
func checkCline(yes, remove bool) {
	dir := clineHooksDir()
	if !remove && !clineInstalled() {
		return
	}
	exe := ""
	if !remove {
		var err error
		if exe, err = heliosPath(); err != nil {
			fmt.Printf(txtHooksSkipped, "Cline", err)
			return
		}
	}
	asked, removed, wrote, updated := false, false, false, false
	for _, ev := range clineEvents {
		path, script := clineHookFile(dir, exe, ev, runtime.GOOS)
		old, err := os.ReadFile(path)
		switch {
		case err != nil && !errors.Is(err, os.ErrNotExist):
			fmt.Printf(txtHooksSetupFailed, "Cline", path, err)
			continue
		case err == nil && !strings.Contains(string(old), clineMark):
			if !remove {
				fmt.Printf(txtClineTheirs, path)
			}
			continue
		case remove:
			if err == nil && os.Remove(path) == nil {
				removed = true
			}
			continue
		case string(old) == script:
			continue
		case err != nil && !asked:
			asked = true
			if !yes && !confirm(fmt.Sprintf(txtClineConfirm, dir)) {
				fmt.Print(txtSkippedRerun)
				return
			}
		}
		if err := writeFileAtomic(path, []byte(script)); err != nil {
			fmt.Printf(txtCouldNotWriteNL, path, err)
			continue
		}
		os.Chmod(path, 0o755) // Cline runs only executable hook files on macOS and Linux
		if old != nil {
			updated = true
		} else {
			wrote = true
		}
	}
	switch {
	case removed:
		fmt.Printf(txtRemovedHooksFromNL, dir)
	case remove:
	case wrote:
		fmt.Print(txtHooksAdded)
	case updated:
		fmt.Printf(txtUpdatedHookPath, dir)
	case clineHooked():
		fmt.Printf(txtHooksInstalled, "Cline", dir)
	}
}

// clineHookExes returns the programs of helios's Cline hook files, for doctor.
func clineHookExes() []string {
	var out []string
	for _, ev := range clineEvents {
		path, _ := clineHookFile(clineHooksDir(), "", ev, runtime.GOOS)
		b, _ := os.ReadFile(path)
		if !strings.Contains(string(b), clineMark) {
			continue
		}
		for _, l := range strings.Split(strings.ReplaceAll(string(b), "\r", ""), "\n") {
			l = strings.TrimPrefix(strings.TrimPrefix(l, "exec "), "$input | & ")
			if !ourCommand(l, "cline") {
				continue
			}
			if strings.HasPrefix(l, "'") {
				exe, _, _ := strings.Cut(l[1:], "' hook")
				out = append(out, strings.ReplaceAll(exe, "''", "'"))
			} else {
				out = append(out, commandExe(l))
			}
		}
	}
	return out
}

func clineHooked() bool { return len(clineHookExes()) > 0 }

func clineStatus(journal []sources.Raw) string {
	return hookStatus(journal, "cline", clineHooked(), clineInstalled())
}
