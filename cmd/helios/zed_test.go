package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/part-avocado/helios/internal/sources"
)

func TestParseZedLine(t *testing.T) {
	// Lines Zed 1.32.0 wrote with "log": {"client": "trace"}.
	const sent = `2026-12-16T14:52:39+00:00 TRACE [client::telemetry] Flexible(FlexibleEvent { event_type: "Agent Message Sent", event_properties: {"side": String("left"), "parent_session_id": Null, "mode": String("write"), "model": String("ollama/fake:latest"), "agent": String("zed"), "session": String("8eff2617-213c-4680-8df3-906db05f7390")} })`
	const usage = `2026-12-16T14:52:45+00:00 TRACE [client::telemetry] Flexible(FlexibleEvent { event_type: "Agent Thread Completion Usage Updated", event_properties: {"model_provider": String("ollama"), "parent_thread_id": Null, "input_tokens": Number(120), "cache_read_input_tokens": Number(0), "cache_creation_input_tokens": Number(0), "thread_id": String("8eff2617-213c-4680-8df3-906db05f7390"), "output_tokens": Number(30), "prompt_id": String("15a70dd9-7fbd-4b3f-b802-2afb230ba1f8"), "model": String("ollama/fake:latest")} })`
	l, ok := parseZedLine([]byte(sent + "\n"))
	want := zedLine{Time: time.Date(2026, 12, 16, 14, 52, 39, 0, time.UTC), Event: "Agent Message Sent", Props: map[string]string{
		"side": "left", "mode": "write", "model": "ollama/fake:latest", "agent": "zed", "session": "8eff2617-213c-4680-8df3-906db05f7390",
	}}
	if !ok || !reflect.DeepEqual(l, want) {
		t.Errorf("a message sent: ok=%v\n got %+v\nwant %+v", ok, l, want)
	}
	if l, ok := parseZedLine([]byte(usage)); !ok || zedNumber(l, "input_tokens") != 120 || zedNumber(l, "output_tokens") != 30 || l.Props["thread_id"] != "8eff2617-213c-4680-8df3-906db05f7390" {
		t.Errorf("a usage update: ok=%v %+v", ok, l)
	}
	// A time in another zone, a name with Rust's escapes, and a value that
	// is a list, which ends what is read of the line.
	l, ok = parseZedLine([]byte(`2026-12-16T09:52:39-05:00 TRACE [client::telemetry] Flexible(FlexibleEvent { event_type: "Agent Message Sent", event_properties: {"agent": String("my \"best\" agent\u{e9}"), "on": Bool(true), "session": String("s1"), "tags": Array [String("a")], "late": String("x")} })`))
	if !ok || !l.Time.Equal(want.Time) || l.Props["agent"] != `my "best" agenté` || l.Props["session"] != "s1" || l.Props["late"] != "" {
		t.Errorf("escapes: ok=%v %+v", ok, l)
	}
	for _, other := range []string{
		`2026-12-16T14:52:39+00:00 INFO  [zed::reliability] Agent Message Sent event_type: "Agent Message Sent"`,
		`[client::telemetry] Flexible(FlexibleEvent { event_type: "Agent Message Sent", event_properties: {} })`,
		`2026-12-16T14:52:39+00:00 TRACE [client::telemetry] Flexible(FlexibleEvent { event_type: "Agent Mess`,
		"",
	} {
		if l, ok := parseZedLine([]byte(other)); ok {
			t.Errorf("%q was read as the event %+v", other, l)
		}
	}
}

// zedTestHome points Zed's and helios's folders into a temporary folder,
// and returns the path of Zed's log and helios's data folder.
func zedTestHome(t *testing.T) (logPath, data string) {
	t.Helper()
	home := t.TempDir()
	data = filepath.Join(home, "helios-data")
	for k, v := range map[string]string{
		"HOME": home, "USERPROFILE": home, "HELIOS_DATA_DIR": data,
		"XDG_CONFIG_HOME": filepath.Join(home, ".config"), "XDG_DATA_HOME": filepath.Join(home, ".local", "share"),
		"APPDATA": filepath.Join(home, "AppData", "Roaming"), "LOCALAPPDATA": filepath.Join(home, "AppData", "Local"),
	} {
		t.Setenv(k, v)
	}
	if err := os.MkdirAll(zedLogsDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(zedLogsDir(), "Zed.log"), data
}

// zedTestLine is a line of Zed's log: a telemetry event with text
// properties, and number properties when a value is all digits.
func zedTestLine(at time.Time, event string, props ...string) string {
	var b strings.Builder
	fmt.Fprintf(&b, `%s TRACE [client::telemetry] Flexible(FlexibleEvent { event_type: %q, event_properties: {`, at.Format("2006-01-02T15:04:05-07:00"), event)
	for i := 0; i+1 < len(props); i += 2 {
		if i > 0 {
			b.WriteString(", ")
		}
		switch v := props[i+1]; {
		case v == "":
			fmt.Fprintf(&b, "%q: Null", props[i])
		case strings.Trim(v, "0123456789") == "":
			fmt.Fprintf(&b, "%q: Number(%s)", props[i], v)
		default:
			fmt.Fprintf(&b, "%q: String(%q)", props[i], v)
		}
	}
	b.WriteString("} })\n")
	return b.String()
}

func TestZedImport(t *testing.T) {
	logPath, data := zedTestHome(t)
	now := time.Date(2026, 12, 16, 15, 0, 0, 0, time.UTC)
	at := func(sec int) time.Time { return now.Add(time.Duration(sec) * time.Second) }
	sent := func(sec int, agent, session, parent string) string {
		return zedTestLine(at(sec), "Agent Message Sent", "agent", agent, "session", session, "parent_session_id", parent, "mode", "write")
	}
	done := func(sec int, agent, session, parent string) string {
		return zedTestLine(at(sec), "Agent Turn Completed", "status", "success", "agent", agent, "session", session, "parent_session_id", parent, "turn_time_ms", "6019")
	}
	call := func(sec int, thread, parent string) string {
		return zedTestLine(at(sec), "Agent Thread Completion", "thread_id", thread, "parent_thread_id", parent, "attempt", "0")
	}
	usage := func(sec int, thread, parent string, in, out, read, written int) string {
		return zedTestLine(at(sec), "Agent Thread Completion Usage Updated", "thread_id", thread, "parent_thread_id", parent,
			"input_tokens", fmt.Sprint(in), "output_tokens", fmt.Sprint(out), "cache_read_input_tokens", fmt.Sprint(read), "cache_creation_input_tokens", fmt.Sprint(written))
	}
	// The one thread of Zed's own agent in the real threads.db.
	const thread = "8eff2617-213c-4680-8df3-906db05f7390"
	db, err := os.ReadFile(filepath.Join("testdata", "zed-threads.db"))
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(zedDataDir(), "threads"), 0o700)
	os.WriteFile(filepath.Join(zedDataDir(), "threads", "threads.db"), db, 0o600)
	// The one Zed window open, for the sessions threads.db doesn't hold.
	os.MkdirAll(data, 0o700)
	os.WriteFile(filepath.Join(data, zedWatchPrefix+"4242"), []byte("/work/window"), 0o600)
	// `helios acp` recorded this session's prompt as it was sent. The agent
	// names itself as its command does.
	wrapped := sources.JournalEvent{Time: at(-40).Add(300 * time.Millisecond), Tool: "wrapped-agent", Event: "prompt", Human: true, Session: "wrapped-1", Cwd: "/work/wrapped", Judged: 5, Real: 5}
	if err := sources.AppendJournal(data, wrapped); err != nil {
		t.Fatal(err)
	}

	first := "2026-12-16T14:58:00+00:00 INFO  [zed] ========== starting zed version 1.32.0 ==========\n"
	log := first +
		done(-58, "zed", "before-setup", "") + // its prompt was sent before the log said so
		sent(-50, "zed", thread, "") +
		call(-50, thread, "") +
		usage(-49, thread, "", 100, 5, 0, 0) +
		usage(-48, thread, "", 120, 30, 40, 2) + // the same call, grown
		sent(-47, "zed", "subagent-1", thread) +
		call(-47, "subagent-1", thread) +
		usage(-46, "subagent-1", thread, 900, 900, 0, 0) +
		done(-46, "zed", "subagent-1", thread) +
		"2026-12-16T14:59:15+00:00 INFO  [agent] a line that is no event\n" +
		call(-45, thread, "") + // a second call of the turn
		usage(-44, thread, "", 10, 5, 0, 0) +
		done(-44, "zed", thread, "") +
		call(-43, thread, "") + // the thread's title, after the turn
		usage(-43, thread, "", 700, 7, 0, 0) +
		sent(-42, "@agentclientprotocol/claude-agent-acp", "claude-1", "") +
		done(-41, "@agentclientprotocol/claude-agent-acp", "claude-1", "") +
		sent(-42, "@agentclientprotocol/codex-acp", "codex-1", "") +
		sent(-41, "gemini-cli", "gemini-1", "") +
		sent(-40, "wrapped-agent", "wrapped-1", "") +
		done(-35, "wrapped-agent", "wrapped-1", "") +
		sent(-30, "Plain Agent", "plain-1", "") +
		done(-25, "Plain Agent", "plain-1", "") +
		sent(-20, "Plain Agent", "plain-1", "") + // a second turn of a session this reader records
		done(-15, "Plain Agent", "plain-1", "") +
		sent(-1, "zed", "new-thread", "") // too new: a hook may still be recording it
	if err := os.WriteFile(logPath, []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}

	type row struct {
		Sec                    int
		Tool, Event, Session   string
		Human                  bool
		Cwd                    string
		In, Out, Cached, Words int64
	}
	rows := func() (out []row) {
		for _, ev := range sources.ReadJournalEvents(data, now.Add(-time.Hour)) {
			if ev.Session == "wrapped-1" && ev.Judged == 5 {
				continue // the one `helios acp` wrote
			}
			out = append(out, row{int(ev.Time.Sub(now) / time.Second), ev.Tool, ev.Event, ev.Session, ev.Human, ev.Cwd, ev.In, ev.Out, ev.Cached, int64(ev.Judged)})
		}
		return out
	}
	want := []row{
		{Sec: -50, Tool: "zed", Event: "Agent Message Sent", Session: thread, Human: true, Cwd: "/tmp/zedtest/proj"},
		{Sec: -44, Tool: "zed", Event: "Agent Turn Completed", Session: thread, Cwd: "/tmp/zedtest/proj", In: 130, Out: 35, Cached: 42},
		{Sec: -30, Tool: "plain-agent", Event: "prompt", Session: "plain-1", Human: true, Cwd: "/work/window"},
		{Sec: -25, Tool: "plain-agent", Event: "turn_end", Session: "plain-1", Cwd: "/work/window"},
		{Sec: -20, Tool: "plain-agent", Event: "prompt", Session: "plain-1", Human: true, Cwd: "/work/window"},
		{Sec: -15, Tool: "plain-agent", Event: "turn_end", Session: "plain-1", Cwd: "/work/window"},
	}
	check := func(what string, n, wantN int) {
		t.Helper()
		if n != wantN {
			t.Errorf("%s: recorded %d events, want %d", what, n, wantN)
		}
		if got := rows(); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: the journal holds\n%+v\nwant\n%+v", what, got, want)
		}
	}
	check("the first read", zedImport(now, zedSettle, true), 6)
	check("a read of nothing new", zedImport(now, zedSettle, true), 0)

	// The line that was too new is read once it has settled, in the folder
	// of the window, since threads.db doesn't hold its thread.
	want = append(want, row{Sec: -1, Tool: "zed", Event: "Agent Message Sent", Session: "new-thread", Human: true, Cwd: "/work/window"})
	check("after the line settled", zedImport(at(5), zedSettle, true), 1)

	// Zed rotates the log: what helios hadn't read of the old one comes
	// first, then the new one from its start. Two windows are open now, so
	// no folder is known.
	os.WriteFile(filepath.Join(data, zedWatchPrefix+"4243"), []byte("/work/other"), 0o600)
	f, _ := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0o600)
	f.WriteString(call(8, "new-thread", "") + usage(9, "new-thread", "", 50, 9, 0, 0) + done(10, "zed", "new-thread", ""))
	f.Close()
	if err := os.Rename(logPath, logPath+".old"); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(logPath, []byte("2026-12-16T15:00:11+00:00 INFO  [zed] a rotated log's first line\n"+sent(12, "Plain Agent", "plain-1", "")+done(13, "Plain Agent", "plain-2", "")), 0o600)
	want = append(want,
		row{Sec: 10, Tool: "zed", Event: "Agent Turn Completed", Session: "new-thread", In: 50, Out: 9},
		row{Sec: 12, Tool: "plain-agent", Event: "prompt", Session: "plain-1", Human: true})
	check("after the log rotated", zedImport(at(60), zedSettle, true), 2)
	check("a read of nothing new in the rotated log", zedImport(at(61), zedSettle, true), 0)

	// Nothing of a message is in the journal: only who, when, and where.
	b, _ := os.ReadFile(filepath.Join(data, "events-2026-12.jsonl"))
	for _, word := range []string{"write", "success", "6019", "left"} {
		if bytes.Contains(b, []byte(word)) {
			t.Errorf("the journal holds %q from Zed's log:\n%s", word, b)
		}
	}
	// A reader that holds the lock keeps another from reading the same lines twice.
	release, held := holdLock(zedLock, zedLockLife)
	if !held {
		t.Fatal("the lock is held after the reads")
	}
	f, _ = os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0o600)
	f.WriteString(done(20, "Plain Agent", "plain-1", ""))
	f.Close()
	check("while another helios reads", zedImport(at(70), zedSettle, true), 0)
	release()
	want = append(want, row{Sec: 20, Tool: "plain-agent", Event: "turn_end", Session: "plain-1"})
	check("once it is done", zedImport(at(70), zedSettle, true), 1)
}

func TestZedImportNoLog(t *testing.T) {
	_, data := zedTestHome(t)
	if n := zedImport(time.Now(), zedSettle, true); n != 0 {
		t.Errorf("recorded %d events with no log", n)
	}
	importZed()
	if files, _ := os.ReadDir(data); len(files) > 0 {
		t.Errorf("a computer without Zed's log got %d files in helios's folder", len(files))
	}
}

func TestSetZedSettings(t *testing.T) {
	// As Zed writes a new settings file, with a person's own server and log level.
	const file = `// Zed settings
//
// For information on how to configure Zed, see the Zed
// documentation: https://zed.dev/docs/configuring-zed
{
  "theme": "One Dark", // dark at night
  "context_servers": {
    // my notes
    "notes": { "command": "notes-mcp", "args": [] },
  },
  "log": { "lsp": "debug" },
}
`
	added, err := setZedSettings([]byte(file), "/Users/John Doe/bin/helios")
	if err != nil {
		t.Fatal(err)
	}
	s, err := parseZedSettings(added)
	if err != nil {
		t.Fatalf("Zed can't read the edited settings: %v\n%s", err, added)
	}
	if srv := s.Servers["helios"]; srv.Command != "/Users/John Doe/bin/helios" || !reflect.DeepEqual(srv.Args, []string{"zed"}) {
		t.Errorf("the helios server is %+v", srv)
	}
	if s.Servers["notes"].Command != "notes-mcp" || s.Log["client"] != "trace" || s.Log["lsp"] != "debug" {
		t.Errorf("the settings lost the person's own, or the log level: %+v\n%s", s, added)
	}
	for _, kept := range []string{"// Zed settings\n//\n", `"theme": "One Dark", // dark at night`, "    // my notes\n"} {
		if !strings.Contains(string(added), kept) {
			t.Errorf("the edit lost %q:\n%s", kept, added)
		}
	}
	if again, err := setZedSettings(added, "/Users/John Doe/bin/helios"); err != nil || !bytes.Equal(again, added) {
		t.Errorf("setting up again changed the file (%v):\n%s", err, again)
	}
	// helios moved: only its path changes.
	moved, err := setZedSettings(added, "/opt/helios")
	if err != nil || string(moved) != strings.Replace(string(added), "/Users/John Doe/bin/helios", "/opt/helios", 1) {
		t.Errorf("a new path changed more than the path (%v):\n%s", err, moved)
	}
	// Removal gives back the file byte for byte.
	if removed, err := setZedSettings(moved, ""); err != nil || string(removed) != file {
		t.Errorf("removal (%v) left:\n%s\nwant:\n%s", err, removed, file)
	}

	// With nothing of the person's in them, the two objects go too.
	for _, bare := range []string{"", "{}\n", "{\n  \"theme\": \"One Dark\"\n}\n", "// only a comment\n{\n}\n"} {
		added, err := setZedSettings([]byte(bare), "/bin/helios")
		if err != nil {
			t.Errorf("%q: %v", bare, err)
			continue
		}
		if s, err := parseZedSettings(added); err != nil || s.Servers["helios"].Command != "/bin/helios" || s.Log["client"] != "trace" {
			t.Errorf("%q: not set up (%v):\n%s", bare, err, added)
		}
		removed, err := setZedSettings(added, "")
		var got, want map[string]any
		json.Unmarshal(jsoncPlain(removed), &got)
		json.Unmarshal(jsoncPlain([]byte(bare)), &want)
		if err != nil || len(got) != len(want) || got["theme"] != want["theme"] {
			t.Errorf("%q: removal (%v) left:\n%s", bare, err, removed)
		}
	}
	// A person's own server named helios, and their own log level, stay on removal.
	const theirs = `{"context_servers": {"helios": {"url": "https://example.com/mcp"}}, "log": {"client": "debug"}}`
	if removed, err := setZedSettings([]byte(theirs), ""); err != nil || string(removed) != theirs {
		t.Errorf("removal took what helios didn't add (%v):\n%s", err, removed)
	}
	if next, err := setZedSettings([]byte(theirs), "/bin/helios"); err == nil {
		t.Errorf("setup replaced a person's own server named helios:\n%s", next)
	}
	// A file helios can't edit safely is refused.
	for _, bad := range []string{`[]`, `{"log": "trace"}`, `{"context_servers": []}`, `{"theme": `} {
		if next, err := setZedSettings([]byte(bad), "/bin/helios"); err == nil {
			t.Errorf("%s was edited to:\n%s", bad, next)
		}
	}
}

func TestServeMCP(t *testing.T) {
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"Zed","version":"1.32.0"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`not json`,
		`{"jsonrpc":"2.0","id":"a","method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":2,"method":"prompts/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"anything"}}`,
		`{"jsonrpc":"2.0","id":4,"method":"ping"}`, // no newline: stdin closed after it
	}, "\n")
	var out bytes.Buffer
	serveMCP(strings.NewReader(in), &out)
	var got []string
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var m struct {
			ID     json.RawMessage `json:"id"`
			Result map[string]any  `json:"result"`
			Error  *struct {
				Code int `json:"code"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("a reply that isn't JSON: %q", line)
		}
		switch {
		case m.Error != nil:
			got = append(got, fmt.Sprintf("%s error %d", m.ID, m.Error.Code))
		case string(m.ID) == "0":
			// Nothing an agent's model would read: Zed hands its context servers to the agents it runs.
			if m.Result["protocolVersion"] != "2025-03-26" || len(m.Result["capabilities"].(map[string]any)) != 0 || m.Result["instructions"] != nil {
				t.Errorf("initialize: %s", line)
			}
			got = append(got, "0 initialized")
		default:
			b, _ := json.Marshal(m.Result)
			got = append(got, fmt.Sprintf("%s %s", m.ID, b))
		}
	}
	want := []string{"0 initialized", `"a" {"tools":[]}`, `2 {"prompts":[]}`, "3 error -32601", "4 {}"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("replies:\n%q\nwant\n%q", got, want)
	}
}
