package timeline

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestSharedCases(t *testing.T) {
	b, err := os.ReadFile("testdata/credit.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name    string   `json:"name"`
		Events  [][2]any `json:"events"`
		Engaged int64    `json:"engaged"`
	}
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	for _, c := range cases {
		var ev []Event
		for _, e := range c.Events {
			s := int64(e[0].(float64))
			k := Agent
			if e[1] == "h" {
				k = Human
			}
			ev = append(ev, Event{Time: base.Add(time.Duration(s) * time.Second), Kind: k})
		}
		if got := Total(Credit(ev, DefaultRules)); got != time.Duration(c.Engaged)*time.Second {
			t.Errorf("%s: %v, want %ds", c.Name, got, c.Engaged)
		}
	}
}

// TestSharedProgressCases runs the cases for how progress proves credited
// time, which the site runs too (worker/test/timeline.test.ts). Each run is
// count prompts, every seconds apart from from, each answered reply seconds later.
func TestSharedProgressCases(t *testing.T) { runProgressCases(t, "testdata/progress.json") }

// TestSharedCommitCases runs the cases for what one commit proves, which the
// site runs too. A commit is [project, seconds, added, removed]; one that
// changes no lines proves nothing, as readCommits in cmd/helios never lists it.
func TestSharedCommitCases(t *testing.T) { runProgressCases(t, "testdata/commits.json") }

func runProgressCases(t *testing.T, file string) {
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name string `json:"name"`
		Runs []struct {
			Project, Session          string
			From, Every, Reply, Count int64
		} `json:"runs"`
		Commits [][]any `json:"commits"`
		Engaged int64   `json:"engaged"`
	}
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	sec := func(s int64) time.Time { return base.Add(time.Duration(s) * time.Second) }
	for _, c := range cases {
		commits := map[string][]time.Time{}
		for _, cm := range c.Commits {
			if len(cm) == 4 && cm[2].(float64)+cm[3].(float64) == 0 {
				continue
			}
			commits[cm[0].(string)] = append(commits[cm[0].(string)], sec(int64(cm[1].(float64))))
		}
		var sessions []Session
		for _, r := range c.Runs {
			s := Session{Tool: "x", ID: r.Session, Project: Project{Key: r.Project, Name: r.Project}, Commits: commits[r.Project]}
			for i := range r.Count {
				p := r.From + i*r.Every
				s.Events = append(s.Events, Event{Time: sec(p), Kind: Human}, Event{Time: sec(p + r.Reply), Kind: Agent})
			}
			sessions = append(sessions, s)
		}
		if got := time.Duration(Build(sessions, DefaultRules).Engaged); got != time.Duration(c.Engaged)*time.Second {
			t.Errorf("%s: %v, want %v", c.Name, got, time.Duration(c.Engaged)*time.Second)
		}
	}
}
