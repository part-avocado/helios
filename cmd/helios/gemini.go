package main

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/part-avocado/helios/internal/sources"
)

// Gemini CLI and Qwen Code, a fork of it, run hooks from the "hooks" setting
// of their user settings.json, in Claude Code's shape. Neither needs a trust
// step for a person's own hooks. helios adds one hook per event and keeps
// every other hook and setting.
//
// Gemini CLI (~/.gemini/settings.json, or $GEMINI_CLI_HOME/.gemini):
//
//   - BeforeAgent is the prompt. It runs once per prompt, not for tool
//     results or subagents, but Gemini CLI also runs it when it nudges the
//     model on its own ("[System: ..."), which counts as its work.
//   - AfterAgent ends the turn. An interrupted turn runs none, so it ends at
//     the next prompt, as Claude Code's does. A retry may run it again with
//     no prompt before it, which counts nothing (strayTurnEnd).
//   - Timeouts are in milliseconds. Hooks run in bash, or PowerShell on
//     Windows, and anything a hook prints is shown, so helios prints nothing.
//
// Qwen Code (~/.qwen/settings.json, or $QWEN_HOME/settings.json) uses Claude
// Code's event names. UserPromptSubmit runs only for a message a person sent:
// not for retries, scheduled tasks, or messages from other sessions. Stop
// runs at the end of those too, so a Stop that follows no prompt counts
// nothing (strayTurnEnd). Timeouts are in seconds, and hooks run in bash, or
// cmd on Windows.
//
// Neither tool's transcripts are read: the hooks see every prompt.

var (
	geminiEvents = []string{"BeforeAgent", "AfterAgent", "SessionStart", "SessionEnd"}
	qwenEvents   = []string{"UserPromptSubmit", "Stop", "SessionStart", "SessionEnd"}
)

// geminiCLIDir is Gemini CLI's folder. Antigravity keeps its own settings in
// the same ~/.gemini, under folders of its own (antigravity.go).
func geminiCLIDir() string {
	if d := os.Getenv("GEMINI_CLI_HOME"); d != "" {
		return filepath.Join(d, ".gemini")
	}
	return geminiDir()
}

func geminiSettingsPath() string { return filepath.Join(geminiCLIDir(), "settings.json") }

// geminiInstalled reports whether Gemini CLI is on this machine: on PATH, or
// with what it alone makes in ~/.gemini.
func geminiInstalled() bool {
	if _, err := exec.LookPath("gemini"); err == nil {
		return true
	}
	for _, f := range []string{"settings.json", "tmp", "history", "installation_id", "projects.json"} {
		if _, err := os.Stat(filepath.Join(geminiCLIDir(), f)); err == nil {
			return true
		}
	}
	return false
}

// qwenHome is Qwen Code's folder.
func qwenHome() string {
	if d := os.Getenv("QWEN_HOME"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".qwen")
}

func qwenSettingsPath() string { return filepath.Join(qwenHome(), "settings.json") }

func qwenInstalled() bool {
	_, err := exec.LookPath("qwen")
	return err == nil || exists(qwenHome())
}

// settingsHookEntries are helios's hooks for Gemini CLI or Qwen Code, one per
// event, each running command.
func settingsHookEntries(tool, command string) map[string]map[string]any {
	events, timeout := qwenEvents, 10 // seconds
	if tool == "gemini" {
		events, timeout = geminiEvents, 10000 // milliseconds
	}
	add := map[string]map[string]any{}
	for _, e := range events {
		add[e] = map[string]any{"name": "helios", "type": "command", "command": command, "timeout": timeout}
	}
	return add
}

// checkGemini installs, updates, or removes helios's Gemini CLI hooks.
func checkGemini(yes, remove bool) {
	checkSettingsHooks("Gemini CLI", "gemini", geminiSettingsPath(), geminiInstalled(), yes, remove)
}

// checkQwen installs, updates, or removes helios's Qwen Code hooks.
func checkQwen(yes, remove bool) {
	checkSettingsHooks("Qwen Code", "qwen", qwenSettingsPath(), qwenInstalled(), yes, remove)
}

// checkSettingsHooks puts tool's hooks in the settings file at path, or
// takes them out, when the tool is installed or the file is there.
func checkSettingsHooks(name, tool, path string, installed, yes, remove bool) {
	if _, err := os.Stat(path); err != nil && (remove || !installed) {
		return
	}
	settings, err := readSettings(path)
	if err != nil {
		fmt.Printf(txtHooksSetupFailed, name, path, err)
		return
	}
	hadOurs, _ := setHookEntries(maps.Clone(settings), tool, nil)
	var add map[string]map[string]any
	if !remove {
		exe, err := heliosPath()
		if err != nil {
			fmt.Printf(txtHooksSkipped, name, err)
			return
		}
		// Gemini CLI runs hooks in PowerShell on Windows; Qwen Code in cmd.
		program := hookProgram(exe)
		if tool == "gemini" {
			program = hookProgramPS(exe)
		}
		add = settingsHookEntries(tool, program+" hook "+tool)
	}
	changed, err := setHookEntries(settings, tool, add)
	switch {
	case err != nil:
		fmt.Printf(txtHooksSetupFailed, name, path, err)
	case !changed && !remove:
		fmt.Printf(txtHooksInstalled, name, path)
	case !changed:
	case remove || hadOurs || yes || confirm(fmt.Sprintf(txtHooksConfirm, name, path)):
		os.MkdirAll(filepath.Dir(path), 0o700)
		if err := writeSettings(path, settings); err != nil {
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

// settingsHooked reports whether a settings file holds helios's hooks for tool.
func settingsHooked(path, tool string) bool { return len(claudeShapeExes(path, tool)) > 0 }

func geminiStatus(journal []sources.Raw) string {
	return hookStatus(journal, "gemini", settingsHooked(geminiSettingsPath(), "gemini"), geminiInstalled())
}

func qwenStatus(journal []sources.Raw) string {
	return hookStatus(journal, "qwen", settingsHooked(qwenSettingsPath(), "qwen"), qwenInstalled())
}
