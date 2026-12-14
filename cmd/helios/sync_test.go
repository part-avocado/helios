package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/part-avocado/helios/internal/sources"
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
