package sources

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/part-avocado/helios/internal/textscore"
	"github.com/part-avocado/helios/internal/timeline"
)

type Raw struct {
	Tool   string
	ID     string
	Path   string
	Cwd    string
	GitURL string
	Events []timeline.Event
	Scores map[int]textscore.Score
	Edits  map[int]Edit
	claims []claim
}

// claim is usage or an edit an event counted under a key that another file,
// such as a resumed session's copy, may count again.
type claim struct {
	event           int
	key             string
	in, out, cached int64
	edit            Edit
}

// Dedupe keeps each claim only in the first raw, in order, that makes it, and
// takes it out of the later ones. Parse files in any order, then call it once
// with the raws in a fixed order so the result doesn't depend on timing.
func Dedupe(raws []Raw) {
	seen := map[string]bool{}
	for ri := range raws {
		r := &raws[ri]
		var dropped map[int]bool
		keep := r.claims[:0:0]
		for _, c := range r.claims {
			if !seen[c.key] {
				seen[c.key] = true
				keep = append(keep, c)
				continue
			}
			ev := &r.Events[c.event]
			ev.In, ev.Out, ev.Cached = ev.In-c.in, ev.Out-c.out, ev.Cached-c.cached
			if c.edit.Added > 0 || c.edit.Removed > 0 || len(c.edit.Hashes) > 0 {
				if dropped == nil {
					dropped = map[int]bool{}
				}
				dropped[c.event] = true
			}
		}
		for i := range dropped {
			var e Edit
			for _, c := range keep {
				if c.event == i {
					e.merge(c.edit)
				}
			}
			ev := &r.Events[i]
			ev.Added, ev.Removed = e.Added, e.Removed
			if e.Added > 0 || e.Removed > 0 {
				r.Edits[i] = e
			} else {
				delete(r.Edits, i)
			}
		}
		r.claims = nil
	}
}

func (r *Raw) addAgent(ev timeline.Event, e Edit) {
	if e.Added > 0 || e.Removed > 0 {
		if r.Edits == nil {
			r.Edits = map[int]Edit{}
		}
		r.Edits[len(r.Events)] = e
		ev.Added, ev.Removed = e.Added, e.Removed
	}
	r.Events = append(r.Events, ev)
}

func (r *Raw) addPrompt(ev timeline.Event, text string) {
	if r.Scores == nil {
		r.Scores = map[int]textscore.Score{}
	}
	r.Scores[len(r.Events)] = textscore.Analyze(text)
	r.Events = append(r.Events, ev)
}

type Parser func(r io.Reader, id string) (Raw, error)

func List(root string, since time.Time) (paths []string, warnings []string) {
	filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if !os.IsNotExist(err) {
				warnings = append(warnings, fmt.Sprintf("skipped %s: %v", path, err))
			}
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		name := d.Name()
		if d.IsDir() || !(strings.HasSuffix(name, ".jsonl") || strings.HasSuffix(name, ".jsonl.zst")) {
			return nil
		}
		if !since.IsZero() {
			if st, err := os.Stat(path); err == nil && st.ModTime().Before(since) {
				return nil
			}
		}
		paths = append(paths, path)
		return nil
	})
	return paths, warnings
}

func ParseFile(path string, parse Parser) (r Raw, warning string) {
	r, err := parseFile(path, parse)
	if err != nil {
		warning = fmt.Sprintf("skipped %s: %v", path, err)
	}
	return r, warning
}

func Walk(root string, parse Parser, since time.Time) (out []Raw, warnings []string) {
	paths, warnings := List(root, since)
	all := ParseAll(paths, func(int) Parser { return parse }, nil)
	for i, r := range all {
		if r.Warning != "" {
			warnings = append(warnings, r.Warning)
		}
		if len(all[i].Events) > 0 {
			out = append(out, all[i].Raw)
		}
	}
	return out, warnings
}

// Parsed is one file's result from ParseAll.
type Parsed struct {
	Raw
	Warning string
}

// ParseAll parses paths on every CPU, with parser(i) for paths[i], and
// returns the results in the order of paths, already passed through Dedupe.
// progress, if not nil, is called once per finished file from one goroutine.
func ParseAll(paths []string, parser func(i int) Parser, progress func()) []Parsed {
	out := make([]Parsed, len(paths))
	next := make(chan int)
	finished := make(chan struct{})
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), max(1, len(paths))) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				out[i].Raw, out[i].Warning = ParseFile(paths[i], parser(i))
				finished <- struct{}{}
			}
		}()
	}
	go func() {
		for i := range paths {
			next <- i
		}
		close(next)
		wg.Wait()
		close(finished)
	}()
	for range finished {
		if progress != nil {
			progress()
		}
	}
	raws := make([]Raw, len(out))
	for i := range out {
		raws[i] = out[i].Raw
	}
	Dedupe(raws)
	for i := range out {
		out[i].Raw = raws[i]
	}
	return out
}

func openLog(path string) (io.Reader, func(), error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	if !strings.HasSuffix(path, ".zst") {
		return f, func() { f.Close() }, nil
	}
	zr, err := zstd.NewReader(f, zstd.WithDecoderLowmem(true))
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return zr, func() { zr.Close(); f.Close() }, nil
}

func parseFile(path string, parse Parser) (Raw, error) {
	rd, done, err := openLog(path)
	if err != nil {
		return Raw{}, err
	}
	defer done()
	id := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(path), ".zst"), ".jsonl")
	r, err := parse(rd, id)
	if real, e := filepath.EvalSymlinks(path); e == nil {
		r.Path = real
	} else {
		r.Path = path
	}
	return r, err
}

func lines(r io.Reader, fn func([]byte)) error {
	br := bufio.NewReaderSize(r, 64<<10)
	for {
		b, err := br.ReadBytes('\n')
		if b = bytes.TrimSpace(b); len(b) > 0 && json.Valid(b) {
			fn(b)
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func parseTime(s string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339Nano, s)
	return t, err == nil && t.Year() > 2000
}
