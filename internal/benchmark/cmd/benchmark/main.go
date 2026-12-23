// Command benchmark scores helios's crediting rules against annotated
// sessions, or against the synthetic controls when given none, and compares
// the result with a baseline:
//
//	go run ./internal/benchmark/cmd/benchmark [-data cases.json] [-policy name] [-baseline file] [-write file] [-json]
//
// It exits 1 when the scores differ from the baseline. Run it before and
// after changing a rule; regenerate the baseline with -write only when the
// change is meant. Keep annotated datasets out of the repository.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/part-avocado/helios/internal/benchmark"
	"github.com/part-avocado/helios/internal/timeline"
)

func main() {
	data := flag.String("data", "", "annotated dataset (default: the synthetic controls)")
	policy := flag.String("policy", "", "score only this policy (default: all)")
	baseline := flag.String("baseline", "", "report file to compare with")
	write := flag.String("write", "", "write the report here, as a new baseline")
	asJSON := flag.Bool("json", false, "print the report as JSON")
	flag.Parse()

	ds := benchmark.Controls()
	if *data != "" {
		f, err := os.Open(*data)
		check(err)
		ds, err = benchmark.Load(f)
		f.Close()
		check(err)
	}
	policies := benchmark.Policies
	if *policy != "" {
		p, ok := benchmark.PolicyNamed(*policy)
		if !ok {
			check(fmt.Errorf("no policy %q", *policy))
		}
		policies = []benchmark.Policy{p}
	}
	var reports []benchmark.Report
	for _, p := range policies {
		reports = append(reports, benchmark.Run(ds, timeline.DefaultRules, p))
	}
	b, err := json.MarshalIndent(reports, "", "\t")
	check(err)
	if *asJSON {
		os.Stdout.Write(append(b, '\n'))
	} else {
		benchmark.Write(os.Stdout, reports)
	}
	if *write != "" {
		check(os.WriteFile(*write, append(b, '\n'), 0o644))
	}
	if *baseline != "" {
		raw, err := os.ReadFile(*baseline)
		check(err)
		var base []benchmark.Report
		check(json.Unmarshal(raw, &base))
		diff := benchmark.Diff(base, reports)
		if len(diff) == 0 {
			fmt.Fprintln(os.Stderr, "Same as the baseline.")
			return
		}
		fmt.Fprintln(os.Stderr, "Differs from the baseline:")
		for _, d := range diff {
			fmt.Fprintln(os.Stderr, "  "+d)
		}
		os.Exit(1)
	}
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "benchmark:", err)
		os.Exit(2)
	}
}
