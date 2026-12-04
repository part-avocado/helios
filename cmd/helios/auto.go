package main

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// helios keeps itself current and the site up to date without being asked.
// Nothing runs on a timer of its own: the coding tools' hooks, which run on
// every prompt and turn, start each chore in the background when it is due.
//
//   - Auto-update: once a day, a hook starts `helios update -background`,
//     which looks up the latest release and installs it (checkForUpdate).
//     A site that answers 426, because this helios is older than its
//     MIN_VERSION, has a background sync or relay look again at once.
//   - Auto-sync: once this computer is connected to a site, a turn that
//     ends starts a background sync, and any other hook starts one when the
//     last is over syncEvery old (syncSoon).
//
// Both are on unless turned off, each by a file in the data folder.
const (
	autoUpdateOffFile = "auto-update-off"
	autoSyncOffFile   = "auto-sync-off"
	// autoUpdateOldFile turned auto-update on when it was off by default.
	autoUpdateOldFile = "auto-update"

	// updateEvery is how often helios looks for a new release.
	updateEvery = 24 * time.Hour
	// updateLaunchEvery is how often hooks may start a look for one, in case
	// the one started died before it could record that it looked.
	updateLaunchEvery = time.Hour
	// upgradeEvery is how often a site's 426 answer may make helios look for
	// a release outside the daily check.
	upgradeEvery = time.Hour
)

// autoOn reports whether the chore that the file off turns off is on.
func autoOn(off string) bool {
	_, err := os.Stat(filepath.Join(dataDir(), off))
	return err != nil
}

// setAuto turns the chore that the file off turns off "on" or "off". flag
// names the option, for the error.
func setAuto(off, to, flag string) error {
	path := filepath.Join(dataDir(), off)
	switch to {
	case "on":
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	case "off":
		if err := os.MkdirAll(dataDir(), 0o700); err != nil {
			return err
		}
		return os.WriteFile(path, nil, 0o600)
	}
	return fmt.Errorf(txtAutoBad, flag, to)
}

func autoUpdateOn() bool { return autoOn(autoUpdateOffFile) }
func autoSyncOn() bool   { return autoOn(autoSyncOffFile) }

// setAutoUpdate turns auto-update on or off.
func setAutoUpdate(to string) error {
	err := setAuto(autoUpdateOffFile, to, "-auto")
	if err == nil {
		os.Remove(filepath.Join(dataDir(), autoUpdateOldFile))
	}
	return err
}

// setAutos applies setup's -auto-update and -auto-sync, each "on", "off",
// or "" to leave it. It changes neither unless both are valid.
func setAutos(update, sync string) error {
	for _, f := range []struct{ to, flag string }{{update, "-auto-update"}, {sync, "-auto-sync"}} {
		if f.to != "" && f.to != "on" && f.to != "off" {
			return fmt.Errorf(txtAutoBad, f.flag, f.to)
		}
	}
	if update != "" {
		if err := setAutoUpdate(update); err != nil {
			return err
		}
	}
	if sync != "" {
		return setAutoSync(sync)
	}
	return nil
}

// setAutoSync turns auto-sync on or off.
func setAutoSync(to string) error { return setAuto(autoSyncOffFile, to, "-auto") }

// updateDue reports whether the daily look for a release is due: this is a
// release, and the last look is a day old, or was never made. A look dated
// ahead of now, from before the clock was set back, is due too.
func updateDue(now time.Time) bool {
	if !releaseVersion.MatchString(version) {
		return false
	}
	info, err := os.Stat(filepath.Join(dataDir(), "update-checked"))
	if err != nil {
		return true
	}
	age := now.Sub(info.ModTime())
	return age >= updateEvery || age < -time.Hour
}

// updateSoon starts `helios update -background` when the daily look for a
// release is due. Hooks call it, so it never waits: one stat, most of the
// time. A disposable cloud machine is set up fresh, so it never looks.
func updateSoon() {
	if cloudEnv() || !updateDue(time.Now()) {
		return
	}
	os.MkdirAll(dataDir(), 0o700)
	if !due(filepath.Join(dataDir(), "update-launched"), updateLaunchEvery) {
		return
	}
	spawn("update.log", "update", "-background")
}

// updateInBackground is `helios update -background`: the daily look for a
// release, which installs it when auto-update is on.
func updateInBackground() {
	exe, _ := heliosPath()
	checkForUpdate(&http.Client{Timeout: 5 * time.Minute}, releasesURL, exe)
}

// upgradeIfRefused looks for a release at once when err is the site
// refusing this version (426, below its MIN_VERSION), rather than waiting
// for the daily look: every record sent until then is refused. It installs
// one only when auto-update is on, and asks GitHub at most once an hour.
// Background syncs and relays call it.
func upgradeIfRefused(err error, client *http.Client, releases string) {
	if !upgradeRequired(err) || !releaseVersion.MatchString(version) {
		return
	}
	if !due(filepath.Join(dataDir(), "update-forced"), upgradeEvery) {
		return
	}
	exe, _ := heliosPath()
	os.WriteFile(filepath.Join(dataDir(), "update-checked"), nil, 0o600)
	lookForUpdate(client, releases, exe)
}
