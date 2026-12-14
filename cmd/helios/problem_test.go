package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A report's trace carries the end of sync.log and the kept errors, and
// never the home folder's path, which names the person.
func TestProblemTrace(t *testing.T) {
	home := filepath.Join(t.TempDir(), "alice")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("HELIOS_DATA_DIR", filepath.Join(home, ".helios"))
	os.MkdirAll(dataDir(), 0o700)
	var log strings.Builder
	for i := 1; i <= 30; i++ {
		fmt.Fprintf(&log, "line %d\n", i)
	}
	os.WriteFile(filepath.Join(dataDir(), "sync.log"), []byte(log.String()), 0o600)
	keepError("sync", errors.New("could not read "+filepath.Join(home, "proj", "a.jsonl")))

	tr := buildProblemTrace([]finding{{"helios", levelFix, "v1 at " + filepath.Join(home, ".local", "bin", "helios"), "fix it"}})
	if len(tr.SyncLog) != syncLogLines || tr.SyncLog[0] != "line 11" || tr.SyncLog[syncLogLines-1] != "line 30" {
		t.Errorf("sync log = %q, want lines 11 to 30", tr.SyncLog)
	}
	if len(tr.Errors) != 1 || tr.Errors[0].Message != "could not read "+filepath.Join("~", "proj", "a.jsonl") {
		t.Errorf("errors = %+v", tr.Errors)
	}
	if want := (problemFinding{"helios", "fix", "v1 at " + filepath.Join("~", ".local", "bin", "helios")}); len(tr.Doctor) != 1 || tr.Doctor[0] != want {
		t.Errorf("doctor = %+v, want %+v", tr.Doctor, want)
	}
}
