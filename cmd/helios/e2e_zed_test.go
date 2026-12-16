//go:build e2e

package main

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/part-avocado/helios/internal/sources"
)

// setup adds helios's context server and the log level to Zed's settings,
// keeping the person's comments. The server, run as Zed runs it, answers
// Zed and records the turns Zed's log holds as they are written, and what
// is left of them when Zed closes it. doctor sees it, and removal gives the
// settings back as they were.
func TestE2EZed(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(root, "John Doe", "helios")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", exe, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	home, data := filepath.Join(root, "home"), filepath.Join(root, "data")
	// This test finds Zed's files through the same functions helios does.
	vars := map[string]string{
		"HOME": home, "USERPROFILE": home, "HELIOS_DATA_DIR": data,
		"XDG_CONFIG_HOME": filepath.Join(home, ".config"), "XDG_DATA_HOME": filepath.Join(home, ".local", "share"),
		"APPDATA": filepath.Join(home, "AppData", "Roaming"), "LOCALAPPDATA": filepath.Join(home, "AppData", "Local"),
		"HELIOS_SERVER": "", "HELIOS_KEY": "", "HELIOS_CLOUD": "",
	}
	env := os.Environ()
	for k, v := range vars {
		t.Setenv(k, v)
		env = append(env, k+"="+v)
	}
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(exe, args...)
		cmd.Env, cmd.Dir = env, root
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("helios %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return string(out)
	}

	const theirs = "// Zed settings\n{\n  \"theme\": \"One Dark\", // dark at night\n  \"log\": { \"lsp\": \"debug\" },\n}\n"
	os.MkdirAll(zedConfigDir(), 0o700)
	os.MkdirAll(zedLogsDir(), 0o700)
	os.WriteFile(zedSettingsPath(), []byte(theirs), 0o600)

	if out := run("setup", "-yes", "zed"); !strings.Contains(out, "  Zed ") {
		t.Errorf("setup's table has no Zed:\n%s", out)
	}
	if exes := zedServerExes(); len(exes) != 1 || exes[0] != filepath.ToSlash(exe) || !zedLogOn() {
		t.Errorf("Zed's settings run %v with the log on=%v, want %s", exes, zedLogOn(), exe)
	}
	if b, _ := os.ReadFile(zedSettingsPath()); !strings.Contains(string(b), "// dark at night") || !strings.Contains(string(b), `"lsp": "debug"`) {
		t.Errorf("setup lost the person's settings or comments:\n%s", b)
	}
	// doctor exits 1 here, for the site this home has none of.
	doctor := exec.Command(exe, "doctor")
	doctor.Env, doctor.Dir = env, root
	if report, _ := doctor.CombinedOutput(); !strings.Contains(string(report), "ok    Zed") {
		t.Errorf("doctor does not say Zed is set up:\n%s", report)
	}

	// The server, as Zed starts it: in the project's folder, with pipes.
	work := filepath.Join(root, "my project")
	os.MkdirAll(work, 0o700)
	server := exec.Command(exe, "zed")
	server.Env, server.Dir = env, work
	stdin, _ := server.StdinPipe()
	stdout, _ := server.StdoutPipe()
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	defer server.Process.Kill()
	stdin.Write([]byte(`{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"Zed","version":"1.32.0"}}}` + "\n"))
	if reply, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || !strings.Contains(reply, `"capabilities":{}`) || !strings.Contains(reply, `"name":"helios"`) {
		t.Fatalf("the server answered initialize with %q (%v)", reply, err)
	}

	logPath := filepath.Join(zedLogsDir(), "Zed.log")
	write := func(lines ...string) {
		f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		f.WriteString(strings.Join(lines, ""))
		f.Close()
	}
	start := time.Now().Add(-20 * time.Second).Truncate(time.Second)
	write("2026-12-16T14:45:51+00:00 INFO  [zed] ========== starting zed ==========\n",
		zedTestLine(start, "Agent Message Sent", "agent", "zed", "session", "thread-1", "parent_session_id", "", "model", "ollama/fake:latest"),
		zedTestLine(start, "Agent Thread Completion", "thread_id", "thread-1", "parent_thread_id", ""),
		zedTestLine(start.Add(5*time.Second), "Agent Thread Completion Usage Updated", "thread_id", "thread-1", "parent_thread_id", "", "input_tokens", "120", "output_tokens", "30"),
		zedTestLine(start.Add(6*time.Second), "Agent Turn Completed", "agent", "zed", "session", "thread-1", "parent_session_id", "", "status", "success"),
		zedTestLine(start.Add(8*time.Second), "Agent Message Sent", "agent", "zed", "session", "thread-1", "parent_session_id", ""))
	events := func() []sources.JournalEvent { return sources.ReadJournalEvents(data, start.Add(-time.Hour)) }
	for wait := time.Now().Add(15 * time.Second); len(events()) < 3 && time.Now().Before(wait); {
		time.Sleep(200 * time.Millisecond)
	}
	// The server is still running: the turns were recorded as the log was written.
	got := events()
	if len(got) != 3 {
		t.Fatalf("the running server recorded %d events, want 3: %+v", len(got), got)
	}
	for i, want := range []sources.JournalEvent{
		{Time: start.UTC(), Tool: "zed", Event: "Agent Message Sent", Human: true, Session: "thread-1", Cwd: work},
		{Time: start.Add(6 * time.Second).UTC(), Tool: "zed", Event: "Agent Turn Completed", Session: "thread-1", Cwd: work, In: 120, Out: 30},
		{Time: start.Add(8 * time.Second).UTC(), Tool: "zed", Event: "Agent Message Sent", Human: true, Session: "thread-1", Cwd: work},
	} {
		if g := got[i]; !g.Time.Equal(want.Time) || g.Tool != want.Tool || g.Event != want.Event || g.Human != want.Human || g.Session != want.Session || g.Cwd != want.Cwd || g.In != want.In || g.Out != want.Out {
			t.Errorf("event %d is %+v, want %+v", i, g, want)
		}
	}

	// Zed closes: a line written a moment before is read without the wait.
	write(zedTestLine(time.Now().Truncate(time.Second), "Agent Turn Completed", "agent", "zed", "session", "thread-1", "parent_session_id", "", "status", "canceled"))
	stdin.Close()
	exited := make(chan error, 1)
	go func() { exited <- server.Wait() }()
	select {
	case err := <-exited:
		if err != nil {
			t.Errorf("the server ended with %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the server kept running after Zed closed its input")
	}
	if got := events(); len(got) != 4 || got[3].Event != "Agent Turn Completed" {
		t.Errorf("after Zed closed, the journal holds %d events, want the last turn's end as the 4th: %+v", len(got), got)
	}
	if left, _ := filepath.Glob(filepath.Join(data, zedWatchPrefix+"*")); len(left) > 0 {
		t.Errorf("the server left %v behind", left)
	}

	run("setup", "-remove-hooks", "zed")
	if b, _ := os.ReadFile(zedSettingsPath()); string(b) != theirs {
		t.Errorf("removal left Zed's settings as:\n%s\nwant:\n%s", b, theirs)
	}
	if b, _ := os.ReadFile(zedSettingsPath() + ".helios-backup"); string(b) != theirs {
		t.Errorf("the backup of Zed's settings holds:\n%s", b)
	}
}
