package timeline

import (
	"math"
	"sort"
	"time"
)

// Summary is every number the dashboard and projects pages show, added up
// from a report's work blocks and day totals, so the pages only lay them
// out. The site adds up synced reports the same way, in Ruby
// (server/app/models/dashboard.rb); both run the cases in
// testdata/dashboard.json.
type Summary struct {
	Today        string           `json:"today"`
	First        string           `json:"first"`
	HasData      bool             `json:"has_data"`
	Project      *Project         `json:"project"`
	Engaged      int64            `json:"engaged_seconds"`
	TodaySeconds int64            `json:"today_seconds"`
	ActiveDays   int              `json:"active_days"`
	Streak       int              `json:"streak"`
	Prompts      int64            `json:"prompts"`
	In           int64            `json:"tokens_in"`
	Out          int64            `json:"tokens_out"`
	Cached       int64            `json:"tokens_cached"`
	Top          *SummaryTop      `json:"top"`
	Hours        []SummaryShare   `json:"hours"`
	Tools        []SummaryTool    `json:"tools"`
	Projects     []SummaryProject `json:"projects"`
	Bars         SummaryBars      `json:"bars"`
	Heatmap      []SummaryDay     `json:"heatmap"`
	Pick         *SummaryPick     `json:"pick"`
	Day          *SummaryDayView  `json:"day"`
	Blocks       []SummaryBlock   `json:"blocks"`
	// Skills are the agent skills loaded in the window, the most used first.
	Skills []SkillUse   `json:"skills"`
	Recap  SummaryRecap `json:"recap"`
}

// SummaryRecap is this week so far, Monday through today, beside last week
// through the same weekday, on the project picked or all of them. It ignores
// the range and any day or week picked.
type SummaryRecap struct {
	// Week is this week's Monday.
	Week string `json:"week"`
	// Earlier says whether any time came before this week: without it, this
	// is the first week, and there is no last week to compare it with.
	Earlier bool          `json:"earlier"`
	This    SummaryPeriod `json:"this"`
	Last    SummaryPeriod `json:"last"`
}

type SummaryPeriod struct {
	Engaged    int64 `json:"engaged_seconds"`
	ActiveDays int   `json:"active_days"`
	// Days is engaged seconds each day, from Monday.
	Days []int64 `json:"days"`
	// Longest is the work block with the most engaged time that started in the period.
	Longest *SummaryBlock `json:"longest"`
}

type SummaryTop struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Engaged int64  `json:"engaged_seconds"`
}

type SummaryShare struct {
	Engaged int64 `json:"engaged_seconds"`
	Share   int64 `json:"share"`
}

type SummaryTool struct {
	Tool    string `json:"tool"`
	Engaged int64  `json:"engaged_seconds"`
	Share   int64  `json:"share"`
}

type SummaryProject struct {
	Key        string   `json:"key"`
	Name       string   `json:"name"`
	Engaged    int64    `json:"engaged_seconds"`
	Prompts    int64    `json:"prompts"`
	In         int64    `json:"tokens_in"`
	Out        int64    `json:"tokens_out"`
	Cached     int64    `json:"tokens_cached"`
	Tools      []string `json:"tools"`
	LastActive int64    `json:"last_active"`
	Share      int64    `json:"share"`
	// ToolSeconds is each tool's engaged seconds in the window.
	ToolSeconds map[string]int64 `json:"tool_seconds"`
	// Bars is the project's engaged seconds in each of the Summary's bars, by the day its blocks start.
	Bars []int64 `json:"bars"`
}

type SummaryBars struct {
	Step int          `json:"step"`
	Bars []SummaryDay `json:"bars"`
}

type SummaryDay struct {
	Date    string `json:"date"`
	Engaged int64  `json:"engaged_seconds"`
}

type SummaryPick struct {
	Date    string `json:"date"`
	Span    int    `json:"span"`
	Engaged int64  `json:"engaged_seconds"`
}

type SummaryDayView struct {
	Date    string            `json:"date"`
	Engaged int64             `json:"engaged_seconds"`
	Blocks  []SummaryDayBlock `json:"blocks"`
}

type SummaryDayBlock struct {
	Project Project  `json:"project"`
	Tools   []string `json:"tools"`
	Start   int64    `json:"start"`
	End     int64    `json:"end"`
	Engaged int64    `json:"engaged_seconds"`
	// ToolSeconds is each tool's engaged seconds in the part of the block kept.
	ToolSeconds map[string]int64 `json:"tool_seconds"`
}

type SummaryBlock struct {
	Project Project  `json:"project"`
	Start   int64    `json:"start"`
	End     int64    `json:"end"`
	Engaged int64    `json:"engaged_seconds"`
	Prompts int64    `json:"prompts"`
	In      int64    `json:"tokens_in"`
	Out     int64    `json:"tokens_out"`
	Cached  int64    `json:"tokens_cached"`
	Tools   []string `json:"tools"`
}

// SummaryOptions is what a page picked: the range in days, a project key or
// "", and a day or week as a date and a span of 1 or 7 days, or "".
type SummaryOptions struct {
	Range    int
	Project  string
	PickDate string
	PickSpan int
}

const (
	summaryListed       = 25
	summaryListedPicked = 100
	summaryHeatmapDays  = 371
)

type sumBlock struct {
	key, name             string
	s, e                  int64
	engaged               float64
	prompts, in, out, cch float64
	tools                 []string
	toolSecs              map[string]float64
	skills                []SkillUse
}

// toolTime calls add with each tool's engaged seconds in b: as its report
// counted them, or, in a report from before helios counted them, the block's
// time split evenly among its tools.
func (b sumBlock) toolTime(add func(tool string, secs float64)) {
	if len(b.toolSecs) > 0 {
		for t, s := range b.toolSecs {
			add(t, s)
		}
		return
	}
	names := toolsOr(b.tools)
	for _, t := range names {
		add(t, b.engaged/float64(len(names)))
	}
}

func toolsOr(t []string) []string {
	if len(t) == 0 {
		return []string{"unknown"}
	}
	return t
}

func share(v, of float64) int64 {
	if of <= 0 {
		return 0
	}
	return int64(math.Round(v * 100 / of))
}

func rnd(v float64) int64 { return int64(math.Round(v)) }

// Summarize adds up a report's blocks and day totals for a page, in loc,
// which decides where days and hours begin. totals are engaged seconds by
// date, which count time on two projects at once only once, or nil to add
// up blocks instead.
func Summarize(blocks []Block, totals map[string]int64, o SummaryOptions, loc *time.Location, now time.Time) Summary {
	rng := o.Range
	if rng != 7 && rng != 30 && rng != 365 {
		rng = 30
	}
	date := func(ms int64) string { return time.UnixMilli(ms).In(loc).Format("2006-01-02") }
	start := func(d time.Time) int64 { return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, loc).UnixMilli() }
	iso := func(d time.Time) string { return d.Format("2006-01-02") }
	ny, nm, nd := now.In(loc).Date()
	today := time.Date(ny, nm, nd, 0, 0, 0, 0, time.UTC)
	addDays := func(d time.Time, n int) time.Time { return d.AddDate(0, 0, n) }
	first := addDays(today, -(rng - 1))
	from := start(first)

	all := make([]sumBlock, 0, len(blocks))
	for _, b := range blocks {
		var secs map[string]float64
		for t, s := range b.ToolSeconds {
			if secs == nil {
				secs = map[string]float64{}
			}
			secs[t] = float64(time.Duration(s) / time.Second)
		}
		all = append(all, sumBlock{b.Project.Key, b.Project.Name, b.Start.UnixMilli(), b.End.UnixMilli(), float64(time.Duration(b.Engaged) / time.Second),
			float64(b.Prompts), float64(b.In), float64(b.Out), float64(b.Cached), b.Tools, secs, b.Skills})
	}
	var named *sumBlock
	for i := range all {
		if all[i].key == o.Project && o.Project != "" {
			named = &all[i]
			break
		}
	}
	scoped := all
	if named != nil {
		scoped = nil
		for _, b := range all {
			if b.key == named.key {
				scoped = append(scoped, b)
			}
		}
		totals = nil
	}
	// The numbers add up a window: the range, or the day or week picked,
	// which narrows every number but the bars and heatmap it is picked from.
	inWindow := func(b sumBlock) bool { return b.e >= from }
	winFirst, winLast := first, today
	var picked *time.Time
	if o.PickSpan == 1 || o.PickSpan == 7 {
		if p, err := time.Parse("2006-01-02", o.PickDate); err == nil {
			picked = &p
			pfrom, pto := start(p), start(addDays(p, o.PickSpan))
			inWindow = func(b sumBlock) bool { return b.s >= pfrom && b.s < pto }
			winFirst, winLast = p, addDays(p, o.PickSpan-1)
		}
	}
	var inRange, window []sumBlock
	for _, b := range scoped {
		if b.e >= from {
			inRange = append(inRange, b)
		}
		if inWindow(b) {
			window = append(window, b)
		}
	}
	// byDay is engaged seconds by date, from the first day to the last.
	byDay := func(blocks []sumBlock, first, last time.Time) map[string]float64 {
		m := map[string]float64{}
		if totals != nil {
			for d := first; !d.After(last); d = addDays(d, 1) {
				if v := totals[iso(d)]; v > 0 {
					m[iso(d)] = float64(v)
				}
			}
			return m
		}
		for _, b := range blocks {
			if d := date(b.s); d >= iso(first) {
				m[d] += b.engaged
			}
		}
		return m
	}
	perDay := byDay(inRange, first, today)
	winDay := perDay
	if picked != nil {
		winDay = byDay(window, winFirst, winLast)
	}

	hours := make([]float64, 24)
	tools := map[string]float64{}
	var engaged, prompts, in, out, cached float64
	skills := []SkillUse{}
	for _, b := range window {
		for _, u := range b.skills {
			skills = addSkill(skills, u.Skill, u.Uses)
		}
		engaged += b.engaged
		prompts += b.prompts
		in += b.in
		out += b.out
		cached += b.cch
		spread(b, loc, func(h int, v float64) { hours[h] += v })
		b.toolTime(func(t string, s float64) { tools[t] += s })
	}
	if totals != nil {
		engaged = 0
		for _, v := range winDay {
			engaged += v
		}
	}

	// The day the Today and Streak cards are about: today, or with a day or
	// week picked, its last day, so a past pick shows that day's time and
	// the streak it ended.
	last := today
	if winLast.Before(today) {
		last = winLast
	}
	var lastSecs float64
	if v, ok := totals[iso(last)]; ok {
		lastSecs = float64(v)
	}
	worked := map[string]bool{}
	for _, b := range scoped {
		worked[date(b.s)] = true
		if totals == nil && date(b.s) == iso(last) {
			lastSecs += b.engaged
		}
	}
	// Streak: days in a row with work, ending on that day, or yesterday when there is none yet today.
	streak := 0
	d := last
	if !worked[iso(d)] && d.Equal(today) {
		d = addDays(d, -1)
	}
	for worked[iso(d)] {
		streak++
		d = addDays(d, -1)
	}

	step := 1
	if rng > 90 {
		step = 7
	}
	n := rng / step
	firstBar := addDays(first, rng-n*step)
	barOf := map[string]int{}
	for i := 0; i < n; i++ {
		for j := 0; j < step; j++ {
			barOf[iso(addDays(firstBar, i*step+j))] = i
		}
	}
	projects := projectTotals(all, inWindow, n, func(b sumBlock) (int, bool) { i, ok := barOf[date(b.s)]; return i, ok })
	sortSkills(skills)
	sum := Summary{Today: iso(today), First: iso(first), HasData: len(all) > 0, Projects: projects, Skills: skills}
	if named != nil {
		sum.Project = &Project{Key: named.key, Name: named.name}
		for _, p := range projects {
			if p.Key == named.key {
				sum.Top = &SummaryTop{p.Key, p.Name, p.Engaged}
			}
		}
	} else if len(projects) > 0 {
		sum.Top = &SummaryTop{projects[0].Key, projects[0].Name, projects[0].Engaged}
	}
	active := 0
	for _, v := range winDay {
		if v > 0 {
			active++
		}
	}
	sum.Engaged, sum.TodaySeconds, sum.ActiveDays, sum.Streak = rnd(engaged), rnd(lastSecs), active, streak
	sum.Prompts, sum.In, sum.Out, sum.Cached = rnd(prompts), rnd(in), rnd(out), rnd(cached)

	var hourTotal, toolTotal float64
	for _, v := range hours {
		hourTotal += v
	}
	for _, v := range tools {
		toolTotal += v
	}
	for _, v := range hours {
		sum.Hours = append(sum.Hours, SummaryShare{rnd(v), share(v, hourTotal)})
	}
	sum.Tools = []SummaryTool{}
	for t, v := range tools {
		sum.Tools = append(sum.Tools, SummaryTool{t, rnd(v), share(v, toolTotal)})
	}
	sort.Slice(sum.Tools, func(i, j int) bool {
		a, b := sum.Tools[i], sum.Tools[j]
		if tools[a.Tool] != tools[b.Tool] {
			return tools[a.Tool] > tools[b.Tool]
		}
		return a.Tool < b.Tool
	})

	sum.Bars = SummaryBars{Step: step, Bars: []SummaryDay{}}
	for i := 0; i < n; i++ {
		d := addDays(firstBar, i*step)
		var v float64
		for j := 0; j < step; j++ {
			v += perDay[iso(addDays(d, j))]
		}
		sum.Bars.Bars = append(sum.Bars.Bars, SummaryDay{iso(d), rnd(v)})
	}

	heat := map[string]float64{}
	if totals != nil {
		for k, v := range totals {
			heat[k] = float64(v)
		}
	} else {
		for _, b := range scoped {
			heat[date(b.s)] += b.engaged
		}
	}
	oldest := iso(addDays(today, -summaryHeatmapDays))
	sum.Heatmap = []SummaryDay{}
	for k, v := range heat {
		if k > oldest && k <= iso(today) && v > 0 {
			sum.Heatmap = append(sum.Heatmap, SummaryDay{k, rnd(v)})
		}
	}
	sort.Slice(sum.Heatmap, func(i, j int) bool { return sum.Heatmap[i].Date < sum.Heatmap[j].Date })

	if picked != nil {
		var v float64
		for _, b := range window {
			v += b.engaged
		}
		sum.Pick = &SummaryPick{iso(*picked), o.PickSpan, rnd(v)}
	}
	listed := append([]sumBlock(nil), window...)
	sort.SliceStable(listed, func(i, j int) bool { return listed[i].s > listed[j].s })
	limit := summaryListed
	if picked != nil {
		limit = summaryListedPicked
	}
	if len(listed) > limit {
		listed = listed[:limit]
	}
	sum.Blocks = []SummaryBlock{}
	for _, b := range listed {
		sum.Blocks = append(sum.Blocks, SummaryBlock{Project{b.key, b.name}, b.s, b.e, rnd(b.engaged), rnd(b.prompts), rnd(b.in), rnd(b.out), rnd(b.cch), b.tools})
	}

	var dayPick *time.Time
	if picked != nil && o.PickSpan == 1 {
		dayPick = picked
	}
	sum.Day = dayView(scoped, totals, dayPick, today, start, date)

	monday := addDays(today, -((int(today.Weekday()) + 6) % 7))
	ndays := int(today.Sub(monday).Hours()/24) + 1
	period := func(m time.Time) SummaryPeriod {
		from, to := start(m), start(addDays(m, ndays))
		days := make([]float64, ndays)
		var longest *sumBlock
		for i, b := range scoped {
			if b.s < from || b.s >= to {
				continue
			}
			if totals == nil {
				d, _ := time.Parse("2006-01-02", date(b.s))
				days[int(d.Sub(m).Hours()/24)] += b.engaged
			}
			if longest == nil || b.engaged > longest.engaged || b.engaged == longest.engaged && b.s < longest.s {
				longest = &scoped[i]
			}
		}
		p := SummaryPeriod{Days: make([]int64, ndays)}
		var total float64
		for i := range days {
			if totals != nil {
				days[i] = float64(totals[iso(addDays(m, i))])
			}
			total += days[i]
			p.Days[i] = rnd(days[i])
			if days[i] > 0 {
				p.ActiveDays++
			}
		}
		p.Engaged = rnd(total)
		if b := longest; b != nil {
			p.Longest = &SummaryBlock{Project{b.key, b.name}, b.s, b.e, rnd(b.engaged), rnd(b.prompts), rnd(b.in), rnd(b.out), rnd(b.cch), b.tools}
		}
		return p
	}
	sum.Recap = SummaryRecap{Week: iso(monday), This: period(monday), Last: period(addDays(monday, -7))}
	for _, b := range scoped {
		sum.Recap.Earlier = sum.Recap.Earlier || b.s < start(monday)
	}
	return sum
}

// spread shares a block's engaged time out over the hours of the day it spans, in loc.
func spread(b sumBlock, loc *time.Location, add func(hour int, v float64)) {
	span := b.e - b.s
	if span < 1 {
		span = 1
	}
	for t := b.s; ; {
		local := time.UnixMilli(t).In(loc)
		hourStart := t - int64(local.Minute()*60+local.Second())*1000 - t%1000
		next := min(b.e, hourStart+3_600_000)
		part := next - t
		if b.e <= b.s {
			part = max(part, 1)
		} else {
			part = max(part, 0)
		}
		add(local.Hour(), b.engaged*float64(part)/float64(span))
		if next <= t || next >= b.e {
			break
		}
		t = next
	}
}

// projectTotals adds up each project's blocks in the window, the most engaged first, with when it was last worked on at all.
// bars is how many bars the Summary has, and barOf the one a block counts in, if any.
func projectTotals(all []sumBlock, inWindow func(sumBlock) bool, bars int, barOf func(sumBlock) (int, bool)) []SummaryProject {
	last := map[string]int64{}
	perBar := map[string][]float64{}
	for _, b := range all {
		last[b.key] = max(last[b.key], b.e)
		if i, ok := barOf(b); ok {
			if perBar[b.key] == nil {
				perBar[b.key] = make([]float64, bars)
			}
			perBar[b.key][i] += b.engaged
		}
	}
	type acc struct {
		p                                SummaryProject
		engaged, prompts, in, out, cched float64
		tools                            map[string]float64
	}
	var order []string
	out := map[string]*acc{}
	for _, b := range all {
		if !inWindow(b) {
			continue
		}
		a := out[b.key]
		if a == nil {
			a = &acc{p: SummaryProject{Key: b.key, Name: b.name}, tools: map[string]float64{}}
			out[b.key] = a
			order = append(order, b.key)
		}
		a.engaged += b.engaged
		a.prompts += b.prompts
		a.in += b.in
		a.out += b.out
		a.cched += b.cch
		b.toolTime(func(t string, s float64) { a.tools[t] += s })
	}
	var total float64
	for _, a := range out {
		total += a.engaged
	}
	list := []SummaryProject{}
	for _, k := range order {
		a := out[k]
		p := a.p
		p.Engaged, p.Prompts, p.In, p.Out, p.Cached = rnd(a.engaged), rnd(a.prompts), rnd(a.in), rnd(a.out), rnd(a.cched)
		for t := range a.tools {
			p.Tools = append(p.Tools, t)
		}
		sort.Slice(p.Tools, func(i, j int) bool {
			x, y := a.tools[p.Tools[i]], a.tools[p.Tools[j]]
			if x != y {
				return x > y
			}
			return p.Tools[i] < p.Tools[j]
		})
		p.LastActive = last[k]
		p.Share = share(a.engaged, total)
		p.ToolSeconds = map[string]int64{}
		for t, v := range a.tools {
			p.ToolSeconds[t] = rnd(v)
		}
		p.Bars = make([]int64, bars)
		for i, v := range perBar[k] {
			p.Bars[i] = rnd(v)
		}
		list = append(list, p)
	}
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.Engaged != b.Engaged {
			return a.Engaged > b.Engaged
		}
		if a.LastActive != b.LastActive {
			return a.LastActive > b.LastActive
		}
		return a.Key < b.Key
	})
	return list
}

// dayView is one day's blocks, each cut at midnight with its engaged time
// shared out by the part kept: the picked day, or today, or, with nothing yet
// today, the latest day with work.
func dayView(scoped []sumBlock, totals map[string]int64, picked *time.Time, today time.Time, start func(time.Time) int64, date func(int64) string) *SummaryDayView {
	if len(scoped) == 0 {
		return nil
	}
	d := today
	if picked != nil {
		d = *picked
	} else {
		any := false
		latest := scoped[0]
		for _, b := range scoped {
			any = any || b.e > start(today)
			if b.s > latest.s {
				latest = b
			}
		}
		if !any {
			d, _ = time.Parse("2006-01-02", date(latest.s))
		}
	}
	from, to := start(d), start(d.AddDate(0, 0, 1))
	type cut struct {
		b       SummaryDayBlock
		engaged float64
	}
	var cuts []cut
	var sum float64
	for _, b := range scoped {
		if !(b.s < to && (b.e > from || b.s >= from)) {
			continue
		}
		s, e := max(b.s, from), min(b.e, to)
		engaged, part := b.engaged, 1.0
		if b.e > b.s {
			part = float64(e-s) / float64(b.e-b.s)
			engaged = b.engaged * part
		}
		sum += engaged
		secs := map[string]int64{}
		b.toolTime(func(t string, v float64) { secs[t] = rnd(v * part) })
		cuts = append(cuts, cut{SummaryDayBlock{Project{b.key, b.name}, toolsOr(b.tools), s, e, 0, secs}, engaged})
	}
	sort.SliceStable(cuts, func(i, j int) bool { return cuts[i].b.Start < cuts[j].b.Start })
	view := &SummaryDayView{Date: d.Format("2006-01-02"), Blocks: []SummaryDayBlock{}}
	if v, ok := totals[view.Date]; ok {
		view.Engaged = v
	} else {
		view.Engaged = rnd(sum)
	}
	for _, c := range cuts {
		c.b.Engaged = rnd(c.engaged)
		view.Blocks = append(view.Blocks, c.b)
	}
	return view
}
