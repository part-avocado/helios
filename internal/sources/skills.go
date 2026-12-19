package sources

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/part-avocado/helios/internal/timeline"
)

// Skills in other tools' transcripts. Most tools load a skill by reading its
// SKILL.md with a tool call, or by calling a skill tool with its name, and
// write the call into the transcript their turn-end hook names. A skill
// counts when such a call names a SKILL.md installed on this computer, in a
// skills folder:
//
//   - personal: in a dot folder of the home folder, such as ~/.copilot,
//     ~/.agents, ~/.config/amp, or ~/.codeium/windsurf;
//   - project: in a dot folder of a project, such as .github or .agents;
//   - plugin: under a plugins or extensions folder of one of those.
//
// Prose is not read: text a person or the agent wrote, a tool's output, and
// the list of skills a tool puts in its instructions. Skills built into a
// tool, and ones in a cache, count nothing.

// skillTools are the names tools give the tool that loads a skill by name.
var skillTools = map[string]bool{"Skill": true, "skill": true, "activate_skill": true, "use_skill": true, "load_skill": true}

// proseKeys hold text, never a call: what a person or agent wrote, and what
// a tool returned or found.
var proseKeys = map[string]bool{"text": true, "content": true, "message": true, "response": true, "prompt": true, "user_response": true,
	"output": true, "result": true, "stdout": true, "stderr": true, "summary": true, "thinking": true, "reasoning": true,
	"results": true, "matches": true, "search_results": true, "entries": true}

// writeKeys mark a call that writes a file: writing a SKILL.md is not loading it.
var writeKeys = []string{"contents", "file_text", "new_content", "new_string", "new_str", "old_string", "old_str", "patch", "diff", "code_edit", "edits"}

// A string longer than this is prose too, such as instructions listing every skill.
const skillArgLimit = 2000

// A JSON line naming this many skills or more lists them; no call loads that many.
// A list under a key that names skills, such as "skills", lists them too.
const skillListing = 3

// SkillMark is how far a transcript has been read for skills: the bytes and
// lines of a transcript of JSON lines, with a hash of the bytes just before
// Offset to tell when the file was written anew; or the loads found in one
// JSON document. Lines is 0 when it is not known, as after a read of only
// the end of a long transcript.
type SkillMark struct {
	Offset int64  `json:"offset,omitempty"`
	Lines  int    `json:"lines,omitempty"`
	Tail   string `json:"tail,omitempty"`
	Loads  int    `json:"loads,omitempty"`
}

const (
	// skillTail is how much of a transcript of JSON lines a first read reads.
	skillTail = 8 << 20
	// skillWhole is how much of a transcript helios reads whole: one JSON
	// document, or a file of JSON lines written anew.
	skillWhole = 32 << 20
)

// TranscriptSkills returns the skills the transcript at path shows loaded
// since mark, once each, and the mark to read from next time. cwd is the
// folder relative paths are in.
//
// A transcript of JSON lines may be written anew, as Windsurf's is each
// turn: then the lines read before are skipped, and when it holds fewer of
// them, as after a turn was undone, it shows nothing new. A skill counted
// once is never counted again.
func TranscriptSkills(path, cwd string, mark SkillMark) ([]timeline.Skill, SkillMark) {
	f, err := os.Open(path)
	if err != nil {
		return nil, mark
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		return nil, mark
	}
	size := st.Size()
	head := make([]byte, 64<<10)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	firstLine, _, _ := bytes.Cut(head, []byte("\n"))
	var loads []skillLoad
	if t := string(bytes.TrimSpace(firstLine)); t == "{" || t == "[" {
		// One indented JSON document, such as Gemini CLI's: written whole each time.
		if size > skillWhole {
			return nil, mark
		}
		f.Seek(0, io.SeekStart)
		var doc any
		if json.NewDecoder(f).Decode(&doc) != nil {
			return nil, mark
		}
		for _, part := range docParts(doc) {
			loads = append(loads, partLoads(part, cwd)...)
		}
		from := min(mark.Loads, len(loads))
		return onceEach(loads[from:]), SkillMark{Loads: len(loads)}
	}
	// tail hashes the bytes just before off.
	tail := func(off int64) string {
		buf := make([]byte, min(off, 64))
		f.ReadAt(buf, off-int64(len(buf)))
		sum := sha256.Sum256(buf)
		return hex.EncodeToString(sum[:8])
	}
	start, lines, skip := int64(0), mark.Lines, 0
	switch {
	case mark.Offset == 0: // a first read
		start = max(0, size-skillTail)
	case mark.Offset <= size && tail(mark.Offset) == mark.Tail:
		start = mark.Offset
	case mark.Lines == 0 || size > skillWhole:
		// Written anew, with no telling which lines are new.
		return nil, SkillMark{Offset: size, Tail: tail(size)}
	default:
		lines, skip = 0, mark.Lines
	}
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return nil, mark
	}
	b, err := io.ReadAll(io.LimitReader(f, size-start))
	if err != nil {
		return nil, mark
	}
	if start > 0 && mark.Offset == 0 {
		// The read starts mid-line, so the first line goes unread, and how
		// many lines come before is not known.
		_, b, _ = bytes.Cut(b, []byte("\n"))
		lines = 0
	}
	read := int64(len(b))
	// A last line still being written is read next time.
	if i := bytes.LastIndexByte(b, '\n'); i < len(b)-1 && !json.Valid(b[i+1:]) {
		read = int64(i + 1)
	}
	known := start == 0 || lines > 0
	for line := range bytes.SplitSeq(b[:read], []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		lines++
		if skip > 0 {
			skip--
			continue
		}
		var v any
		if json.Unmarshal(line, &v) == nil {
			loads = append(loads, partLoads(v, cwd)...)
		}
	}
	end := size - int64(len(b)) + read
	next := SkillMark{Offset: end, Tail: tail(end)}
	if known {
		next.Lines = lines
	}
	return onceEach(loads), next
}

// partLoads are the skills one line of a transcript, or one part of a
// document, shows loaded: none when it names so many that it lists them.
func partLoads(v any, cwd string) []skillLoad {
	var found []skillLoad
	walkSkills(v, "", cwd, func(s timeline.Skill, byName bool) { found = append(found, skillLoad{s, byName}) })
	if len(onceEach(found)) >= skillListing {
		return nil
	}
	return found
}

// docParts splits a transcript written as one JSON document into the parts
// a transcript of lines would have: each item of its lists, such as each of
// Gemini CLI's messages, and each other field, with a list of skills whole.
func docParts(doc any) []any {
	m, ok := doc.(map[string]any)
	if !ok {
		if list, ok := doc.([]any); ok {
			return list
		}
		return []any{doc}
	}
	var out []any
	for k, v := range m {
		if list, ok := v.([]any); ok && !strings.Contains(strings.ToLower(k), "skill") {
			out = append(out, list...)
		} else {
			out = append(out, map[string]any{k: v})
		}
	}
	return out
}

type skillLoad struct {
	skill  timeline.Skill
	byName bool // asked for by name, and found on disk by it
}

// onceEach is each skill of loads once, in order. One asked for by name is
// left out when a SKILL.md read names a skill of that name: the read says
// where it really came from.
func onceEach(loads []skillLoad) []timeline.Skill {
	var out []timeline.Skill
	for _, l := range loads {
		if slices.Contains(out, l.skill) || l.byName && slices.ContainsFunc(loads, func(o skillLoad) bool { return !o.byName && o.skill.Name == l.skill.Name }) {
			continue
		}
		out = append(out, l.skill)
	}
	return out
}

// walkSkills calls add for each skill v shows loaded: a call of a skill
// tool, or a SKILL.md path in a short string that is not prose.
func walkSkills(v any, key, cwd string, add func(timeline.Skill, bool)) {
	switch x := v.(type) {
	case map[string]any:
		if name := skillToolArg(x); name != "" {
			if s, ok := SkillNamed(name, cwd); ok {
				add(s, true)
			}
		}
		if slices.ContainsFunc(writeKeys, func(k string) bool { _, ok := x[k]; return ok }) {
			return
		}
		for k, c := range x {
			if _, list := c.([]any); list && strings.Contains(strings.ToLower(k), "skill") {
				continue // a list of skills, such as those a session can load
			}
			walkSkills(c, k, cwd, add)
		}
	case []any:
		for _, c := range x {
			walkSkills(c, key, cwd, add)
		}
	case string:
		if proseKeys[key] || len(x) > skillArgLimit {
			return
		}
		for _, file := range skillFiles(x) {
			if s, ok := skillAt(file, cwd); ok {
				add(s, false)
			}
		}
	}
}

// skillToolArg is the skill a call of a skill tool asks for, or "".
func skillToolArg(call map[string]any) string {
	named := false
	for _, k := range []string{"name", "tool", "toolName", "tool_name"} {
		if s, _ := call[k].(string); skillTools[s] {
			named = true
		}
	}
	if !named {
		return ""
	}
	for _, k := range []string{"input", "arguments", "args", "parameters"} {
		args := call[k]
		if s, ok := args.(string); ok {
			json.Unmarshal([]byte(s), &args)
		}
		m, _ := args.(map[string]any)
		for _, f := range []string{"skill", "name", "skill_name", "command"} {
			if s, _ := m[f].(string); s != "" {
				return strings.TrimPrefix(s, "/")
			}
		}
	}
	return ""
}

// skillFiles returns the SKILL.md paths s may name, with forward slashes:
// each word of it, as in a shell command, each quoted part of it, and s
// whole, for a path with a space in it. Only those that are files name a
// skill (skillAt).
func skillFiles(s string) []string {
	if !strings.Contains(s, "SKILL.md") {
		return nil
	}
	s = strings.ReplaceAll(s, `\`, "/")
	words := strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune("\"'`=(),;<>|&", r) })
	if whole := strings.TrimSpace(s); strings.Contains(whole, " ") && !strings.ContainsAny(whole, "\n\"'`") {
		words = append(words, whole)
	}
	for _, m := range quotedSkillFile.FindAllStringSubmatch(s, -1) {
		words = append(words, m[1])
	}
	var out []string
	for _, w := range words {
		if !strings.HasSuffix(w, "/SKILL.md") {
			continue
		}
		if u, ok := strings.CutPrefix(w, "file://"); ok {
			if p, err := url.PathUnescape(u); err == nil {
				u = p
			}
			if len(u) > 2 && u[0] == '/' && u[2] == ':' {
				u = u[1:] // file:///C:/...
			}
			w = u
		}
		out = append(out, w)
	}
	return out
}

// quotedSkillFile is a quoted SKILL.md path, as in cat 'My Skills/x/SKILL.md'.
// In a JSON string its quote may be escaped, which reads as /" here.
var quotedSkillFile = regexp.MustCompile(`["']([^"'\n]+/SKILL\.md)/?["']`)

// skillAt is the skill whose SKILL.md is file, if it is installed here in a
// skills folder. A relative file is in cwd. homes are tool homes besides
// toolHomes, such as the Codex home a log was found in.
func skillAt(file, cwd string, homes ...string) (timeline.Skill, bool) {
	file = filepath.FromSlash(file)
	if !filepath.IsAbs(file) {
		if cwd == "" {
			return timeline.Skill{}, false
		}
		file = filepath.Join(cwd, file)
	}
	dir := filepath.Dir(filepath.Clean(file))
	folder := filepath.Dir(dir)
	name := filepath.Base(dir)
	if b := filepath.Base(folder); b != "skills" && b != "skill" || !skillName.MatchString(name) {
		return timeline.Skill{}, false
	}
	if st, err := os.Stat(file); err != nil || st.IsDir() {
		return timeline.Skill{}, false
	}
	source := skillOwner(filepath.Dir(folder), homes...)
	if source == "" {
		return timeline.Skill{}, false
	}
	return timeline.Skill{Name: name, Source: source}, true
}

// toolHomes are folders tools keep their settings in when told to keep them
// outside the home folder.
func toolHomes() []string {
	return []string{claudeConfig(), os.Getenv("CODEX_HOME"), os.Getenv("COPILOT_HOME")}
}

// skillOwner says where the folder that holds a skills folder puts its
// skills: personal, project, or plugin, or "" for anywhere else. homes are
// tool homes besides toolHomes.
func skillOwner(owner string, homes ...string) string {
	home, _ := os.UserHomeDir()
	// The folder and the homes are each taken as written and with links
	// resolved, as on macOS, whose temporary folders are links to /private.
	owners := []string{owner}
	if real, err := filepath.EvalSymlinks(owner); err == nil && real != owner {
		owners = append(owners, real)
	}
	under := func(base string) []string {
		for _, o := range owners {
			rel, err := filepath.Rel(base, o)
			if base == "" || err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				continue
			}
			return strings.Split(filepath.ToSlash(rel), "/")
		}
		return nil
	}
	var dirs []string
	for _, d := range append(toolHomes(), homes...) {
		if real, err := filepath.EvalSymlinks(d); d != "" && err == nil && real != d {
			dirs = append(dirs, real)
		}
		dirs = append(dirs, d)
	}
	for _, d := range dirs {
		if parts := under(d); parts != nil {
			if parts[0] == "." {
				return "personal"
			}
			if slices.Contains(parts, "plugins") || slices.Contains(parts, "extensions") {
				return "plugin"
			}
		}
	}
	if parts := under(home); parts != nil && strings.HasPrefix(parts[0], ".") && parts[0] != "." {
		switch {
		case parts[0] == ".cache":
			return "" // a tool's own skills, kept up to date by it
		case slices.Contains(parts, "plugins") || slices.Contains(parts, "extensions"):
			return "plugin"
		case len(parts) <= 2:
			return "personal"
		}
	}
	if strings.HasPrefix(filepath.Base(owner), ".") {
		return "project"
	}
	return ""
}

// SkillNamed finds the installed skill an agent asked for by name: the
// nearest project's, in a dot folder of cwd or of a folder above it, else
// the person's, in a dot folder of the home folder.
func SkillNamed(name, cwd string) (timeline.Skill, bool) {
	if !skillName.MatchString(name) || strings.Contains(name, ":") {
		return timeline.Skill{}, false
	}
	home, _ := os.UserHomeDir()
	var globs []string
	for dir := cwd; dir != "" && filepath.IsAbs(dir) && dir != home; dir = filepath.Dir(dir) {
		globs = append(globs, filepath.Join(dir, ".*"))
		if filepath.Dir(dir) == dir {
			break
		}
	}
	if home != "" {
		globs = append(globs, filepath.Join(home, ".*"), filepath.Join(home, ".config", "*"), filepath.Join(home, ".codeium", "*"))
	}
	for _, d := range toolHomes() {
		if d != "" {
			globs = append(globs, d)
		}
	}
	for _, g := range globs {
		for _, folder := range []string{"skills", "skill"} {
			matches, _ := filepath.Glob(filepath.Join(g, folder, name, "SKILL.md"))
			for _, m := range matches {
				if s, ok := skillAt(m, ""); ok {
					return s, true
				}
			}
		}
	}
	return timeline.Skill{}, false
}
