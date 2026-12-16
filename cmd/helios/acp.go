package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"

	"github.com/part-avocado/helios/internal/hidden"
	"github.com/part-avocado/helios/internal/sources"
)

// The Agent Client Protocol (agentclientprotocol.com) is how editors and
// control planes such as T3 Code, Zed, and JetBrains drive a coding agent:
// JSON-RPC, one message per line, over the agent's stdin and stdout. Any
// agent that speaks it can be counted by running it through
//
//	helios acp [-tool <name>] -- <agent command> [args...]
//
// which starts the agent, passes every byte between it and the client
// unchanged, and records what it sees as harness events: the client's
// session/prompt as a prompt, and the end of the work it started as a turn
// end. ACP v1 ends a turn with the prompt's response; v2 answers the prompt
// at once and ends the turn with an idle state_update. Nothing else is
// recorded, so an open session that nobody prompts adds no time. Events go
// through runHookFrom, as if the agent had run `helios hook <tool>`.

// acpCounted names agents whose ACP mode writes the logs, or runs the hooks,
// that helios already reads, under the tool they are counted as. helios acp
// passes them through without recording, or each prompt would count twice.
var acpCounted = map[string]string{
	"claude-agent-acp": "claude-code", // Claude Code's SDK, with the person's settings and transcripts
	"claude-code-acp":  "claude-code",
	"codex-acp":        "codex", // Codex's core, writing to $CODEX_HOME/sessions
	"fx":               "fx",    // `fx acp` writes fx's session logs
	"opencode":         "opencode",
	"vibe-acp":         "vibe", // Mistral Vibe runs the hooks in ~/.vibe/hooks.toml
	"mistral-vibe":     "vibe", // uvx --from mistral-vibe vibe-acp
	"vibe":             "vibe",
	"gemini":           "gemini", // gemini --experimental-acp runs the hooks in ~/.gemini/settings.json
	"gemini-cli":       "gemini", // npx @google/gemini-cli
	"qwen":             "qwen",   // qwen --acp runs the hooks in ~/.qwen/settings.json
	"qwen-code":        "qwen",
	"cline":            "cline",   // Cline's CLI runs the hook files in ~/Documents/Cline/Hooks
	"kilo":             "kilo",    // `kilo acp` loads helios's plugin in ~/.config/kilo/plugin
	"auggie":           "augment", // `auggie --acp` runs the hooks in ~/.augment/settings.json
}

// acpCountedAs returns the tool that an agent named name is already counted
// as, from its own logs or hooks, and whether it is.
func acpCountedAs(name string) (string, bool) {
	if counted, ok := acpCounted[name]; ok {
		return counted, true
	}
	if harnessFor(name) != nil {
		return name, true
	}
	return "", false
}

// acpScratch reports whether a session's folder is one a client makes for
// its own housekeeping, such as T3 Code's titles and commit messages: its
// prompts are the client's, not a person's.
func acpScratch(cwd string) bool {
	return strings.HasPrefix(filepath.Base(cwd), "t3-acp-text-")
}

// acpRunners are commands that run an agent named by their first argument.
var acpRunners = map[string]bool{"npx": true, "bunx": true, "pnpx": true, "uvx": true, "pipx": true, "node": true, "bun": true, "deno": true, "python": true, "python3": true, "uv": true, "npm": true, "pnpm": true, "yarn": true}

// acpToolName is the tool an agent's events are recorded as, from its
// command: its program, or the package a runner such as npx starts.
func acpToolName(command string, args []string) string {
	trim := func(s string) string {
		// A Windows path names the program after its last \ on any system.
		s = strings.ToLower(strings.ReplaceAll(s, `\`, "/"))
		s = s[strings.LastIndex(s, "/")+1:]
		for _, ext := range []string{".exe", ".cmd", ".bat", ".ps1", ".js", ".mjs", ".py"} {
			s = strings.TrimSuffix(s, ext)
		}
		return s
	}
	name := trim(command)
	if acpRunners[name] {
		for _, a := range args {
			if strings.HasPrefix(a, "-") || a == "exec" || a == "dlx" || a == "run" || a == "x" || a == "tool" {
				continue
			}
			// @scope/agent@1.2.3 is agent.
			a = strings.TrimPrefix(a, "@")
			if i := strings.LastIndex(a, "/"); i >= 0 {
				a = a[i+1:]
			}
			if i := strings.Index(a, "@"); i > 0 {
				a = a[:i]
			}
			name = trim(a)
			break
		}
	}
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	name = strings.Trim(b.String(), "-")
	if len(name) > 32 {
		name = strings.TrimRight(name[:32], "-")
	}
	if !toolName.MatchString(name) {
		return "acp"
	}
	return name
}

// runAcp is `helios acp`. It exits with the agent's exit code.
func runAcp(args []string) {
	fs := flag.NewFlagSet("acp", flag.ExitOnError)
	tool := fs.String("tool", "", txtFlagAcpTool)
	fs.Usage = func() {
		fmt.Fprint(os.Stderr, txtAcpUsage)
		fs.PrintDefaults()
	}
	fs.Parse(args)
	if fs.NArg() == 0 {
		fs.Usage()
		os.Exit(2)
	}
	command := fs.Args()
	name := *tool
	if name == "" {
		name = acpToolName(command[0], command[1:])
	}
	if !toolName.MatchString(name) {
		fmt.Fprintf(os.Stderr, txtHookBadTool, name)
		os.Exit(2)
	}
	// Clients such as T3 Code take ~/bin/agent and start it with no shell to expand it.
	if rest, ok := strings.CutPrefix(command[0], "~/"); ok {
		if home, err := os.UserHomeDir(); err == nil {
			command[0] = filepath.Join(home, rest)
		}
	}
	cmd := hidden.Command(command[0], command[1:]...)
	cmd.Stderr = os.Stderr
	agentIn, err1 := cmd.StdinPipe()
	agentOut, err2 := cmd.StdoutPipe()
	if err := errors.Join(err1, err2); err != nil {
		fmt.Fprintln(os.Stderr, txtAcpPrefix, err)
		os.Exit(1)
	}
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(os.Stderr, txtAcpPrefix, err)
		os.Exit(127)
	}
	// The client stops the agent by stopping helios; pass it on.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		for s := range sig {
			if cmd.Process.Signal(s) != nil {
				cmd.Process.Kill()
			}
		}
	}()

	var w *acpWatch
	if counted, ok := acpCountedAs(name); ok {
		// Counted from its own logs or hooks; recording here would count it twice.
		fmt.Fprintf(os.Stderr, txtAcpCounted, counted)
	} else {
		w = newAcpWatch(name)
	}
	go func() {
		acpPump(os.Stdin, agentIn, w.fromClient)
		agentIn.Close()
	}()
	acpPump(agentOut, os.Stdout, w.fromAgent)
	err := cmd.Wait()
	w.close()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		os.Exit(exit.ExitCode())
	}
}

// acpPump copies src to dst a line at a time and hands each whole line to
// see before its last part goes on, so a request is noted before the other
// side can answer it. It returns when src ends or dst can't be written.
func acpPump(src io.Reader, dst io.Writer, see func([]byte)) {
	r := bufio.NewReaderSize(src, 64<<10)
	var line []byte
	for {
		part, err := r.ReadSlice('\n')
		line = append(line, part...)
		if errors.Is(err, bufio.ErrBufferFull) {
			// A long line, such as streamed text: pass it on as it comes.
			if _, werr := dst.Write(part); werr != nil {
				return
			}
			continue
		}
		if len(line) > 0 {
			see(line)
			line = line[:0]
		}
		if len(part) > 0 {
			if _, werr := dst.Write(part); werr != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

// acpWatch follows one ACP connection and records its prompts and turns. A
// nil acpWatch records nothing.
type acpWatch struct {
	emit func(kind string, payload map[string]any)
	stop func()        // no more events
	done chan struct{} // closed once every event is recorded

	mu       sync.Mutex
	newCwd   map[string]string // a session/new or session/fork request's ID, to its folder
	prompts  map[string]string // a session/prompt request's ID, to its session
	cwd      map[string]string // a session, to its folder
	open     map[string]bool   // sessions with a person's turn under way
	running  map[string]bool   // ... that the agent has said it is working on
	diffs    map[string][]acpDiff
	finished map[string]bool // tool calls whose lines are counted
}

type acpMsg struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  json.RawMessage `json:"error"`
}

// acpUsage is a turn's tokens, which agents may report (unstable in ACP).
type acpUsage struct {
	In     int64 `json:"inputTokens"`
	Out    int64 `json:"outputTokens"`
	Cached int64 `json:"cachedReadTokens"`
}

// acpDiff is a file change in a tool call: v1's old and new text, or v2's patch.
type acpDiff struct {
	Type    string  `json:"type"`
	OldText *string `json:"oldText"`
	NewText string  `json:"newText"`
	Patch   *struct {
		Text string `json:"text"`
	} `json:"patch"`
}

// newAcpWatch returns a watch that records tool's events with runHookFrom,
// one at a time and in order, apart from the pumps, so a slow disk never
// holds up the agent or the client.
func newAcpWatch(tool string) *acpWatch {
	type event struct {
		kind    string
		payload []byte
	}
	events := make(chan event, 256)
	w := &acpWatch{
		done: make(chan struct{}), stop: func() { close(events) },
		newCwd: map[string]string{}, prompts: map[string]string{}, cwd: map[string]string{},
		open: map[string]bool{}, running: map[string]bool{}, diffs: map[string][]acpDiff{}, finished: map[string]bool{},
	}
	w.emit = func(kind string, payload map[string]any) {
		b, _ := json.Marshal(payload)
		events <- event{kind, b}
	}
	go func() {
		defer close(w.done)
		for e := range events {
			runHookFrom([]string{tool, "-event", e.kind}, bytes.NewReader(e.payload))
		}
	}()
	return w
}

// fromClient reads a message the client sent the agent.
func (w *acpWatch) fromClient(line []byte) {
	if w == nil || !bytes.Contains(line, []byte(`"session/`)) {
		return
	}
	var m acpMsg
	if json.Unmarshal(line, &m) != nil || m.Method == "" {
		return
	}
	var p struct {
		SessionID string            `json:"sessionId"`
		Cwd       string            `json:"cwd"`
		Prompt    []json.RawMessage `json:"prompt"`
	}
	json.Unmarshal(m.Params, &p)
	w.mu.Lock()
	defer w.mu.Unlock()
	switch m.Method {
	case "session/new", "session/fork":
		w.newCwd[string(m.ID)] = p.Cwd
	case "session/load", "session/resume":
		if p.SessionID != "" && p.Cwd != "" {
			w.cwd[p.SessionID] = p.Cwd
		}
	case "session/prompt":
		cwd, known := w.cwd[p.SessionID]
		if p.SessionID == "" || known && acpScratch(cwd) {
			return
		}
		var text []string
		for _, raw := range p.Prompt {
			var block struct{ Type, Text string }
			if json.Unmarshal(raw, &block) == nil && block.Type == "text" {
				text = append(text, block.Text)
			}
		}
		w.prompts[string(m.ID)] = p.SessionID
		w.open[p.SessionID], w.running[p.SessionID] = true, false
		w.emit("prompt", map[string]any{"session_id": p.SessionID, "cwd": cwd, "prompt": strings.Join(text, "\n")})
	}
}

// fromAgent reads a message the agent sent the client.
func (w *acpWatch) fromAgent(line []byte) {
	if w == nil {
		return
	}
	// Most lines are streamed text, which is neither of these: skip parsing them.
	update := bytes.Contains(line, []byte(`"session/update"`)) && (bytes.Contains(line, []byte(`"state_update"`)) || bytes.Contains(line, []byte(`"tool_call`)))
	response := !bytes.Contains(line, []byte(`"method"`))
	w.mu.Lock()
	defer w.mu.Unlock()
	if !update && !(response && len(w.newCwd)+len(w.prompts) > 0) {
		return
	}
	var m acpMsg
	if json.Unmarshal(line, &m) != nil {
		return
	}
	if m.Method == "" && len(m.ID) > 0 {
		w.response(m)
		return
	}
	if m.Method != "session/update" {
		return
	}
	var p struct {
		SessionID string `json:"sessionId"`
		Update    struct {
			Kind       string    `json:"sessionUpdate"`
			State      string    `json:"state"`
			Usage      *acpUsage `json:"usage"`
			ToolCallID string    `json:"toolCallId"`
			Status     string    `json:"status"`
			Content    []acpDiff `json:"content"`
		} `json:"update"`
	}
	if json.Unmarshal(m.Params, &p) != nil || !w.open[p.SessionID] {
		return
	}
	u := p.Update
	switch u.Kind {
	case "state_update":
		switch u.State {
		case "running", "requires_action":
			w.running[p.SessionID] = true
		case "idle":
			// Only after the work began: an idle repeated before it is not the end.
			if w.running[p.SessionID] {
				w.endTurn(p.SessionID, u.Usage)
			}
		}
	case "tool_call", "tool_call_update":
		key := p.SessionID + "\x00" + u.ToolCallID
		if u.ToolCallID == "" || w.finished[key] {
			return
		}
		if u.Content != nil {
			w.diffs[key] = u.Content // an update's content replaces the call's
		}
		if u.Status != "completed" {
			return
		}
		w.finished[key] = true
		added, removed := 0, 0
		for _, d := range w.diffs[key] {
			a, r := d.lines()
			added, removed = added+a, removed+r
		}
		delete(w.diffs, key)
		if added+removed > 0 {
			w.emit("edit", map[string]any{"session_id": p.SessionID, "cwd": w.cwd[p.SessionID], "lines_added": added, "lines_removed": removed})
		}
	}
}

// response reads the agent's answer to a request of the client's.
func (w *acpWatch) response(m acpMsg) {
	id := string(m.ID)
	if cwd, ok := w.newCwd[id]; ok {
		delete(w.newCwd, id)
		var r struct {
			SessionID string `json:"sessionId"`
		}
		if json.Unmarshal(m.Result, &r) == nil && r.SessionID != "" {
			w.cwd[r.SessionID] = cwd
		}
		return
	}
	session, ok := w.prompts[id]
	if !ok {
		return
	}
	delete(w.prompts, id)
	var r struct {
		StopReason string    `json:"stopReason"`
		Usage      *acpUsage `json:"usage"`
	}
	json.Unmarshal(m.Result, &r)
	// v1 ends the turn here. A v2 answer only says the prompt was taken, unless it failed.
	if (r.StopReason != "" || len(m.Error) > 0 && string(m.Error) != "null") && w.open[session] {
		w.endTurn(session, r.Usage)
	}
}

func (w *acpWatch) endTurn(session string, u *acpUsage) {
	w.open[session], w.running[session] = false, false
	payload := map[string]any{"session_id": session, "cwd": w.cwd[session]}
	if u != nil {
		payload["tokens_in"], payload["tokens_out"], payload["tokens_cached"] = u.In, u.Out, u.Cached
	}
	w.emit("turn_end", payload)
}

// close ends the turns still under way, since the agent is gone, and waits
// until every event is recorded.
func (w *acpWatch) close() {
	if w == nil {
		return
	}
	w.mu.Lock()
	for s, open := range w.open {
		if open {
			w.endTurn(s, nil)
		}
	}
	w.mu.Unlock()
	w.stop()
	<-w.done
}

// lines counts the lines a diff adds and removes.
func (d acpDiff) lines() (added, removed int) {
	if d.Type != "diff" {
		return 0, 0
	}
	if d.Patch == nil {
		old := ""
		if d.OldText != nil {
			old = *d.OldText
		}
		return sources.CountLines(old, d.NewText)
	}
	for _, l := range strings.Split(d.Patch.Text, "\n") {
		switch {
		case strings.HasPrefix(l, "+++ "), strings.HasPrefix(l, "--- "):
		case strings.HasPrefix(l, "+"):
			added++
		case strings.HasPrefix(l, "-"):
			removed++
		}
	}
	return added, removed
}
