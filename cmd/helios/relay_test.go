package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/part-avocado/helios/internal/sources"
)

func TestSendOutbox(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HELIOS_DATA_DIR", dir)
	at := time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC)
	queue := func(n int) {
		t.Helper()
		for i := 0; i < n; i++ {
			ev := sources.JournalEvent{Time: at.Add(time.Duration(i) * time.Second), Tool: "amp", Event: "agent.start", Human: true, Session: "T-1", Cwd: strings.Repeat("d", 300)}
			if err := queueRelay(relayOutbox, ev); err != nil {
				t.Fatal(err)
			}
		}
	}
	var sent [][]byte
	answer := func(status int, err error) func([]byte) (int, error) {
		return func(lines []byte) (int, error) {
			sent = append(sent, bytes.Clone(lines))
			return status, err
		}
	}
	down := errors.New("server said 503")

	// What a site that is down, or that says to wait, didn't take goes out again on the next run.
	queue(2)
	if err := sendOutbox(dir, relayOutbox, answer(503, down)); err == nil {
		t.Fatal("a failed upload was reported as sent")
	}
	if err := sendOutbox(dir, relayOutbox, answer(429, errors.New("server said 429"))); err == nil {
		t.Fatal("an upload the site said to send later was reported as sent")
	}
	queue(1)
	sent = nil
	if err := sendOutbox(dir, relayOutbox, answer(200, nil)); err != nil {
		t.Fatal(err)
	}
	if n := bytes.Count(bytes.Join(sent, nil), []byte("\n")); n != 3 {
		t.Errorf("after a failed upload, the next run sent %d events, want all 3", n)
	}

	// A large outbox goes in several uploads, each of whole lines.
	queue(1000)
	sent = nil
	if err := sendOutbox(dir, relayOutbox, answer(200, nil)); err != nil {
		t.Fatal(err)
	}
	if len(sent) < 2 {
		t.Errorf("%d upload for 1000 events, want several", len(sent))
	}
	for _, batch := range sent {
		if len(batch) > relayBatchBytes || !bytes.HasSuffix(batch, []byte("\n")) {
			t.Fatalf("an upload of %d bytes is too large or ends mid-line", len(batch))
		}
	}
	if n := bytes.Count(bytes.Join(sent, nil), []byte("\n")); n != 1000 {
		t.Errorf("sent %d events, want 1000", n)
	}

	// Events the site refuses for good are dropped, so they don't block later ones.
	queue(1)
	if err := sendOutbox(dir, relayOutbox, answer(400, errors.New("server said 400"))); err != nil {
		t.Errorf("a refused upload stopped the outbox: %v", err)
	}
	sent = nil
	sendOutbox(dir, relayOutbox, answer(200, nil))
	if len(sent) != 0 {
		t.Errorf("a refused upload was sent again: %q", sent)
	}
}

func TestHappenedAt(t *testing.T) {
	now := time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC)
	for given, want := range map[string]time.Time{
		"2026-11-21T11:40:00.5Z":    time.Date(2026, 11, 21, 11, 40, 0, 500_000_000, time.UTC),
		"2026-11-21T06:40:00-05:00": now.Add(-20 * time.Minute),
		"2026-11-21T10:30:00Z":      now, // too long ago to trust
		"2026-11-21T12:30:00Z":      now, // not yet
		"":                          now,
	} {
		if got := happenedAt(now, given); !got.Equal(want) {
			t.Errorf("happenedAt(%q) = %v, want %v", given, got, want)
		}
	}
}

// Events queued before their project was excluded are dropped from both
// outboxes when they are sent: by folder, by a folder's key, and by the
// key of a repository an excluded folder holds, commits too. The rest of
// the queue goes as it was, and nothing excluded stays to go later.
func TestSendOutboxDropsExcludedProjects(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root, _ := filepath.EvalSymlinks(t.TempDir())
	home, dir := filepath.Join(root, "home"), filepath.Join(root, "data")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("HELIOS_DATA_DIR", dir)
	secret, plain, open := filepath.Join(home, "code", "secret"), filepath.Join(home, "code", "plain"), filepath.Join(home, "code", "open")
	for _, d := range []string{filepath.Join(secret, "pkg"), filepath.Join(plain, "sub"), open, dir} {
		os.MkdirAll(d, 0o700)
	}
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", "git@github.com:ada/secret.git"}} {
		if out, err := exec.Command("git", append([]string{"-C", secret}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	at := time.Now().UTC()
	queue := func(outbox, session, cwd, key string) {
		t.Helper()
		if err := queueRelay(outbox, sources.JournalEvent{Time: at, Tool: "amp", Event: "agent.start", Human: true, Session: session, Cwd: cwd, Git: key}); err != nil {
			t.Fatal(err)
		}
	}
	// Queued while nothing was excluded.
	queue(localOutbox, "l-secret", "", "github.com/ada/secret")
	queue(localOutbox, "l-plain", "", "~/code/plain")
	queue(localOutbox, "l-nested", "", "~/code/plain/vendor/lib") // its own project, inside an excluded folder
	queue(localOutbox, "l-near", "", "~/code/plain-notes")
	queue(localOutbox, "l-open", "", "github.com/ada/open")
	queueRelay(localOutbox, sources.JournalEvent{Time: at, Tool: "git", Event: "commit", Session: "c-secret", Git: "github.com/ada/secret", Sha: "c-secret"})
	queue(relayOutbox, "r-plain", filepath.Join(plain, "sub"), "")
	queue(relayOutbox, "r-secret", "", "github.com/ada/secret")
	queue(relayOutbox, "r-open", open, "")
	t.Setenv(excludeEnv, secret+"\n"+plain)

	sent := map[string]string{}
	for _, outbox := range []string{localOutbox, relayOutbox} {
		if err := sendOutbox(dir, outbox, func(lines []byte) (int, error) {
			sent[outbox] += string(lines)
			return 200, nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	sessions := func(lines string) []string {
		var out []string
		for _, l := range strings.Split(strings.TrimSpace(lines), "\n") {
			var ev sources.JournalEvent
			json.Unmarshal([]byte(l), &ev)
			out = append(out, ev.Session)
		}
		return out
	}
	if got := sessions(sent[localOutbox]); fmt.Sprint(got) != "[l-near l-open]" {
		t.Errorf("local outbox sent %v, want [l-near l-open]", got)
	}
	if got := sessions(sent[relayOutbox]); fmt.Sprint(got) != "[r-open]" {
		t.Errorf("relay outbox sent %v, want [r-open]", got)
	}
	if hasFile(localOutbox) || hasFile(relayOutbox) {
		t.Error("excluded events stayed queued")
	}
}
