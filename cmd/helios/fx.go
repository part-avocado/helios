package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// fx (fx.sh) writes session logs that helios reads (sources.ParseFx), so its
// time counts without hooks. Hooks add a sync at each turn's end. fx runs
// Claude Code-shaped hooks from ~/.fx/hooks.json, with Claude Code's event
// names and payload, once `experimental.hooks` is on in ~/.fx/settings.json
// and the person approved the file with `fx hook trust`. A hook's session_id
// is its session's log, so the report keeps the log's fuller record. Releases
// up to 0.0.18 have no hooks and leave the file unread.

// fxHooksPath is fx's own hooks file.
func fxHooksPath() string { return filepath.Join(fxHome(), "hooks.json") }

// fxInstalled reports whether fx is on this machine.
func fxInstalled() bool {
	_, err := exec.LookPath("fx")
	return err == nil || exists(fxHome())
}

// fxHooksOn reports whether fx's settings turn hooks on.
func fxHooksOn() bool {
	settings, err := readSettings(filepath.Join(fxHome(), "settings.json"))
	if err != nil {
		return false
	}
	var experimental struct {
		Hooks bool `json:"hooks"`
	}
	json.Unmarshal(settings["experimental"], &experimental)
	return experimental.Hooks
}

// checkFx installs, updates, or removes helios's fx hooks.
func checkFx(yes, remove bool) {
	path := fxHooksPath()
	if !remove && !fxInstalled() {
		return
	}
	settings, err := readSettings(path)
	if err != nil {
		fmt.Printf(txtFxSetupFailed, path, err)
		return
	}
	command := ""
	if !remove {
		if command, err = hookCommandFor("fx", ""); err != nil {
			fmt.Printf(txtFxSkipped, err)
			return
		}
	}
	changed, err := setHooksFor(settings, command, "fx", hookEvents, !remove)
	switch {
	case err != nil:
		fmt.Printf(txtFxSetupFailed, path, err)
	case !changed && !remove:
		fmt.Printf(txtFxInstalled, path)
		if !fxHooksOn() {
			fmt.Print(txtFxTurnOn)
		}
	case !changed:
	case remove || yes || confirm(fmt.Sprintf(txtFxConfirm, path)):
		os.MkdirAll(filepath.Dir(path), 0o700)
		if err := writeSettings(path, settings); err != nil {
			fmt.Printf(txtCouldNotUpdate, path, err)
		} else if remove {
			fmt.Printf(txtRemovedHooksFromNL, path)
		} else {
			fmt.Print(txtFxAdded)
			if !fxHooksOn() {
				fmt.Print(txtFxTurnOn)
			}
		}
	}
}
