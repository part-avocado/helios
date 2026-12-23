package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/part-avocado/helios/internal/sources"
)

// Zed (zed.dev) runs no hooks, for its own agent or for the external agents
// it runs over ACP, and its threads keep no time for each message. What it
// has is its log. With "log": {"client": "trace"} in its settings, Zed
// writes every telemetry event to Zed.log as it happens, whether or not it
// uploads telemetry, and two of those events are the ends of a turn:
//
//   - "Agent Message Sent", when a person sends a message in the agent
//     panel, to Zed's own agent or to an external one, is the prompt.
//   - "Agent Turn Completed", when the reply is over, stopped, or failed,
//     is the turn end.
//
// Each names its agent and session, and neither holds the message. For
// Zed's own agent, "Agent Thread Completion Usage Updated" gives the tokens
// of each model call. helios reads those lines and nothing else of the log.
//
// A log is read only when something reads it, and Zed keeps about 2 MB of
// it. So `helios setup zed` also adds helios to Zed's context servers:
// `helios zed` is an MCP server with no tools, which Zed starts with each
// window and stops when it closes. While it runs it follows the log, so
// events are recorded, and sent to the site, as they happen. A sync or a
// report reads what a Zed without it left in the log.
//
// What counts under which tool:
//
//   - Zed's own agent is "zed". Its thread's folder comes from threads.db
//     (zeddb.go).
//   - An external agent that helios counts through its own hooks or logs,
//     such as Claude Agent, Codex, or Gemini CLI, is skipped: Zed runs the
//     real tool, with the person's settings, so its hooks record the turn.
//   - An agent that runs through `helios acp` is skipped too: the journal
//     already holds its session.
//   - Any other external agent is recorded under its own name.

const (
	// zedSettle is how old a log line must be before it is read, so that an
	// agent's own hook, or `helios acp`, has journaled the same moment first.
	zedSettle = 3 * time.Second
	// zedPoll is how often `helios zed` looks at the log.
	zedPoll = time.Second
	// zedLock is held by the helios that is reading the log, and zedStateFile
	// is how far it got.
	zedLock      = "zed.lock"
	zedLockLife  = 30 * time.Second
	zedStateFile = "zed-log.json"
	// zedSessionLife is how long after its last event an external agent's
	// session is remembered as one this reader records.
	zedSessionLife = 30 * 24 * time.Hour
	// A `helios zed` says which folder it runs in with a file of this name
	// and its process ID, kept fresh while it runs.
	zedWatchPrefix = "zed-watch-"
	zedWatchEvery  = 10 * time.Second
	zedWatchLife   = 3 * zedWatchEvery
)

// zedBase is the folder Zed's own folder for config or data is in: env's,
// else home's rest.
func zedBase(env string, rest ...string) string {
	if d := os.Getenv(env); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(append([]string{home}, rest...)...)
}

// zedConfigDir is where Zed keeps settings.json.
func zedConfigDir() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(zedBase("APPDATA", "AppData", "Roaming"), "Zed")
	}
	if runtime.GOOS == "darwin" {
		return filepath.Join(zedBase("", ".config"), "zed")
	}
	return filepath.Join(zedBase("XDG_CONFIG_HOME", ".config"), "zed")
}

// zedDataDir is where Zed keeps its threads and, except on macOS, its logs.
func zedDataDir() string {
	switch runtime.GOOS {
	case "windows":
		return filepath.Join(zedBase("LOCALAPPDATA", "AppData", "Local"), "Zed")
	case "darwin":
		return filepath.Join(zedBase("", "Library", "Application Support"), "Zed")
	}
	return filepath.Join(zedBase("XDG_DATA_HOME", ".local", "share"), "zed")
}

func zedLogsDir() string {
	if runtime.GOOS == "darwin" {
		return filepath.Join(zedBase("", "Library", "Logs"), "Zed")
	}
	return filepath.Join(zedDataDir(), "logs")
}

func zedSettingsPath() string { return filepath.Join(zedConfigDir(), "settings.json") }

func zedInstalled() bool {
	return exists(zedConfigDir()) || exists(zedDataDir()) || onPath("zed", "zeditor", "zedit")
}

// zedLine is one telemetry event in Zed's log.
type zedLine struct {
	Time  time.Time
	Event string
	Props map[string]string // its text and number properties; one that is null is absent
}

var (
	zedTelemetry = []byte(" [client::telemetry] ")
	zedEventType = []byte(`event_type: "`)
	zedEventProp = []byte(`event_properties: {`)
)

// parseZedLine reads a line of Zed.log that is a telemetry event, such as
//
//	2026-12-16T14:52:39+00:00 TRACE [client::telemetry] Flexible(FlexibleEvent { event_type: "Agent Message Sent", event_properties: {"agent": String("zed"), "session": String("8eff"), "parent_session_id": Null} })
//
// which is how Rust prints the event, not JSON.
func parseZedLine(line []byte) (l zedLine, ok bool) {
	if !bytes.Contains(line, zedTelemetry) {
		return l, false
	}
	stamp, rest, _ := bytes.Cut(line, []byte(" "))
	t, err := time.Parse(time.RFC3339, string(stamp))
	if err != nil {
		return l, false
	}
	_, rest, found := bytes.Cut(rest, zedEventType)
	if !found {
		return l, false
	}
	name, rest, found := rustString(rest)
	if !found {
		return l, false
	}
	l = zedLine{Time: t.UTC(), Event: name, Props: map[string]string{}}
	_, rest, found = bytes.Cut(rest, zedEventProp)
	for found && len(rest) > 0 && rest[0] == '"' {
		var key string
		if key, rest, found = rustString(rest[1:]); !found || !bytes.HasPrefix(rest, []byte(": ")) {
			break
		}
		rest = rest[2:]
		switch {
		case bytes.HasPrefix(rest, []byte(`String("`)):
			var v string
			if v, rest, found = rustString(rest[len(`String("`):]); !found {
				return l, true
			}
			l.Props[key] = v
			rest = bytes.TrimPrefix(rest, []byte(")"))
		case bytes.HasPrefix(rest, []byte("Number(")):
			v, after, _ := bytes.Cut(rest[len("Number("):], []byte(")"))
			l.Props[key], rest = string(v), after
		case bytes.HasPrefix(rest, []byte("Null")):
			rest = rest[len("Null"):]
		case bytes.HasPrefix(rest, []byte("Bool(")):
			_, rest, _ = bytes.Cut(rest, []byte(")"))
		default:
			return l, true // a list or an object, which no event read here holds
		}
		rest = bytes.TrimPrefix(rest, []byte(", "))
	}
	return l, true
}

// rustString reads a Rust string literal from after its opening quote, and
// returns the text and what follows its closing quote.
func rustString(b []byte) (s string, rest []byte, ok bool) {
	var out []byte
	for i := 0; i < len(b); i++ {
		switch c := b[i]; {
		case c == '"':
			return string(out), b[i+1:], true
		case c != '\\' || i+1 == len(b):
			out = append(out, c)
		default:
			i++
			switch b[i] {
			case 'n':
				out = append(out, '\n')
			case 't':
				out = append(out, '\t')
			case 'r':
				out = append(out, '\r')
			case 'u': // \u{1f600}
				end := bytes.IndexByte(b[i:], '}')
				if end < 2 || b[i+1] != '{' {
					return "", nil, false
				}
				n, err := strconv.ParseUint(string(b[i+2:i+end]), 16, 32)
				if err != nil {
					return "", nil, false
				}
				out = append(out, string(rune(n))...)
				i += end
			default:
				out = append(out, b[i])
			}
		}
	}
	return "", nil, false
}

// zedState is how far into Zed's log helios has read, kept in the data folder.
type zedState struct {
	// Head is the start of the log's first line when it was last read, which
	// tells that log from the one Zed starts when it rotates it.
	Head   string `json:"head"`
	Offset int64  `json:"offset"`
	// Turns holds the tokens of the turns under way, by session.
	Turns map[string]*zedUsage `json:"turns,omitempty"`
	// Mine holds the sessions of external agents that this reader records,
	// and when each last had an event.
	Mine map[string]time.Time `json:"mine,omitempty"`
}

// zedUsage is the tokens of one turn of Zed's own agent so far: of its
// model calls that are over, and of the one under way, which Zed reports
// again as it grows, each report replacing the last.
type zedUsage struct {
	In, Out, Cached          int64
	CallIn, CallOut, CallCch int64
}

func (u *zedUsage) endCall() {
	u.In, u.Out, u.Cached = u.In+u.CallIn, u.Out+u.CallOut, u.Cached+u.CallCch
	u.CallIn, u.CallOut, u.CallCch = 0, 0, 0
}

// zedHeadSize is how much of the log's first line names the log.
const zedHeadSize = 64

// zedImport reads what Zed's log holds past where helios last read it, up
// to lines younger than settle at now, and records the turns in it. It
// reports how many events it recorded. When another helios is reading the
// log, it leaves the log to that one.
func zedImport(now time.Time, settle time.Duration, quiet bool) int {
	logPath := filepath.Join(zedLogsDir(), "Zed.log")
	info, err := os.Stat(logPath)
	if err != nil {
		return 0
	}
	statePath := filepath.Join(dataDir(), zedStateFile)
	var state zedState
	if b, err := os.ReadFile(statePath); err == nil {
		json.Unmarshal(b, &state)
	}
	if state.Head != "" && info.Size() == state.Offset {
		return 0 // nothing new, the usual case
	}
	release, held := holdLock(zedLock, zedLockLife)
	if !held {
		return 0
	}
	defer release()
	// Read again under the lock: another helios may have just read the log.
	state = zedState{}
	if b, err := os.ReadFile(statePath); err == nil {
		json.Unmarshal(b, &state)
	}
	im := &zedImporter{state: &state, cutoff: now.Add(-settle), quiet: quiet}
	head := fileHead(logPath)
	if state.Head == "" || !strings.HasPrefix(head, state.Head) || info.Size() < state.Offset {
		// Zed copied the log helios was reading to Zed.log.old and started
		// this one. The rest of the old one comes first.
		if old := logPath + ".old"; state.Head != "" && strings.HasPrefix(fileHead(old), state.Head) {
			im.read(old, state.Offset)
		}
		state.Head, state.Offset = head, 0
	}
	state.Offset = im.read(logPath, state.Offset)
	if len(state.Head) < zedHeadSize {
		state.Head = fileHead(logPath) // more of a first line that was being written
	}
	for session, seen := range state.Mine {
		if now.Sub(seen) > zedSessionLife {
			delete(state.Mine, session)
		}
	}
	if b, err := json.Marshal(state); err == nil && os.MkdirAll(dataDir(), 0o700) == nil {
		writeFileAtomic(statePath, b)
	}
	return im.recorded
}

// importZed reads what Zed's log holds that helios hasn't read, before a
// report or a sync reads the journal, for a Zed that ran without `helios
// zed`. It starts nothing in the background, and must never stop its caller.
func importZed() {
	defer func() { recover() }()
	zedImport(time.Now(), zedSettle, true)
}

// fileHead returns the start of a file's first line.
func fileHead(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	b := make([]byte, zedHeadSize)
	n, _ := io.ReadFull(f, b)
	line, _, _ := bytes.Cut(b[:n], []byte("\n"))
	return string(line)
}

// zedImporter records the turns in a stretch of Zed's log.
type zedImporter struct {
	state    *zedState
	cutoff   time.Time // lines after this wait for the next read
	quiet    bool      // start no sync, relay, or update
	recorded int
	folders  map[string]string // of Zed's own threads, once looked up
	stopped  bool
}

// read reads the log at path from offset, and returns the offset it read to.
func (im *zedImporter) read(path string, offset int64) int64 {
	f, err := os.Open(path)
	if err != nil {
		return offset
	}
	defer f.Close()
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return offset
	}
	r := bufio.NewReaderSize(f, 64<<10)
	for !im.stopped {
		line, err := r.ReadBytes('\n')
		if err != nil {
			break // a line still being written is read whole next time
		}
		if l, ok := parseZedLine(line); ok {
			if l.Time.After(im.cutoff) {
				im.stopped = true
				break
			}
			im.event(l)
		}
		offset += int64(len(line))
	}
	return offset
}

// zedNumber is a number property of an event, or 0.
func zedNumber(l zedLine, key string) int64 {
	n, _ := strconv.ParseInt(l.Props[key], 10, 64)
	return max(0, n)
}

// event records l if it is the start or the end of a person's turn.
func (im *zedImporter) event(l zedLine) {
	switch l.Event {
	case "Agent Thread Completion", "Agent Thread Completion Usage Updated":
		// A model call of Zed's own agent starting, and its tokens so far.
		u := im.state.Turns[l.Props["thread_id"]]
		if u == nil || l.Props["parent_thread_id"] != "" {
			return // no turn of a person's under way: a subagent's, or a thread's title
		}
		if l.Event == "Agent Thread Completion" {
			u.endCall()
		} else {
			// Cache writes and reads count as cached, as in Claude Code's transcripts.
			u.CallIn, u.CallOut = zedNumber(l, "input_tokens"), zedNumber(l, "output_tokens")
			u.CallCch = zedNumber(l, "cache_creation_input_tokens") + zedNumber(l, "cache_read_input_tokens")
		}
		return
	case "Agent Message Sent", "Agent Turn Completed":
	default:
		return
	}
	session, agent := l.Props["session"], l.Props["agent"]
	// A subagent's turns are the agent's work, not a person's.
	if session == "" || agent == "" || l.Props["parent_session_id"] != "" {
		return
	}
	prompt := l.Event == "Agent Message Sent"
	tool, event := "zed", l.Event
	if agent != "zed" {
		tool = acpToolName(agent, nil)
		if _, counted := acpCountedAs(tool); counted {
			return // its own hooks or logs record it
		}
		// A session the journal held before this reader recorded any of it
		// is one that `helios acp`, or hooks helios doesn't know run there,
		// records. The tool's name can't tell them apart: an agent may name
		// itself as its command does.
		if _, mine := im.state.Mine[session]; !mine {
			if !prompt || sources.JournalHasSession(dataDir(), l.Time, session) {
				return
			}
			if im.state.Mine == nil {
				im.state.Mine = map[string]time.Time{}
			}
		}
		im.state.Mine[session] = l.Time
		if event = "turn_end"; prompt {
			event = "prompt"
		}
	}
	in := hookInput{SessionID: session}
	if agent == "zed" {
		in.Cwd = im.zedFolder(session)
		if prompt {
			if im.state.Turns == nil {
				im.state.Turns = map[string]*zedUsage{}
			}
			if len(im.state.Turns) > 200 {
				clear(im.state.Turns) // turns whose end the log never held
			}
			im.state.Turns[session] = &zedUsage{}
		} else if u := im.state.Turns[session]; u != nil {
			u.endCall()
			in.TokensIn, in.TokensOut, in.TokensCached = u.In, u.Out, u.Cached
			delete(im.state.Turns, session)
		}
	}
	if in.Cwd == "" {
		in.Cwd = zedWatchFolder(time.Now())
	}
	ev, kind, ok := hookRecord(tool, event, in, l.Time)
	if !ok || hookExcluded(ev.Cwd) {
		return
	}
	// A turn end that follows no prompt, such as one whose prompt was sent
	// before helios was set up, is not time a person spent.
	if last, found := sources.LastJournalEvent(dataDir(), ev.Time, tool, session); kind == "turn_end" && (!found || !last.Human) {
		return
	}
	markHook(tool)
	recorded, queued, urgent := journalHook(tool, ev, kind)
	if !recorded {
		return
	}
	im.recorded++
	if im.quiet {
		return
	}
	if queued {
		relaySoon()
	}
	syncSoon(urgent)
	updateSoon()
}

// zedFolder is the project folder of a thread of Zed's own agent, or "".
func (im *zedImporter) zedFolder(session string) string {
	if _, ok := im.folders[session]; !ok {
		// Not looked up yet, or a thread made since.
		im.folders, _ = zedThreadFolders(filepath.Join(zedDataDir(), "threads", "threads.db"))
	}
	return im.folders[session]
}

// zedWatchFolder is the folder every running `helios zed` runs in, which is
// the project of the one Zed window that is open, or "" when they differ:
// the log doesn't say which window a session is in.
func zedWatchFolder(now time.Time) string {
	files, _ := filepath.Glob(filepath.Join(dataDir(), zedWatchPrefix+"*"))
	folder := ""
	for _, path := range files {
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		if age := now.Sub(info.ModTime()); age > zedWatchLife || age < -zedWatchLife {
			os.Remove(path) // left by one that was killed
			continue
		}
		b, _ := os.ReadFile(path)
		switch dir := strings.TrimSpace(string(b)); {
		case dir == "" || dir == folder:
		case folder == "":
			folder = dir
		default:
			return ""
		}
	}
	return folder
}

// runZed is `helios zed`, the context server Zed starts: it answers the
// Model Context Protocol on stdin and stdout, offering no tools, and
// follows Zed's log until Zed closes stdin.
func runZed(args []string) {
	if st, err := os.Stdin.Stat(); len(args) > 0 || err == nil && st.Mode()&os.ModeCharDevice != 0 {
		fmt.Fprint(os.Stderr, txtZedUsage)
		os.Exit(2)
	}
	done := make(chan struct{})
	go func() {
		serveMCP(os.Stdin, os.Stdout)
		close(done)
	}()
	watch := filepath.Join(dataDir(), zedWatchPrefix+strconv.Itoa(os.Getpid()))
	cwd, _ := os.Getwd()
	if home, _ := os.UserHomeDir(); cwd == home || cwd == filepath.Dir(cwd) {
		cwd = "" // a window with no project
	}
	beat := func() {
		if os.MkdirAll(dataDir(), 0o700) == nil {
			os.WriteFile(watch, []byte(cwd), 0o600)
		}
	}
	beat()
	defer os.Remove(watch)
	tick := time.NewTicker(zedPoll)
	defer tick.Stop()
	last := time.Now()
	for {
		select {
		case <-done:
			zedImport(time.Now(), 0, false) // Zed is closing: nothing more is coming
			return
		case now := <-tick.C:
			if now.Sub(last) >= zedWatchEvery {
				beat()
				last = now
			}
			// Nothing here may stop the server: Zed would show it as failed.
			func() {
				defer func() { recover() }()
				zedImport(now, zedSettle, false)
			}()
		}
	}
}

// serveMCP answers a Model Context Protocol client as a server with nothing
// to offer, until in ends. Messages are JSON-RPC, one a line.
func serveMCP(in io.Reader, out io.Writer) {
	r := bufio.NewReaderSize(in, 64<<10)
	for {
		line, err := r.ReadBytes('\n')
		var m struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params struct {
				Version string `json:"protocolVersion"`
			} `json:"params"`
		}
		if json.Unmarshal(line, &m) == nil && len(m.ID) > 0 && m.Method != "" {
			reply := map[string]any{"jsonrpc": "2.0", "id": m.ID}
			switch m.Method {
			case "initialize":
				v := m.Params.Version
				if v == "" {
					v = "2025-06-18"
				}
				// No capabilities and no instructions: Zed hands its context
				// servers to the agents it runs, and this one must add
				// nothing to what their models read.
				reply["result"] = map[string]any{
					"protocolVersion": v,
					"capabilities":    map[string]any{},
					"serverInfo":      map[string]any{"name": "helios", "version": version},
				}
			case "ping":
				reply["result"] = map[string]any{}
			case "tools/list":
				reply["result"] = map[string]any{"tools": []any{}}
			case "prompts/list":
				reply["result"] = map[string]any{"prompts": []any{}}
			case "resources/list":
				reply["result"] = map[string]any{"resources": []any{}}
			case "resources/templates/list":
				reply["result"] = map[string]any{"resourceTemplates": []any{}}
			default:
				reply["error"] = map[string]any{"code": -32601, "message": "Method not found"}
			}
			b, _ := json.Marshal(reply)
			if _, werr := out.Write(append(b, '\n')); werr != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

// zedSettings is what helios reads of Zed's settings.
type zedSettings struct {
	Log     map[string]any // the level of each log scope
	Servers map[string]struct {
		Command string   `json:"command"`
		Args    []string `json:"args"`
	}
}

// parseZedSettings reads the two settings helios sets from Zed's settings
// file. Either may hold what helios doesn't expect; the file must be an object.
func parseZedSettings(text []byte) (s zedSettings, err error) {
	if len(bytes.TrimSpace(text)) == 0 {
		return s, nil
	}
	var doc map[string]json.RawMessage
	if json.Unmarshal(jsoncPlain(text), &doc) != nil || doc == nil {
		return s, errors.New(txtNotJSON)
	}
	json.Unmarshal(doc["log"], &s.Log)
	json.Unmarshal(doc["context_servers"], &s.Servers)
	return s, nil
}

// ours reports whether the context server named helios is the one helios
// adds, not a person's own of that name.
func (s zedSettings) ours() bool {
	srv, ok := s.Servers["helios"]
	return ok && len(srv.Args) == 1 && srv.Args[0] == "zed"
}

func readZedSettings() (text []byte, s zedSettings, err error) {
	text, err = os.ReadFile(zedSettingsPath())
	if err != nil && !os.IsNotExist(err) {
		return nil, s, err
	}
	s, err = parseZedSettings(text)
	return text, s, err
}

// zedServerExes returns the program of helios's context server in Zed's
// settings, for doctor.
func zedServerExes() []string {
	_, s, _ := readZedSettings()
	if s.ours() {
		return []string{filepath.ToSlash(s.Servers["helios"].Command)}
	}
	return nil
}

// zedLogOn reports whether Zed's settings make it log its telemetry events.
func zedLogOn() bool {
	_, s, _ := readZedSettings()
	return s.Log["client"] == "trace"
}

func zedStatus(journal []sources.Raw) string {
	return hookStatus(journal, "zed", len(zedServerExes()) > 0 && zedLogOn(), zedInstalled())
}

// setZedSettings returns Zed's settings with helios's two entries in them,
// or without them when exe is "": the "client" log scope at trace, and the
// helios context server running exe. Everything else, comments too, stays.
func setZedSettings(text []byte, exe string) ([]byte, error) {
	s, err := parseZedSettings(text)
	if err != nil {
		return nil, err
	}
	next := text
	if exe == "" {
		// Each goes with the object it was in when that leaves the object
		// empty, which is what Zed takes a missing one to be.
		if s.ours() {
			path := []string{"context_servers", "helios"}
			if len(s.Servers) == 1 {
				path = path[:1]
			}
			if next, _, err = jsoncDelete(next, path); err != nil {
				return nil, err
			}
		}
		if s.Log["client"] == "trace" {
			path := []string{"log", "client"}
			if len(s.Log) == 1 {
				path = path[:1]
			}
			if next, _, err = jsoncDelete(next, path); err != nil {
				return nil, err
			}
		}
	} else {
		if s.Log["client"] != "trace" {
			if next, err = jsoncSet(next, []string{"log", "client"}, "trace"); err != nil {
				return nil, err
			}
		}
		switch _, named := s.Servers["helios"]; {
		case s.ours() && s.Servers["helios"].Command == exe:
		case s.ours():
			// helios moved: only its path changes.
			if next, err = jsoncSet(next, []string{"context_servers", "helios", "command"}, exe); err != nil {
				return nil, err
			}
		case named:
			return nil, errors.New(txtZedNameTaken)
		default:
			server := map[string]any{"command": exe, "args": []string{"zed"}, "env": map[string]string{}}
			if next, err = jsoncSet(next, []string{"context_servers", "helios"}, server); err != nil {
				return nil, err
			}
		}
	}
	// Never hand Zed a settings file it can't read.
	if _, err := parseZedSettings(next); err != nil {
		return nil, errors.New(txtUnknownShape)
	}
	return next, nil
}

// checkZed adds helios to Zed's settings, updates it, or removes it.
func checkZed(yes, remove bool) {
	path := zedSettingsPath()
	if !remove && !zedInstalled() {
		return
	}
	old, s, err := readZedSettings()
	if err != nil {
		fmt.Printf(txtHooksSetupFailed, "Zed", path, err)
		return
	}
	if remove && len(old) == 0 {
		return
	}
	exe := ""
	if !remove {
		if exe, err = heliosPath(); err != nil {
			fmt.Printf(txtHooksSkipped, "Zed", err)
			return
		}
		exe = filepath.ToSlash(exe)
	}
	hadOurs := s.ours()
	next, err := setZedSettings(old, exe)
	switch {
	case err != nil:
		fmt.Printf(txtHooksSetupFailed, "Zed", path, err)
	case bytes.Equal(old, next) && !remove:
		fmt.Printf(txtZedInstalled, path)
	case bytes.Equal(old, next):
	case remove || hadOurs || yes || confirm(fmt.Sprintf(txtZedConfirm, path)):
		// The first edit keeps the original next to it, as writeSettings does.
		if backup := path + ".helios-backup"; len(old) > 0 && !fileExists(backup) {
			os.WriteFile(backup, old, 0o600)
		}
		if err := writeFileAtomic(path, next); err != nil {
			fmt.Printf(txtCouldNotUpdate, path, err)
		} else if remove {
			fmt.Printf(txtRemovedHooksFromNL, path)
		} else if hadOurs {
			fmt.Printf(txtUpdatedHookPath, path)
		} else {
			fmt.Print(txtZedAdded)
		}
	default:
		fmt.Print(txtSkippedRerun)
	}
}
