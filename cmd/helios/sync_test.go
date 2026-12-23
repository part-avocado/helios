package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/part-avocado/helios/internal/sources"
	"github.com/part-avocado/helios/internal/timeline"
)

func TestSyncKeyGoesOnlyToItsServer(t *testing.T) {
	t.Setenv("HELIOS_DATA_DIR", t.TempDir())
	t.Setenv("HELIOS_SERVER", "")
	t.Setenv("HELIOS_KEY", "")
	var got string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Authorization")
	}))
	defer ts.Close()

	// `helios sync -server ... -key ...` remembers both for later runs.
	srv, err := serverURL(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := syncKey("tdk_mine", srv); err != nil {
		t.Fatal(err)
	}
	srv, _ = serverURL("")
	key, _ := syncKey("", srv)
	if _, err := relayRequest(ts.Client(), "GET", srv+"/api/v1/whoami", key, nil, nil); err != nil || got != "Bearer tdk_mine" {
		t.Fatalf("a later sync sent Authorization %q (%v), want the remembered key", got, err)
	}

	t.Setenv("HELIOS_SERVER", "https://elsewhere.example")
	srv, _ = serverURL("")
	if key, _ := syncKey("", srv); srv != "https://elsewhere.example" || key != "" {
		t.Errorf("$HELIOS_SERVER: server %q got key %q, want none", srv, key)
	}
	t.Setenv("HELIOS_SERVER", "")
	srv, _ = serverURL("https://new.example")
	if key, _ := syncKey("", srv); key != "" {
		t.Errorf("after switching servers, the new one got the old key %q", key)
	}
}

// `sync -dry-run` prints what a sync would send and changes nothing: no
// request, no stamp, and no remembered server or key.
func TestSyncDryRunSendsNothing(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HELIOS_DATA_DIR", dir)
	t.Setenv("HELIOS_SERVER", "")
	t.Setenv("HELIOS_KEY", "")
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("dry run sent %s %s", r.Method, r.URL.Path)
	}))
	defer ts.Close()
	srv, _ := serverURL(ts.URL)
	syncKey("tdk_mine", srv)

	now := time.Now()
	stamp := filepath.Join(dir, "last-records")
	os.WriteFile(stamp, nil, 0o600)
	stampTime := now.Add(-3 * time.Hour)
	os.Chtimes(stamp, stampTime, stampTime)
	// One event after the stamp, which a sync sends, and one long before it, which it doesn't.
	sources.AppendJournal(dir, sources.JournalEvent{Time: now.Add(-time.Hour), Tool: "claude-code", Event: "UserPromptSubmit", Human: true, Session: "new-session"})
	sources.AppendJournal(dir, sources.JournalEvent{Time: now.Add(-48 * time.Hour), Tool: "claude-code", Event: "UserPromptSubmit", Human: true, Session: "old-session"})

	out, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = out
	empty := t.TempDir()
	runSync([]string{"-dry-run", "-server", "https://elsewhere.example", "-key", "tdk_other", "-claude-dir", empty, "-codex-dir", empty})
	os.Stdout = stdout
	out.Close()

	got, _ := os.ReadFile(out.Name())
	if !strings.Contains(string(got), "new-session") || strings.Contains(string(got), "old-session") || strings.Count(string(got), "\n") != 1 {
		t.Errorf("dry run printed %q, want only the event after the last sync", got)
	}
	if info, _ := os.Stat(stamp); !info.ModTime().Equal(stampTime) {
		t.Error("dry run moved the last-records stamp")
	}
	if s, _ := serverURL(""); s != srv {
		t.Errorf("dry run remembered server %q, want %q", s, srv)
	}
	if k, _ := syncKey("", srv); k != "tdk_mine" {
		t.Errorf("dry run remembered key %q", k)
	}
}

// A sync says when the site refused records as dated in its future, and
// warns when this computer's clock is off by enough to lose time.
func TestSyncWarnsAboutTheClock(t *testing.T) {
	cases := []struct {
		name  string
		skew  time.Duration // how far this computer's clock is ahead of the site's
		whoam bool          // whether the site answers whoami
		want  []string
		not   []string
	}{
		{"slow clock", -10 * time.Minute, true, []string{"10 minutes behind the site's", "rejected 2 records"}, []string{"ahead of the site's"}},
		{"fast clock", 7 * time.Minute, true, []string{"7 minutes ahead of the site's"}, []string{"behind the site's"}},
		{"right clock", 30 * time.Second, true, nil, []string{"Your clock"}},
		{"site without whoami", -10 * time.Minute, false, nil, []string{"Your clock"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("HELIOS_DATA_DIR", dir)
			t.Setenv("HELIOS_SERVER", "")
			t.Setenv("HELIOS_KEY", "")
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/v1/events":
					// The site measures the clock from when the batch says it was sent.
					if sent, err := time.Parse(time.RFC3339Nano, r.Header.Get("X-Helios-Sent-At")); err != nil || time.Since(sent).Abs() > time.Minute {
						t.Errorf("X-Helios-Sent-At was %q", r.Header.Get("X-Helios-Sent-At"))
					}
					// The computer's details, and nothing that names it.
					raw := r.Header.Get("X-Helios-Device")
					d, _ := url.ParseQuery(raw)
					if d.Get("os") != runtime.GOOS || d.Get("arch") != runtime.GOARCH || d.Get("cores") != strconv.Itoa(runtime.NumCPU()) {
						t.Errorf("X-Helios-Device was %q", raw)
					}
					if host, _ := os.Hostname(); len(host) > 3 && strings.Contains(strings.ToLower(raw), strings.ToLower(host)) {
						t.Errorf("X-Helios-Device %q holds the hostname %q", raw, host)
					}
					w.Write([]byte(`{"stored":0,"records":1,"dropped_future":2}`))
				case "/api/v1/whoami":
					if !c.whoam {
						http.NotFound(w, r)
						return
					}
					fmt.Fprintf(w, `{"name":"Ada","time":%q}`, time.Now().Add(-c.skew).Format(time.RFC3339Nano))
				default:
					w.Write([]byte("{}"))
				}
			}))
			defer ts.Close()
			sources.AppendJournal(dir, sources.JournalEvent{Time: time.Now().Add(-time.Minute), Tool: "claude-code", Event: "UserPromptSubmit", Human: true, Session: "s"})

			out, err := os.Create(filepath.Join(t.TempDir(), "out"))
			if err != nil {
				t.Fatal(err)
			}
			stdout := os.Stdout
			os.Stdout = out
			empty := t.TempDir()
			runSync([]string{"-server", ts.URL, "-key", "tdk_k", "-claude-dir", empty, "-codex-dir", empty})
			os.Stdout = stdout
			out.Close()
			got, _ := os.ReadFile(out.Name())
			for _, w := range c.want {
				if !strings.Contains(string(got), w) {
					t.Errorf("sync printed %q, want %q in it", got, w)
				}
			}
			for _, n := range c.not {
				if strings.Contains(string(got), n) {
					t.Errorf("sync printed %q, want no %q", got, n)
				}
			}
		})
	}
}

func TestSyncQueued(t *testing.T) {
	dir := t.TempDir()
	lock, note := filepath.Join(dir, "sync.lock"), filepath.Join(dir, "sync-wanted")
	runs := 0
	// A turn ends while the first sync runs: it goes once more, then stops.
	err := syncQueued(dir, func() error {
		if runs++; runs == 1 {
			if _, err := os.Stat(lock); err != nil {
				t.Error("no lock was held while syncing")
			}
			os.WriteFile(note, nil, 0o600)
			ended := time.Now().Add(20 * time.Millisecond)
			os.Chtimes(note, ended, ended)
			time.Sleep(40 * time.Millisecond)
		}
		return nil
	})
	if err != nil || runs != 2 {
		t.Errorf("a turn ended during a sync: %d runs and err %v, want 2 and none", runs, err)
	}
	// With the note older than the sync, one run is enough.
	if runs = 0; syncQueued(dir, func() error { runs++; return nil }) != nil || runs != 1 {
		t.Errorf("nothing ended during the sync: %d runs, want 1", runs)
	}

	// While another sync holds the lock, this one leaves it to that one, and
	// says so, so it doesn't clear that sync's kept error.
	os.WriteFile(lock, nil, 0o600)
	if runs = 0; !errors.Is(syncQueued(dir, func() error { runs++; return nil }), errSyncBusy) || runs != 0 {
		t.Errorf("another sync was running: %d runs, want none", runs)
	}
	// A lock left by a sync that died is taken over.
	long := time.Now().Add(-2 * syncLockStale)
	os.Chtimes(lock, long, long)
	failed := errors.New("no network")
	if err := syncQueued(dir, func() error { runs++; return failed }); err != failed || runs != 1 {
		t.Errorf("a stale lock: %d runs and err %v, want 1 and the sync's error", runs, err)
	}
	if _, err := os.Stat(lock); err == nil {
		t.Error("a failed sync left its lock behind")
	}
}

// `sync --force` sends records from before the last sync too, asks the site
// to replace what it has, and says when a site from before forced syncs
// only added the missing ones.
func TestSyncForceSendsEverythingAgain(t *testing.T) {
	for _, c := range []struct{ name, reply, want string }{
		{"site that replaces", `{"records":1,"replaced":1}`, "1 new, 1 replaced"},
		{"older site", `{"records":1}`, "can't replace records yet"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("HELIOS_DATA_DIR", dir)
			t.Setenv("HELIOS_SERVER", "")
			t.Setenv("HELIOS_KEY", "")
			var sent, forced string
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/v1/events" {
					b, _ := io.ReadAll(r.Body)
					sent += string(b)
					forced = r.Header.Get("X-Helios-Force")
					w.Write([]byte(c.reply))
					return
				}
				http.NotFound(w, r)
			}))
			defer ts.Close()
			now := time.Now()
			stamp := filepath.Join(dir, "last-records")
			os.WriteFile(stamp, nil, 0o600)
			os.Chtimes(stamp, now.Add(-3*time.Hour), now.Add(-3*time.Hour))
			sources.AppendJournal(dir, sources.JournalEvent{Time: now.Add(-time.Hour), Tool: "claude-code", Event: "UserPromptSubmit", Human: true, Session: "new-session"})
			sources.AppendJournal(dir, sources.JournalEvent{Time: now.Add(-48 * time.Hour), Tool: "claude-code", Event: "UserPromptSubmit", Human: true, Session: "old-session"})

			out, err := os.Create(filepath.Join(t.TempDir(), "out"))
			if err != nil {
				t.Fatal(err)
			}
			stdout := os.Stdout
			os.Stdout = out
			empty := t.TempDir()
			runSync([]string{"--force", "-server", ts.URL, "-key", "tdk_k", "-claude-dir", empty, "-codex-dir", empty})
			os.Stdout = stdout
			out.Close()
			got, _ := os.ReadFile(out.Name())
			if !strings.Contains(sent, "new-session") || !strings.Contains(sent, "old-session") || forced != "1" {
				t.Errorf("forced sync sent %q with X-Helios-Force %q, want both sessions, forced", sent, forced)
			}
			if !strings.Contains(string(got), c.want) {
				t.Errorf("sync printed %q, want %q in it", got, c.want)
			}
		})
	}
}

func TestDue(t *testing.T) {
	stamp := filepath.Join(t.TempDir(), "last-sync")
	if !due(stamp, time.Hour) {
		t.Fatal("the first run was not due")
	}
	if due(stamp, time.Hour) {
		t.Error("a run right after another was due")
	}
	if !due(stamp, 0) {
		t.Error("a run was not due once enough time had passed")
	}
}

// Two background syncs that start at once don't both find the check due,
// which would run two updates over the same files.
func TestDueOnce(t *testing.T) {
	// Many rounds, since one round without the lock can still come out right.
	for round := range 20 {
		stamp := filepath.Join(t.TempDir(), "update-checked")
		var wg sync.WaitGroup
		var got atomic.Int32
		for range 50 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if due(stamp, time.Hour) {
					got.Add(1)
				}
			}()
		}
		wg.Wait()
		if n := got.Load(); n != 1 {
			t.Fatalf("round %d: %d of 50 at once found it due, want 1", round, n)
		}
	}
	// A lock dated in the future, left when the clock was set back, is stale too.
	stamp := filepath.Join(t.TempDir(), "update-checked")
	os.WriteFile(stamp+".lock", nil, 0o600)
	future := time.Now().Add(time.Hour)
	os.Chtimes(stamp+".lock", future, future)
	if !due(stamp, time.Hour) {
		t.Error("a lock from the future kept the check from ever running")
	}
	// One a few seconds ahead, such as from a clock that just stepped back, is someone's live lock.
	os.Remove(stamp)
	os.WriteFile(stamp+".lock", nil, 0o600)
	soon := time.Now().Add(5 * time.Second)
	os.Chtimes(stamp+".lock", soon, soon)
	if due(stamp, time.Hour) {
		t.Error("a lock a few seconds ahead was taken as stale")
	}
}

// A project in HELIOS_EXCLUDE_PROJECTS leaves no trace: its hooks, also in a
// subfolder or a git worktree of it and through the relay, record nothing,
// and the timeline and sync leave out what its logs and the journal already
// held. A folder whose name only starts with its name is still counted. With
// HELIOS_DEVICE_DETAILS=0, sync's computer details name only the system.
func TestExcludedProjectsAreNeitherKeptNorSent(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	old := spawn
	spawn = func(string, ...string) {}
	t.Cleanup(func() { spawn = old })
	root, _ := filepath.EvalSymlinks(t.TempDir())
	home, data, claude, empty := filepath.Join(root, "home"), filepath.Join(root, "data"), filepath.Join(root, "claude"), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("HELIOS_DATA_DIR", data)
	t.Setenv("HELIOS_SERVER", "")
	t.Setenv("HELIOS_KEY", "")
	t.Setenv("CLAUDE_CONFIG_DIR", claude)
	secret := filepath.Join(home, "code", "secret")
	sub, notes, open := filepath.Join(secret, "pkg"), filepath.Join(home, "code", "secret-notes"), filepath.Join(home, "code", "open")
	tree := filepath.Join(root, "trees", "secret-fix")
	for _, d := range []string{sub, notes, open, data} {
		os.MkdirAll(d, 0o700)
	}
	for _, args := range [][]string{{"init", "-q"}, {"-c", "user.name=a", "-c", "user.email=a@example.com", "commit", "-q", "--allow-empty", "-m", "x"}, {"worktree", "add", "-q", tree}} {
		if out, err := exec.Command("git", append([]string{"-C", secret}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	// Spaces, a blank line, a Windows line end, and a relative path, which is ignored.
	t.Setenv(excludeEnv, "code/open\n\n  ~/code/secret  \r\n")

	capture := func(f func()) (stdout, stderr string) {
		t.Helper()
		o, _ := os.Create(filepath.Join(t.TempDir(), "out"))
		e, _ := os.Create(filepath.Join(t.TempDir(), "err"))
		oldOut, oldErr := os.Stdout, os.Stderr
		os.Stdout, os.Stderr = o, e
		f()
		os.Stdout, os.Stderr = oldOut, oldErr
		o.Close()
		e.Close()
		bo, _ := os.ReadFile(o.Name())
		be, _ := os.ReadFile(e.Name())
		return string(bo), string(be)
	}
	hook := func(cwd, session string, flags ...string) string {
		payload := `{"session_id":"` + session + `","hook_event_name":"UserPromptSubmit","cwd":` + mustJSON(cwd) + `,"prompt":"fix the parser"}`
		out, _ := capture(func() { runHookFrom(append([]string{"claude-code"}, flags...), strings.NewReader(payload)) })
		return out
	}
	hook(sub, "s-sub")
	hook(tree, "s-tree")
	hook(secret, "s-relay", "-relay")
	hook(notes, "s-notes")
	hook(open, "s-open")
	var journaled []string
	for _, ev := range sources.ReadJournalEvents(data, time.Time{}) {
		journaled = append(journaled, ev.Session)
	}
	if fmt.Sprint(journaled) != "[s-notes s-open]" {
		t.Errorf("hooks journaled %v, want only s-notes and s-open", journaled)
	}
	if hasFile(relayOutbox) {
		t.Error("a relayed hook in an excluded project queued its event")
	}
	if out := hook(sub, "s-check", "-check"); !strings.Contains(out, "HELIOS_EXCLUDE_PROJECTS") {
		t.Errorf("hook -check printed %q, want it to say the folder is excluded", out)
	}

	// What was kept before the project was excluded: a hook's event and transcripts.
	now := time.Now().UTC()
	sources.AppendJournal(data, sources.JournalEvent{Time: now.Add(-time.Hour), Tool: "claude-code", Event: "UserPromptSubmit", Human: true, Session: "old-secret", Cwd: sub})
	transcript := func(session, cwd string) {
		dir := filepath.Join(claude, "projects", session)
		os.MkdirAll(dir, 0o700)
		line := `{"type":"user","timestamp":"` + now.Add(-time.Hour).Format(time.RFC3339Nano) + `","sessionId":"` + session + `","cwd":` + mustJSON(cwd) + `,"origin":{"kind":"human"},"message":{"role":"user","content":"fix the parser"}}` + "\n"
		os.WriteFile(filepath.Join(dir, session+".jsonl"), []byte(line), 0o600)
	}
	transcript("t-secret", secret)
	transcript("t-tree", tree)
	transcript("t-open", open)
	sent := []string{"s-notes", "s-open", "t-open"}
	kept := []string{"s-sub", "s-tree", "s-relay", "s-check", "old-secret", "t-secret", "t-tree"}

	raws, _ := loadAll(claude, empty)
	_, sessions := buildReport(raws, now.Add(-24*time.Hour), timeline.DefaultRules)
	var counted []string
	for _, s := range sessions {
		counted = append(counted, s.ID)
	}
	slices.Sort(counted)
	if fmt.Sprint(counted) != fmt.Sprint(sent) {
		t.Errorf("the timeline counted %v, want %v", counted, sent)
	}

	t.Setenv(deviceDetailsEnv, "0")
	records, summary := capture(func() { runSync([]string{"-dry-run", "-claude-dir", claude, "-codex-dir", empty}) })
	for _, s := range sent {
		if !strings.Contains(records, `"`+s+`"`) {
			t.Errorf("dry run left out %s:\n%s", s, records)
		}
	}
	for _, s := range kept {
		if strings.Contains(records, `"`+s+`"`) {
			t.Errorf("dry run would send excluded %s:\n%s", s, records)
		}
	}
	if !strings.Contains(summary, "os="+runtime.GOOS) || strings.Contains(summary, "arch=") || strings.Contains(summary, "cpu=") || strings.Contains(summary, "cores=") || strings.Contains(summary, "memory_gb=") {
		t.Errorf("with %s=0 the dry run would send %q, want only the system", deviceDetailsEnv, summary)
	}
	t.Setenv(deviceDetailsEnv, "")
	if _, summary := capture(func() { runSync([]string{"-dry-run", "-claude-dir", claude, "-codex-dir", empty}) }); !strings.Contains(summary, "cores=") {
		t.Errorf("by default the dry run would send %q, want the hardware details too", summary)
	}
}

// An excluded folder matches through symlinks either way: listed by a link,
// it matches the real folder a tool names, and listed as itself, it matches
// a link to it that a tool names. A link to a folder that isn't excluded
// still counts.
func TestExcludeFollowsSymlinks(t *testing.T) {
	root, _ := filepath.EvalSymlinks(t.TempDir())
	real, open := filepath.Join(root, "real", "secret"), filepath.Join(root, "real", "open")
	os.MkdirAll(filepath.Join(real, "pkg"), 0o700)
	os.MkdirAll(open, 0o700)
	link, openLink := filepath.Join(root, "link"), filepath.Join(root, "open-link")
	if err := os.Symlink(real, link); err != nil {
		t.Skip("can't make symlinks here:", err)
	}
	os.Symlink(open, openLink)
	for _, c := range []struct{ listed, named string }{
		{link, filepath.Join(real, "pkg")},
		{real, filepath.Join(link, "pkg")},
		{real, link},
	} {
		t.Setenv(excludeEnv, c.listed)
		if !projectFilter()(c.named) {
			t.Errorf("with %s excluded, %s still counts", c.listed, c.named)
		}
		if projectFilter()(openLink) {
			t.Errorf("with %s excluded, %s, a link to another folder, was skipped", c.listed, openLink)
		}
	}
}
