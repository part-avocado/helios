package timeline

import (
	"math/rand"
	"testing"
	"time"
)

func randomSession(r *rand.Rand, n int) []Event {
	t := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	ev := make([]Event, n)
	for i := range ev {
		t = t.Add(time.Duration(r.Int63n(int64(time.Hour))))
		k := Agent
		if r.Intn(3) == 0 {
			k = Human
		}
		ev[i] = Event{Time: t, Kind: k}
	}
	return ev
}

func TestCreditProperties(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for i := 0; i < 2000; i++ {
		ev := randomSession(r, 2+r.Intn(30))
		got := Total(Credit(ev, DefaultRules))
		if span := ev[len(ev)-1].Time.Sub(ev[0].Time); got > span {
			t.Fatalf("engaged %v exceeds the session's span %v", got, span)
		}
		if limit := time.Duration(len(ev)-1) * max(DefaultRules.ComposeCap, DefaultRules.WatchCap); got > limit {
			t.Fatalf("engaged %v exceeds %v", got, limit)
		}
		shuffled := append([]Event(nil), ev...)
		r.Shuffle(len(shuffled), func(a, b int) { shuffled[a], shuffled[b] = shuffled[b], shuffled[a] })
		if again := Total(Credit(shuffled, DefaultRules)); again != got {
			t.Fatalf("shuffled events gave %v, want %v", again, got)
		}
		if twice := Total(Union(append(Credit(ev, DefaultRules), Credit(ev, DefaultRules)...))); twice != got {
			t.Fatalf("a session run twice in parallel gave %v, want %v", twice, got)
		}
		more := DefaultRules
		more.ComposeCap += time.Duration(r.Int63n(int64(10 * time.Minute)))
		more.WatchCap += time.Duration(r.Int63n(int64(10 * time.Minute)))
		more.WatchFull = min(more.WatchFull+time.Duration(r.Int63n(int64(time.Minute))), more.WatchCap)
		if higher := Total(Credit(ev, more)); higher < got {
			t.Fatalf("raising the caps to %v/%v lowered %v to %v", more.ComposeCap, more.WatchCap, got, higher)
		}
	}
}

// Unproven, given a proof of Lead at each commit and kept edit, cuts what
// Build does, so offline weighing of evidence starts from the live totals.
func TestUnprovenMatchesBuild(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	p := Project{Key: "p", Name: "p"}
	cuts := 0
	for i := 0; i < 500; i++ {
		var sessions []Session
		var iv []Interval
		var proofs []Proof
		for j := 0; j < 1+r.Intn(3); j++ {
			// Turns minutes apart for hours, so most runs outlast the grace.
			at := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC).Add(time.Duration(r.Int63n(int64(6 * time.Hour))))
			var ev []Event
			for range 20 + r.Intn(100) {
				at = at.Add(time.Duration(r.Int63n(int64(7 * time.Minute))))
				e := Event{Time: at, Kind: Kind(r.Intn(2))}
				if r.Intn(40) == 0 {
					e.Kept = 1
					proofs = append(proofs, Proof{at, DefaultRules.Lead})
				}
				ev = append(ev, e)
			}
			var commits []time.Time
			for range r.Intn(3) {
				c := ev[0].Time.Add(time.Duration(r.Int63n(int64(12 * time.Hour))))
				commits = append(commits, c)
				proofs = append(proofs, Proof{c, DefaultRules.Lead})
			}
			sessions = append(sessions, Session{Tool: "x", Project: p, Events: ev, Commits: commits})
			iv = append(iv, Credit(ev, DefaultRules)...)
		}
		rep := Build(sessions, DefaultRules)
		if rep.Projects[0].Unproven > 0 {
			cuts++
		}
		cut := Total(Unproven(iv, proofs, DefaultRules))
		if got, want := Total(iv)-cut+cut/4, time.Duration(rep.Engaged); (got - want).Abs() > time.Microsecond {
			t.Fatalf("Unproven leaves %v, Build %v", got, want)
		}
	}
	if cuts < 100 {
		t.Errorf("only %d of 500 runs had time no progress proved", cuts)
	}
}
