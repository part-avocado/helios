// Package benchmark scores helios's crediting against sessions whose real
// effort is known: annotated by someone other than the person who worked
// them, or synthetic controls whose truth is set by construction.
//
// A case holds only what helios already records (times, kinds, prompt
// fingerprints and word counts, tokens, lines, commits) and the annotation.
// It never holds prompt text, file names, or code: the loader rejects any
// field it doesn't know, so a dataset can't carry them by accident.
//
// What an annotator marks, in seconds after the case's start:
//
//   - Active: the person was working on the task: writing or reading
//     prompts and replies, watching the agent with attention, reading code
//     or docs, testing, or thinking it through, in the tool or out of it.
//   - Unattended: the agent ran, or the tool stayed open, while the person
//     was away or on something else.
//   - Ambiguous: the annotator could not tell, such as half-watching an
//     agent during a call. Ambiguous time counts neither for nor against
//     the rules.
//
// Time in none of the three is not effort. Active, unattended, and
// ambiguous spans may not overlap each other.
package benchmark

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"
)

// Format is the version of the dataset and report files.
const Format = 1

// Provenances: where a dataset's truth comes from. Only Annotated is
// human data; a report says which it scored.
const (
	Synthetic = "synthetic" // controls whose truth is set by construction
	Annotated = "annotated" // consented sessions, labeled by an independent annotator
)

// Languages a case's prompts are in.
var Languages = []string{"english", "non-english", "technical", "mixed", "none"}

type Dataset struct {
	Format     int    `json:"format"`
	Provenance string `json:"provenance"`
	Cases      []Case `json:"cases"`
}

type Case struct {
	ID       string `json:"id"`
	Scenario string `json:"scenario"`
	// Tester is a pseudonym for the person who worked the session, and
	// Annotator for the one who labeled it.
	Tester    string `json:"tester"`
	Annotator string `json:"annotator"`
	Consented bool   `json:"consented"`
	Harness   string `json:"harness"` // the tool, as in records: amp, claude-code, codex, ...
	Language  string `json:"language"`
	// Start anchors the seconds below; its zone is the person's.
	Start      time.Time `json:"start"`
	Records    []Record  `json:"records"`
	Commits    []Commit  `json:"commits,omitempty"`
	Active     []Span    `json:"active"`
	Unattended []Span    `json:"unattended,omitempty"`
	Ambiguous  []Span    `json:"ambiguous,omitempty"`
}

// A Record is a prompt or agent output, with what helios records of it.
type Record struct {
	At      int64  `json:"at"`             // seconds after the case's start
	Tool    string `json:"tool,omitempty"` // the case's harness when empty
	Session string `json:"session"`
	Project string `json:"project"` // a label, not a path or remote
	Human   bool   `json:"human,omitempty"`
	// A prompt's word counts, fingerprint, and whether it only steers
	// (textscore.Score); a Sim of 0 means helios had no text to score.
	Judged int    `json:"judged,omitempty"`
	Real   int    `json:"real,omitempty"`
	Sim    uint64 `json:"sim,omitempty"`
	Low    bool   `json:"low,omitempty"`
	In     int64  `json:"in,omitempty"`
	Out    int64  `json:"out,omitempty"`
	Added  int    `json:"added,omitempty"`
	// Kept is how many of an agent edit's added lines were later
	// committed, which only the person's computer can tell.
	Kept int `json:"kept,omitempty"`
}

// A Commit is one of the person's commits during the case, and the evidence
// around it:
//
//   - Every commit is local evidence: the computer saw it in git, with its
//     time and line counts. Anyone can make one, so alone it shows that the
//     project changed, not who worked on it or for how long.
//   - Hosted: the project has a remote on a host, so the site is sent the
//     commit. Until the host has it, the site holds it unverified: the
//     computer's word.
//   - Verified: the host has the commit at the time it claims, so it was
//     made then and pushed. That still doesn't tie it to the session.
//   - Linked: lines the session's agent wrote are in it (Record.Kept), which
//     ties the commit to the session's work. Only the computer can tell.
//
// None of these measures engagement: how long a person worked comes only
// from the times of prompts and replies. A commit can only vouch for time
// those already credit.
type Commit struct {
	At       int64  `json:"at"`
	Project  string `json:"project"`
	Added    int    `json:"added"`
	Removed  int    `json:"removed"`
	Hosted   bool   `json:"hosted,omitempty"`
	Verified bool   `json:"verified,omitempty"`
	Linked   bool   `json:"linked,omitempty"`
}

// A Span is [from, to) in seconds after the case's start.
type Span [2]int64

// Load reads a dataset and checks it.
func Load(r io.Reader) (Dataset, error) {
	var ds Dataset
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&ds); err != nil {
		return ds, err
	}
	return ds, ds.Check()
}

// Marshal writes ds as Load reads it.
func (ds Dataset) Marshal() ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetIndent("", "\t")
	err := enc.Encode(ds)
	return b.Bytes(), err
}

// Check reports the first problem that would make ds's scores mean
// something other than they say.
func (ds Dataset) Check() error {
	if ds.Format != Format {
		return fmt.Errorf("format %d, want %d", ds.Format, Format)
	}
	if ds.Provenance != Synthetic && ds.Provenance != Annotated {
		return fmt.Errorf("provenance %q, want %q or %q", ds.Provenance, Synthetic, Annotated)
	}
	if len(ds.Cases) == 0 {
		return errors.New("no cases")
	}
	ids := map[string]bool{}
	for _, c := range ds.Cases {
		if err := c.check(ds.Provenance); err != nil {
			return fmt.Errorf("case %q: %w", c.ID, err)
		}
		if ids[c.ID] {
			return fmt.Errorf("case %q twice", c.ID)
		}
		ids[c.ID] = true
	}
	return nil
}

func (c Case) check(provenance string) error {
	switch {
	case c.ID == "" || c.Scenario == "" || c.Harness == "":
		return errors.New("needs an id, a scenario, and a harness")
	case !slices.Contains(Languages, c.Language):
		return fmt.Errorf("language %q, want one of %v", c.Language, Languages)
	case c.Start.IsZero():
		return errors.New("no start")
	case len(c.Records) == 0:
		return errors.New("no records")
	case provenance == Annotated && !c.Consented:
		return errors.New("the tester did not consent")
	case provenance == Annotated && (c.Tester == "" || c.Annotator == "" || c.Tester == c.Annotator):
		return errors.New("needs a tester and a different annotator")
	}
	for _, r := range c.Records {
		if r.At < 0 || r.Session == "" || r.Project == "" {
			return fmt.Errorf("record at %ds needs a time, a session, and a project", r.At)
		}
	}
	for _, m := range c.Commits {
		if m.At < 0 || m.Project == "" || m.Verified && !m.Hosted {
			return fmt.Errorf("commit at %ds needs a time and a project, and a host to be verified", m.At)
		}
	}
	var all []Span
	for _, spans := range [][]Span{c.Active, c.Unattended, c.Ambiguous} {
		for _, s := range spans {
			if s[0] < 0 || s[1] <= s[0] {
				return fmt.Errorf("span %v is empty or before the start", s)
			}
		}
		all = append(all, spans...)
	}
	slices.SortFunc(all, func(a, b Span) int { return int(a[0] - b[0]) })
	for i := 1; i < len(all); i++ {
		if all[i][0] < all[i-1][1] {
			return fmt.Errorf("spans %v and %v overlap", all[i-1], all[i])
		}
	}
	return nil
}
