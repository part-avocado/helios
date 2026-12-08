package timeline

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"time"
)

// dashboardView turns a summary into what testdata/dashboard.json expects:
// the hours with time in them as [hour, seconds, share], and the bars as
// their step, count, and the ones with time in them as [date, seconds].
// server/test/dashboard_test.rb does the same.
func dashboardView(m map[string]any) {
	var hours []any
	for h, v := range m["hours"].([]any) {
		x := v.(map[string]any)
		if x["engaged_seconds"].(float64) > 0 {
			hours = append(hours, []any{float64(h), x["engaged_seconds"], x["share"]})
		}
	}
	m["hours"] = hours
	bars := m["bars"].(map[string]any)
	nonzero := []any{}
	for _, v := range bars["bars"].([]any) {
		x := v.(map[string]any)
		if x["engaged_seconds"].(float64) > 0 {
			nonzero = append(nonzero, []any{x["date"], x["engaged_seconds"]})
		}
	}
	m["bars"] = map[string]any{"step": bars["step"], "count": float64(len(bars["bars"].([]any))), "nonzero": nonzero}
}

func TestDashboardCases(t *testing.T) {
	b, err := os.ReadFile("testdata/dashboard.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name    string           `json:"name"`
		TZ      string           `json:"tz"`
		Now     time.Time        `json:"now"`
		Options struct {
			Range   int    `json:"range"`
			Project string `json:"project"`
			Pick    string `json:"pick"`
			Span    int    `json:"span"`
		} `json:"options"`
		Totals map[string]int64 `json:"totals"`
		Blocks []Block          `json:"blocks"`
		Expect map[string]any   `json:"expect"`
	}
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		loc, err := time.LoadLocation(c.TZ)
		if err != nil {
			t.Fatal(err)
		}
		o := SummaryOptions{Range: c.Options.Range, Project: c.Options.Project, PickDate: c.Options.Pick, PickSpan: c.Options.Span}
		out, _ := json.Marshal(Summarize(c.Blocks, c.Totals, o, loc, c.Now))
		var got map[string]any
		json.Unmarshal(out, &got)
		dashboardView(got)
		for k, want := range c.Expect {
			// Compare as JSON, so [] and an empty list read the same.
			w, _ := json.Marshal(want)
			g, _ := json.Marshal(got[k])
			var wv, gv any
			json.Unmarshal(w, &wv)
			json.Unmarshal(g, &gv)
			if !reflect.DeepEqual(wv, gv) {
				t.Errorf("%s: %s = %s, want %s", c.Name, k, g, w)
			}
		}
	}
}
