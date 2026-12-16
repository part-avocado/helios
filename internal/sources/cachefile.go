package sources

import (
	"bufio"
	"encoding/gob"
	"os"
	"path/filepath"
	"time"

	"github.com/part-avocado/helios/internal/textscore"
	"github.com/part-avocado/helios/internal/timeline"
)

// A Cache can be saved to a file and read back by a later run, so a program
// that starts again, such as the desktop app's dashboard, parses only the
// transcripts written since instead of every one. The file is only good for
// the same build that wrote it, since a newer parser may read a log
// differently: Load ignores a file saved under another stamp.

type savedCache struct {
	Stamp string
	Files map[string]savedFile
}

type savedFile struct {
	Size    int64
	Mod     time.Time
	Warning string
	Tool    string
	ID      string
	Path    string
	Cwd     string
	GitURL  string
	Events  []timeline.Event
	Scores  map[int]textscore.Score
	Edits   map[int]Edit
	Claims  []savedClaim
}

type savedClaim struct {
	Event           int
	Key             string
	In, Out, Cached int64
	Edit            Edit
	Skill           timeline.Skill
}

// Load reads the parses a Cache saved to path under the same stamp. It
// returns an empty Cache when there is no such file, or it is from another
// build or unreadable.
func Load(path, stamp string) *Cache {
	c := &Cache{}
	f, err := os.Open(path)
	if err != nil {
		return c
	}
	defer f.Close()
	var s savedCache
	if gob.NewDecoder(bufio.NewReader(f)).Decode(&s) != nil || s.Stamp != stamp {
		return c
	}
	c.files = make(map[string]cachedFile, len(s.Files))
	for p, sf := range s.Files {
		r := Raw{Tool: sf.Tool, ID: sf.ID, Path: sf.Path, Cwd: sf.Cwd, GitURL: sf.GitURL, Events: sf.Events, Scores: sf.Scores, Edits: sf.Edits}
		for _, cl := range sf.Claims {
			r.claims = append(r.claims, claim{event: cl.Event, key: cl.Key, in: cl.In, out: cl.Out, cached: cl.Cached, edit: cl.Edit, skill: cl.Skill})
		}
		c.files[p] = cachedFile{size: sf.Size, mod: sf.Mod, raw: r, warning: sf.Warning}
	}
	return c
}

// Save writes the parses in c to path under stamp, when they changed since
// it was loaded or last saved. It writes a new file and renames it into
// place, so a reader never sees half of one.
func (c *Cache) Save(path, stamp string) error {
	c.mu.Lock()
	if !c.dirty {
		c.mu.Unlock()
		return nil
	}
	s := savedCache{Stamp: stamp, Files: make(map[string]savedFile, len(c.files))}
	for p, f := range c.files {
		r := f.raw
		sf := savedFile{Size: f.size, Mod: f.mod, Warning: f.warning, Tool: r.Tool, ID: r.ID, Path: r.Path, Cwd: r.Cwd, GitURL: r.GitURL, Events: r.Events, Scores: r.Scores, Edits: r.Edits}
		for _, cl := range r.claims {
			sf.Claims = append(sf.Claims, savedClaim{cl.event, cl.key, cl.in, cl.out, cl.cached, cl.edit, cl.skill})
		}
		s.Files[p] = sf
	}
	c.dirty = false
	c.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	w := bufio.NewWriter(tmp)
	err = gob.NewEncoder(w).Encode(&s)
	if err == nil {
		err = w.Flush()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		os.Remove(tmp.Name())
		c.mu.Lock()
		c.dirty = true
		c.mu.Unlock()
	}
	return err
}
