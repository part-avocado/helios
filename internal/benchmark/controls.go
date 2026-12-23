package benchmark

import (
	"time"

	"github.com/part-avocado/helios/internal/textscore"
)

// Controls are synthetic cases whose truth is set by construction: each
// says what the person did, and its spans follow from that. They check
// that the benchmark measures what it claims and show where the rules are
// known to miss. They are not human data, and their rates say nothing
// about how often each situation happens.
func Controls() Dataset {
	ds := Dataset{Format: Format, Provenance: Synthetic}
	add := func(c Case) {
		c.Tester, c.Annotator = "control", "construction"
		if c.Start.IsZero() {
			c.Start = time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)
		}
		if c.Language == "" {
			c.Language = "english"
		}
		ds.Cases = append(ds.Cases, c)
	}
	debugging := []string{
		"the login form posts but the session cookie never gets set",
		"add logging around the cookie write in the auth handler",
		"the log shows the write happens before the redirect, so why is it missing",
		"check whether the cookie domain matches the dev host",
		"try setting SameSite to lax and run the login test again",
	}

	// Asked, read, and asked again within eight minutes, then done.
	add(Case{ID: "short-burst", Scenario: "short burst", Harness: "claude-code",
		Records: join(turn("s", "a", 0, 40, debugging[0]), turn("s", "a", 90, 40, debugging[1]), turn("s", "a", 240, 40, debugging[2])),
		Active:  []Span{{0, 330}}})

	// One prompt, then away for 49 minutes while the agent works; back to
	// read what it did and ask once more.
	away := turn("s", "a", 0, 120, "migrate every test file to the new fixtures helper")
	for t := int64(240); t <= 3000; t += 120 {
		away = append(away, Record{At: t, Session: "s", Project: "a", Out: 200})
	}
	away = append(away, turn("s", "a", 3240, 60, "the snapshot tests still import the old helper, update those too")...)
	add(Case{ID: "unattended-agent", Scenario: "unattended agent", Harness: "amp", Records: away,
		Active: []Span{{0, 60}, {3000, 3360}}, Unattended: []Span{{60, 3000}}})

	// Reads docs for 25 minutes between prompts, outside any tool.
	add(Case{ID: "research", Scenario: "research", Harness: "codex",
		Records: join(turn("s", "a", 0, 120, "which rate limiter does the API gateway use"),
			turn("s", "a", 1620, 120, "switch to a token bucket with a burst of twenty like the gateway docs describe"),
			turn("s", "a", 3240, 120, "add a test that sends twenty one requests in one second")),
		Active: []Span{{0, 3420}}})

	// Three approaches in 45 minutes, none kept: all of it work, nothing committed.
	var tries []Record
	for i, p := range []string{
		"try caching the parsed config in a sync once",
		"that deadlocks under the test runner, try a mutex instead",
		"still slow, profile the startup and show the top ten functions",
		"the time is in the yaml decoder, try the streaming decoder",
		"the streaming decoder breaks anchors, revert that and try lazy loading the plugin section",
		"lazy loading saves forty milliseconds, not enough, revert everything",
	} {
		tries = append(tries, turn("s", "a", int64(i)*450, 300, p)...)
	}
	add(Case{ID: "failed-experiment", Scenario: "failed experiment", Harness: "claude-code", Records: tries,
		Active: []Span{{0, 2700}}})

	// Two agents in one project, the person moving between them.
	notes := []string{
		"draft release notes for the cookie fix",
		"list the config flags that changed since the last tag",
		"group the dependency bumps under one heading",
		"explain the new retry setting with an example",
		"move the breaking changes to the top",
		"shorten every entry to one sentence",
	}
	var both []Record
	for i := int64(0); i < 6; i++ {
		both = append(both, turn("s1", "a", i*600, 240, debugging[i%5])...)
		both = append(both, turn("s2", "a", i*600+300, 240, notes[i])...)
	}
	add(Case{ID: "parallel-agents", Scenario: "parallel agents", Harness: "codex", Records: both,
		Active: []Span{{0, 3600}}})

	// Five projects, twelve minutes each, nothing committed.
	var five []Record
	for p, name := range []string{"a", "b", "c", "d", "e"} {
		for i := int64(0); i < 6; i++ {
			five = append(five, turn("s-"+name, name, int64(p)*720+i*120, 60, debugging[i%5]+" in project "+name)...)
		}
	}
	add(Case{ID: "five-projects", Scenario: "five-project switching", Harness: "amp", Records: five,
		Active: []Span{{0, 3600}}})

	// Eighty minutes across midnight in the person's zone, ending in a fix.
	var late []Record
	for i := int64(0); i < 20; i++ {
		late = append(late, turn("s", "a", i*240, 90, debugging[i%5]+" step "+string(rune('a'+i)))...)
	}
	late[len(late)-1].Added, late[len(late)-1].Kept = 4, 4
	add(Case{ID: "midnight", Scenario: "midnight", Harness: "claude-code",
		Start:   time.Date(2026, 3, 2, 23, 20, 0, 0, time.FixedZone("UTC-6", -6*3600)),
		Records: late, Commits: []Commit{{At: 4740, Project: "a", Added: 4, Removed: 1, Hosted: true, Verified: true, Linked: true}},
		Active: []Span{{0, 4800}}})

	// The same forty minutes with prompts in four languages: seven
	// requests, then three nudges sent while on a call, and the person back
	// for the last two minutes. Only the nudges in English are told apart.
	for _, l := range []struct {
		id, language, harness string
		prompts               []string
	}{
		{"language-english", "english", "claude-code", []string{
			"the export button downloads an empty file", "check how the csv writer is flushed",
			"flush after the last row and add a test", "the test passes but the header row is missing now",
			"write the header before the first row", "run the whole export suite", "two tests fail on the date column format",
			"continue", "keep going", "go on"}},
		{"language-japanese", "non-english", "claude-code", []string{
			"エクスポートボタンで空のファイルがダウンロードされる", "CSVライターのフラッシュ処理を確認して",
			"最後の行の後にフラッシュしてテストを追加して", "テストは通るけどヘッダー行が消えた",
			"最初の行の前にヘッダーを書いて", "エクスポートのテストを全部実行して", "日付の列のフォーマットで二つ失敗している",
			"続けて", "そのまま進めて", "続けてください"}},
		{"language-spanish", "non-english", "codex", []string{
			"el botón de exportar descarga un archivo vacío", "revisa cómo se vacía el escritor de csv",
			"vacía el búfer después de la última fila y añade una prueba", "la prueba pasa pero ahora falta la fila de cabecera",
			"escribe la cabecera antes de la primera fila", "ejecuta todas las pruebas de exportación", "dos pruebas fallan en el formato de la columna de fecha",
			"sigue", "continúa", "adelante"}},
		{"language-technical", "technical", "amp", []string{
			"GET /export?fmt=csv returns 200 with Content-Length: 0", "check csv.Writer.Flush() in internal/export/csv.go",
			"call w.Flush() after the loop, add TestExportCSVRows", "TestExportCSVRows ok but rows[0] != header",
			"w.Write(header) before range rows", "go test ./internal/export/... -run CSV", "FAIL TestDateColumn: want 2006-01-02 got 01/02/2006",
			"continue", "keep going", "go on"}},
	} {
		var recs []Record
		for i, p := range l.prompts {
			recs = append(recs, turn("s", "a", int64(i)*240, 90, p)...)
		}
		add(Case{ID: l.id, Scenario: "same work, " + l.id[len("language-"):] + " prompts", Harness: l.harness, Language: l.language, Records: recs,
			Active: []Span{{0, 1740}, {2280, 2400}}, Unattended: []Span{{1740, 2280}}})
	}
	// The same, from a harness that sends no prompt text: helios has no
	// fingerprint, so it can tell neither repeats nor nudges.
	var blind []Record
	for i := int64(0); i < 10; i++ {
		blind = append(blind, Record{At: i * 240, Session: "s", Project: "a", Human: true}, Record{At: i*240 + 90, Session: "s", Project: "a"})
	}
	add(Case{ID: "language-no-text", Scenario: "same work, no prompt text", Harness: "crush", Language: "none", Records: blind,
		Active: []Span{{0, 1740}, {2280, 2400}}, Unattended: []Span{{1740, 2280}}})

	// Commit evidence (HEL-6): the same hour of prompts every 4 minutes,
	// each answered in 90 seconds. Either the person debugged throughout,
	// or wrote each prompt in the minute before sending it and was away
	// otherwise. Only the commits differ.
	hour := func(n int) []Record {
		var recs []Record
		for i := 0; i < n; i++ {
			recs = append(recs, turn("s", "a", int64(i)*240, 90, debugging[i%5]+" attempt "+string(rune('a'+i%26))+string(rune('a'+i/26)))...)
		}
		return recs
	}
	split := func(n int) (active, away []Span) {
		for i := int64(0); i < int64(n); i++ {
			from := max(0, i*240-60)
			active = append(active, Span{from, i*240 + 30})
			away = append(away, Span{i*240 + 30, i*240 + 180})
		}
		return active, away
	}
	kept := func(recs []Record) []Record {
		recs[len(recs)-1].Added, recs[len(recs)-1].Kept = 1, 1
		return recs
	}
	fix := func(at int64, hosted, verified, linked bool) []Commit {
		return []Commit{{At: at, Project: "a", Added: 1, Removed: 1, Hosted: hosted, Verified: verified, Linked: linked}}
	}
	attention, gone := split(15)
	for _, c := range []Case{
		{ID: "debug-no-commit", Scenario: "debugging, no commit", Records: hour(15)},
		{ID: "debug-linked-fix", Scenario: "debugging, agent's one-line fix, verified", Records: kept(hour(15)), Commits: fix(3500, true, true, true)},
		{ID: "debug-hand-fix", Scenario: "debugging, hand-written one-line fix, verified", Records: hour(15), Commits: fix(3500, true, true, false)},
		{ID: "debug-local-fix", Scenario: "debugging, hand-written one-line fix, no remote", Records: hour(15), Commits: fix(3500, false, false, false)},
		{ID: "away-no-commit", Scenario: "split attention, no commit", Records: hour(15), Unattended: gone},
		{ID: "away-trivial", Scenario: "split attention, unrelated one-line commit, verified", Records: hour(15), Commits: fix(3500, true, true, false), Unattended: gone},
		{ID: "away-trivial-unpushed", Scenario: "split attention, unrelated one-line commit, unpushed", Records: hour(15), Commits: fix(3500, true, false, false), Unattended: gone},
	} {
		c.Harness = "claude-code"
		if c.Active = []Span{{0, 3600}}; c.Unattended != nil {
			c.Active = attention
		}
		add(c)
	}
	long, longAway := split(45)
	add(Case{ID: "long-debug-linked-fix", Scenario: "three hours debugging, agent's fix, verified", Harness: "codex",
		Records: kept(hour(45)), Commits: fix(10700, true, true, true), Active: []Span{{0, 10800}}})
	add(Case{ID: "long-debug-hand-fix", Scenario: "three hours debugging, hand-written fix, verified", Harness: "codex",
		Records: hour(45), Commits: fix(10700, true, true, false), Active: []Span{{0, 10800}}})
	add(Case{ID: "long-away-trivial", Scenario: "three hours split attention, unrelated commit, verified", Harness: "codex",
		Records: hour(45), Commits: fix(10700, true, true, false), Active: long, Unattended: longAway})
	return ds
}

// turn is a prompt in session at, and the agent's reply after reply seconds.
func turn(session, project string, at, reply int64, prompt string) []Record {
	s := textscore.Analyze(prompt)
	return []Record{
		{At: at, Session: session, Project: project, Human: true, Judged: s.Judged, Real: s.Real, Sim: uint64(s.Sim), Low: s.Low},
		{At: at + reply, Session: session, Project: project, In: 4000, Out: 300},
	}
}

func join(parts ...[]Record) []Record {
	var out []Record
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}
