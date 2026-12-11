package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// T3 Code (t3.codes) runs the coding agents on a computer and gives them one
// interface. It has no sessions of its own to read: a thread is a session of
// the agent it runs, so its time counts under that agent.
//
//   - Claude Code runs through its SDK with the person's settings, so
//     helios's hooks and transcripts record it. A provider with its own
//     CLAUDE_CONFIG_DIR is read there too (t3Homes).
//   - Codex runs its app server, which writes to $CODEX_HOME/sessions, or to
//     a provider's own CODEX_HOME. An account's shadow home links its
//     sessions back to the shared one.
//   - fx, OpenCode, and Antigravity are counted from their own logs or hooks.
//   - An ACP agent from a local command runs through `helios acp` once
//     `helios setup t3` points the command at it (acp.go). An agent from the
//     ACP Registry is started by T3 Code with arguments helios can't wrap.
//
// T3 Code's own chores, such as thread titles and commit messages, run with
// hooks off and leave no session, so they never count as prompting.
// Threads in T3 Code's worktrees count toward their repository (worktree.go).

// t3SettingsPath is the settings file T3 Code's server keeps.
func t3SettingsPath() string { return filepath.Join(t3Home(), "userdata", "settings.json") }

// t3Installed reports whether T3 Code is on this computer.
func t3Installed() bool {
	_, err := exec.LookPath("t3")
	return err == nil || exists(t3Home())
}

// t3Provider is one agent T3 Code runs, as its settings keep it.
type t3Provider struct {
	Driver string `json:"driver"`
	Config struct {
		HomePath    string   `json:"homePath"`
		Source      string   `json:"source"`
		CommandPath string   `json:"commandPath"`
		CommandArgs []string `json:"commandArgs"`
		AgentID     string   `json:"agentId"`
	} `json:"config"`
}

func t3Providers() map[string]t3Provider {
	settings, err := readSettings(t3SettingsPath())
	if err != nil {
		return nil
	}
	var out map[string]t3Provider
	json.Unmarshal(settings["providerInstances"], &out)
	return out
}

// t3Homes returns the Claude Code and Codex homes T3 Code's providers are
// set to, other than the defaults.
func t3Homes() (claude, codex []string) {
	home, _ := os.UserHomeDir()
	for _, p := range t3Providers() {
		d := strings.TrimSpace(p.Config.HomePath)
		if rest, ok := strings.CutPrefix(d, "~"); ok && home != "" {
			d = filepath.Join(home, rest)
		}
		if d == "" || !filepath.IsAbs(d) {
			continue
		}
		switch p.Driver {
		case "claudeAgent":
			claude = append(claude, d)
		case "codex":
			codex = append(codex, d)
		}
	}
	return claude, codex
}

// wrappedAcp reports whether a local ACP command already runs through helios.
func wrappedAcp(path string, args []string) bool {
	return strings.Contains(filepath.Base(path), "helios") && len(args) >= 2 && args[0] == "acp" && args[1] == "--"
}

// setT3Acp points every local ACP command in T3 Code's settings at `helios
// acp`, or with install false puts each back. Agents whose logs or hooks
// helios already reads are left alone. It returns how many it changed, and
// how many come from the ACP Registry, which it can't wrap.
func setT3Acp(settings map[string]json.RawMessage, exe string, install bool) (changed, registry int, err error) {
	raw, ok := settings["providerInstances"]
	if !ok || string(raw) == "null" {
		return 0, 0, nil
	}
	var instances map[string]map[string]json.RawMessage
	if json.Unmarshal(raw, &instances) != nil {
		return 0, 0, errors.New(txtUnknownShape)
	}
	for id, inst := range instances {
		var driver string
		json.Unmarshal(inst["driver"], &driver)
		if driver != "acpRegistry" {
			continue
		}
		var config map[string]json.RawMessage
		if json.Unmarshal(inst["config"], &config) != nil || config == nil {
			continue
		}
		var source, path string
		var args []string
		json.Unmarshal(config["source"], &source)
		json.Unmarshal(config["commandPath"], &path)
		json.Unmarshal(config["commandArgs"], &args)
		if source != "local" {
			registry++
			continue
		}
		wrapped := wrappedAcp(path, args)
		switch {
		case install && !wrapped && path != "":
			if _, counted := acpCounted[acpToolName(path, args)]; counted {
				continue
			}
			path, args = exe, append([]string{"acp", "--", path}, args...)
		case !install && wrapped && len(args) >= 3:
			path, args = args[2], args[3:]
		case install && wrapped && path != exe:
			path = exe // helios moved
		default:
			continue
		}
		if args == nil {
			args = []string{}
		}
		config["commandPath"], _ = json.Marshal(path)
		config["commandArgs"], _ = json.Marshal(args)
		inst["config"], _ = json.Marshal(config)
		instances[id] = inst
		changed++
	}
	if changed > 0 {
		settings["providerInstances"], _ = json.Marshal(instances)
	}
	return changed, registry, nil
}

// checkT3 sets up T3 Code: its local ACP agents run through helios. It
// reports whether T3 Code is here.
func checkT3(yes, remove bool) bool {
	if !remove && !t3Installed() {
		return false
	}
	path := t3SettingsPath()
	settings, err := readSettings(path)
	if err != nil {
		fmt.Printf(txtT3SetupFailed, path, err)
		return true
	}
	exe := ""
	if !remove {
		if exe, err = heliosPath(); err != nil {
			fmt.Printf(txtT3Skipped, err)
			return true
		}
		exe = filepath.ToSlash(exe)
	}
	changed, registry, err := setT3Acp(settings, exe, !remove)
	switch {
	case err != nil:
		fmt.Printf(txtT3SetupFailed, path, err)
	case changed == 0 && !remove:
		fmt.Printf(txtT3Counted, path)
	case changed == 0:
	case remove || yes || confirm(fmt.Sprintf(txtT3Confirm, plural(changed, txtNounAcpAgent), path)):
		if err := writeSettings(path, settings); err != nil {
			fmt.Printf(txtCouldNotUpdate, path, err)
		} else if remove {
			fmt.Printf(txtRemovedHooksFromNL, path)
		} else {
			fmt.Print(txtT3Added)
		}
	default:
		fmt.Print(txtSkippedRerun)
	}
	if registry > 0 && !remove {
		fmt.Printf(txtT3Registry, plural(registry, txtNounAcpAgent))
	}
	return true
}
