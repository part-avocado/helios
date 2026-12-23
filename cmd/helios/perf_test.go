//go:build perf

// The performance check builds helios and measures what tracking costs the
// computer it runs on (HEL-10): how long a hook keeps a coding tool waiting,
// and the time, CPU, peak memory, and disk a sync takes, the first time and
// afterwards. It runs on synthetic data made from a fixed seed in a
// throwaway folder: a year of Claude Code transcripts and hook journal, and a
// large git repository, against a fake site on this machine. It also runs the
// hooks with no network and with the data folder unwritable, where they must
// still return at once and print nothing.
//
//	go test -tags perf -run Perf -v ./cmd/helios
//
// HELIOS_PERF_PROFILE picks the data's size: ci (the default) or full.
// HELIOS_PERF_OUT names a file for the metrics, as JSON. HELIOS_PERF_HOOK_MS,
// HELIOS_PERF_HOOK_MB, and HELIOS_PERF_SYNC_MB change the budgets the check
// fails on.
package main

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/part-avocado/helios/internal/sources"
)

// perfProfile is the size of the synthetic data and how often each
// measurement is repeated.
type perfProfile struct {
	Name           string `json:"name"`
	Seed           uint64 `json:"seed"`
	Days           int    `json:"days"`
	SessionsPerDay int    `json:"sessions_per_day"`
	TurnsPerSess   int    `json:"turns_per_session"`
	RepoFiles      int    `json:"repo_files"`
	RepoCommits    int    `json:"repo_commits"`
	HookRuns       int    `json:"hook_runs"`
	SyncRuns       int    `json:"sync_runs"`
	Warmup         int    `json:"warmup_runs"`
}

var perfProfiles = map[string]perfProfile{
	"ci":   {Name: "ci", Seed: 10, Days: 365, SessionsPerDay: 1, TurnsPerSess: 6, RepoFiles: 1500, RepoCommits: 300, HookRuns: 30, SyncRuns: 3, Warmup: 3},
	"full": {Name: "full", Seed: 10, Days: 365, SessionsPerDay: 4, TurnsPerSess: 15, RepoFiles: 20000, RepoCommits: 3000, HookRuns: 100, SyncRuns: 3, Warmup: 5},
}

// The budgets the check fails on. The hook's time is the provisional 100 ms
// routine budget HEL-10 names, at the 95th percentile.
const (
	defaultHookMS = 100
	defaultHookMB = 64
	defaultSyncMB = 512
)

// perfStats summarises one measure over a scenario's runs.
type perfStats struct {
	Median float64 `json:"median"`
	P95    float64 `json:"p95"`
	Max    float64 `json:"max"`
}

type perfScenario struct {
	Name         string    `json:"name"`
	Command      string    `json:"command"`
	Runs         int       `json:"runs"`
	Warmup       int       `json:"warmup_runs"`
	Failed       int       `json:"nonzero_exits"`
	Stdout       int       `json:"runs_with_stdout"`
	Stderr       int       `json:"runs_with_stderr"`
	WallMS       perfStats `json:"wall_ms"`
	CPUMS        perfStats `json:"cpu_ms"`
	PeakRSS      perfStats `json:"peak_rss_bytes"`
	IORead       perfStats `json:"io_read_bytes"`
	IOWrite      perfStats `json:"io_write_bytes"`
	IOSource     string    `json:"io_source"`
	DataDirBytes int64     `json:"data_dir_bytes_after"`
}

type perfCheck struct {
	Name  string  `json:"name"`
	OK    bool    `json:"ok"`
	Value float64 `json:"value"`
	Limit float64 `json:"limit"`
}

type perfReport struct {
	Schema    string         `json:"schema"`
	Generated time.Time      `json:"generated_at"`
	Anchor    time.Time      `json:"data_anchor"`
	Go        string         `json:"go_version"`
	Machine   map[string]any `json:"machine"`
	Synthetic bool           `json:"synthetic_data"`
	Profile   perfProfile    `json:"profile"`
	Inputs    map[string]any `json:"inputs"`
	// RSSFloor is the least peak a run can report, where the probe starts
	// each run from a launcher (perf_unix_test.go); 0 where it doesn't.
	RSSFloor  int64          `json:"peak_rss_floor_bytes"`
	Scenarios []perfScenario `json:"scenarios"`
	Checks    []perfCheck    `json:"checks"`
}

// perfSample is one run of helios.
type perfSample struct {
	wall, cpu        time.Duration
	rss, read, write int64
	exit             int
	stdout, stderr   []byte
}

// perfRun runs cmd and measures it. The probe (perf_unix_test.go,
// perf_windows_test.go) reads what the system counted for the process.
func perfRun(t *testing.T, cmd *exec.Cmd) perfSample {
	t.Helper()
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	probe := newProbe(t, cmd)
	start := time.Now()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	probe.started(cmd.Process)
	cmd.Wait()
	s := perfSample{wall: time.Since(start), cpu: cmd.ProcessState.UserTime() + cmd.ProcessState.SystemTime(),
		exit: cmd.ProcessState.ExitCode(), stdout: out.Bytes(), stderr: errOut.Bytes()}
	probe.finish(&s)
	return s
}

func perfStatsOf(v []float64) perfStats {
	if len(v) == 0 {
		return perfStats{}
	}
	s := slices.Sorted(slices.Values(v))
	rank := func(p float64) float64 { // nearest rank
		i := int(p*float64(len(s))+0.999999) - 1
		return s[max(0, min(i, len(s)-1))]
	}
	return perfStats{Median: rank(0.5), P95: rank(0.95), Max: s[len(s)-1]}
}

func summarise(name, command string, warmup int, samples []perfSample, dataDir string) perfScenario {
	sc := perfScenario{Name: name, Command: command, Runs: len(samples), Warmup: warmup, IOSource: probeIOSource}
	var wall, cpu, rss, rd, wr []float64
	for _, s := range samples {
		wall = append(wall, float64(s.wall.Microseconds())/1000)
		cpu = append(cpu, float64(s.cpu.Microseconds())/1000)
		rss = append(rss, float64(s.rss))
		rd = append(rd, float64(s.read))
		wr = append(wr, float64(s.write))
		if s.exit != 0 {
			sc.Failed++
		}
		if len(s.stdout) > 0 {
			sc.Stdout++
		}
		if len(s.stderr) > 0 {
			sc.Stderr++
		}
	}
	sc.WallMS, sc.CPUMS, sc.PeakRSS, sc.IORead, sc.IOWrite = perfStatsOf(wall), perfStatsOf(cpu), perfStatsOf(rss), perfStatsOf(rd), perfStatsOf(wr)
	sc.DataDirBytes = dirBytes(dataDir)
	return sc
}

func dirBytes(dir string) int64 {
	var n int64
	filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if info, err := d.Info(); err == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n
}

func envNumber(t *testing.T, name string, def float64) float64 {
	s := os.Getenv(name)
	if s == "" {
		return def
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		t.Fatalf("%s=%q is not a number", name, s)
	}
	return v
}

func TestPerf(t *testing.T) {
	name := cmp.Or(os.Getenv("HELIOS_PERF_PROFILE"), "ci")
	prof, ok := perfProfiles[name]
	if !ok {
		t.Fatalf("HELIOS_PERF_PROFILE=%q: want ci or full", name)
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(root, "bin", "helios")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", exe, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	floor := prepareProbe(t, root)

	// The fake site answers at once and keeps no bodies: it measures helios, not the network.
	var received atomic.Int64
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/api/v1/events":
			n := bytes.Count(b, []byte("\n"))
			received.Add(int64(n))
			fmt.Fprintf(w, `{"records":%d}`, n)
		case "/api/v1/whoami":
			fmt.Fprintf(w, `{"name":"Perf","handle":"perf","time":%q}`, time.Now().Format(time.RFC3339Nano))
		default:
			w.Write([]byte("{}"))
		}
	}))
	defer site.Close()
	// No network: a site whose port refuses every connection.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	offline := "http://" + l.Addr().String()
	l.Close()

	home := filepath.Join(root, "home")
	claude := filepath.Join(home, ".claude")
	repo := filepath.Join(home, "code", "large")
	seed := filepath.Join(root, "seed-data")
	for _, d := range []string{claude, repo, seed} {
		os.MkdirAll(d, 0o700)
	}
	gitConfig := filepath.Join(root, "gitconfig")
	os.WriteFile(gitConfig, nil, 0o600)
	base := append(os.Environ(),
		"HOME="+home, "USERPROFILE="+home,
		"LOCALAPPDATA="+filepath.Join(home, "AppData", "Local"), "APPDATA="+filepath.Join(home, "AppData", "Roaming"),
		"XDG_CONFIG_HOME="+filepath.Join(home, ".config"), "XDG_DATA_HOME="+filepath.Join(home, ".local", "share"),
		"CLAUDE_CONFIG_DIR="+claude, "CODEX_HOME="+filepath.Join(home, ".codex"), "FX_HOME="+filepath.Join(home, ".fx"),
		"GIT_CONFIG_GLOBAL="+gitConfig, "GIT_CONFIG_NOSYSTEM=1",
		"HELIOS_SERVER=", "HELIOS_KEY=", "HELIOS_CLOUD=", "CLAUDE_CODE_REMOTE=", "CODESPACES=",
	)
	envWith := func(data, server string) []string {
		env := append(slices.Clone(base), "HELIOS_DATA_DIR="+data)
		if server != "" {
			env = append(env, "HELIOS_SERVER="+server, "HELIOS_KEY=tdk_perf")
		}
		return env
	}

	anchor := time.Now().UTC().Truncate(24 * time.Hour)
	inputs := makeRepo(t, repo, prof, anchor, base)
	for k, v := range makeLogs(t, claude, seed, repo, prof, anchor) {
		inputs[k] = v
	}

	command := func(env []string, stdin []byte, args ...string) *exec.Cmd {
		cmd := exec.Command(exe, args...)
		cmd.Env, cmd.Dir = env, repo
		cmd.Stdin = bytes.NewReader(stdin)
		return cmd
	}
	// settle waits for the relay and sync a hook or sync started in the
	// background to finish, so each run starts from a quiet machine.
	settle := func(data string) {
		time.Sleep(150 * time.Millisecond)
		quiet := 0
		for deadline := time.Now().Add(60 * time.Second); quiet < 3 && time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
			if _, e1 := os.Stat(filepath.Join(data, "sync.lock")); e1 == nil {
				quiet = 0
			} else if _, e2 := os.Stat(filepath.Join(data, relayLock)); e2 == nil {
				quiet = 0
			} else {
				quiet++
			}
		}
	}
	var report perfReport
	measure := func(name, label string, runs, warmup int, data *string, cmd func(i int) *exec.Cmd) perfScenario {
		var samples []perfSample
		for i := 0; i < warmup+runs; i++ {
			s := perfRun(t, cmd(i))
			settle(*data)
			if i >= warmup {
				samples = append(samples, s)
			}
		}
		sc := summarise(name, label, warmup, samples, *data)
		report.Scenarios = append(report.Scenarios, sc)
		return sc
	}
	turn := func(i int, session string) []byte {
		ev := map[string]string{"session_id": session, "cwd": repo, "transcript_path": filepath.Join(claude, "projects", "perf", session+".jsonl")}
		if i%2 == 0 {
			ev["hook_event_name"], ev["prompt"] = "UserPromptSubmit", prompt(rand.New(rand.NewPCG(prof.Seed, uint64(i))))
		} else {
			ev["hook_event_name"] = "Stop"
		}
		b, _ := json.Marshal(ev)
		return b
	}
	hookRuns := func(name, data, server string) perfScenario {
		session := "perf-" + name
		return measure(name, "hook claude-code", prof.HookRuns, prof.Warmup, &data, func(i int) *exec.Cmd {
			return command(envWith(data, server), turn(i, session), "hook", "claude-code")
		})
	}
	copyDir := func(dst string) string {
		os.RemoveAll(dst)
		if err := os.CopyFS(dst, os.DirFS(seed)); err != nil {
			t.Fatal(err)
		}
		return dst
	}

	// The first sync: every run starts from the year of journal alone, as on
	// a computer that just signed in, so it sends the whole year.
	var firstData string
	firstSync := measure("sync_first", "sync -quiet -background", prof.SyncRuns, 0, &firstData, func(i int) *exec.Cmd {
		firstData = copyDir(filepath.Join(root, fmt.Sprintf("data-first-%d", i)))
		return command(envWith(firstData, site.URL), nil, "sync", "-quiet", "-background")
	})
	if firstSync.Failed > 0 {
		t.Errorf("the first sync failed %d times", firstSync.Failed)
	}
	if received.Load() == 0 {
		t.Error("the first sync sent the site no records")
	}
	data := firstData
	syncSteady := measure("sync_steady", "sync -quiet -background", prof.SyncRuns, 0, &data, func(int) *exec.Cmd {
		return command(envWith(data, site.URL), nil, "sync", "-quiet", "-background")
	})
	if syncSteady.Failed > 0 {
		t.Errorf("a later sync failed %d times", syncSteady.Failed)
	}

	// Hooks with a site, as for a person signed in: each starts a relay, and
	// each turn's end a sync, in the background.
	routine := hookRuns("hook_steady", data, site.URL)
	// Hooks for a person not signed in: the journal only.
	local := hookRuns("hook_local", copyDir(filepath.Join(root, "data-local")), "")
	// No network: the site refuses every connection. The hooks record the
	// turns and leave them for later.
	offData := copyDir(filepath.Join(root, "data-offline"))
	off := hookRuns("hook_offline", offData, offline)
	want := (prof.HookRuns + prof.Warmup + 1) / 2
	if n := journalCount(offData, "perf-hook_offline"); n < want {
		t.Errorf("with no network, the journal holds %d of the session's prompts, want %d", n, want)
	}
	offSync := measure("sync_offline", "sync -quiet -background", 1, 0, &offData, func(int) *exec.Cmd {
		return command(envWith(offData, offline), nil, "sync", "-quiet", "-background")
	})
	if offSync.Failed == 0 {
		t.Error("a sync with no network reported success")
	}
	// Tracking fails: the data folder is a file, so nothing can be written.
	// The tool must not notice: the hook exits 0 and prints nothing.
	broken := filepath.Join(root, "not-a-folder")
	os.WriteFile(broken, []byte("x"), 0o600)
	fail := hookRuns("hook_tracking_broken", broken, site.URL)
	if fail.Failed > 0 || fail.Stdout > 0 {
		t.Errorf("with tracking broken, %d hooks exited non-zero and %d printed to stdout; want none", fail.Failed, fail.Stdout)
	}
	for _, sc := range []perfScenario{routine, local, off} {
		if sc.Failed > 0 || sc.Stdout > 0 {
			t.Errorf("%s: %d hooks exited non-zero and %d printed to stdout; want none", sc.Name, sc.Failed, sc.Stdout)
		}
	}

	hookMS := envNumber(t, "HELIOS_PERF_HOOK_MS", defaultHookMS)
	hookMB := envNumber(t, "HELIOS_PERF_HOOK_MB", defaultHookMB)
	syncMB := envNumber(t, "HELIOS_PERF_SYNC_MB", defaultSyncMB)
	check := func(name string, value, limit float64) {
		report.Checks = append(report.Checks, perfCheck{Name: name, OK: value <= limit, Value: value, Limit: limit})
		if value > limit {
			t.Errorf("%s: %.1f is over the budget of %.1f", name, value, limit)
		}
	}
	for _, sc := range []perfScenario{routine, local, off, fail} {
		check(sc.Name+".wall_ms.p95", sc.WallMS.P95, hookMS)
		if probeHasRSS {
			check(sc.Name+".peak_rss_mb.max", sc.PeakRSS.Max/(1<<20), hookMB)
		}
	}
	if probeHasRSS {
		for _, sc := range []perfScenario{firstSync, syncSteady} {
			check(sc.Name+".peak_rss_mb.max", sc.PeakRSS.Max/(1<<20), syncMB)
		}
	}

	d := thisDevice()
	report.Schema, report.Generated, report.Anchor, report.Go = "helios-perf/1", time.Now().UTC(), anchor, runtime.Version()
	report.Machine = map[string]any{"os": d.OS, "os_version": d.OSVersion, "arch": d.Arch, "cpu": d.CPU, "cores": d.Cores, "memory_gb": d.MemoryGB}
	report.Synthetic, report.Profile, report.Inputs, report.RSSFloor = true, prof, inputs, floor
	inputs["site_records_received"] = received.Load()
	out, _ := json.MarshalIndent(report, "", "  ")
	if path := os.Getenv("HELIOS_PERF_OUT"); path != "" {
		if err := os.WriteFile(path, append(out, '\n'), 0o644); err != nil {
			t.Error(err)
		}
	}
	t.Logf("metrics:\n%s", out)
}

// journalCount counts a session's prompts in the journal at data.
func journalCount(data, session string) int {
	n := 0
	files, _ := filepath.Glob(filepath.Join(data, "events-*.jsonl"))
	for _, f := range files {
		b, _ := os.ReadFile(f)
		for _, line := range bytes.Split(b, []byte("\n")) {
			var ev sources.JournalEvent
			if json.Unmarshal(line, &ev) == nil && ev.Session == session && ev.Human {
				n++
			}
		}
	}
	return n
}

// perfWords are dictionary words, so a synthetic prompt is judged like a
// person's.
var perfWords = strings.Fields(`add fix test parser module explain change refactor function error handle
update the build cache server client request response file folder config option value check review
rename move split merge branch commit release version log message timeout retry limit memory speed
page table column index query result report chart window button screen layout style color`)

func prompt(r *rand.Rand) string {
	n := 6 + r.IntN(14)
	w := make([]string, n)
	for i := range w {
		w[i] = perfWords[r.IntN(len(perfWords))]
	}
	return strings.Join(w, " ")
}

// makeLogs writes a year of Claude Code sessions in repo, ending at anchor,
// and the hook journal those sessions' hooks would have written to seed.
func makeLogs(t *testing.T, claude, seed, repo string, p perfProfile, anchor time.Time) map[string]any {
	t.Helper()
	r := rand.New(rand.NewPCG(p.Seed, 1))
	dir := filepath.Join(claude, "projects", "perf")
	os.MkdirAll(dir, 0o700)
	months := map[string]*bytes.Buffer{}
	var transcriptBytes, journalEvents int64
	files := 0
	jr := func(ev sources.JournalEvent) {
		b, _ := json.Marshal(ev)
		k := ev.Time.Format("2006-01")
		if months[k] == nil {
			months[k] = &bytes.Buffer{}
		}
		months[k].Write(append(b, '\n'))
		journalEvents++
	}
	line := func(w *bufio.Writer, v map[string]any) {
		b, _ := json.Marshal(v)
		w.Write(append(b, '\n'))
	}
	for day := p.Days; day >= 1; day-- {
		for s := 0; s < p.SessionsPerDay; s++ {
			session := fmt.Sprintf("synthetic-%03d-%d", day, s)
			at := anchor.AddDate(0, 0, -day).Add(time.Duration(9+2*s) * time.Hour).Add(time.Duration(r.IntN(60)) * time.Minute)
			f, err := os.Create(filepath.Join(dir, session+".jsonl"))
			if err != nil {
				t.Fatal(err)
			}
			w := bufio.NewWriter(f)
			ts := func() string { return at.Format("2006-01-02T15:04:05.000Z") }
			for turn := 0; turn < p.TurnsPerSess; turn++ {
				text := prompt(r)
				line(w, map[string]any{"type": "user", "timestamp": ts(), "cwd": repo, "sessionId": session, "uuid": fmt.Sprintf("%s-u%d", session, turn),
					"origin": map[string]string{"kind": "human"}, "message": map[string]any{"role": "user", "content": text}})
				jr(sources.JournalEvent{Time: at, Tool: "claude-code", Event: "UserPromptSubmit", Human: true, Session: session, Cwd: repo, Judged: 1, Real: 1})
				for step := 0; step < 3+r.IntN(5); step++ {
					at = at.Add(time.Duration(5+r.IntN(40)) * time.Second)
					old := strings.Repeat("old line\n", 1+r.IntN(4))
					line(w, map[string]any{"type": "assistant", "timestamp": ts(), "cwd": repo, "sessionId": session, "requestId": fmt.Sprintf("%s-r%d-%d", session, turn, step),
						"message": map[string]any{"id": fmt.Sprintf("%s-m%d-%d", session, turn, step), "role": "assistant",
							"content": []map[string]any{{"type": "tool_use", "id": fmt.Sprintf("tu%d", step), "name": "Edit",
								"input": map[string]string{"file_path": filepath.Join(repo, "pkg", "file.go"), "old_string": old, "new_string": old + "new line\n"}}},
							"usage": map[string]int{"input_tokens": 200 + r.IntN(4000), "output_tokens": 20 + r.IntN(800), "cache_read_input_tokens": r.IntN(30000)}}})
					line(w, map[string]any{"type": "user", "timestamp": ts(), "cwd": repo, "sessionId": session,
						"message": map[string]any{"role": "user", "content": []map[string]any{{"type": "tool_result", "tool_use_id": fmt.Sprintf("tu%d", step), "content": "ok"}}}})
				}
				at = at.Add(time.Duration(2+r.IntN(20)) * time.Second)
				jr(sources.JournalEvent{Time: at, Tool: "claude-code", Event: "Stop", Session: session, Cwd: repo})
				at = at.Add(time.Duration(30+r.IntN(600)) * time.Second)
			}
			w.Flush()
			if info, err := f.Stat(); err == nil {
				transcriptBytes += info.Size()
			}
			f.Close()
			files++
		}
	}
	var journalBytes int64
	for k, b := range months {
		journalBytes += int64(b.Len())
		if err := os.WriteFile(filepath.Join(seed, "events-"+k+".jsonl"), b.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return map[string]any{"transcript_files": files, "transcript_bytes": transcriptBytes, "journal_events": journalEvents, "journal_bytes": journalBytes}
}

// makeRepo makes a git repository at dir with a GitHub remote, p.RepoFiles
// source files, and p.RepoCommits commits by its configured author over the
// year before anchor, with git fast-import.
func makeRepo(t *testing.T, dir string, p perfProfile, anchor time.Time, env []string) map[string]any {
	t.Helper()
	git := func(stdin io.Reader, args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir, cmd.Env, cmd.Stdin = dir, env, stdin
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git(nil, "init", "-q", "-b", "main")
	git(nil, "config", "user.email", "synthetic@example.com")
	git(nil, "config", "user.name", "Synthetic")
	git(nil, "remote", "add", "origin", "https://github.com/synthetic/large.git")
	r := rand.New(rand.NewPCG(p.Seed, 2))
	path := func(i int) string { return fmt.Sprintf("pkg%02d/sub%02d/file%05d.go", i%37, i%11, i) }
	source := func(i, rev int) string {
		var b strings.Builder
		fmt.Fprintf(&b, "package pkg%02d\n\n", i%37)
		for f := 0; f < 20; f++ {
			fmt.Fprintf(&b, "// %s %s %s\nfunc %s%s%d_%d(%s int) int { return %s * %d }\n\n",
				perfWords[r.IntN(len(perfWords))], perfWords[r.IntN(len(perfWords))], perfWords[r.IntN(len(perfWords))],
				perfWords[r.IntN(len(perfWords))], strings.ToUpper(perfWords[r.IntN(len(perfWords))][:1]), i, f,
				perfWords[r.IntN(len(perfWords))], perfWords[r.IntN(len(perfWords))], rev+f)
		}
		return b.String()
	}
	var stream bytes.Buffer
	var repoBytes int64
	data := func(s string) { fmt.Fprintf(&stream, "data %d\n%s\n", len(s), s) }
	start := anchor.AddDate(0, 0, -p.Days)
	commit := func(at time.Time, msg string, files map[string]string) {
		fmt.Fprintf(&stream, "commit refs/heads/main\nauthor Synthetic <synthetic@example.com> %d +0000\ncommitter Synthetic <synthetic@example.com> %d +0000\n", at.Unix(), at.Unix())
		data(msg)
		for _, k := range slices.Sorted(maps.Keys(files)) {
			fmt.Fprintf(&stream, "M 100644 inline %s\n", k)
			data(files[k])
		}
	}
	all := map[string]string{}
	for i := 0; i < p.RepoFiles; i++ {
		all[path(i)] = source(i, 0)
		repoBytes += int64(len(all[path(i)]))
	}
	commit(start, "synthetic initial import", all)
	step := time.Duration(p.Days) * 24 * time.Hour / time.Duration(p.RepoCommits+1)
	for c := 1; c < p.RepoCommits; c++ {
		changed := map[string]string{}
		for j := 0; j < 1+r.IntN(5); j++ {
			i := r.IntN(p.RepoFiles)
			changed[path(i)] = source(i, c)
		}
		commit(start.Add(time.Duration(c)*step), fmt.Sprintf("synthetic change %d", c), changed)
	}
	git(&stream, "fast-import", "--quiet")
	git(nil, "reset", "-q", "--hard", "main")
	return map[string]any{"repo_files": p.RepoFiles, "repo_commits": p.RepoCommits, "repo_source_bytes": repoBytes}
}
