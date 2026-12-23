package timeline

import (
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Kind uint8

const (
	Agent Kind = iota
	Human
	Noise
	Repeat
	Autopilot
)

type Event struct {
	Time                 time.Time
	Kind                 Kind
	In                   int64 // uncached input; cache writes and reads go in Cached
	Out                  int64
	Cached               int64 // input read back from the prompt cache
	Added, Removed, Kept int
	// Skills are the agent skills loaded at this event.
	Skills []Skill
}

// A Skill is an agent skill a session loaded: its name, and where it was
// installed, one of SkillSources. Nothing else about it leaves the computer.
type Skill struct {
	Name   string `json:"name"`
	Source string `json:"source"`
}

// SkillSources are where a skill can be installed: for the person, in the
// project, or by a plugin.
var SkillSources = []string{"personal", "project", "plugin"}

// SkillUse is how many times a skill was loaded.
type SkillUse struct {
	Skill
	Uses int `json:"uses"`
}

// addSkill counts s as used n more times in uses.
func addSkill(uses []SkillUse, s Skill, n int) []SkillUse {
	i := slices.IndexFunc(uses, func(u SkillUse) bool { return u.Skill == s })
	if i < 0 {
		return append(uses, SkillUse{s, n})
	}
	uses[i].Uses += n
	return uses
}

// sortSkills puts the most used first, then by name and source.
func sortSkills(uses []SkillUse) {
	slices.SortFunc(uses, func(a, b SkillUse) int {
		if a.Uses != b.Uses {
			return b.Uses - a.Uses
		}
		if a.Name != b.Name {
			return strings.Compare(a.Name, b.Name)
		}
		return strings.Compare(a.Source, b.Source)
	})
}

type Project struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

type Session struct {
	Tool    string
	ID      string
	Path    string
	Project Project
	Events  []Event
	// Commits are when the person committed to the project's repository,
	// which prove the credited time around them (Rules.Lead).
	Commits []time.Time
}

type Rules struct {
	ComposeCap time.Duration
	WatchFull  time.Duration
	WatchCap   time.Duration
	BlockGap   time.Duration

	// Progress (docs/time.md). A commit, or an agent edit whose lines were
	// committed, proves up to Lead of a project's credited time before it.
	// The first Grace of credited time after progress, or after a gap of
	// Break in the project, counts without proof. The rest counts at
	// 1/Unproven; an Unproven of 0 or 1 turns this off.
	Lead     time.Duration
	Grace    time.Duration
	Break    time.Duration
	Unproven int
}

func (r Rules) watched(a, b time.Duration) time.Duration {
	full := min(r.WatchFull, r.WatchCap)
	at := func(t time.Duration) time.Duration {
		t = min(t, r.WatchCap)
		if t <= full {
			return t
		}
		return full + (t-full)/2
	}
	return at(b) - at(a)
}

var DefaultRules = Rules{
	ComposeCap: 5 * time.Minute,
	WatchFull:  3 * time.Minute,
	WatchCap:   5 * time.Minute,
	BlockGap:   15 * time.Minute,
	Lead:       2 * time.Hour,
	Grace:      30 * time.Minute,
	Break:      time.Hour,
	Unproven:   4,
}

// A Proof is progress at At that proves up to Lead of a project's credited
// time before it, and r.Grace after it. Build gives every commit and kept
// edit r.Lead; other leads are for weighing evidence offline (Unproven).
type Proof struct {
	At   time.Time
	Lead time.Duration
}

// unproven returns the parts of a project's credited time (iv, merged) that
// no progress proves: not within its Lead of credited time before a proof,
// and not within r.Grace of credited time after one or after a gap of
// r.Break. Each part lies within one interval of iv.
func unproven(iv []Interval, progress []Proof, r Rules) []Interval {
	if r.Unproven <= 1 || len(iv) == 0 {
		return nil
	}
	// Positions are credited time since the project's first interval.
	cum := make([]time.Duration, len(iv)+1)
	for i, x := range iv {
		cum[i+1] = cum[i] + x.End.Sub(x.Start)
	}
	pos := func(t time.Time) time.Duration {
		i := sort.Search(len(iv), func(i int) bool { return iv[i].End.After(t) })
		if i == len(iv) {
			return cum[i]
		}
		return cum[i] + max(0, t.Sub(iv[i].Start))
	}
	type span struct{ from, to time.Duration }
	full := []span{{0, r.Grace}}
	for i := 1; i < len(iv); i++ {
		if iv[i].Start.Sub(iv[i-1].End) >= r.Break {
			full = append(full, span{cum[i], cum[i] + r.Grace})
		}
	}
	for _, p := range progress {
		c := pos(p.At)
		full = append(full, span{c - p.Lead, c + r.Grace})
	}
	slices.SortFunc(full, func(a, b span) int { return int(a.from - b.from) })
	var gaps []span
	at := time.Duration(0)
	for _, f := range full {
		if f.from > at {
			gaps = append(gaps, span{at, f.from})
		}
		at = max(at, f.to)
	}
	if at < cum[len(iv)] {
		gaps = append(gaps, span{at, cum[len(iv)]})
	}
	var out []Interval
	for i, x := range iv {
		for _, g := range gaps {
			from, to := max(g.from, cum[i]), min(g.to, cum[i+1])
			if to > from {
				out = append(out, Interval{x.Start.Add(from - cum[i]), x.Start.Add(to - cum[i])})
			}
		}
	}
	return out
}

// squeeze cuts x where it crosses an unproven region and shrinks each piece
// inside one toward the region's start, to 1/n of its length, so stretches
// that overlapped still overlap and their union shrinks by the same share.
func squeeze(x Interval, regions []Interval, n int) []Interval {
	var out []Interval
	at := x.Start
	for _, g := range regions {
		if !g.End.After(at) || !g.Start.Before(x.End) {
			continue
		}
		if g.Start.After(at) {
			out = append(out, Interval{at, g.Start})
		}
		from, to := later(at, g.Start), earlier(x.End, g.End)
		out = append(out, Interval{g.Start.Add(from.Sub(g.Start) / time.Duration(n)), g.Start.Add(to.Sub(g.Start) / time.Duration(n))})
		at = to
	}
	if x.End.After(at) {
		out = append(out, Interval{at, x.End})
	}
	return slices.DeleteFunc(out, func(i Interval) bool { return !i.End.After(i.Start) })
}

type Interval struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

type Seconds time.Duration

func (s Seconds) MarshalJSON() ([]byte, error) {
	return []byte(strconv.FormatInt(int64(time.Duration(s)/time.Second), 10)), nil
}

func (s *Seconds) UnmarshalJSON(b []byte) error {
	n, err := strconv.ParseInt(string(b), 10, 64)
	*s = Seconds(time.Duration(n) * time.Second)
	return err
}

func Credit(events []Event, r Rules) []Interval {
	ev := slices.Clone(events)
	sort.SliceStable(ev, func(i, j int) bool { return ev[i].Time.Before(ev[j].Time) })

	var out []Interval
	var lastHuman time.Time
	haveHuman := false
	for i, e := range ev {
		if i > 0 {
			prev := ev[i-1].Time
			var start, end time.Time
			switch {
			case e.Kind == Human && ev[i-1].Kind == Human:
				start, end = prev, prev.Add(min(e.Time.Sub(prev), r.WatchFull, r.WatchCap))
			case e.Kind == Human && (ev[i-1].Kind != Agent || !haveHuman):
			case e.Kind == Human:
				start, end = later(prev, e.Time.Add(-r.ComposeCap)), e.Time
			case haveHuman:
				start = prev
				end = start.Add(r.watched(prev.Sub(lastHuman), earlier(e.Time, lastHuman.Add(r.WatchCap)).Sub(lastHuman)))
			}
			if end.After(start) {
				out = append(out, Interval{start, end})
			}
		}
		if e.Kind == Human {
			lastHuman, haveHuman = e.Time, true
		}
	}
	return merge(out, 0)
}

type Block struct {
	Project Project   `json:"project"`
	Start   time.Time `json:"start"`
	End     time.Time `json:"end"`
	Engaged Seconds   `json:"engaged_seconds"`
	Prompts int       `json:"prompts"`
	In      int64     `json:"tokens_in"`
	Out     int64     `json:"tokens_out"`
	Cached  int64     `json:"tokens_cached"`
	Lines
	Tools []string `json:"tools"`
	// ToolSeconds is how much of Engaged each tool earned (toolSeconds).
	ToolSeconds map[string]Seconds `json:"tool_seconds,omitempty"`
	Skills      []SkillUse         `json:"skills,omitempty"`
}

// tagged is a stretch of credited time and the tool that earned it.
type tagged struct {
	Interval
	tool string
}

// toolSeconds divides the credited time within span among the tools that
// earned it: a moment one tool alone was credited is that tool's, and a
// moment several were is split evenly among them, so the shares add up to
// the span's engaged time. A tool that was credited for a minute of a
// two-hour block gets that minute, not half the block.
func toolSeconds(credited []tagged, span Interval) map[string]Seconds {
	var in []tagged
	var cuts []time.Time
	for _, t := range credited {
		if t.Start.Before(span.End) && t.End.After(span.Start) {
			in = append(in, t)
			cuts = append(cuts, later(t.Start, span.Start), earlier(t.End, span.End))
		}
	}
	slices.SortFunc(cuts, func(a, b time.Time) int { return a.Compare(b) })
	out := map[string]Seconds{}
	var tools []string
	for i := 1; i < len(cuts); i++ {
		from, to := cuts[i-1], cuts[i]
		if !to.After(from) {
			continue
		}
		tools = tools[:0]
		for _, t := range in {
			if !t.Start.After(from) && !t.End.Before(to) && !slices.Contains(tools, t.tool) {
				tools = append(tools, t.tool)
			}
		}
		for _, tool := range tools {
			out[tool] += Seconds(to.Sub(from) / time.Duration(len(tools)))
		}
	}
	return out
}

type Lines struct {
	Added   int `json:"lines_added"`
	Removed int `json:"lines_removed"`
	Kept    int `json:"lines_kept"`
}

func (l *Lines) add(e Event) {
	l.Added, l.Removed, l.Kept = l.Added+e.Added, l.Removed+e.Removed, l.Kept+e.Kept
}

type ProjectTotal struct {
	Project          Project `json:"project"`
	Engaged          Seconds `json:"engaged_seconds"`
	Unproven         Seconds `json:"unproven_seconds"` // credited time no progress proved, before Engaged cut it to 1/Rules.Unproven
	SessionTime      Seconds `json:"session_seconds"`
	Prompts          int     `json:"prompts"`
	NoisePrompts     int     `json:"noise_prompts"`
	RepeatPrompts    int     `json:"repeat_prompts"`
	AutopilotPrompts int     `json:"autopilot_prompts"`
	In               int64   `json:"tokens_in"`
	Out              int64   `json:"tokens_out"`
	Cached           int64   `json:"tokens_cached"`
	Lines
	Committed int `json:"lines_committed"`
}

type Report struct {
	Blocks   []Block        `json:"blocks"`
	Projects []ProjectTotal `json:"projects"`
	Engaged  Seconds        `json:"engaged_seconds"`
	Days     []Day          `json:"days"`
}

type Day struct {
	Date    string  `json:"date"`
	Engaged Seconds `json:"engaged_seconds"`
}

func Days(iv []Interval, loc *time.Location) []Day {
	var out []Day
	for _, x := range merge(iv, 0) {
		for s := x.Start.In(loc); s.Before(x.End); {
			y, m, d := s.Date()
			next := earlier(time.Date(y, m, d+1, 0, 0, 0, 0, loc), x.End)
			date := s.Format("2006-01-02")
			if n := len(out); n > 0 && out[n-1].Date == date {
				out[n-1].Engaged += Seconds(next.Sub(s))
			} else {
				out = append(out, Day{date, Seconds(next.Sub(s))})
			}
			s = next
		}
	}
	return out
}

func Build(sessions []Session, r Rules) Report {
	type acc struct {
		project  Project
		credited []tagged
		progress []time.Time
		spans    []Interval
		prompts  []time.Time
		skipped  [3]int
		usage    []Event
	}
	byKey := map[string]*acc{}
	var keys []string
	for _, s := range sessions {
		if len(s.Events) == 0 {
			continue
		}
		a := byKey[s.Project.Key]
		if a == nil {
			a = &acc{project: s.Project}
			byKey[s.Project.Key] = a
			keys = append(keys, s.Project.Key)
		}
		for _, iv := range Credit(s.Events, r) {
			a.credited = append(a.credited, tagged{iv, s.Tool})
		}
		a.progress = append(a.progress, s.Commits...)
		first, last := s.Events[0].Time, s.Events[0].Time
		for _, e := range s.Events {
			first, last = earlier(first, e.Time), later(last, e.Time)
			if e.Kept > 0 {
				a.progress = append(a.progress, e.Time)
			}
			switch e.Kind {
			case Human:
				a.prompts = append(a.prompts, e.Time)
			case Noise, Repeat, Autopilot:
				a.skipped[e.Kind-Noise]++
			}
			if e.In > 0 || e.Out > 0 || e.Cached > 0 || e.Added > 0 || e.Removed > 0 || len(e.Skills) > 0 {
				a.usage = append(a.usage, e)
			}
		}
		a.spans = append(a.spans, Interval{first, last})
	}

	var rep Report
	var everything []Interval
	for _, k := range keys {
		a := byKey[k]
		var plain []Interval
		for _, t := range a.credited {
			plain = append(plain, t.Interval)
		}
		clock := merge(plain, 0)
		proofs := make([]Proof, len(a.progress))
		for i, t := range a.progress {
			proofs[i] = Proof{t, r.Lead}
		}
		regions := unproven(clock, proofs, r)
		if len(regions) > 0 {
			var proven []tagged
			for _, t := range a.credited {
				for _, iv := range squeeze(t.Interval, regions, r.Unproven) {
					proven = append(proven, tagged{iv, t.tool})
				}
			}
			a.credited, plain = proven, nil
			for _, t := range a.credited {
				plain = append(plain, t.Interval)
			}
		}
		engaged := merge(plain, 0)
		everything = append(everything, engaged...)
		pt := ProjectTotal{
			Project:          a.project,
			Engaged:          Seconds(total(engaged)),
			Unproven:         Seconds(total(regions)),
			SessionTime:      Seconds(total(merge(a.spans, 0))),
			Prompts:          len(a.prompts),
			NoisePrompts:     a.skipped[0],
			RepeatPrompts:    a.skipped[1],
			AutopilotPrompts: a.skipped[2],
		}
		for _, e := range a.usage {
			pt.In, pt.Out, pt.Cached = pt.In+e.In, pt.Out+e.Out, pt.Cached+e.Cached
			pt.Lines.add(e)
		}
		rep.Projects = append(rep.Projects, pt)
		// Blocks span the clock time worked; Engaged is what of it was credited.
		for _, span := range merge(clock, r.BlockGap) {
			b := Block{Project: a.project, Start: span.Start, End: span.End}
			for _, iv := range engaged {
				if !iv.Start.Before(span.Start) && !iv.End.After(span.End) {
					b.Engaged += Seconds(iv.End.Sub(iv.Start))
				}
			}
			for _, p := range a.prompts {
				if !p.Before(span.Start) && !p.After(span.End) {
					b.Prompts++
				}
			}
			for _, e := range a.usage {
				if !e.Time.Before(span.Start) && !e.Time.After(span.End) {
					b.In, b.Out, b.Cached = b.In+e.In, b.Out+e.Out, b.Cached+e.Cached
					b.Lines.add(e)
					for _, s := range e.Skills {
						b.Skills = addSkill(b.Skills, s, 1)
					}
				}
			}
			sortSkills(b.Skills)
			for _, t := range a.credited {
				if t.Start.Before(span.End) && t.End.After(span.Start) && !slices.Contains(b.Tools, t.tool) {
					b.Tools = append(b.Tools, t.tool)
				}
			}
			slices.Sort(b.Tools)
			b.ToolSeconds = toolSeconds(a.credited, span)
			rep.Blocks = append(rep.Blocks, b)
		}
	}
	sort.Slice(rep.Blocks, func(i, j int) bool { return rep.Blocks[i].Start.Before(rep.Blocks[j].Start) })
	sort.SliceStable(rep.Projects, func(i, j int) bool { return rep.Projects[i].Engaged > rep.Projects[j].Engaged })
	rep.Engaged = Seconds(total(merge(everything, 0)))
	rep.Days = Days(everything, time.Local)
	return rep
}

// Unproven returns the parts of one project's credited time iv that its
// proofs leave unproven, which Build counts at 1/r.Unproven. With a Proof
// of r.Lead at each commit and kept edit, they are what Build cuts.
func Unproven(iv []Interval, proofs []Proof, r Rules) []Interval {
	return unproven(merge(iv, 0), proofs, r)
}

func Engaged(sessions []Session, r Rules) []Interval {
	var all []Interval
	for _, s := range sessions {
		all = append(all, Credit(s.Events, r)...)
	}
	return merge(all, 0)
}

func Union(iv []Interval) []Interval { return merge(iv, 0) }

func Total(iv []Interval) time.Duration { return total(merge(iv, 0)) }

func Overlap(a, b []Interval) time.Duration {
	a, b = merge(a, 0), merge(b, 0)
	var d time.Duration
	for i, j := 0, 0; i < len(a) && j < len(b); {
		if s, e := later(a[i].Start, b[j].Start), earlier(a[i].End, b[j].End); e.After(s) {
			d += e.Sub(s)
		}
		if a[i].End.Before(b[j].End) {
			i++
		} else {
			j++
		}
	}
	return d
}

func merge(iv []Interval, gap time.Duration) []Interval {
	if len(iv) == 0 {
		return nil
	}
	s := slices.Clone(iv)
	sort.Slice(s, func(i, j int) bool { return s[i].Start.Before(s[j].Start) })
	out := []Interval{s[0]}
	for _, x := range s[1:] {
		last := &out[len(out)-1]
		if !x.Start.After(last.End.Add(gap)) {
			last.End = later(last.End, x.End)
		} else {
			out = append(out, x)
		}
	}
	return out
}

func total(iv []Interval) time.Duration {
	var d time.Duration
	for _, x := range iv {
		d += x.End.Sub(x.Start)
	}
	return d
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func earlier(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
