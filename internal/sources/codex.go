package sources

import (
	"encoding/json"
	"io"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/part-avocado/helios/internal/timeline"
)

// ParseCodex parses one Codex session log from $CODEX_HOME, or ~/.codex.
func ParseCodex(r io.Reader, id string) (Raw, error) { return CodexParser("")(r, id) }

// CodexParser parses one Codex session log found in the Codex home home,
// whose own skills are personal and whose plugins' skills are plugins'.
//
// A skill loads, once a turn and not in a subagent's session, when:
//   - the person picks it: Codex adds a user message that opens with
//     <skill><name>…</name><path>…/SKILL.md</path>;
//   - a command reads its SKILL.md;
//   - a command runs a script in its scripts folder, as Codex itself tells
//     one (codex-rs/skills/src/invocation.rs): a runner such as python or
//     bash, then a script as the first word after the runner's flags;
//   - a call of the skills.read tool returns its folder as skill_root.
func CodexParser(home string) Parser {
	return func(r io.Reader, id string) (Raw, error) { return parseCodex(r, id, home) }
}

func parseCodex(r io.Reader, id, home string) (Raw, error) {
	out := Raw{Tool: "codex", ID: id}
	subagent, seenMeta := false, false
	var lastIn, lastOut, lastCached int64
	patched := map[string]bool{}
	var turnSkills []timeline.Skill // the skills this turn loaded so far
	reads := map[string]bool{}      // skills.read calls waiting for their output
	// load counts the skill whose SKILL.md is file, relative to dir, under key.
	load := func(ev *timeline.Event, file, dir, key string) {
		s, ok := skillAt(file, dir, home)
		if !ok || slices.Contains(turnSkills, s) {
			return
		}
		turnSkills = append(turnSkills, s)
		ev.Skills = append(ev.Skills, s)
		if key != "" {
			out.claims = append(out.claims, claim{event: len(out.Events), key: "skill\x00" + key + "\x00" + s.Name, skill: s})
		}
	}
	// A turn's context and the person's message, which Codex writes as the
	// turn starts, are input to the agent, not its work: counted as agent
	// output they would take the time before each prompt. The skills such a
	// line loads go on the next event, at whose index load claimed them.
	var carried []timeline.Skill
	var carriedAt time.Time
	carry := func(ev *timeline.Event) {
		ev.Skills, carried = append(carried, ev.Skills...), nil
	}
	err := lines(r, func(b []byte) {
		var rec struct {
			Timestamp string `json:"timestamp"`
			Type      string `json:"type"`
			Payload   struct {
				Type         string          `json:"type"`
				ID           string          `json:"id"`
				Cwd          string          `json:"cwd"`
				Source       json.RawMessage `json:"source"`
				ThreadSource string          `json:"thread_source"`
				Message      json.RawMessage `json:"message"`
				Item         json.RawMessage `json:"item"`
				Info         json.RawMessage `json:"info"`
				Git          json.RawMessage `json:"git"`
				Name         string          `json:"name"`
				Namespace    string          `json:"namespace"`
				Role         string          `json:"role"`
				Action       json.RawMessage `json:"action"`
				CallID       string          `json:"call_id"`
				Input        string          `json:"input"`
				Arguments    string          `json:"arguments"`
			} `json:"payload"`
		}
		if json.Unmarshal(b, &rec) != nil {
			return
		}
		p := rec.Payload
		switch rec.Type {
		case "session_meta":
			if seenMeta {
				return
			}
			seenMeta = true
			var git struct {
				RepositoryURL string `json:"repository_url"`
			}
			json.Unmarshal(p.Git, &git)
			out.Cwd, out.GitURL = p.Cwd, git.RepositoryURL
			if p.ID != "" {
				out.ID = p.ID
			}
			var src string
			subagent = (p.ThreadSource != "" && p.ThreadSource != "user") || (len(p.Source) > 0 && json.Unmarshal(p.Source, &src) != nil)
			return
		case "turn_context":
			if p.Cwd != "" {
				out.Cwd = p.Cwd
			}
		}
		t, ok := parseTime(rec.Timestamp)
		if !ok {
			return
		}
		ev := timeline.Event{Time: t, Kind: timeline.Agent}
		if rec.Type == "response_item" && (p.Type == "custom_tool_call" || p.Type == "function_call") && !patched[p.CallID] {
			if patch, ok := findPatch(p.Input + p.Arguments); ok {
				if p.CallID != "" {
					patched[p.CallID] = true
				}
				carry(&ev)
				out.addAgent(ev, patchEdit(patch))
				return
			}
			// A skill loads when a command reads its SKILL.md; it counts once a
			// turn, and not in a subagent's session, as in Claude Code's.
			if !subagent && len(p.Input+p.Arguments) <= skillArgLimit {
				for _, file := range skillFiles(p.Input + p.Arguments) {
					load(&ev, file, out.Cwd, p.CallID)
				}
			}
		}
		if rec.Type == "response_item" && !subagent {
			switch {
			case p.Type == "message" && p.Role == "user":
				var m struct {
					Payload struct{ Content []struct{ Text string } }
				}
				json.Unmarshal(b, &m)
				for _, b := range m.Payload.Content {
					if m := codexPicked.FindStringSubmatch(strings.TrimSpace(b.Text)); m != nil {
						load(&ev, strings.TrimSpace(m[1]), out.Cwd, "pick\x00"+rec.Timestamp)
					}
				}
			case p.Type == "function_call" && p.Namespace == "skills" && p.Name == "read":
				var a struct{ Resource string }
				json.Unmarshal([]byte(p.Arguments), &a)
				if p.CallID != "" && (a.Resource == "" || path.Base(a.Resource) == "SKILL.md") {
					reads[p.CallID] = true
				}
			case p.Type == "function_call_output" && reads[p.CallID]:
				delete(reads, p.CallID)
				var o struct {
					Payload struct{ Output json.RawMessage }
				}
				json.Unmarshal(b, &o)
				var res struct {
					SkillRoot string `json:"skill_root"`
				}
				if json.Unmarshal([]byte(outputText(o.Payload.Output)), &res) == nil && res.SkillRoot != "" {
					load(&ev, filepath.Join(res.SkillRoot, "SKILL.md"), out.Cwd, p.CallID)
				}
			case p.Type == "local_shell_call" || p.Type == "function_call" && p.Namespace == "" && slices.Contains(codexShells, p.Name):
				for _, run := range codexCommands(p.Arguments, p.Action, out.Cwd) {
					if file, ok := codexScript(run.words, run.dir, 0); ok {
						load(&ev, file, run.dir, p.CallID)
					}
				}
			}
		}
		if rec.Type == "turn_context" || rec.Type == "response_item" && p.Type == "message" && (p.Role == "user" || p.Role == "developer") ||
			rec.Type == "event_msg" && p.Type == "task_started" {
			carried, carriedAt = append(carried, ev.Skills...), t
			return
		}
		carry(&ev)
		if rec.Type != "event_msg" {
			out.Events = append(out.Events, ev)
			return
		}
		switch p.Type {
		case "token_count":
			var info struct {
				Total struct {
					Input  int64 `json:"input_tokens"`
					Cached int64 `json:"cached_input_tokens"`
					Output int64 `json:"output_tokens"`
				} `json:"total_token_usage"`
			}
			if json.Unmarshal(p.Info, &info) == nil && (info.Total.Input > lastIn || info.Total.Output > lastOut) {
				// Codex's input_tokens includes the cached part; count it apart.
				cached := min(max(0, info.Total.Cached-lastCached), max(0, info.Total.Input-lastIn))
				ev.In, ev.Out, ev.Cached = max(0, info.Total.Input-lastIn)-cached, max(0, info.Total.Output-lastOut), cached
				lastIn, lastOut, lastCached = info.Total.Input, info.Total.Output, max(lastCached, info.Total.Cached)
			}
		case "user_message", "item_completed":
			text, ok := codexPrompt(p.Type, p.Message, p.Item)
			if ok && !subagent && !PaseoRelayed(text) {
				turnSkills = turnSkills[:0]
				ev.Kind = timeline.Human
				out.addPrompt(ev, text)
				return
			}
		}
		out.Events = append(out.Events, ev)
	})
	if len(carried) > 0 {
		out.Events = append(out.Events, timeline.Event{Time: carriedAt, Kind: timeline.Agent, Skills: carried})
	}
	return out, err
}

func codexPrompt(typ string, message, item json.RawMessage) (string, bool) {
	if typ == "user_message" {
		var s string
		json.Unmarshal(message, &s)
		return s, true
	}
	var it struct {
		Type    string `json:"type"`
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if json.Unmarshal(item, &it) != nil && it.Type == "" {
		return "", false
	}
	if it.Type != "UserMessage" {
		return "", false
	}
	var parts []string
	for _, c := range it.Content {
		parts = append(parts, c.Text)
	}
	return strings.Join(parts, "\n"), true
}

var (
	// codexPicked is the start of what Codex adds to the conversation with
	// the instructions of a skill the person picked.
	codexPicked = regexp.MustCompile(`^<skill>\s*<name>[^<\n]*</name>\s*<path>([^<\n]*)</path>`)
	codexShells = []string{"exec_command", "shell", "shell_command"}
	// codexRunners and codexScriptTypes are those Codex counts as running a skill's script.
	codexRunners     = map[string]bool{"python": true, "python3": true, "bash": true, "zsh": true, "sh": true, "node": true, "deno": true, "ruby": true, "perl": true, "pwsh": true}
	codexScriptTypes = []string{".py", ".sh", ".js", ".ts", ".rb", ".pl", ".ps1"}
)

type codexRun struct {
	words []string
	dir   string
}

// codexCommands are the commands a shell call runs, each as its words and
// the folder it runs in: its workdir, relative to cwd, or cwd. The command
// is a string or a list of words, in the call's arguments or, for a local
// shell call, its action.
func codexCommands(args string, action json.RawMessage, cwd string) []codexRun {
	var out []codexRun
	for _, raw := range [][]byte{[]byte(args), action} {
		var v map[string]any
		if len(raw) > skillArgLimit || json.Unmarshal(raw, &v) != nil {
			continue
		}
		dir := cwd
		for _, k := range []string{"workdir", "working_directory"} {
			if d, ok := v[k].(string); ok && d != "" {
				if dir = d; !filepath.IsAbs(d) && cwd != "" {
					dir = filepath.Join(cwd, d)
				}
			}
		}
		for _, k := range []string{"cmd", "command"} {
			switch x := v[k].(type) {
			case string:
				out = append(out, codexRun{shellSplit(x), dir})
			case []any:
				var words []string
				for _, w := range x {
					if s, ok := w.(string); ok {
						words = append(words, s)
					}
				}
				out = append(out, codexRun{words, dir})
			}
		}
	}
	return out
}

// codexScript returns the SKILL.md beside the script words run, if they
// start with a runner and the first word after its flags is a script in a
// skill's scripts folder, <skills>/<skill>/scripts/…. A shell's -c command,
// as in bash -lc "python3 …", is read the same way.
func codexScript(words []string, dir string, depth int) (string, bool) {
	if len(words) < 2 {
		return "", false
	}
	runner := strings.TrimSuffix(strings.ToLower(path.Base(strings.ReplaceAll(words[0], `\`, "/"))), ".exe")
	if !codexRunners[runner] {
		return "", false
	}
	for i, w := range words[1:] {
		isShell := runner == "bash" || runner == "zsh" || runner == "sh" || runner == "pwsh"
		if isShell && depth == 0 && i+2 < len(words) && (strings.HasPrefix(w, "-") && !strings.HasPrefix(w, "--") && strings.HasSuffix(w, "c") || strings.EqualFold(w, "-Command")) {
			return codexScript(shellSplit(words[i+2]), dir, depth+1)
		}
		if w == "--" || strings.HasPrefix(w, "-") {
			continue
		}
		lower := strings.ToLower(w)
		if !slices.ContainsFunc(codexScriptTypes, func(ext string) bool { return strings.HasSuffix(lower, ext) }) {
			return "", false
		}
		file := filepath.FromSlash(strings.ReplaceAll(w, `\`, "/"))
		if !filepath.IsAbs(file) {
			if dir == "" {
				return "", false
			}
			file = filepath.Join(dir, file)
		}
		parts := strings.Split(filepath.ToSlash(file), "/")
		for j := len(parts) - 2; j >= 2; j-- {
			if parts[j] == "scripts" && (parts[j-2] == "skills" || parts[j-2] == "skill") {
				return filepath.FromSlash(strings.Join(parts[:j], "/") + "/SKILL.md"), true
			}
		}
		return "", false
	}
	return "", false
}

// shellSplit splits a command into words as a shell would, near enough:
// quotes group words, and a backslash escapes a quote or a space. It does
// not end at ;, &&, or |: as in Codex's own count, only how a command
// starts tells what it runs.
func shellSplit(s string) []string {
	var words []string
	var w strings.Builder
	inWord := false
	var quote rune
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case quote != '\'' && r == '\\' && i+1 < len(rs) && strings.ContainsRune(`"' \`, rs[i+1]):
			i++
			w.WriteRune(rs[i])
			inWord = true
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			w.WriteRune(r)
		case r == '\'' || r == '"':
			quote, inWord = r, true
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			if inWord {
				words = append(words, w.String())
				w.Reset()
				inWord = false
			}
		default:
			w.WriteRune(r)
			inWord = true
		}
	}
	if inWord {
		words = append(words, w.String())
	}
	return words
}

// outputText is a tool call's output as Codex logs it: a string, a list of
// content items, or an object holding its content.
func outputText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var items []struct{ Text string }
	if json.Unmarshal(raw, &items) == nil {
		var parts []string
		for _, it := range items {
			parts = append(parts, it.Text)
		}
		return strings.Join(parts, "")
	}
	var o struct{ Content json.RawMessage }
	if json.Unmarshal(raw, &o) == nil && len(o.Content) > 0 {
		return outputText(o.Content)
	}
	return ""
}
