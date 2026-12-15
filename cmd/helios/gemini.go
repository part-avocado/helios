package main

import (
	"os"
	"os/exec"
	"path/filepath"
)

// Gemini CLI and Qwen Code, a fork of it, run hooks from the "hooks" setting
// of their user settings.json, in Claude Code's shape. Neither needs a trust
// step for a person's own hooks. Their connectors (connectors.go) add one
// hook per event and keep every other hook and setting.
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
