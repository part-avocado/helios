package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// cleanAutoEnv gives a test its own data folder, as a computer that is not
// a cloud machine and has no site in its environment.
func cleanAutoEnv(t *testing.T) string {
	t.Helper()
	data := t.TempDir()
	t.Setenv("HELIOS_DATA_DIR", data)
	t.Setenv("HELIOS_SERVER", "")
	t.Setenv("HELIOS_KEY", "")
	for _, v := range []string{"HELIOS_CLOUD", "CLAUDE_CODE_REMOTE", "CODESPACES"} {
		t.Setenv(v, "")
	}
	return data
}

// spawned records what spawn would have started, instead of starting it.
func spawned(t *testing.T) *[]string {
	t.Helper()
	var got []string
	old := spawn
	spawn = func(log string, args ...string) { got = append(got, strings.Join(args, " ")) }
	t.Cleanup(func() { spawn = old })
	return &got
}

// Both chores are on until turned off, and setup's flags turn them off and
// on again. A bad value changes neither.
func TestAutoSettings(t *testing.T) {
	data := cleanAutoEnv(t)
	if !autoUpdateOn() || !autoSyncOn() {
		t.Fatal("auto-update and auto-sync should be on by default")
	}
	if err := setAutos("off", "maybe"); err == nil || !strings.Contains(err.Error(), "-auto-sync takes on or off") {
		t.Errorf("setAutos with a bad -auto-sync: %v", err)
	}
	if !autoUpdateOn() {
		t.Error("a bad -auto-sync still turned auto-update off")
	}
	if err := setAutos("off", "off"); err != nil {
		t.Fatal(err)
	}
	if autoUpdateOn() || autoSyncOn() {
		t.Error("-auto-update off -auto-sync off left one on")
	}
	if err := setAutos("", "on"); err != nil {
		t.Fatal(err)
	}
	if autoUpdateOn() || !autoSyncOn() {
		t.Error("-auto-sync on alone should leave auto-update off")
	}
	// The file that turned auto-update on, when it was off by default, goes.
	os.WriteFile(filepath.Join(data, autoUpdateOldFile), nil, 0o600)
	if err := setAutoUpdate("on"); err != nil {
		t.Fatal(err)
	}
	if !autoUpdateOn() {
		t.Error("auto-update still off")
	}
	if _, err := os.Stat(filepath.Join(data, autoUpdateOldFile)); err == nil {
		t.Error("the old auto-update file stayed")
	}
	if err := setAutoSync("yes"); err == nil {
		t.Error("`helios sync -auto yes` was taken")
	}
}

func TestUpdateDue(t *testing.T) {
	data := cleanAutoEnv(t)
	defer func(v string) { version = v }(version)
	now := time.Now()
	stamp := filepath.Join(data, "update-checked")

	version = "dev"
	if updateDue(now) {
		t.Error("a build that is not a release is due an update")
	}
	version = "v0.9.0"
	if !updateDue(now) {
		t.Error("never checked, but not due")
	}
	os.WriteFile(stamp, nil, 0o600)
	for _, c := range []struct {
		age time.Duration
		due bool
	}{
		{time.Hour, false},
		{23 * time.Hour, false},
		{25 * time.Hour, true},
		// Checked "in the future", before the clock was set back.
		{-2 * time.Hour, true},
	} {
		at := now.Add(-c.age)
		os.Chtimes(stamp, at, at)
		if got := updateDue(now); got != c.due {
			t.Errorf("checked %v ago: due %v, want %v", c.age, got, c.due)
		}
	}
}

// A hook starts the daily look for a release once a day, whether or not this
// computer is logged in, and whether or not auto-update is on: off still
// tells the person about new releases. It never does on a cloud machine or
// in a build that is not a release.
func TestUpdateSoon(t *testing.T) {
	data := cleanAutoEnv(t)
	defer func(v string) { version = v }(version)
	got := spawned(t)

	version = "dev"
	updateSoon()
	if len(*got) != 0 {
		t.Errorf("a dev build started %v", *got)
	}

	version = "v0.9.0"
	updateSoon()
	updateSoon() // a second hook in the same hour starts nothing
	if !slices.Equal(*got, []string{"update -background"}) {
		t.Errorf("started %v, want one update -background", *got)
	}

	// The look it started recorded that it looked; nothing more today.
	*got = nil
	os.WriteFile(filepath.Join(data, "update-checked"), nil, 0o600)
	os.Remove(filepath.Join(data, "update-launched"))
	updateSoon()
	if len(*got) != 0 {
		t.Errorf("started %v though it looked today", *got)
	}

	// A day later, it looks again.
	old := time.Now().Add(-25 * time.Hour)
	os.Chtimes(filepath.Join(data, "update-checked"), old, old)
	updateSoon()
	if len(*got) != 1 {
		t.Errorf("a day later started %v", *got)
	}

	// A cloud machine is set up fresh each time.
	*got = nil
	os.Remove(filepath.Join(data, "update-launched"))
	t.Setenv("HELIOS_SERVER", "https://site.example")
	t.Setenv("HELIOS_KEY", "tdk_x")
	t.Setenv("HELIOS_CLOUD", "1")
	updateSoon()
	if len(*got) != 0 {
		t.Errorf("a cloud machine started %v", *got)
	}
}

// Hooks sync only a computer connected to a site, and only with auto-sync on.
func TestSyncSoonFollowsAutoSync(t *testing.T) {
	data := cleanAutoEnv(t)
	got := spawned(t)

	syncSoon(true)
	if len(*got) != 0 {
		t.Errorf("a computer that is not logged in started %v", *got)
	}

	os.WriteFile(filepath.Join(data, "server"), []byte("https://site.example\n"), 0o600)
	syncSoon(true)
	if !slices.Equal(*got, []string{"sync -quiet -background"}) {
		t.Errorf("a turn that ended started %v", *got)
	}
	// Activity that is not a turn's end waits out syncEvery after the last sync.
	os.WriteFile(filepath.Join(data, "last-sync"), nil, 0o600)
	syncSoon(false)
	if len(*got) != 1 {
		t.Errorf("activity right after a sync started %v", *got)
	}
	old := time.Now().Add(-syncEvery - time.Minute)
	os.Chtimes(filepath.Join(data, "last-sync"), old, old)
	syncSoon(false)
	if len(*got) != 2 {
		t.Errorf("activity after syncEvery started %v", *got)
	}

	*got = nil
	setAutoSync("off")
	os.Remove(filepath.Join(data, "sync-wanted"))
	os.Chtimes(filepath.Join(data, "last-sync"), old, old)
	syncSoon(true)
	syncSoon(false)
	if len(*got) != 0 {
		t.Errorf("with auto-sync off, started %v", *got)
	}
	if _, err := os.Stat(filepath.Join(data, "sync-wanted")); err == nil {
		t.Error("with auto-sync off, a turn's end asked for a sync")
	}
}

// A site that refuses this version (426, below its MIN_VERSION) has helios
// look for a release at once, not the next day, and install it with
// auto-update on. It asks GitHub at most once an hour for that.
func TestUpgradeIfRefused(t *testing.T) {
	data := cleanAutoEnv(t)
	defer func(v string) { version = v }(version)
	version = "v0.9.0"
	setAutoUpdate("off") // so the look only notes the release
	asked := 0
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		http.Redirect(w, r, "/tag/v0.10.0", http.StatusFound)
	}))
	defer gh.Close()
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "This site needs helios v0.10.0 or newer.", http.StatusUpgradeRequired)
	}))
	defer site.Close()

	// Looked today already: only the site's answer makes it look again.
	os.WriteFile(filepath.Join(data, "update-checked"), nil, 0o600)
	_, _, err := sendRecords(site.Client(), site.URL, "tdk_x", []byte("{}\n"), nil)
	if !upgradeRequired(err) {
		t.Fatalf("sendRecords: %v, want the site's 426", err)
	}
	upgradeIfRefused(err, gh.Client(), gh.URL)
	if asked != 1 || !strings.Contains(updateNotice(), "v0.10.0 is out") {
		t.Errorf("asked %d times, notice %q", asked, updateNotice())
	}
	upgradeIfRefused(err, gh.Client(), gh.URL)
	if asked != 1 {
		t.Errorf("asked %d times in an hour, want 1", asked)
	}

	// Any other refusal is left to the daily look.
	os.Remove(filepath.Join(data, "update-forced"))
	other := &serverError{http.StatusInternalServerError, "server said 500"}
	if upgradeRequired(other) {
		t.Error("a 500 taken as a 426")
	}
	upgradeIfRefused(other, gh.Client(), gh.URL)
	if asked != 1 {
		t.Error("a 500 made helios look for a release")
	}

	// A build that is not a release has nothing to update to.
	version = "dev"
	upgradeIfRefused(err, gh.Client(), gh.URL)
	if asked != 1 {
		t.Error("a dev build looked for a release")
	}
}

// Doctor says whether each chore is on, and what to run to turn it on.
func TestDoctorShowsAutoChores(t *testing.T) {
	data := cleanAutoEnv(t)
	defer func(v string) { version = v }(version)
	version = "v0.9.0"
	find := func(name string) finding {
		t.Helper()
		for _, f := range autoFindings(time.Now()) {
			if f.Name == name {
				return f
			}
		}
		t.Fatalf("no %s finding", name)
		return finding{}
	}
	if f := find("Auto-update"); f.Level != levelOK || !strings.Contains(f.Detail, "first check") {
		t.Errorf("never checked: %+v", f)
	}
	os.WriteFile(filepath.Join(data, "update-checked"), nil, 0o600)
	if f := find("Auto-update"); f.Level != levelOK || !strings.Contains(f.Detail, "last checked") {
		t.Errorf("checked: %+v", f)
	}
	if f := find("Auto-sync"); f.Level != levelOK || !strings.Contains(f.Detail, "helios login") {
		t.Errorf("not logged in: %+v", f)
	}
	os.WriteFile(filepath.Join(data, "server"), []byte("https://site.example\n"), 0o600)
	if f := find("Auto-sync"); f.Level != levelOK || !strings.Contains(f.Detail, "turn ends") {
		t.Errorf("logged in: %+v", f)
	}
	setAutos("off", "off")
	if f := find("Auto-update"); f.Level != levelNote || !strings.Contains(f.Fix, "-auto-update on") {
		t.Errorf("auto-update off: %+v", f)
	}
	if f := find("Auto-sync"); f.Level != levelNote || !strings.Contains(f.Fix, "-auto-sync on") {
		t.Errorf("auto-sync off: %+v", f)
	}
	if s := autoStatus(); !strings.Contains(s, "Auto-update: off. Auto-sync: off.") {
		t.Errorf("setup's last lines: %q", s)
	}
}
