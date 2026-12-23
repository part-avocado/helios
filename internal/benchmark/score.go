package benchmark

import (
	"cmp"
	"slices"
	"time"

	"github.com/part-avocado/helios/internal/sources"
	"github.com/part-avocado/helios/internal/textscore"
	"github.com/part-avocado/helios/internal/timeline"
)

// Rules is the version of the live rules: Timeline::RULES in
// server/app/models/timeline.rb, which a test holds this to. A report names
// it, so a baseline from other rules is not taken for this one.
const Rules = 6

// A Policy decides which progress proves credited time, and how much of it.
// Only the live ones are what helios counts; the others are candidates,
// scored here so a change can be weighed before anyone's totals move.
type Policy struct {
	Name string
	// Lead is how much credited time before c it proves, if any.
	Lead func(c Commit, r timeline.Rules) (time.Duration, bool)
	// Kept says whether an agent edit whose lines were committed proves r.Lead before it.
	Kept bool
}

func changed(c Commit) bool { return c.Added+c.Removed > 0 }

// Policies are the live rules on a computer and on the site, then the candidates.
var Policies = []Policy{
	// What `helios report` counts: every commit that changed a line, and
	// every agent edit later committed, proves r.Lead.
	{Name: "live-computer", Kept: true, Lead: func(c Commit, r timeline.Rules) (time.Duration, bool) {
		return r.Lead, changed(c)
	}},
	// What the site counts: it sees only commits in projects with a remote,
	// and can't tell which edits were committed. It also works out each day
	// alone and shares time between projects open at once, which this leaves out.
	{Name: "live-site", Lead: func(c Commit, r timeline.Rules) (time.Duration, bool) {
		return r.Lead, changed(c) && c.Hosted
	}},
	// A commit tied to the session proves r.Lead; any other proves only the
	// r.Grace before it, as if it began a new stretch.
	{Name: "candidate-linked/1", Kept: true, Lead: func(c Commit, r timeline.Rules) (time.Duration, bool) {
		if c.Linked {
			return r.Lead, changed(c)
		}
		return r.Grace, changed(c)
	}},
	// A commit the host verified, or one tied to the session, proves r.Lead;
	// one only the computer vouches for proves nothing.
	{Name: "candidate-verified/1", Kept: true, Lead: func(c Commit, r timeline.Rules) (time.Duration, bool) {
		return r.Lead, changed(c) && (c.Verified || c.Linked)
	}},
}

// PolicyNamed returns the policy called name.
func PolicyNamed(name string) (Policy, bool) {
	i := slices.IndexFunc(Policies, func(p Policy) bool { return p.Name == name })
	if i < 0 {
		return Policy{}, false
	}
	return Policies[i], true
}

// Result is how one case's credit compares with its annotation, in seconds.
type Result struct {
	ID       string `json:"id"`
	Scenario string `json:"scenario"`
	Tester   string `json:"tester"`
	Harness  string `json:"harness"`
	Language string `json:"language"`
	Active   int64  `json:"active"`
	// Credited leaves out what was credited of ambiguous time.
	Credited int64 `json:"credited"`
	// Over is credited time that was not active, and Unattended the part
	// of it marked unattended. Under is active time that was not credited.
	Over       int64 `json:"over"`
	Unattended int64 `json:"unattended"`
	Under      int64 `json:"under"`
	// Rejected counts the prompts that earned nothing, by why.
	Rejected Rejected `json:"rejected"`
}

// Rejected counts prompts that earned nothing: mostly unrecognized words,
// a third near-repeat, or a third low-effort nudge in a row.
type Rejected struct {
	Noise     int `json:"noise"`
	Repeat    int `json:"repeat"`
	Autopilot int `json:"autopilot"`
}

func (a Rejected) add(b Rejected) Rejected {
	return Rejected{a.Noise + b.Noise, a.Repeat + b.Repeat, a.Autopilot + b.Autopilot}
}

// Score credits one case under r and p and compares it with the annotation.
func Score(c Case, r timeline.Rules, p Policy) Result {
	at := func(s int64) time.Time { return c.Start.Add(time.Duration(s) * time.Second) }
	spans := func(list []Span) []timeline.Interval {
		var out []timeline.Interval
		for _, s := range list {
			out = append(out, timeline.Interval{Start: at(s[0]), End: at(s[1])})
		}
		return timeline.Union(out)
	}

	// Each session's records, in time order, become events as the journal
	// makes them (sources.ReadJournal), and Discount marks the prompts that
	// earn nothing.
	type key struct{ tool, session string }
	bySession := map[key][]Record{}
	var order []key
	for _, rec := range c.Records {
		k := key{cmp.Or(rec.Tool, c.Harness), rec.Session}
		if bySession[k] == nil {
			order = append(order, k)
		}
		bySession[k] = append(bySession[k], rec)
	}
	credited := map[string][]timeline.Interval{}
	proofs := map[string][]timeline.Proof{}
	var projects []string
	res := Result{ID: c.ID, Scenario: c.Scenario, Tester: c.Tester, Harness: c.Harness, Language: c.Language}
	for _, k := range order {
		recs := bySession[k]
		slices.SortStableFunc(recs, func(a, b Record) int { return cmp.Compare(a.At, b.At) })
		ev := make([]timeline.Event, len(recs))
		scores := map[int]textscore.Score{}
		for i, rec := range recs {
			ev[i] = timeline.Event{Time: at(rec.At), Kind: timeline.Agent, In: rec.In, Out: rec.Out, Added: rec.Added, Kept: rec.Kept}
			if rec.Human {
				ev[i].Kind = timeline.Human
				scores[i] = textscore.Score{Judged: rec.Judged, Real: rec.Real, Sim: textscore.Fingerprint(rec.Sim), Low: rec.Low}
			}
		}
		sources.Discount(ev, scores, func(_ timeline.Event, s textscore.Score) bool { return s.Noise(nil) > sources.NoiseThreshold })
		project := recs[0].Project
		if !slices.Contains(projects, project) {
			projects = append(projects, project)
		}
		for _, e := range ev {
			switch e.Kind {
			case timeline.Noise:
				res.Rejected.Noise++
			case timeline.Repeat:
				res.Rejected.Repeat++
			case timeline.Autopilot:
				res.Rejected.Autopilot++
			}
			if p.Kept && e.Kept > 0 {
				proofs[project] = append(proofs[project], timeline.Proof{At: e.Time, Lead: r.Lead})
			}
		}
		credited[project] = append(credited[project], timeline.Credit(ev, r)...)
	}
	for _, m := range c.Commits {
		if lead, ok := p.Lead(m, r); ok {
			proofs[m.Project] = append(proofs[m.Project], timeline.Proof{At: at(m.At), Lead: lead})
		}
	}
	// A moment a project credits counts in full, or at 1/r.Unproven where
	// no proof covers it; where projects overlap, the most any of them gives.
	type weighed struct{ credited, cut []timeline.Interval }
	var all []weighed
	for _, project := range projects {
		all = append(all, weighed{timeline.Union(credited[project]), timeline.Unproven(credited[project], proofs[project], r)})
	}
	active, unattended, ambiguous := spans(c.Active), spans(c.Unattended), spans(c.Ambiguous)
	var edges []time.Time
	for _, list := range [][]timeline.Interval{active, unattended, ambiguous} {
		for _, x := range list {
			edges = append(edges, x.Start, x.End)
		}
	}
	for _, w := range all {
		for _, x := range append(slices.Clone(w.credited), w.cut...) {
			edges = append(edges, x.Start, x.End)
		}
	}
	slices.SortFunc(edges, time.Time.Compare)
	edges = slices.CompactFunc(edges, time.Time.Equal)
	in := func(list []timeline.Interval, from, to time.Time) bool {
		return slices.ContainsFunc(list, func(x timeline.Interval) bool { return !x.Start.After(from) && !x.End.Before(to) })
	}
	var got, over, under, away, act time.Duration
	for i := 1; i < len(edges); i++ {
		from, to := edges[i-1], edges[i]
		d, w := to.Sub(from), time.Duration(0)
		for _, p := range all {
			switch {
			case !in(p.credited, from, to):
			case in(p.cut, from, to):
				w = max(w, d/time.Duration(max(1, r.Unproven)))
			default:
				w = d
			}
		}
		switch {
		case in(ambiguous, from, to):
		case in(active, from, to):
			got, act, under = got+w, act+d, under+d-w
		default:
			got, over = got+w, over+w
			if in(unattended, from, to) {
				away += w
			}
		}
	}
	sec := func(d time.Duration) int64 { return int64(d.Round(time.Second) / time.Second) }
	res.Active, res.Credited, res.Over, res.Under, res.Unattended = sec(act), sec(got), sec(over), sec(under), sec(away)
	return res
}
