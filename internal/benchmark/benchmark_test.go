package benchmark

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/part-avocado/helios/internal/sources"
	"github.com/part-avocado/helios/internal/textscore"
	"github.com/part-avocado/helios/internal/timeline"
)

var update = flag.Bool("update", false, "rewrite testdata/baseline.json")

// The controls' scores under every policy are the baseline a rule change is
// measured against: a change that moves them fails here until the baseline
// is written again (go test ./internal/benchmark -update).
func TestBaseline(t *testing.T) {
	var reports []Report
	for _, p := range Policies {
		reports = append(reports, Run(Controls(), timeline.DefaultRules, p))
	}
	got, err := json.MarshalIndent(reports, "", "\t")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	if *update {
		if err := os.WriteFile("testdata/baseline.json", got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile("testdata/baseline.json")
	if err != nil {
		t.Fatal(err)
	}
	// A Windows checkout may turn the file's line ends into CRLF.
	want = bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n"))
	var base []Report
	if err := json.Unmarshal(want, &base); err != nil {
		t.Fatal(err)
	}
	if diff := Diff(base, reports); len(diff) > 0 || !bytes.Equal(got, want) {
		t.Errorf("the controls' scores moved from testdata/baseline.json:\n%s", strings.Join(diff, "\n"))
	}
}

// Rules is the site's version of the rules, so a baseline names the rules it was made under.
func TestRulesVersion(t *testing.T) {
	b, err := os.ReadFile("../../server/app/models/timeline.rb")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^\s*RULES = (\d+)\r?$`).FindSubmatch(b)
	if m == nil {
		t.Fatal("no RULES in timeline.rb")
	}
	if n, _ := strconv.Atoi(string(m[1])); n != Rules {
		t.Errorf("Rules = %d, the site's are %d: score the controls again and write a new baseline", Rules, n)
	}
}

// Under the live rules on a computer, a case is credited what `helios
// report` credits the same events and commits.
func TestLiveIsBuild(t *testing.T) {
	live, _ := PolicyNamed("live-computer")
	for _, c := range Controls().Cases {
		at := func(s int64) time.Time { return c.Start.Add(time.Duration(s) * time.Second) }
		bySession := map[string]*timeline.Session{}
		var sessions []*timeline.Session
		scores := map[string]map[int]textscore.Score{}
		for _, r := range c.Records {
			s := bySession[r.Session]
			if s == nil {
				s = &timeline.Session{Tool: c.Harness, ID: r.Session, Project: timeline.Project{Key: r.Project}}
				for _, m := range c.Commits {
					if m.Project == r.Project && m.Added+m.Removed > 0 {
						s.Commits = append(s.Commits, at(m.At))
					}
				}
				bySession[r.Session], scores[r.Session] = s, map[int]textscore.Score{}
				sessions = append(sessions, s)
			}
			e := timeline.Event{Time: at(r.At), Kind: timeline.Agent, Kept: r.Kept}
			if r.Human {
				e.Kind = timeline.Human
				scores[r.Session][len(s.Events)] = textscore.Score{Judged: r.Judged, Real: r.Real, Sim: textscore.Fingerprint(r.Sim), Low: r.Low}
			}
			s.Events = append(s.Events, e)
		}
		var all []timeline.Session
		for _, s := range sessions {
			sources.Discount(s.Events, scores[s.ID], func(_ timeline.Event, sc textscore.Score) bool { return sc.Noise(nil) > sources.NoiseThreshold })
			all = append(all, *s)
		}
		want := time.Duration(timeline.Build(all, timeline.DefaultRules).Engaged).Round(time.Second)
		c.Ambiguous = nil
		if got := time.Duration(Score(c, timeline.DefaultRules, live).Credited) * time.Second; got != want {
			t.Errorf("%s: credited %v, helios report %v", c.ID, got, want)
		}
	}
}

// One prompt, a reply a minute later, and more output at 400s earn 0-240s
// (3 minutes in full, then 2 at half). With a 60s grace and no proof, the
// last 180s count at a quarter.
func TestScore(t *testing.T) {
	c := Case{ID: "x", Scenario: "x", Harness: "x", Language: "english", Start: time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC),
		Records: []Record{{At: 0, Session: "s", Project: "a", Human: true}, {At: 60, Session: "s", Project: "a"}, {At: 400, Session: "s", Project: "a"}},
		Active:  []Span{{0, 120}}, Unattended: []Span{{120, 400}}}
	live, _ := PolicyNamed("live-computer")
	if got, want := Score(c, timeline.DefaultRules, live), (Result{ID: "x", Scenario: "x", Harness: "x", Language: "english",
		Active: 120, Credited: 240, Over: 120, Unattended: 120}); got != want {
		t.Errorf("in full: %+v, want %+v", got, want)
	}
	r := timeline.DefaultRules
	r.Grace, r.Lead = time.Minute, 0
	// 0-60 in full; 60-240 at a quarter, of which 60-120 is active.
	if got := Score(c, r, live); got.Credited != 105 || got.Over != 30 || got.Under != 45 || got.Unattended != 30 {
		t.Errorf("at a quarter: %+v, want credited 105, over 30, under 45, unattended 30", got)
	}
	c.Unattended, c.Ambiguous = nil, []Span{{200, 400}}
	if got := Score(c, r, live); got.Credited != 95 || got.Over != 20 || got.Unattended != 0 {
		t.Errorf("ambiguous 200-400: %+v, want credited 95, over 20", got)
	}
}

func TestLoad(t *testing.T) {
	good, err := Controls().Marshal()
	if err != nil {
		t.Fatal(err)
	}
	ds, err := Load(bytes.NewReader(good))
	if err != nil {
		t.Fatalf("the controls don't load: %v", err)
	}
	if a, b := Run(ds, timeline.DefaultRules, Policies[0]), Run(Controls(), timeline.DefaultRules, Policies[0]); len(Diff([]Report{b}, []Report{a})) > 0 {
		t.Error("the controls score differently after a round trip")
	}
	annotated := strings.Replace(string(good), `"provenance": "synthetic"`, `"provenance": "annotated"`, 1)
	for _, c := range []struct{ name, from, to string }{
		{"prompt text", `"human": true,`, `"human": true, "prompt": "fix the login page",`},
		{"no consent", `"provenance": "synthetic"`, `"provenance": "annotated"`},
		{"overlapping spans", `"active": [`, `"ambiguous": [[0, 10]], "active": [`},
		{"unknown provenance", `"provenance": "synthetic"`, `"provenance": "survey"`},
		{"verified without a host", `"hosted": true,`, ``},
	} {
		if _, err := Load(strings.NewReader(strings.Replace(string(good), c.from, c.to, 1))); err == nil {
			t.Errorf("%s: loaded", c.name)
		}
	}
	consented := strings.ReplaceAll(annotated, `"consented": false`, `"consented": true`)
	if _, err := Load(strings.NewReader(consented)); err != nil {
		t.Errorf("consented, independently annotated cases: %v", err)
	}
	if _, err := Load(strings.NewReader(strings.ReplaceAll(consented, `"annotator": "construction"`, `"annotator": "control"`))); err == nil {
		t.Error("a case its own tester annotated: loaded")
	}
}
