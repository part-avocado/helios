package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"text/tabwriter"
	"time"

	"github.com/part-avocado/helios/internal/sources"
	"github.com/part-avocado/helios/internal/timeline"
)

// The same timed workflows replayed through each kind of integration, from
// what the tool writes to the time helios credits: Claude Code's and Codex's
// transcripts, Amp's plugin hooks, and Crush's hooks, which carry no prompt
// text and no usage. Equivalent work should earn the same seconds whatever
// the tool; where it doesn't, the test says why.

// A parityTurn is a prompt sent at seconds after the start, and the agent's
// reply ending reply seconds later, or the person stopping it then.
type parityTurn struct {
	at, reply   int64
	prompt      string
	interrupted bool
}

type parityFlow struct {
	name   string
	turns  []parityTurn
	usage  bool // the tool reports tokens
	blind  bool // helios needs prompt text to judge it: Crush's earns more
	reject string
}

var parityStart = time.Date(2026, 3, 2, 14, 0, 0, 0, time.UTC)

func paritySec(s int64) time.Time { return parityStart.Add(time.Duration(s) * time.Second) }

// every makes a turn of each prompt, gap seconds apart, each answered in reply.
func every(gap, reply int64, prompts ...string) []parityTurn {
	var out []parityTurn
	for i, p := range prompts {
		out = append(out, parityTurn{at: int64(i) * gap, reply: reply, prompt: p})
	}
	return out
}

func parityClaude(t *testing.T, f parityFlow) []sources.Raw {
	var b strings.Builder
	line := func(v any) {
		j, _ := json.Marshal(v)
		b.Write(append(j, '\n'))
	}
	ts := func(s int64) string { return paritySec(s).Format("2006-01-02T15:04:05.000Z") }
	for i, turn := range f.turns {
		line(map[string]any{"type": "user", "timestamp": ts(turn.at), "cwd": "/w", "sessionId": "cc", "uuid": fmt.Sprint("u", i),
			"message": map[string]any{"role": "user", "content": turn.prompt}})
		for j, at := range []int64{turn.at + turn.reply/2, turn.at + turn.reply} {
			if turn.interrupted && j == 1 {
				line(map[string]any{"type": "user", "timestamp": ts(at), "message": map[string]any{"role": "user",
					"content": []any{map[string]any{"type": "text", "text": "[Request interrupted by user]"}}}})
				continue
			}
			msg := map[string]any{"id": fmt.Sprint("m", i, j), "role": "assistant", "content": []any{map[string]any{"type": "text", "text": "done"}}}
			if f.usage {
				msg["usage"] = map[string]any{"input_tokens": 900, "output_tokens": 120, "cache_read_input_tokens": 3000}
			}
			line(map[string]any{"type": "assistant", "timestamp": ts(at), "requestId": fmt.Sprint("r", i, j), "message": msg})
		}
	}
	return []sources.Raw{parityParse(t, b.String(), sources.ClaudeParser())}
}

// parityCodex writes a turn as Codex does: its context, the prompt as a
// response item and then as an event, the agent's work, and token counts.
func parityCodex(t *testing.T, f parityFlow) []sources.Raw {
	var b strings.Builder
	line := func(s int64, typ string, payload map[string]any) {
		j, _ := json.Marshal(map[string]any{"timestamp": paritySec(s).Format("2006-01-02T15:04:05.000Z"), "type": typ, "payload": payload})
		b.Write(append(j, '\n'))
	}
	line(0, "session_meta", map[string]any{"id": "cx", "cwd": "/w", "source": "cli"})
	var in, out int64
	for _, turn := range f.turns {
		line(turn.at, "turn_context", map[string]any{"cwd": "/w", "model": "gpt"})
		line(turn.at, "response_item", map[string]any{"type": "message", "role": "user", "content": []any{map[string]any{"type": "input_text", "text": turn.prompt}}})
		line(turn.at, "event_msg", map[string]any{"type": "user_message", "message": turn.prompt})
		line(turn.at+turn.reply/2, "event_msg", map[string]any{"type": "agent_reasoning", "text": "thinking"})
		if turn.interrupted {
			line(turn.at+turn.reply, "event_msg", map[string]any{"type": "turn_aborted", "reason": "interrupted"})
			continue
		}
		line(turn.at+turn.reply, "event_msg", map[string]any{"type": "agent_message", "message": "done"})
		if f.usage {
			in, out = in+3900, out+240
			line(turn.at+turn.reply, "event_msg", map[string]any{"type": "token_count", "info": map[string]any{"total_token_usage": map[string]any{"input_tokens": in, "cached_input_tokens": in - 1800, "output_tokens": out}}})
		}
	}
	return []sources.Raw{parityParse(t, b.String(), sources.ParseCodex)}
}

func parityParse(t *testing.T, log string, parse sources.Parser) sources.Raw {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	if err := os.WriteFile(path, []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}
	r, warning := sources.ParseFile(path, parse)
	if warning != "" {
		t.Fatal(warning)
	}
	return r
}

// parityHooks runs each turn's hooks as the tool would, at the turn's
// times, into a journal of its own, and reads the journal back.
func parityHooks(t *testing.T, f parityFlow, tool, start, end, interrupt string, text bool) []sources.Raw {
	t.Setenv("HELIOS_DATA_DIR", t.TempDir())
	hook := func(event string, in hookInput, s int64) {
		in.SessionID, in.Cwd = tool+"-session", "/w"
		ev, kind, ok := hookRecord(tool, event, in, paritySec(s))
		if !ok {
			t.Fatalf("%s %s: not a hook event", tool, event)
		}
		journalHook(tool, ev, kind)
	}
	for _, turn := range f.turns {
		prompt := turn.prompt
		if !text {
			prompt = ""
		}
		hook(start, hookInput{Prompt: prompt}, turn.at)
		stop, in := end, hookInput{}
		if turn.interrupted {
			stop = interrupt
		}
		if f.usage && text {
			in.TokensIn, in.TokensOut, in.TokensCached = 1800, 240, 6000
		}
		hook(stop, in, turn.at+turn.reply)
	}
	raws, warnings := sources.ReadJournal(dataDir())
	if len(warnings) > 0 {
		t.Fatal(warnings)
	}
	return raws
}

type parityResult struct {
	seconds  int64
	rejected [3]int // noise, repeat, autopilot
}

func parityCredit(raws []sources.Raw) parityResult {
	look := newLookups(func(sources.Raw) (timeline.Project, string) { return timeline.Project{Key: "p", Name: "p"}, "" })
	sessions, _ := buildSessions(raws, time.Time{}, look)
	var res parityResult
	for _, s := range sessions {
		for _, e := range s.Events {
			if e.Kind >= timeline.Noise {
				res.rejected[e.Kind-timeline.Noise]++
			}
		}
	}
	res.seconds = int64(time.Duration(timeline.Build(sessions, timeline.DefaultRules).Engaged) / time.Second)
	return res
}

var parityHarnesses = []struct {
	name   string
	replay func(*testing.T, parityFlow) []sources.Raw
}{
	{"claude-code", parityClaude},
	{"codex", parityCodex},
	{"amp", func(t *testing.T, f parityFlow) []sources.Raw {
		return parityHooks(t, f, "amp", "agent.start", "agent.end", "agent.end", true)
	}},
	// Crush's TurnStart carries no prompt text, and its hooks no usage.
	{"crush", func(t *testing.T, f parityFlow) []sources.Raw {
		return parityHooks(t, f, "crush", "TurnStart", "TurnEnd", "Interrupt", false)
	}},
}

func TestHarnessParity(t *testing.T) {
	english := []string{
		"the export button downloads an empty file", "check how the csv writer is flushed",
		"flush after the last row and add a test", "the test passes but the header row is missing now",
		"write the header before the first row", "run the whole export suite",
		"two tests fail on the date column format", "use the iso date layout in both tests"}
	flows := []parityFlow{
		{name: "english", usage: true, turns: every(240, 90, english...)},
		{name: "english, no usage", turns: every(240, 90, english...)},
		{name: "japanese", usage: true, turns: every(240, 90,
			"エクスポートボタンで空のファイルがダウンロードされる", "CSVライターのフラッシュ処理を確認して",
			"最後の行の後にフラッシュしてテストを追加して", "テストは通るけどヘッダー行が消えた",
			"最初の行の前にヘッダーを書いて", "エクスポートのテストを全部実行して",
			"日付の列のフォーマットで二つ失敗している", "両方のテストでISOの日付形式を使って")},
		{name: "spanish", usage: true, turns: every(240, 90,
			"el botón de exportar descarga un archivo vacío", "revisa cómo se vacía el escritor de csv",
			"vacía el búfer después de la última fila y añade una prueba", "la prueba pasa pero ahora falta la fila de cabecera",
			"escribe la cabecera antes de la primera fila", "ejecuta todas las pruebas de exportación",
			"dos pruebas fallan en el formato de la columna de fecha", "usa el formato de fecha iso en las dos pruebas")},
		{name: "technical", usage: true, turns: every(240, 90,
			"GET /export?fmt=csv returns 200 with Content-Length: 0", "check csv.Writer.Flush() in internal/export/csv.go",
			"call w.Flush() after the loop, add TestExportCSVRows", "TestExportCSVRows ok but rows[0] != header",
			"w.Write(header) before range rows", "go test ./internal/export/... -run CSV",
			"FAIL TestDateColumn: want 2006-01-02 got 01/02/2006", "time.DateOnly in both tests")},
		// Reading 5 minutes between replies, the most a prompt's writing time covers.
		{name: "long reads", usage: true, turns: every(480, 180, english[:6]...)},
		{name: "interrupted turns", usage: true, turns: []parityTurn{
			{at: 0, reply: 90, prompt: english[0]}, {at: 240, reply: 20, prompt: english[1], interrupted: true},
			{at: 270, reply: 90, prompt: english[2]}, {at: 510, reply: 60, prompt: english[3], interrupted: true},
			{at: 600, reply: 90, prompt: english[4]}, {at: 840, reply: 90, prompt: english[5]}}},
		{name: "asked again, reworded", usage: true, blind: true, reject: "repeat", turns: every(240, 90,
			"the login button does nothing when I click it", "Login button still does nothing when I click it!",
			"login button still does nothing when i click it", "the login button STILL does nothing when I click it",
			"why does the login button do nothing when I click it")},
		{name: "english nudges", usage: true, blind: true, reject: "autopilot", turns: every(240, 90,
			english[0], english[1], "continue", "keep going", "go on", "continue please")},
		// Not told apart in Japanese: textscore knows English nudges only.
		{name: "japanese nudges", usage: true, turns: every(240, 90,
			"エクスポートボタンで空のファイルがダウンロードされる", "CSVライターのフラッシュ処理を確認して", "続けて", "そのまま進めて", "続けてください", "続けて")},
	}

	results := map[string]map[string]parityResult{}
	for _, f := range flows {
		results[f.name] = map[string]parityResult{}
		for _, h := range parityHarnesses {
			results[f.name][h.name] = parityCredit(h.replay(t, f))
		}
	}
	var table strings.Builder
	w := tabwriter.NewWriter(&table, 0, 0, 2, ' ', 0)
	fmt.Fprint(w, "workflow")
	for _, h := range parityHarnesses {
		fmt.Fprintf(w, "\t%s s (noise/repeat/autopilot)", h.name)
	}
	fmt.Fprintln(w)
	for _, f := range flows {
		fmt.Fprint(w, f.name)
		for _, h := range parityHarnesses {
			r := results[f.name][h.name]
			fmt.Fprintf(w, "\t%d (%d/%d/%d)", r.seconds, r.rejected[0], r.rejected[1], r.rejected[2])
		}
		fmt.Fprintln(w)
	}
	w.Flush()
	t.Logf("credited seconds by tool:\n%s", table.String())

	// Eight turns 4 minutes apart, each answered in 90s: 90s of watching
	// each, and the 150s before each prompt but the first.
	if got := results["english"]["claude-code"].seconds; got != 8*90+7*150 {
		t.Errorf("english in Claude Code: %ds, want %ds", got, 8*90+7*150)
	}
	for _, f := range flows {
		ref := results[f.name]["claude-code"]
		for _, h := range parityHarnesses {
			got := results[f.name][h.name]
			if h.name == "crush" && f.blind {
				// Without the text, nothing is rejected, so Crush earns more.
				if got.rejected != [3]int{} || got.seconds <= ref.seconds {
					t.Errorf("%s in Crush: %+v, want more than Claude Code's %ds and nothing rejected", f.name, got, ref.seconds)
				}
				continue
			}
			if got != ref {
				t.Errorf("%s: %s credits %ds and rejects %v, Claude Code %ds and %v", f.name, h.name, got.seconds, got.rejected, ref.seconds, ref.rejected)
			}
		}
	}
	for _, f := range flows {
		if r := results[f.name]["claude-code"].rejected; f.reject == "" && r != [3]int{} || f.reject == "repeat" && r[1] == 0 || f.reject == "autopilot" && r[2] == 0 {
			t.Errorf("%s: rejected %v, want only %q", f.name, r, f.reject)
		}
	}
	// Six turns 8 minutes apart, each answered in 3: 3 minutes of watching
	// each, and the full 5 minutes before each prompt but the first. With
	// nothing committed, what passes the first 30 minutes counts at a quarter.
	if got, want := results["long reads"]["codex"].seconds, int64(1800+(6*180+5*300-1800)/4); got != want {
		t.Errorf("long reads in Codex: %ds, want %ds", got, want)
	}
	// A known gap: textscore tells nudges apart in English only, so the
	// same nudges in Japanese earn the time English ones lose. Telling them
	// apart should change this on purpose.
	if ja, en := results["japanese nudges"]["claude-code"], results["english nudges"]["claude-code"]; ja.rejected != [3]int{} || ja.seconds-en.seconds != 330 {
		t.Errorf("japanese nudges: %ds rejecting %v, english %ds: want 330s more and nothing rejected", ja.seconds, ja.rejected, en.seconds)
	}
	for _, name := range []string{"japanese", "spanish", "technical", "english, no usage"} {
		if got, want := results[name]["claude-code"].seconds, results["english"]["claude-code"].seconds; got != want {
			t.Errorf("%s: %ds, english %ds", name, got, want)
		}
	}
}
