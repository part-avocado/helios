package benchmark

import (
	"fmt"
	"io"
	"slices"
	"text/tabwriter"
	"time"

	"github.com/part-avocado/helios/internal/timeline"
)

// A Row adds up the cases of one group, in seconds.
type Row struct {
	Group      string   `json:"group"`
	Cases      int      `json:"cases"`
	Testers    int      `json:"testers"`
	Active     int64    `json:"active"`
	Credited   int64    `json:"credited"`
	Over       int64    `json:"over"`
	Unattended int64    `json:"unattended"`
	Under      int64    `json:"under"`
	AbsError   int64    `json:"abs_error"` // the sum of each case's |credited - active|
	Rejected   Rejected `json:"rejected"`
}

// A Report is one policy's scores on one dataset.
type Report struct {
	Format     int      `json:"format"`
	Provenance string   `json:"provenance"`
	Rules      int      `json:"rules"`
	Policy     string   `json:"policy"`
	Total      Row      `json:"total"`
	Scenarios  []Row    `json:"scenarios"`
	Harnesses  []Row    `json:"harnesses"`
	Languages  []Row    `json:"languages"`
	Cases      []Result `json:"cases"`
}

// Run scores every case of ds under r and p.
func Run(ds Dataset, r timeline.Rules, p Policy) Report {
	rep := Report{Format: Format, Provenance: ds.Provenance, Rules: Rules, Policy: p.Name}
	for _, c := range ds.Cases {
		rep.Cases = append(rep.Cases, Score(c, r, p))
	}
	rep.Total = rows(rep.Cases, func(Result) string { return "all" })[0]
	rep.Scenarios = rows(rep.Cases, func(r Result) string { return r.Scenario })
	rep.Harnesses = rows(rep.Cases, func(r Result) string { return r.Harness })
	rep.Languages = rows(rep.Cases, func(r Result) string { return r.Language })
	return rep
}

// rows adds up results by group, in the order each group first appears.
func rows(results []Result, group func(Result) string) []Row {
	var out []Row
	testers := map[string]map[string]bool{}
	for _, r := range results {
		g := group(r)
		i := slices.IndexFunc(out, func(x Row) bool { return x.Group == g })
		if i < 0 {
			out = append(out, Row{Group: g})
			i = len(out) - 1
			testers[g] = map[string]bool{}
		}
		x := &out[i]
		testers[g][r.Tester] = true
		x.Cases++
		x.Testers = len(testers[g])
		x.Active += r.Active
		x.Credited += r.Credited
		x.Over += r.Over
		x.Unattended += r.Unattended
		x.Under += r.Under
		x.AbsError += max(r.Credited-r.Active, r.Active-r.Credited)
		x.Rejected = x.Rejected.add(r.Rejected)
	}
	return out
}

// Write prints reports as tables, saying first what kind of data they scored.
func Write(w io.Writer, reports []Report) {
	if len(reports) == 0 {
		return
	}
	t := reports[0].Total
	switch reports[0].Provenance {
	case Synthetic:
		fmt.Fprintf(w, "Synthetic controls, not human data: %d cases whose truth is set by construction. Rules %d.\n", t.Cases, reports[0].Rules)
	default:
		fmt.Fprintf(w, "Annotated sessions: %d cases from %d testers. Rules %d.\n", t.Cases, t.Testers, reports[0].Rules)
		if t.Testers < 10 {
			fmt.Fprintf(w, "Fewer than 10 testers: read the rates as anecdotes.\n")
		}
	}
	for _, rep := range reports {
		fmt.Fprintf(w, "\n%s\n", rep.Policy)
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', tabwriter.AlignRight)
		fmt.Fprintln(tw, "\tcases\ttesters\tactive\tcredited\tover\t(unattended)\tunder\tmean |error|\tover %\tunder %\trejected n/r/a\t")
		for _, group := range [][]Row{rep.Scenarios, {rep.Total}, rep.Harnesses, rep.Languages} {
			for _, x := range group {
				fmt.Fprintf(tw, "%s\t%d\t%d\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%d/%d/%d\t\n", x.Group, x.Cases, x.Testers,
					clock(x.Active), clock(x.Credited), clock(x.Over), clock(x.Unattended), clock(x.Under),
					clock(x.AbsError/int64(x.Cases)), rate(x.Over, x.Active), rate(x.Under, x.Active),
					x.Rejected.Noise, x.Rejected.Repeat, x.Rejected.Autopilot)
			}
			fmt.Fprintln(tw, "\t\t\t\t\t\t\t\t\t\t\t\t")
		}
		tw.Flush()
	}
}

func clock(s int64) string {
	d := time.Duration(s) * time.Second
	return fmt.Sprintf("%dh%02dm%02ds", int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60)
}

func rate(n, of int64) string {
	if of == 0 {
		return "-"
	}
	return fmt.Sprintf("%.0f%%", float64(n)*100/float64(of))
}

// Diff lists how now differs from base, a group's change in seconds at a
// time; it is empty when they agree.
func Diff(base, now []Report) []string {
	var out []string
	for _, n := range now {
		i := slices.IndexFunc(base, func(b Report) bool { return b.Policy == n.Policy })
		if i < 0 {
			out = append(out, fmt.Sprintf("%s: not in the baseline", n.Policy))
			continue
		}
		b := base[i]
		if b.Rules != n.Rules || b.Provenance != n.Provenance {
			out = append(out, fmt.Sprintf("%s: baseline is %s data under rules %d, now %s under rules %d", n.Policy, b.Provenance, b.Rules, n.Provenance, n.Rules))
		}
		for _, pair := range [][2][]Row{{append([]Row{b.Total}, b.Scenarios...), append([]Row{n.Total}, n.Scenarios...)}, {b.Harnesses, n.Harnesses}, {b.Languages, n.Languages}} {
			for _, x := range pair[1] {
				j := slices.IndexFunc(pair[0], func(y Row) bool { return y.Group == x.Group })
				if j < 0 {
					out = append(out, fmt.Sprintf("%s / %s: not in the baseline", n.Policy, x.Group))
					continue
				}
				y := pair[0][j]
				if x.Cases != y.Cases || x.Credited != y.Credited || x.Over != y.Over || x.Under != y.Under || x.Rejected != y.Rejected {
					out = append(out, fmt.Sprintf("%s / %s: credited %+ds, over %+ds, under %+ds, mean |error| %+ds (cases %d→%d)", n.Policy, x.Group,
						x.Credited-y.Credited, x.Over-y.Over, x.Under-y.Under, x.AbsError/int64(x.Cases)-y.AbsError/int64(max(1, y.Cases)), y.Cases, x.Cases))
				}
			}
		}
	}
	return out
}
