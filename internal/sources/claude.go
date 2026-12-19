package sources

import (
	"cmp"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/part-avocado/helios/internal/timeline"
)

// ClaudeParser parses one Claude Code transcript. A response saved more than
// once in the file counts once. Each counted response and edit is also noted
// as a claim, so Dedupe can drop the copies a resumed session carries over
// from another file; that lets files be parsed in parallel.
//
// The skills a session loads are noted on the event that loaded them, and
// only skills found on this computer: a skill Claude Code says it read
// from a folder, or one the agent asked for by name that has a SKILL.md
// here. A slash command that loads no skill, such as /clear, is not one.
func ClaudeParser() Parser {
	return func(r io.Reader, id string) (Raw, error) {
		out := Raw{Tool: "claude-code", ID: id}
		counted := map[string]bool{}
		// asked are the skills named this turn, by a slash command or a call
		// of the Skill tool, that no folder has been read for yet.
		var asked []askedSkill
		addSkill := func(i int, key string, s timeline.Skill) {
			out.Events[i].Skills = append(out.Events[i].Skills, s)
			out.claims = append(out.claims, claim{event: i, key: key, skill: s})
		}
		// endTurn notes each skill the agent called for this turn whose folder
		// Claude Code didn't name, if it is installed here.
		endTurn := func() {
			for _, a := range asked {
				if a.tool != "" {
					if s, ok := installedSkill(a.name, a.cwd); ok {
						addSkill(a.event, "skill\x00"+a.tool, s)
					}
				}
			}
			asked = asked[:0]
		}
		err := lines(r, func(b []byte) {
			var rec claudeRecord
			if decodeClaude(b, &rec) != nil || (rec.Type != "user" && rec.Type != "assistant") {
				return
			}
			t, ok := parseTime(rec.Timestamp)
			if !ok {
				return
			}
			if out.Cwd == "" {
				out.Cwd = rec.Cwd
			}
			if rec.IsSidechain {
				return
			}
			if rec.SessionID != "" {
				out.ID = rec.SessionID
			}
			msg := rec.Message
			ev := timeline.Event{Time: t, Kind: timeline.Agent}

			if rec.Type == "assistant" {
				key := msg.ID + "\x00" + rec.RequestID
				if u := msg.Usage; key != "\x00" && !counted[key] {
					counted[key] = true
					ev.In, ev.Out, ev.Cached = u.Input, u.Output, u.CacheCreate+u.CacheRead
					out.claims = append(out.claims, claim{event: len(out.Events), key: key, in: ev.In, out: ev.Out, cached: ev.Cached})
				}
				var edit Edit
				var calls []struct {
					Type  string          `json:"type"`
					ID    string          `json:"id"`
					Name  string          `json:"name"`
					Input json.RawMessage `json:"input"`
				}
				json.Unmarshal(msg.Content, &calls)
				for _, c := range calls {
					if c.Type != "tool_use" || counted["tool\x00"+c.ID] {
						continue
					}
					if c.Name == "Skill" && c.ID != "" {
						var in struct{ Skill, Command string }
						json.Unmarshal(c.Input, &in)
						asked = append(asked, askedSkill{name: cmp.Or(in.Skill, in.Command), event: len(out.Events), tool: c.ID, cwd: rec.Cwd})
					}
					if e, ok := claudeEdit(c.Name, c.Input); ok {
						if c.ID != "" {
							counted["tool\x00"+c.ID] = true
							out.claims = append(out.claims, claim{event: len(out.Events), key: "tool\x00" + c.ID, edit: e})
						}
						edit.merge(e)
					}
				}
				out.addAgent(ev, edit)
				return
			}
			text, human := rec.prompt(msg.Content)
			if human {
				endTurn()
			}
			if m := commandName.FindStringSubmatch(text); m != nil {
				asked = append(asked, askedSkill{name: m[1]})
			}
			loaded, hasDir := skillDir(msg.Content)
			if !human {
				out.Events = append(out.Events, ev)
			} else {
				ev.Kind = timeline.Human
				out.addPrompt(ev, text)
			}
			// Claude Code adds the line itself; a person who types it loads nothing.
			if hasDir && !human && rec.UUID != "" {
				// Named as it was asked for, which keeps a plugin's name in front.
				name := filepath.Base(loaded)
				if i := slices.IndexFunc(asked, func(a askedSkill) bool { return a.name == name || strings.HasSuffix(a.name, ":"+name) }); i >= 0 {
					name = asked[i].name
					asked = slices.Delete(asked, i, i+1)
				}
				if source := skillSource(loaded); source != "" && skillName.MatchString(name) {
					addSkill(len(out.Events)-1, "skill\x00"+rec.UUID, timeline.Skill{Name: name, Source: source})
				}
			}
		})
		endTurn()
		return out, err
	}
}

type askedSkill struct {
	name  string
	event int    // the event that called the Skill tool
	tool  string // the call's ID, or "" for a slash command
	cwd   string
}

var (
	commandName = regexp.MustCompile(`<command-name>/?([^<\s]+)</command-name>`)
	// skillName is a name a skill may have; anything else is left out.
	skillName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,99}$`)
)

const skillDirLine = "Base directory for this skill: "

// skillDir is the folder Claude Code says it read a skill from, in the
// text it adds to the conversation with the skill's instructions.
func skillDir(content json.RawMessage) (string, bool) {
	var texts []string
	var s string
	if json.Unmarshal(content, &s) == nil {
		texts = []string{s}
	} else {
		var blocks []struct{ Type, Text string }
		json.Unmarshal(content, &blocks)
		for _, b := range blocks {
			if b.Type == "text" {
				texts = append(texts, b.Text)
			}
		}
	}
	for _, t := range texts {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(t), skillDirLine); ok {
			dir, _, _ := strings.Cut(rest, "\n")
			return strings.TrimSpace(dir), true
		}
	}
	return "", false
}

// claudeConfig is Claude Code's own folder: $CLAUDE_CONFIG_DIR, or ~/.claude.
func claudeConfig() string {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".claude")
}

// skillSource says where the skill in dir was installed: personal for one in
// Claude Code's own folder, project for one in a project's .claude folder,
// and plugin for one a plugin brought. It is "" for anywhere else.
func skillSource(dir string) string {
	slash := func(p string) string { return strings.TrimSuffix(strings.ReplaceAll(p, `\`, "/"), "/") }
	dir = slash(dir)
	parent := path.Dir(dir)
	config := slash(claudeConfig())
	switch {
	case path.Base(parent) != "skills":
		return ""
	case path.Dir(parent) == config:
		return "personal"
	case strings.HasPrefix(dir, config+"/plugins/"):
		return "plugin"
	case path.Base(path.Dir(parent)) == ".claude":
		return "project"
	}
	return ""
}

// installedSkill finds the skill the agent called for by name, as Claude
// Code would: a plugin's when the name has the plugin in front, else the
// person's own, else the project's, in cwd's .claude folder or one above it.
func installedSkill(name, cwd string) (timeline.Skill, bool) {
	if !skillName.MatchString(name) {
		return timeline.Skill{}, false
	}
	config := claudeConfig()
	if plugin, skill, ok := strings.Cut(name, ":"); ok {
		for _, p := range pluginSkills(config) {
			if path.Base(p) == skill && slices.Contains(strings.Split(p, "/"), plugin) {
				return timeline.Skill{Name: name, Source: "plugin"}, true
			}
		}
		return timeline.Skill{}, false
	}
	has := func(dir string) bool {
		_, err := os.Stat(filepath.Join(dir, "skills", name, "SKILL.md"))
		return err == nil
	}
	if has(config) {
		return timeline.Skill{Name: name, Source: "personal"}, true
	}
	for dir := cwd; dir != "" && filepath.IsAbs(dir); dir = filepath.Dir(dir) {
		if has(filepath.Join(dir, ".claude")) {
			return timeline.Skill{Name: name, Source: "project"}, true
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	return timeline.Skill{}, false
}

var pluginSkillDirs sync.Map // Claude Code's folder: the folders of its plugins' skills

// pluginSkills lists the folders of the skills installed plugins brought,
// with forward slashes, read once a run.
func pluginSkills(config string) []string {
	if v, ok := pluginSkillDirs.Load(config); ok {
		return v.([]string)
	}
	var dirs []string
	filepath.WalkDir(filepath.Join(config, "plugins"), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() == "SKILL.md" {
			dirs = append(dirs, filepath.ToSlash(filepath.Dir(p)))
		}
		return nil
	})
	pluginSkillDirs.Store(config, dirs)
	return dirs
}

type claudeRecord struct {
	Type             string          `json:"type"`
	Timestamp        string          `json:"timestamp"`
	Cwd              string          `json:"cwd"`
	SessionID        string          `json:"sessionId"`
	RequestID        string          `json:"requestId"`
	UUID             string          `json:"uuid"`
	IsMeta           bool            `json:"isMeta"`
	IsSidechain      bool            `json:"isSidechain"`
	IsCompactSummary bool            `json:"isCompactSummary"`
	Origin           json.RawMessage `json:"origin"`
	// Message is decoded with the record, in one pass over the line.
	Message claudeMessage `json:"message"`
}

// decodeClaude decodes one transcript line. A message whose fields have
// unexpected types keeps the fields it could read, as when it was decoded
// apart from the record.
func decodeClaude(b []byte, rec *claudeRecord) error {
	err := json.Unmarshal(b, rec)
	if te, ok := err.(*json.UnmarshalTypeError); ok && (te.Field == "message" || strings.HasPrefix(te.Field, "message.")) {
		return nil
	}
	return err
}

type claudeMessage struct {
	ID      string          `json:"id"`
	Content json.RawMessage `json:"content"`
	Usage   struct {
		Input       int64 `json:"input_tokens"`
		CacheCreate int64 `json:"cache_creation_input_tokens"`
		CacheRead   int64 `json:"cache_read_input_tokens"`
		Output      int64 `json:"output_tokens"`
	} `json:"usage"`
}

func (rec claudeRecord) prompt(content json.RawMessage) (string, bool) {
	var origin struct {
		Kind string `json:"kind"`
	}
	hasOrigin := len(rec.Origin) > 0 && string(rec.Origin) != "null" && json.Unmarshal(rec.Origin, &origin) == nil
	text, typed := typedText(content)
	human := !rec.IsMeta && !rec.IsSidechain && !rec.IsCompactSummary && !PaseoRelayed(allText(content)) &&
		((hasOrigin && origin.Kind == "human") || (!hasOrigin && typed))
	return text, human
}

var injected = []string{
	"<task-notification>", "<teammate-message", "Another Claude session sent a message",
	"<local-command-stdout>", "<local-command-stderr>", "<local-command-caveat>",
	"<bash-stdout>", "<bash-stderr>", "<system-reminder>",
}

func typedText(content json.RawMessage) (string, bool) {
	var s string
	if json.Unmarshal(content, &s) == nil {
		return s, !isInjected(s)
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(content, &blocks) != nil {
		return "", false
	}
	var parts []string
	typed := false
	for _, b := range blocks {
		switch {
		case b.Type == "text" && !isInjected(b.Text):
			parts, typed = append(parts, b.Text), true
		case b.Type == "image":
			typed = true
		}
	}
	return strings.Join(parts, "\n"), typed
}

// allText is all of a message's text, even what typedText leaves out.
func allText(content json.RawMessage) string {
	var s string
	if json.Unmarshal(content, &s) == nil {
		return s
	}
	var blocks []struct{ Type, Text string }
	json.Unmarshal(content, &blocks)
	var parts []string
	for _, b := range blocks {
		if b.Type == "text" {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func isInjected(s string) bool {
	return strings.TrimSpace(s) == "" || Injected(s)
}

func Injected(s string) bool {
	s = strings.TrimSpace(s)
	for _, p := range injected {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return PaseoRelayed(s)
}
