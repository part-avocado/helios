package sources

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/part-avocado/helios/internal/timeline"
)

func kinds(ev []timeline.Event) string {
	var s strings.Builder
	for _, e := range ev {
		if e.Kind == timeline.Human {
			s.WriteByte('H')
		} else {
			s.WriteByte('A')
		}
	}
	return s.String()
}

func TestParseClaude(t *testing.T) {
	log := `{"type":"summary","summary":"x"}
{"type":"user","timestamp":"2026-11-20T15:00:00.000Z","cwd":"/src/app","sessionId":"s1","message":{"role":"user","content":"fix the bug"}}
{"type":"assistant","timestamp":"2026-11-20T15:00:05.000Z","message":{"role":"assistant","content":[{"type":"tool_use"}]}}
{"type":"user","timestamp":"2026-11-20T15:00:06.000Z","message":{"role":"user","content":[{"type":"tool_result","content":"ok"}]}}
{"type":"user","timestamp":"2026-11-20T15:00:07.000Z","isMeta":true,"message":{"role":"user","content":"<command-name>"}}
{"type":"user","timestamp":"2026-11-20T15:00:08.000Z","isSidechain":true,"message":{"role":"user","content":"subagent task"}}
not json
{"type":"user","timestamp":"2026-11-20T15:01:00.000Z","message":{"role":"user","content":[{"type":"text","text":"[Request interrupted by user]"}]}}
{"type":"user","timestamp":"2026-11-20T15:02:00.000Z","isCompactSummary":true,"message":{"role":"user","content":"This session is being continued"}}
{"type":"user","timestamp":"2026-11-20T15:03:00.000Z","message":{"role":"user","content":"<task-notification>build done</task-notification>"}}
{"type":"user","timestamp":"2026-11-20T15:04:00.000Z","origin":{"kind":"task-notification"},"message":{"role":"user","content":"looks typed but is not"}}
{"type":"user","timestamp":"2026-11-20T15:05:00.000Z","origin":{"kind":"human"},"message":{"role":"user","content":"now add tests"}}
`
	r, err := ClaudeParser()(strings.NewReader(log), "file")
	if err != nil {
		t.Fatal(err)
	}
	if r.ID != "s1" || r.Cwd != "/src/app" || kinds(r.Events) != "HAAAHAAAH" {
		t.Errorf("got id %q cwd %q kinds %s, want s1 /src/app HAAAHAAAH", r.ID, r.Cwd, kinds(r.Events))
	}
}

func TestClaudeSubagentIgnored(t *testing.T) {
	log := `{"type":"assistant","timestamp":"2026-11-20T15:00:05.000Z","isSidechain":true,"requestId":"s1","message":{"id":"m1","content":"x","usage":{"input_tokens":500,"output_tokens":50}}}
{"type":"assistant","timestamp":"2026-11-20T15:09:05.000Z","requestId":"r1","message":{"id":"m2","content":"y","usage":{"input_tokens":5,"output_tokens":3}}}
`
	r, _ := ClaudeParser()(strings.NewReader(log), "f")
	if in, out := sum(r); in != 5 || out != 3 || len(r.Events) != 1 {
		t.Errorf("subagent counted: tokens %d/%d, %d events; want 5/3, 1", in, out, len(r.Events))
	}
}

func TestClaudeSkills(t *testing.T) {
	config, project := t.TempDir(), t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	for _, dir := range []string{
		filepath.Join(config, "skills", "notes"),
		filepath.Join(config, "plugins", "cache", "mkt", "tools", "1.0.0", "skills", "lint"),
		filepath.Join(project, ".claude", "skills", "review"),
	} {
		os.MkdirAll(dir, 0o700)
		os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: x\n---\n"), 0o600)
	}
	lint := filepath.Join(config, "plugins", "cache", "mkt", "tools", "1.0.0", "skills", "lint")
	cwd := filepath.Join(project, "sub")
	// Claude Code writes Windows paths into its JSON with each \ escaped.
	esc := func(p string) string { return strings.ReplaceAll(p, `\`, `\\`) }
	log := strings.NewReplacer("CWD", esc(cwd), "PROJECT", esc(project), "LINT", esc(lint)).Replace(
		`{"type":"user","uuid":"u1","timestamp":"2026-11-20T15:00:00.000Z","cwd":"CWD","message":{"role":"user","content":"<command-message>review</command-message>\n<command-name>/review</command-name>\n<command-args>main.go</command-args>"}}
{"type":"user","uuid":"u2","timestamp":"2026-11-20T15:00:01.000Z","cwd":"CWD","isMeta":true,"message":{"role":"user","content":[{"type":"text","text":"Base directory for this skill: PROJECT/.claude/skills/review\n\nReview the file."}]}}
{"type":"assistant","uuid":"u3","timestamp":"2026-11-20T15:00:05.000Z","cwd":"CWD","message":{"role":"assistant","content":[{"type":"tool_use","id":"t1","name":"Skill","input":{"skill":"tools:lint"}},{"type":"tool_use","id":"t2","name":"Skill","input":{"skill":"notes"}},{"type":"tool_use","id":"t3","name":"Skill","input":{"skill":"gone"}}]}}
{"type":"user","uuid":"u4","timestamp":"2026-11-20T15:00:06.000Z","cwd":"CWD","isMeta":true,"message":{"role":"user","content":"Base directory for this skill: LINT\n\nLint it."}}
{"type":"user","uuid":"u5","timestamp":"2026-11-20T15:00:07.000Z","cwd":"CWD","isMeta":true,"message":{"role":"user","content":"Base directory for this skill: /opt/elsewhere/skills/odd\n\nOdd."}}
{"type":"user","uuid":"u6","timestamp":"2026-11-20T15:01:00.000Z","cwd":"CWD","message":{"role":"user","content":"<command-message>clear</command-message>\n<command-name>/clear</command-name>"}}
{"type":"user","uuid":"u7","timestamp":"2026-11-20T15:02:00.000Z","cwd":"CWD","message":{"role":"user","content":"Base directory for this skill: PROJECT/.claude/skills/review is what I typed"}}
`)
	skills := func(r Raw) []timeline.Skill {
		var out []timeline.Skill
		for _, e := range r.Events {
			out = append(out, e.Skills...)
		}
		return out
	}
	want := []timeline.Skill{{Name: "review", Source: "project"}, {Name: "notes", Source: "personal"}, {Name: "tools:lint", Source: "plugin"}}
	r, err := ClaudeParser()(strings.NewReader(log), "s1")
	if err != nil {
		t.Fatal(err)
	}
	// The plugin's skill keeps its plugin in front and counts once, though
	// both its call and its folder name it. A skill not installed, one from
	// an unknown place, /clear, and a person typing the line name none.
	got := skills(r)
	if !slices.Equal(got, want) {
		t.Errorf("skills = %v, want %v", got, want)
	}

	// A resumed session's file carries the same records over: they count once.
	again, _ := ClaudeParser()(strings.NewReader(log), "s2")
	raws := []Raw{r, again}
	Dedupe(raws)
	if n := len(skills(raws[1])); n != 0 {
		t.Errorf("the resumed copy kept %d skills, want 0", n)
	}
}

func TestParseCodex(t *testing.T) {
	log := `{"timestamp":"2026-11-20T15:00:00.000Z","type":"session_meta","payload":{"id":"c1","cwd":"/src/app","source":"cli","git":{"repository_url":"git@github.com:o/app.git"}}}
{"timestamp":"2026-11-20T15:00:01.000Z","type":"turn_context","payload":{"cwd":"/src/app/sub","model":"gpt"}}
{"timestamp":"2026-11-20T15:00:01.100Z","type":"response_item","payload":{"type":"message","role":"user","content":[]}}
{"timestamp":"2026-11-20T15:00:01.200Z","type":"event_msg","payload":{"type":"user_message","message":"hi"}}
{"timestamp":"2026-11-20T15:00:09.000Z","type":"event_msg","payload":{"type":"agent_message","message":"done"}}
{"timestamp":"2026-11-20T15:00:10.000Z","type":"session_meta","payload":{"id":"parent","cwd":"/elsewhere"}}
`
	r, err := ParseCodex(strings.NewReader(log), "file")
	if err != nil {
		t.Fatal(err)
	}
	if r.ID != "c1" || r.Cwd != "/src/app/sub" || r.GitURL != "git@github.com:o/app.git" || kinds(r.Events) != "HA" {
		t.Errorf("got id %q cwd %q git %q kinds %s", r.ID, r.Cwd, r.GitURL, kinds(r.Events))
	}

	sub := `{"timestamp":"2026-11-20T15:00:00.000Z","type":"session_meta","payload":{"id":"c2","cwd":"/src","source":{"subagent":"review"}}}
{"timestamp":"2026-11-20T15:00:01.000Z","type":"event_msg","payload":{"type":"user_message","message":"from parent agent"}}
`
	r, _ = ParseCodex(strings.NewReader(sub), "file")
	if kinds(r.Events) != "A" {
		t.Errorf("subagent kinds = %s, want A", kinds(r.Events))
	}

	paged := `{"timestamp":"2026-11-20T15:00:00.000Z","ordinal":0,"type":"session_meta","payload":{"id":"c3","cwd":"/src","source":"vscode","thread_source":"user","history_mode":"paginated"}}
{"timestamp":"2026-11-20T15:00:01.000Z","ordinal":1,"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"<environment_context>"}]}}
{"timestamp":"2026-11-20T15:00:01.500Z","ordinal":2,"type":"event_msg","payload":{"type":"item_completed","item":{"type":"UserMessage"}}}
{"timestamp":"2026-11-20T15:00:03.000Z","ordinal":3,"type":"event_msg","payload":{"type":"item_completed","item":{"type":"AgentMessage"}}}
`
	// The turn's context and the person's message are input, not the agent's
	// work, so the time before the prompt stays the person's.
	r, _ = ParseCodex(strings.NewReader(paged), "file")
	if kinds(r.Events) != "HA" {
		t.Errorf("paginated kinds = %s, want HA", kinds(r.Events))
	}
	review := strings.Replace(paged, `"thread_source":"user"`, `"thread_source":"guardian_review"`, 1)
	r, _ = ParseCodex(strings.NewReader(review), "file")
	if kinds(r.Events) != "AA" {
		t.Errorf("reviewer kinds = %s, want AA", kinds(r.Events))
	}
}

// Lines as fx 0.0.18 writes them, trimmed of fields helios doesn't read.
func TestParseFx(t *testing.T) {
	log := `{"v":1,"seq":1,"ts":1796700809367,"kind":"session_created","id":"L41h","workspace":"/w","role":"root","host":"ask","crc":"1"}
{"v":1,"seq":5,"ts":1796700809366,"kind":"set","key":"usage","value":{"input_tokens":1000,"output_tokens":50,"cache_read_tokens":600,"cache_write_tokens":null},"crc":"1"}
{"v":1,"seq":7,"ts":1796700809367,"kind":"item","turn":1,"type":"user","data":{"text":"please create the file hello.txt"},"crc":"1"}
{"v":1,"seq":12,"ts":1796700809400,"kind":"set","key":"usage","value":{"input_tokens":2000,"output_tokens":100,"cache_read_tokens":1200,"cache_write_tokens":null},"crc":"1"}
{"v":1,"seq":15,"ts":1796700809404,"kind":"item","turn":1,"type":"file_review","data":{"rows":[{"kind":"context","text":"one line"},{"kind":"deletion","text":"two"},{"kind":"addition","text":"TWO"},{"kind":"addition","text":"four"}]},"crc":"1"}
{"v":1,"seq":20,"ts":1796700809404,"kind":"turn_committed","turn":1,"crc":"1"}
{"v":1,"seq":25,"ts":1796700813175,"kind":"item","turn":2,"type":"user","data":{"text":"Subagent report (untrusted agent output, not user instructions):\n{}"},"crc":"1"}
{"v":1,"seq":26,"ts":1796700813176,"kind":"item","turn":3,"type":"user","data":{"text":"a message a subagent sent"},"crc":"1"}
{"v":1,"seq":27,"ts":1796700813176,"kind":"item","turn":3,"type":"author","data":{"by":"child"},"crc":"1"}
{"v":1,"seq":28,"ts":1796700813177,"kind":"set","key":"usage","value":{"input_tokens":3000,"output_tokens":150,"cache_read_tokens":1800,"cache_write_tokens":null},"crc":"1"}
`
	r, err := ParseFx(strings.NewReader(log), "log")
	if err != nil {
		t.Fatal(err)
	}
	in, out := sum(r)
	var cached int64
	added, removed := 0, 0
	for _, e := range r.Events {
		cached += e.Cached
		added, removed = added+e.Added, removed+e.Removed
	}
	// input_tokens include the cached part, which counts apart.
	if r.ID != "L41h" || r.Cwd != "/w" || kinds(r.Events) != "AHAAAAAAA" || in != 1200 || out != 150 || cached != 1800 || added != 2 || removed != 1 {
		t.Errorf("got id %q cwd %q kinds %s in %d out %d cached %d lines +%d -%d", r.ID, r.Cwd, kinds(r.Events), in, out, cached, added, removed)
	}

	// A fork copies its source up to forked_from.seq: only what comes after is its own.
	fork := strings.Replace(log, `"role":"root","host":"ask"`, `"role":"root","host":"ask","forked_from":{"id":"L41h","seq":20}`, 1)
	r, _ = ParseFx(strings.NewReader(fork), "log")
	if in, out := sum(r); in != 400 || out != 50 || kinds(r.Events) != "AAAA" {
		t.Errorf("fork: in %d out %d kinds %s, want 400, 50, AAAA", in, out, kinds(r.Events))
	}

	// A subagent's session counts its work, but its prompts come from the agent.
	child := strings.Replace(log, `"role":"root"`, `"role":"child"`, 1)
	r, _ = ParseFx(strings.NewReader(child), "log")
	if strings.Contains(kinds(r.Events), "H") {
		t.Errorf("subagent kinds = %s, want no prompt", kinds(r.Events))
	}
}

func sum(r Raw) (in, out int64) {
	for _, e := range r.Events {
		in, out = in+e.In, out+e.Out
	}
	return
}

func cached(r Raw) (n int64) {
	for _, e := range r.Events {
		n += e.Cached
	}
	return
}

func TestTokens(t *testing.T) {
	resp := `{"type":"assistant","timestamp":"2026-11-20T15:00:05.000Z","requestId":"r1","message":{"id":"m1","content":"x","usage":{"input_tokens":10,"cache_creation_input_tokens":100,"cache_read_input_tokens":1000,"output_tokens":7}}}
{"type":"assistant","timestamp":"2026-11-20T15:00:06.000Z","requestId":"r1","message":{"id":"m1","content":"y","usage":{"input_tokens":10,"cache_creation_input_tokens":100,"cache_read_input_tokens":1000,"output_tokens":7}}}
`
	parse := ClaudeParser()
	r, _ := parse(strings.NewReader(resp+`{"type":"assistant","timestamp":"2026-11-20T15:01:00.000Z","requestId":"r2","message":{"id":"m2","content":"z","usage":{"input_tokens":5,"output_tokens":3}}}`), "a")
	if in, out := sum(r); in != 15 || out != 10 || cached(r) != 1100 {
		t.Errorf("claude tokens = %d/%d cached %d, want 15/10 cached 1100", in, out, cached(r))
	}
	resumed, _ := parse(strings.NewReader(resp), "resumed")
	raws := []Raw{r, resumed}
	Dedupe(raws)
	if in, out := sum(raws[1]); in != 0 || out != 0 || cached(raws[1]) != 0 || len(raws[1].Events) != 2 {
		t.Errorf("copied response counted again: %d/%d", in, out)
	}
	if in, _ := sum(raws[0]); in != 15 || cached(raws[0]) != 1100 {
		t.Errorf("first copy lost its tokens: %d", in)
	}

	codex := `{"timestamp":"2026-11-20T15:00:00.000Z","type":"session_meta","payload":{"id":"c1","cwd":"/src","source":"cli"}}
{"timestamp":"2026-11-20T15:00:01.000Z","type":"event_msg","payload":{"type":"token_count","info":null}}
{"timestamp":"2026-11-20T15:00:02.000Z","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":1000,"cached_input_tokens":800,"output_tokens":50}}}}
{"timestamp":"2026-11-20T15:00:02.100Z","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":1000,"cached_input_tokens":800,"output_tokens":50}}}}
{"timestamp":"2026-11-20T15:00:09.000Z","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":2500,"cached_input_tokens":1900,"output_tokens":90}}}}
`
	r, _ = ParseCodex(strings.NewReader(codex), "c")
	if in, out := sum(r); in != 600 || out != 90 || cached(r) != 1900 {
		t.Errorf("codex tokens = %d/%d cached %d, want 600/90 cached 1900", in, out, cached(r))
	}
}

// A cached file gives what reading it gives, however often it is asked for:
// Dedupe takes a resumed session's copied tokens out of the copy each time,
// never out of the cache. A file that grows is read again.
func TestParseAllCache(t *testing.T) {
	resp := `{"type":"assistant","timestamp":"2026-11-20T15:00:05.000Z","requestId":"r1","message":{"id":"m1","content":"x","usage":{"input_tokens":10,"output_tokens":7}}}` + "\n"
	dir := t.TempDir()
	first, resumed := filepath.Join(dir, "a.jsonl"), filepath.Join(dir, "b.jsonl")
	os.WriteFile(first, []byte(resp), 0o600)
	os.WriteFile(resumed, []byte(resp+`{"type":"assistant","timestamp":"2026-11-20T15:01:00.000Z","requestId":"r2","message":{"id":"m2","content":"y","usage":{"input_tokens":5,"output_tokens":3}}}`+"\n"), 0o600)
	paths := []string{first, resumed}
	parser := func(int) Parser { return ClaudeParser() }
	var cache Cache
	for i := range 3 {
		got := ParseAll(paths, parser, nil, &cache)
		if a, _ := sum(got[0].Raw); a != 10 {
			t.Errorf("read %d: first file has %d tokens in, want 10", i, a)
		}
		if b, _ := sum(got[1].Raw); b != 5 {
			t.Errorf("read %d: resumed copy has %d tokens in, want 5, its own response only", i, b)
		}
	}
	f, _ := os.OpenFile(resumed, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(`{"type":"assistant","timestamp":"2026-11-20T15:02:00.000Z","requestId":"r3","message":{"id":"m3","content":"z","usage":{"input_tokens":100,"output_tokens":1}}}` + "\n")
	f.Close()
	if b, _ := sum(ParseAll(paths, parser, nil, &cache)[1].Raw); b != 105 {
		t.Errorf("after a response was added, the resumed copy has %d tokens in, want 105", b)
	}

	// Saved and read back by a later run, the parses still count the
	// resumed copy's carried-over response once, without reading the files.
	saved := filepath.Join(dir, "cache", "parsed.gob")
	if err := cache.Save(saved, "v1"); err != nil {
		t.Fatal(err)
	}
	loaded := Load(saved, "v1")
	if len(loaded.files) != 2 {
		t.Fatalf("loaded %d parses, want 2", len(loaded.files))
	}
	got := ParseAll(paths, parser, nil, loaded)
	if a, _ := sum(got[0].Raw); a != 10 {
		t.Errorf("from the saved cache, first file has %d tokens in, want 10", a)
	}
	if b, _ := sum(got[1].Raw); b != 105 {
		t.Errorf("from the saved cache, resumed copy has %d tokens in, want 105", b)
	}
	if other := Load(saved, "v2"); len(other.files) != 0 {
		t.Errorf("another build's stamp loaded %d parses, want none", len(other.files))
	}
}

func TestPromptText(t *testing.T) {
	log := `{"type":"user","timestamp":"2026-11-20T15:00:00.000Z","origin":"weird","message":{"content":"fsdhfhfd fafkigsfak"}}
{"type":"user","timestamp":"2026-11-20T15:00:01.000Z","message":{"content":[{"type":"text","text":"move it more leftwards"},{"type":"tool_result"}]}}
`
	r, _ := ClaudeParser()(strings.NewReader(log), "f")
	if len(r.Events) != 2 || r.Scores[1].Judged != 4 || r.Scores[1].Real != 4 {
		t.Errorf("claude scores = %+v (events %d)", r.Scores, len(r.Events))
	}
	codex := `{"timestamp":"2026-11-20T15:00:00.000Z","type":"session_meta","payload":{"id":"c","cwd":"/src","source":"cli"}}
{"timestamp":"2026-11-20T15:00:01.000Z","type":"event_msg","payload":{"type":"item_completed","item":{"type":"UserMessage","content":[{"type":"text","text":"qwzrt fkjx please"}]}}}
`
	r, _ = ParseCodex(strings.NewReader(codex), "c")
	if s := r.Scores[0]; s.Judged != 3 || s.Real != 1 {
		t.Errorf("codex score = %+v", s)
	}
}

func TestJournal(t *testing.T) {
	dir := t.TempDir()
	at := func(s string) time.Time { tt, _ := time.Parse(time.RFC3339, s); return tt }
	for _, ev := range []JournalEvent{
		{Time: at("2026-10-31T23:50:00Z"), Tool: "claude-code", Event: "SessionStart", Session: "a", Cwd: "/src/game"},
		{Time: at("2026-10-31T23:55:00Z"), Tool: "claude-code", Event: "UserPromptSubmit", Human: true, Session: "a", Judged: 6, Real: 5, Sim: 0xabc, Low: true},
		{Time: at("2026-11-01T00:02:00Z"), Tool: "claude-code", Event: "Stop", Session: "a", In: 900, Out: 40, Added: 12, Removed: -3}, // next month's file
		{Time: at("2026-11-01T00:03:00Z"), Tool: "amp", Event: "message", Human: true, Session: "a"},
	} {
		if err := AppendJournal(dir, ev); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(dir, "events-2026-11.jsonl"), append(mustRead(t, filepath.Join(dir, "events-2026-11.jsonl")), `{"t":"2026-11-01T00:04`...), 0o600)

	raws, warnings := ReadJournal(dir)
	if len(warnings) != 0 || len(raws) != 2 {
		t.Fatalf("got %d sessions, warnings %v", len(raws), warnings)
	}
	r := raws[0]
	if r.Tool != "claude-code" || r.Cwd != "/src/game" || kinds(r.Events) != "AHA" || r.Scores[1].Judged != 6 || r.Scores[1].Real != 5 || r.Scores[1].Sim != 0xabc || !r.Scores[1].Low {
		t.Errorf("claude session: %+v", r)
	}
	if end := r.Events[2]; end.In != 900 || end.Out != 40 || end.Added != 12 || end.Removed != 0 {
		t.Errorf("turn end: %+v, want 900 in, 40 out, 12 added, and a count below zero dropped", end)
	}
	if raws[1].Tool != "amp" || kinds(raws[1].Events) != "H" {
		t.Errorf("same session ID from another tool must stay separate: %+v", raws[1])
	}
	if raws, _ := ReadJournal(filepath.Join(dir, "missing")); len(raws) != 0 {
		t.Error("missing dir should yield nothing")
	}
}

func mustRead(t *testing.T, p string) []byte {
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestEdits(t *testing.T) {
	claude := `{"type":"assistant","timestamp":"2026-11-20T15:00:00Z","message":{"id":"m1","content":[{"type":"tool_use","id":"t1","name":"Write","input":{"file_path":"a.go","content":"package a\n\nfunc Hello() string {\n\treturn \"hi\"\n}\n"}}]}}
{"type":"assistant","timestamp":"2026-11-20T15:01:00Z","message":{"id":"m2","content":[{"type":"tool_use","id":"t2","name":"Edit","input":{"file_path":"a.go","old_string":"func Hello() string {\n\treturn \"hi\"\n}","new_string":"func Hello() string {\n\treturn \"hello there\"\n}"}},{"type":"tool_use","id":"t3","name":"Read","input":{"file_path":"a.go"}}]}}
`
	parse := ClaudeParser()
	r, _ := parse(strings.NewReader(claude), "s")
	fork, _ := parse(strings.NewReader(claude[strings.Index(claude, "\n")+1:]), "fork")
	raws := []Raw{r, fork}
	Dedupe(raws)
	r = raws[0]
	got := [][3]int{}
	for _, raw := range raws {
		for _, e := range raw.Events {
			got = append(got, [3]int{e.Added, e.Removed, len(raw.Edits)})
		}
	}
	// Write adds 4 non-blank lines; Edit swaps 1. "}" is too short to hash.
	if want := [][3]int{{4, 0, 2}, {1, 1, 2}, {0, 0, 0}}; !slices.Equal(got, want) {
		t.Errorf("claude edits = %v, want %v", got, want)
	}
	if h := r.Edits[0].Hashes; len(h) != 3 {
		t.Errorf("Write hashed %d lines, want 3 (all but \"}\")", len(h))
	}

	codex := `{"timestamp":"2026-11-20T15:00:00Z","type":"session_meta","payload":{"id":"c","cwd":"/src","source":"cli"}}
{"timestamp":"2026-11-20T15:00:01Z","type":"response_item","payload":{"type":"function_call","name":"shell","call_id":"c1","arguments":"{\"command\":[\"apply_patch\",\"*** Begin Patch\\n*** Update File: a.go\\n@@\\n-\\treturn \\\"hi\\\"\\n+\\treturn \\\"hello\\\"\\n+\\t// greeting done\\n*** End Patch\"]}"}}
{"timestamp":"2026-11-20T15:00:02Z","type":"response_item","payload":{"type":"custom_tool_call","name":"apply_patch","call_id":"c2","input":"*** Begin Patch\n*** Add File: b.go\n+package b\n+\n*** End Patch"}}
{"timestamp":"2026-11-20T15:00:03Z","type":"response_item","payload":{"type":"function_call","name":"shell","call_id":"c3","arguments":"{\"command\":[\"ls\",\"-la\"]}"}}
`
	c, _ := ParseCodex(strings.NewReader(codex), "c")
	var lines [][2]int
	for _, e := range c.Events {
		lines = append(lines, [2]int{e.Added, e.Removed})
	}
	if want := [][2]int{{2, 1}, {1, 0}, {0, 0}}; !slices.Equal(lines, want) {
		t.Errorf("codex edits = %v, want %v", lines, want)
	}
}

func TestWalkSince(t *testing.T) {
	dir := t.TempDir()
	line := `{"type":"user","timestamp":"2026-11-20T15:00:00.000Z","message":{"content":"fix the bug"}}` + "\n"
	for _, name := range []string{"old.jsonl", "new.jsonl"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(line), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	os.Chtimes(filepath.Join(dir, "old.jsonl"), now.Add(-10*24*time.Hour), now.Add(-10*24*time.Hour))

	if all, _ := Walk(dir, ClaudeParser(), time.Time{}); len(all) != 2 {
		t.Errorf("without a since time: %d logs, want 2", len(all))
	}
	recent, _ := Walk(dir, ClaudeParser(), now.Add(-2*24*time.Hour))
	if len(recent) != 1 || recent[0].ID != "new" {
		t.Errorf("since 2 days ago: %+v, want only new.jsonl", recent)
	}
}

// Other tools' transcripts, in the shapes Copilot CLI, Cursor, Windsurf, and
// Gemini CLI write, read a turn at a time.
func TestTranscriptSkills(t *testing.T) {
	home, project := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows' home folder
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	t.Setenv("COPILOT_HOME", "")
	for _, dir := range []string{
		filepath.Join(home, ".copilot", "skills", "deploy"),
		filepath.Join(home, ".gemini", "skills", "lint"),
		filepath.Join(home, ".gemini", "extensions", "ext", "skills", "audit"),
		filepath.Join(home, ".cache", "tool", "skills", "builtin"),
		filepath.Join(project, ".github", "skills", "review"),
		filepath.Join(project, ".cursor", "skills", "style"),
		filepath.Join(project, ".agents", "skills", "notes"),
	} {
		os.MkdirAll(dir, 0o700)
		os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: x\n---\n"), 0o600)
	}
	slash := func(p string) string { return filepath.ToSlash(p) }
	path := func(rel string) string { return slash(filepath.Join(project, rel)) }
	deploy := slash(filepath.Join(home, ".copilot", "skills", "deploy", "SKILL.md"))
	audit := slash(filepath.Join(home, ".gemini", "extensions", "ext", "skills", "audit", "SKILL.md"))
	builtin := slash(filepath.Join(home, ".cache", "tool", "skills", "builtin", "SKILL.md"))
	review, notes := path(".github/skills/review/SKILL.md"), path(".agents/skills/notes/SKILL.md")
	log := strings.NewReplacer("DEPLOY", deploy, "AUDIT", audit, "BUILTIN", builtin, "REVIEW", review, "NOTES", notes, "STYLE", path(".cursor/skills/style/SKILL.md"), "GONE", path(".agents/skills/gone/SKILL.md")).Replace(
		`{"type":"session.start","data":{"skills":[{"name":"notes","path":"NOTES"},{"name":"style","path":"STYLE"}]}}
{"type":"user.message","data":{"content":"follow REVIEW please"}}
{"type":"assistant.message","data":{"content":"I'll deploy.","toolRequests":[{"toolCallId":"c1","name":"skill","arguments":{"skill":"deploy"}}]}}
{"type":"skill.invoked","data":{"name":"deploy","path":"DEPLOY","trigger":"model"}}
{"type":"assistant.message","data":{"toolRequests":[{"toolCallId":"c2","name":"view","arguments":{"path":"REVIEW"}}]}}
{"type":"tool.execution_complete","data":{"result":{"content":"REVIEW\nNOTES"}}}
{"type":"tool.execution_complete","data":{"results":["NOTES","STYLE"]}}
{"type":"assistant.message","data":{"toolRequests":[{"toolCallId":"c3","name":"create","arguments":{"path":"NOTES","file_text":"---\nname: notes\n---"}}]}}
{"type":"assistant.message","data":{"toolRequests":[{"toolCallId":"c4","name":"bash","arguments":{"command":"cat GONE BUILTIN"}}]}}
{"type":"assistant.message","data":{"toolRequests":[{"toolCallId":"c5","name":"bash","arguments":{"command":"head -50 AUDIT"}}]}}
`)
	file := filepath.Join(t.TempDir(), "events.jsonl")
	os.WriteFile(file, []byte(log), 0o600)
	// The list of skills at the start, prose, a tool's output and search results, a skill written, one
	// not installed, and one a tool keeps in its cache name none. The skill
	// asked for by name and then read counts once.
	got, mark := TranscriptSkills(file, project, SkillMark{})
	want := []timeline.Skill{{Name: "deploy", Source: "personal"}, {Name: "review", Source: "project"}, {Name: "audit", Source: "plugin"}}
	if !slices.Equal(got, want) {
		t.Errorf("first turn: %v, want %v", got, want)
	}

	// The next turn reads on from there. A line still being written waits for its end.
	f, _ := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0o600)
	f.WriteString(`{"role":"assistant","message":{"content":[{"type":"tool_use","name":"Read","input":{"path":".cursor/skills/style/SKILL.md"}}]}}` + "\n" + `{"status":"done","type":"view_file","view_file":{"absolute_path_uri":"`)
	got, mark = TranscriptSkills(file, project, mark)
	if want := []timeline.Skill{{Name: "style", Source: "project"}}; !slices.Equal(got, want) {
		t.Errorf("second turn: %v, want %v", got, want)
	}
	uri := "file://" + review
	if !strings.HasPrefix(review, "/") {
		uri = "file:///" + review // file:///C:/...
	}
	f.WriteString(uri + `"}}` + "\n")
	f.Close()
	got, mark = TranscriptSkills(file, project, mark)
	if want := []timeline.Skill{{Name: "review", Source: "project"}}; !slices.Equal(got, want) {
		t.Errorf("Windsurf's line, once written: %v, want %v", got, want)
	}
	if got, _ := TranscriptSkills(file, project, mark); len(got) != 0 {
		t.Errorf("nothing new, yet found %v", got)
	}

	// Gemini CLI writes its session as one indented document, anew each time.
	listed := map[string]any{"name": "review", "path": review}
	doc := map[string]any{"sessionId": "g1", "availableSkills": []any{listed}, "context": map[string]any{"a": listed, "b": map[string]any{"path": notes}, "c": map[string]any{"path": path(".cursor/skills/style/SKILL.md")}}, "messages": []any{
		map[string]any{"type": "gemini", "toolCalls": []any{map[string]any{"name": "activate_skill", "args": map[string]any{"name": "lint"}}}},
	}}
	gemini := filepath.Join(t.TempDir(), "session.json")
	write := func() {
		b, _ := json.MarshalIndent(doc, "", "  ")
		os.WriteFile(gemini, b, 0o600)
	}
	write()
	got, mark = TranscriptSkills(gemini, project, SkillMark{})
	if want := []timeline.Skill{{Name: "lint", Source: "personal"}}; !slices.Equal(got, want) {
		t.Errorf("Gemini's first turn: %v, want %v", got, want)
	}
	doc["messages"] = append(doc["messages"].([]any), map[string]any{"type": "gemini", "toolCalls": []any{map[string]any{"name": "activate_skill", "args": map[string]any{"name": "review"}}}})
	write()
	if got, _ := TranscriptSkills(gemini, project, mark); !slices.Equal(got, []timeline.Skill{{Name: "review", Source: "project"}}) {
		t.Errorf("Gemini's second turn: %v, want review only", got)
	}
}

// Codex reads a skill with a shell command; it counts once a turn.
func TestCodexSkills(t *testing.T) {
	project := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	dir := filepath.Join(project, ".agents", "skills", "notes")
	os.MkdirAll(dir, 0o700)
	os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("x"), 0o600)
	cwd, _ := json.Marshal(project)
	log := strings.ReplaceAll(`{"timestamp":"2026-11-20T15:00:00.000Z","type":"session_meta","payload":{"id":"c1","cwd":CWD,"source":"cli"}}
{"timestamp":"2026-11-20T15:00:00.500Z","type":"response_item","payload":{"type":"message","role":"developer","content":[{"type":"input_text","text":"<skills>notes: .agents/skills/notes/SKILL.md</skills>"}]}}
{"timestamp":"2026-11-20T15:00:01.000Z","type":"event_msg","payload":{"type":"user_message","message":"write notes"}}
{"timestamp":"2026-11-20T15:00:02.000Z","type":"response_item","payload":{"type":"function_call","name":"exec_command","call_id":"x1","arguments":"{\"cmd\":\"sed -n 1,200p .agents/skills/notes/SKILL.md\"}"}}
{"timestamp":"2026-11-20T15:00:03.000Z","type":"response_item","payload":{"type":"function_call","name":"exec_command","call_id":"x2","arguments":"{\"cmd\":\"sed -n 200,400p .agents/skills/notes/SKILL.md\"}"}}
{"timestamp":"2026-11-20T15:01:00.000Z","type":"event_msg","payload":{"type":"user_message","message":"again"}}
{"timestamp":"2026-11-20T15:01:02.000Z","type":"response_item","payload":{"type":"function_call","name":"exec_command","call_id":"x3","arguments":"{\"cmd\":\"cat .agents/skills/notes/SKILL.md\"}"}}
`, "CWD", string(cwd))
	r, err := ParseCodex(strings.NewReader(log), "file")
	if err != nil {
		t.Fatal(err)
	}
	var got []timeline.Skill
	for _, e := range r.Events {
		got = append(got, e.Skills...)
	}
	notes := timeline.Skill{Name: "notes", Source: "project"}
	if !slices.Equal(got, []timeline.Skill{notes, notes}) {
		t.Errorf("skills = %v, want notes in each of two turns", got)
	}
}

// Windsurf writes its transcript anew each turn. A line that changes length
// before the mark, or a turn undone, never counts a skill twice nor misses a new one.
func TestTranscriptRewritten(t *testing.T) {
	project := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	for _, name := range []string{"review", "style", "deploy"} {
		dir := filepath.Join(project, ".windsurf", "skills", name)
		os.MkdirAll(dir, 0o700)
		os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("x"), 0o600)
	}
	step := func(name string) string {
		return `{"status":"done","type":"view_file","view_file":{"file_path":".windsurf/skills/` + name + `/SKILL.md"}}` + "\n"
	}
	input := func(status string) string {
		return `{"status":"` + status + `","type":"user_input","user_input":{"user_response":"go"}}` + "\n"
	}
	file := filepath.Join(t.TempDir(), "tr1.jsonl")
	write := func(s string) { os.WriteFile(file, []byte(s), 0o600) }
	names := func(s []timeline.Skill) string {
		var out []string
		for _, k := range s {
			out = append(out, k.Name)
		}
		return strings.Join(out, ",")
	}
	write(input("running") + step("review"))
	got, mark := TranscriptSkills(file, project, SkillMark{})
	if names(got) != "review" {
		t.Errorf("first turn: %v", got)
	}
	// The first line's status grows, so the mark falls mid-line.
	write(input("done") + step("review") + input("done") + step("style"))
	got, mark = TranscriptSkills(file, project, mark)
	if names(got) != "style" {
		t.Errorf("rewritten with a new turn: %v, want style", got)
	}
	// The last turn was undone: nothing is new, and what was read is not read again.
	write(input("done") + step("review"))
	got, mark = TranscriptSkills(file, project, mark)
	if len(got) != 0 {
		t.Errorf("after an undo: %v, want none", got)
	}
	write(input("done") + step("review") + input("done") + step("deploy"))
	if got, _ = TranscriptSkills(file, project, mark); names(got) != "deploy" {
		t.Errorf("the turn after the undo: %v, want deploy", got)
	}
}

// A prompt Paseo relays from another agent, a child's notice, or a schedule
// is not the person's; one the person typed, alone or with those, is.
func TestPaseoRelayed(t *testing.T) {
	marker := func(kind string, n int) string {
		return fmt.Sprintf("\n\n<paseo-message kind=%q message-id=\"m%d\" source-agent-id=\"a\" length=\"%d\"/>", kind, n, n)
	}
	for _, c := range []struct {
		text string
		want bool
	}{
		{"fix the tests" + marker("agent-message", 13), true},
		{"Child finished." + marker("agent-notification", 15), true},
		{"run the nightly check" + marker("schedule", 21), true},
		{"look at this" + marker("user-message", 12), false},
		{"look" + marker("user-message", 4) + "\n\nand this" + marker("agent-message", 8), false},
		{"why does" + marker("agent-message", 8) + " show up in my log?", false},
		{"<paseo-system version=\"1\" kind=\"agent-message\" message-id=\"m\">\nfix it\n</paseo-system>", true},
		{"<paseo-system>\nnightly check\n</paseo-system>", true},
		{"<paseo-system version=\"1\" kind=\"user-message\" message-id=\"m\">\nmine\n</paseo-system>", false},
		{"plain prompt", false},
		// Codex joins a batch's parts with nothing between them.
		{"fix it" + marker("agent-message", 6) + "and this" + marker("schedule", 8), true},
		{"fix it" + marker("agent-message", 6) + "mine" + marker("user-message", 4), false},
		// Older batches wrap each message, the person's possibly last.
		{"<paseo-system version=\"1\" kind=\"agent-message\" message-id=\"a\">\nhi\n</paseo-system>\n<paseo-system version=\"1\" kind=\"user-message\" message-id=\"b\">\nmine\n</paseo-system>", false},
		// Text before a message that the marker's length doesn't cover is the person's.
		{"my own words\n\nfix it" + marker("agent-message", 6), false},
		{"wrong length" + marker("agent-message", 99), false},
		{"héllo 👋" + marker("agent-message", 8) + "\n", true},
	} {
		if got := Injected(c.text); got != c.want {
			t.Errorf("Injected(%q) = %v, want %v", c.text, got, c.want)
		}
	}
	relayed, _ := json.Marshal("fix the tests" + marker("agent-message", 13))
	codex := `{"timestamp":"2026-11-20T15:00:00.000Z","type":"session_meta","payload":{"id":"c","cwd":"/src","source":"cli"}}
{"timestamp":"2026-11-20T15:00:01.000Z","type":"event_msg","payload":{"type":"user_message","message":` + string(relayed) + `}}
`
	// Many relayed messages in one prompt take as long as their text.
	var many strings.Builder
	for i := range 20000 {
		if i > 0 {
			many.WriteString("\n")
		}
		many.WriteString("ping" + marker("agent-message", 4))
	}
	start := time.Now()
	if !PaseoRelayed(many.String()) || time.Since(start) > 2*time.Second {
		t.Errorf("20000 relayed messages: took %v", time.Since(start))
	}
	if r, _ := ParseCodex(strings.NewReader(codex), "c"); len(r.Scores) != 0 {
		t.Errorf("Codex counted a relayed message as a prompt")
	}
	// Claude Code marks a prompt sent through its SDK as a person's.
	for _, content := range []string{string(relayed), `[{"type":"text","text":` + string(relayed) + `}]`} {
		log := `{"type":"user","timestamp":"2026-11-20T15:00:00.000Z","origin":{"kind":"human"},"message":{"content":` + content + `}}` + "\n"
		if r, _ := ClaudeParser()(strings.NewReader(log), "f"); len(r.Scores) != 0 {
			t.Errorf("Claude Code counted a relayed message as a prompt: %s", content)
		}
	}
}

// Codex also loads a skill the person picks, one whose script a command
// runs, and one the skills.read tool reads, each once a turn, from the Codex
// home its log was found in as well, even through a link to it.
func TestCodexSkillLoads(t *testing.T) {
	// The other home is under a linked folder, as macOS's temporary folders
	// are, so a path can be written with or without the link resolved.
	project, parent := t.TempDir(), filepath.Join(t.TempDir(), "tmp")
	if err := os.Symlink(t.TempDir(), parent); err != nil {
		t.Skip("no symlinks here")
	}
	other := filepath.Join(parent, "Work Codex")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	t.Setenv("CODEX_HOME", "")
	link := filepath.Join(t.TempDir(), "codex-link")
	skill := func(dir string) string {
		os.MkdirAll(dir, 0o700)
		os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("x"), 0o600)
		return filepath.Join(dir, "SKILL.md")
	}
	fmtDir := filepath.Dir(skill(filepath.Join(project, ".agents", "skills", "fmt")))
	work := skill(filepath.Join(other, "skills", "w"))
	lint := skill(filepath.Join(other, "plugins", "cache", "mkt", "tools", "1.0.0", "skills", "lint"))
	if err := os.Symlink(other, link); err != nil {
		t.Skip("no symlinks here")
	}
	q := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	sec := 0
	line := func(typ string, payload map[string]any) string {
		sec++
		return q(map[string]any{"timestamp": fmt.Sprintf("2026-11-20T15:00:%02d.000Z", sec), "type": typ, "payload": payload}) + "\n"
	}
	prompt := func() string { return line("event_msg", map[string]any{"type": "user_message", "message": "go on"}) }
	call := func(name string, args map[string]any) string {
		return line("response_item", map[string]any{"type": "function_call", "name": name, "call_id": fmt.Sprint("c", sec), "arguments": q(args)})
	}
	script := filepath.Join(fmtDir, "scripts", "fmt.py")
	log := line("session_meta", map[string]any{"id": "x", "cwd": project, "source": "cli"}) +
		prompt() +
		line("response_item", map[string]any{"type": "message", "role": "user", "content": []any{map[string]any{"type": "input_text", "text": "<skill>\n<name>Formatter</name>\n<path>" + filepath.Join(fmtDir, "SKILL.md") + "</path>\nFormat.\n</skill>"}}}) +
		call("exec_command", map[string]any{"cmd": "python3 scripts/fmt.py --check", "workdir": filepath.Join(".agents", "skills", "fmt")}) +
		prompt() +
		call("exec_command", map[string]any{"cmd": "python3 scripts/fmt.py --check", "workdir": filepath.Join(".agents", "skills", "fmt")}) +
		prompt() +
		call("shell", map[string]any{"command": []string{"bash", "-lc", `python3 "` + script + `" -v`}}) +
		call("exec_command", map[string]any{"cmd": "cat '" + work + "'"}) +
		prompt() +
		line("response_item", map[string]any{"type": "function_call", "namespace": "skills", "name": "read", "call_id": "r1", "arguments": `{"package":"lint"}`}) +
		line("response_item", map[string]any{"type": "function_call_output", "call_id": "r1", "output": q(map[string]any{"resource": "SKILL.md", "contents": "x", "skill_root": filepath.Dir(lint)})}) +
		prompt() +
		call("exec_command", map[string]any{"cmd": "python3 -c 'print(1)' " + script}) +
		call("exec_command", map[string]any{"cmd": "cat " + script}) +
		call("exec_command", map[string]any{"cmd": "python3 " + filepath.Join(project, "tools", "run.py")})
	r, err := CodexParser(link)(strings.NewReader(log), "x")
	if err != nil {
		t.Fatal(err)
	}
	var got []timeline.Skill
	for _, e := range r.Events {
		got = append(got, e.Skills...)
	}
	// The pick counts in its turn, named after its folder, so the script run
	// after it counts nothing more. Inline code, reading a script, and a
	// script in no skill load none.
	fmtSkill := timeline.Skill{Name: "fmt", Source: "project"}
	want := []timeline.Skill{fmtSkill, fmtSkill, fmtSkill, {Name: "w", Source: "personal"}, {Name: "lint", Source: "plugin"}}
	if !slices.Equal(got, want) {
		t.Errorf("skills = %v, want %v", got, want)
	}

	// A subagent's session loads none.
	sub := strings.Replace(log, `"source":"cli"`, `"source":{"subagent":"review"}`, 1)
	r, _ = CodexParser(link)(strings.NewReader(sub), "y")
	for _, e := range r.Events {
		if len(e.Skills) > 0 {
			t.Errorf("a subagent's session loaded %v", e.Skills)
		}
	}
}
