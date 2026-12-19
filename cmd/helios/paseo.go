package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Paseo (paseo.sh) runs coding agents on a computer, from its desktop and
// phone apps, like T3 Code (t3.go). It has no sessions of its own: an agent
// in Paseo is a session of the tool it runs, so its time counts under that
// tool.
//
//   - Claude Code runs through its SDK with the person's settings, and
//     Codex runs its app server, so their hooks and logs record them. A
//     provider whose env sets its own CLAUDE_CONFIG_DIR or CODEX_HOME is
//     read there too (paseoHomes).
//   - OpenCode, fx, and Antigravity run as they do on their own, counted
//     from their own logs, hooks, or plugin. Pi and Oh My Pi are
//     not counted: helios reads neither.
//   - Any other ACP agent, added in Paseo's settings, runs through
//     `helios acp` once `helios setup paseo` points its command at it.
//   - A message one agent sends another, a child agent's notice, and a
//     schedule's prompt reach an agent as prompts Paseo marks as its own,
//     so they never count as the person's (sources.PaseoRelayed).
//
// Paseo's own chores, such as branch names and commit messages, run with
// Claude Code's hooks off and leave no session behind.

// paseoHome is Paseo's data folder.
func paseoHome() string {
	if d := os.Getenv("PASEO_HOME"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".paseo")
}

// paseoConfigPath is the settings file Paseo's daemon keeps.
func paseoConfigPath() string { return filepath.Join(paseoHome(), "config.json") }

// paseoInstalled reports whether Paseo is on this computer.
func paseoInstalled() bool { return onPath("paseo") || exists(paseoHome()) }

// paseoProviders returns the agents Paseo's settings add or change, by ID,
// as they are written, and the settings' agents section they are in.
func paseoProviders(config map[string]json.RawMessage) (map[string]json.RawMessage, map[string]json.RawMessage) {
	var agents, providers map[string]json.RawMessage
	if json.Unmarshal(config["agents"], &agents) != nil || agents == nil {
		return nil, nil
	}
	json.Unmarshal(agents["providers"], &providers)
	return providers, agents
}

// paseoHomes returns the Claude Code and Codex homes Paseo's providers are
// set to, other than the defaults.
func paseoHomes() (claude, codex []string) {
	config, err := readSettings(paseoConfigPath())
	if err != nil {
		return nil, nil
	}
	providers, _ := paseoProviders(config)
	home, _ := os.UserHomeDir()
	for _, raw := range providers {
		var p struct{ Env map[string]string }
		json.Unmarshal(raw, &p)
		env := p.Env
		for key, d := range env {
			d = strings.TrimSpace(d)
			if rest, ok := strings.CutPrefix(d, "~"); ok && home != "" {
				d = filepath.Join(home, rest)
			}
			if d == "" || !filepath.IsAbs(d) {
				continue
			}
			switch key {
			case "CLAUDE_CONFIG_DIR":
				claude = append(claude, d)
			case "CODEX_HOME":
				codex = append(codex, d)
			}
		}
	}
	return claude, codex
}

// setPaseoAcp points the command of every ACP agent added in Paseo's
// settings at `helios acp`, or with install false puts each back. Agents
// whose logs or hooks helios already reads are left alone. It returns how
// many it changed.
func setPaseoAcp(config map[string]json.RawMessage, exe string, install bool) (int, error) {
	if _, ok := config["agents"]; !ok {
		return 0, nil
	}
	providers, agents := paseoProviders(config)
	if agents == nil {
		return 0, errors.New(txtUnknownShape)
	}
	changed := 0
	for id, raw := range providers {
		var p map[string]json.RawMessage
		if json.Unmarshal(raw, &p) != nil || p == nil {
			continue
		}
		var extends string
		var cmd []string
		json.Unmarshal(p["extends"], &extends)
		if json.Unmarshal(p["command"], &cmd) != nil || len(cmd) == 0 {
			continue
		}
		// Paseo may drop extends from an agent helios wrapped, as it does
		// for goose and hermes, so a wrapped one is helios's either way.
		wrapped := wrappedAcp(cmd[0], cmd[1:])
		if extends != "acp" && !wrapped {
			continue
		}
		switch {
		case install && !wrapped:
			if _, counted := acpCounted[acpToolName(cmd[0], cmd[1:])]; counted {
				continue
			}
			cmd = append([]string{exe, "acp", "--"}, cmd...)
		case !install && wrapped && len(cmd) >= 4:
			cmd = cmd[3:]
		case install && wrapped && cmd[0] != exe:
			cmd[0] = exe // helios moved
		default:
			continue
		}
		p["command"], _ = json.Marshal(cmd)
		providers[id], _ = json.Marshal(p)
		changed++
	}
	if changed > 0 {
		agents["providers"], _ = json.Marshal(providers)
		config["agents"], _ = json.Marshal(agents)
	}
	return changed, nil
}

// checkPaseo sets up Paseo: the ACP agents added in its settings run
// through helios. It reports whether Paseo is here.
func checkPaseo(yes, remove bool) bool {
	if !remove && !paseoInstalled() {
		return false
	}
	path := paseoConfigPath()
	config, err := readSettings(path)
	if err != nil {
		fmt.Printf(txtPaseoSetupFailed, path, err)
		return true
	}
	exe := ""
	if !remove {
		if exe, err = heliosPath(); err != nil {
			fmt.Printf(txtPaseoSkipped, err)
			return true
		}
		exe = filepath.ToSlash(exe)
	}
	changed, err := setPaseoAcp(config, exe, !remove)
	switch {
	case err != nil:
		fmt.Printf(txtPaseoSetupFailed, path, err)
	case changed == 0 && !remove:
		fmt.Printf(txtPaseoCounted, path)
	case changed == 0:
	case remove || yes || confirm(fmt.Sprintf(txtPaseoConfirm, plural(changed, txtNounAcpAgent), path)):
		if err := writeSettings(path, config); err != nil {
			fmt.Printf(txtCouldNotUpdate, path, err)
		} else if remove {
			fmt.Printf(txtRemovedHooksFromNL, path)
		} else {
			fmt.Print(txtPaseoAdded)
		}
	default:
		fmt.Print(txtSkippedRerun)
	}
	return true
}
