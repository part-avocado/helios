package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/part-avocado/helios/internal/sources"
)

// Windsurf's Cascade agent runs the hooks in ~/.codeium/windsurf/hooks.json,
// {"hooks": {event: [{"command": ..., "powershell": ...}]}}, with command run
// by bash and powershell by PowerShell on Windows. helios adds one hook per
// event and keeps the rest. The payload names its event in agent_action_name
// and its conversation in trajectory_id, and has no folder: hooks run in the
// workspace's, which helios takes as the session's.
//
//   - pre_user_prompt is the prompt, run before Cascade reads a person's text.
//   - post_cascade_response ends the turn. It runs once Cascade has answered
//     a prompt, so one that follows no prompt counts nothing (strayTurnEnd).
//   - post_write_code counts the lines an edit changed.
//   - post_cascade_response_with_transcript names the conversation's
//     transcript, which Windsurf writes to ~/.windsurf/transcripts for it.
//     helios reads the skills the turn loaded from it (turnSkills in hooks.go).
//
// Windsurf is now Devin Desktop, which runs these hooks only for Cascade, its
// legacy agent. Its new agent, Devin Local, runs the person's Claude Code
// hooks, which helios records as Devin's (claudeHost in hooks.go).

var windsurfEvents = []string{"pre_user_prompt", "post_cascade_response", "post_write_code", "post_cascade_response_with_transcript"}

func windsurfDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".codeium", "windsurf")
}

func windsurfHooksPath() string { return filepath.Join(windsurfDir(), "hooks.json") }

func windsurfInstalled() bool { return exists(windsurfDir()) }

// windsurfHookEntries are helios's Windsurf hooks, each running exe.
func windsurfHookEntries(exe string) map[string]map[string]any {
	add := map[string]map[string]any{}
	for _, ev := range windsurfEvents {
		add[ev] = map[string]any{"command": hookProgram(exe) + " hook windsurf", "powershell": powershellProgram(exe) + " hook windsurf", "show_output": false}
	}
	return add
}

// checkWindsurf installs, updates, or removes helios's Windsurf hooks.
func checkWindsurf(yes, remove bool) {
	path := windsurfHooksPath()
	old, err := os.ReadFile(path)
	if err != nil && (remove || !windsurfInstalled()) {
		return
	}
	hadOurs := strings.Contains(string(old), " hook windsurf")
	var add map[string]map[string]any
	if !remove {
		exe, err := heliosPath()
		if err != nil {
			fmt.Printf(txtHooksSkipped, "Windsurf", err)
			return
		}
		add = windsurfHookEntries(exe)
	}
	next, changed, err := setListHooks(old, "windsurf", add, nil)
	switch {
	case err != nil:
		fmt.Printf(txtHooksSetupFailed, "Windsurf", path, err)
	case !changed && !remove:
		fmt.Printf(txtHooksInstalled, "Windsurf", path)
	case !changed:
	case remove || hadOurs || yes || confirm(fmt.Sprintf(txtHooksConfirm, "Windsurf", path)):
		if err := writeFileAtomic(path, next); err != nil {
			fmt.Printf(txtCouldNotUpdate, path, err)
		} else if remove {
			fmt.Printf(txtRemovedHooksFromNL, path)
		} else if hadOurs {
			fmt.Printf(txtUpdatedHookPath, path)
		} else {
			fmt.Print(txtHooksAdded)
		}
	default:
		fmt.Print(txtSkippedRerun)
	}
}

// windsurfHookExes returns the programs of helios's Windsurf hooks, for doctor.
func windsurfHookExes() []string { return fileHookExes(windsurfHooksPath(), "command", "windsurf") }

func windsurfStatus(journal []sources.Raw) string {
	return hookStatus(journal, "windsurf", len(windsurfHookExes()) > 0, windsurfInstalled())
}
