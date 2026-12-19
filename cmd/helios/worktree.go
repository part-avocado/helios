package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// A git worktree is a second checkout of a repository, in a folder of its
// own: T3 Code gives each thread one under ~/.t3/worktrees/<repo>/, and many
// people make their own with `git worktree add`. Its time belongs to the
// repository, not to the folder, which is named after a branch and often
// deleted once the work is merged. So helios names a worktree's project after
// its main checkout, and remembers which project each worktree was, in the
// data folder's "worktrees" file, so a session counts the same after its
// folder is gone.

// worktreeOf returns the top folder of the linked worktree that holds dir,
// and its repository's main checkout, or "" for both when dir is in none. It
// reads the worktree's .git file, which names the repository's own .git
// folder, and runs no git, so a hook stays quick.
func worktreeOf(dir string) (top, main string) {
	if dir == "" {
		return "", ""
	}
	for d := filepath.Clean(dir); ; {
		info, err := os.Lstat(filepath.Join(d, ".git"))
		if err == nil {
			if info.IsDir() {
				return "", "" // a main checkout
			}
			b, _ := os.ReadFile(filepath.Join(d, ".git"))
			line, _, _ := strings.Cut(string(b), "\n")
			gitdir, ok := strings.CutPrefix(strings.TrimSpace(line), "gitdir:")
			if !ok {
				return "", ""
			}
			gitdir = filepath.FromSlash(strings.TrimSpace(gitdir))
			if !filepath.IsAbs(gitdir) {
				gitdir = filepath.Join(d, gitdir)
			}
			// <repo>/.git/worktrees/<name>. A submodule's points into .git/modules instead.
			common := filepath.Dir(filepath.Dir(gitdir))
			if filepath.Base(filepath.Dir(gitdir)) != "worktrees" {
				return "", ""
			}
			switch {
			case filepath.Base(common) == ".git":
				return d, filepath.Dir(common)
			case strings.HasSuffix(common, ".git"): // a bare repository, such as repo.git
				return d, common
			}
			return "", ""
		}
		parent := filepath.Dir(d)
		if parent == d {
			return "", ""
		}
		d = parent
	}
}

// A worktree helios has seen, and the project it was.
type worktreeNote struct {
	Top  string `json:"top"`
	Key  string `json:"key"`
	Main string `json:"main"`
}

func worktreesFile() string { return filepath.Join(dataDir(), "worktrees") }

var (
	notes     []worktreeNote
	notesFrom string // the file notes were read from
)

// worktreeNotes reads the worktrees helios has seen, once per data folder.
func worktreeNotes() []worktreeNote {
	if path := worktreesFile(); path != notesFrom {
		notes, notesFrom = nil, path
		b, _ := os.ReadFile(path)
		sc := bufio.NewScanner(bytes.NewReader(b))
		for sc.Scan() {
			var n worktreeNote
			if json.Unmarshal(sc.Bytes(), &n) == nil && n.Top != "" && n.Key != "" {
				notes = append(notes, n)
			}
		}
	}
	return notes
}

// noteWorktree remembers that the worktree at top is the project key, whose
// main checkout is main, unless it already does.
func noteWorktree(top, key, main string) {
	for _, n := range worktreeNotes() {
		if n.Top == top && n.Key == key {
			return
		}
	}
	n := worktreeNote{Top: top, Key: key, Main: main}
	notes = append(notes, n)
	b, _ := json.Marshal(n)
	if os.MkdirAll(dataDir(), 0o700) != nil {
		return
	}
	if f, err := os.OpenFile(worktreesFile(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
		f.Write(append(b, '\n'))
		f.Close()
	}
}

// notedWorktree returns what helios remembers of the worktree that held dir,
// a folder that may be gone. Lacking that, for a folder under T3 Code's
// worktrees, <worktrees>/<repo>/<branch>, or Paseo's, <worktrees>/<hash of
// repo>/<name>, it returns another worktree of the same repository, since
// each keeps all of a repository's together.
func notedWorktree(dir string) (worktreeNote, bool) {
	dir = filepath.Clean(dir)
	best := worktreeNote{}
	for _, n := range worktreeNotes() {
		if (dir == n.Top || strings.HasPrefix(dir, n.Top+string(filepath.Separator))) && len(n.Top) >= len(best.Top) {
			best = n
		}
	}
	if best.Top != "" {
		return best, true
	}
	repo := worktreeRepo(append(t3Worktrees(), paseoWorktrees()...), dir)
	if repo == "" {
		return best, false
	}
	for i := len(worktreeNotes()) - 1; i >= 0; i-- {
		if n := worktreeNotes()[i]; filepath.Dir(n.Top) == repo {
			return n, true
		}
	}
	return best, false
}

// t3Home is T3 Code's data folder.
func t3Home() string {
	if d := os.Getenv("T3CODE_HOME"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".t3")
}

// t3Worktrees are the folders T3 Code has made worktrees in.
func t3Worktrees() []string {
	dirs := []string{filepath.Join(t3Home(), "worktrees")}
	// The folder can be moved in T3 Code's settings; worktrees made before stay where they were.
	settings, err := readSettings(filepath.Join(t3Home(), "userdata", "settings.json"))
	if err != nil {
		return dirs
	}
	var now string
	var before []string
	json.Unmarshal(settings["worktreesDirectory"], &now)
	json.Unmarshal(settings["previousWorktreesDirectories"], &before)
	home, _ := os.UserHomeDir()
	for _, d := range append(before, now) {
		if rest, ok := strings.CutPrefix(d, "~"); ok && home != "" {
			d = filepath.Join(home, rest)
		}
		if filepath.IsAbs(d) {
			dirs = append(dirs, filepath.Clean(d))
		}
	}
	return dirs
}

// paseoWorktrees are the folders Paseo makes worktrees in: its data
// folder's, or the one its settings name.
func paseoWorktrees() []string {
	dirs := []string{filepath.Join(paseoHome(), "worktrees")}
	config, err := readSettings(paseoConfigPath())
	if err != nil {
		return dirs
	}
	var worktrees struct{ Root string }
	json.Unmarshal(config["worktrees"], &worktrees)
	d := strings.TrimSpace(worktrees.Root)
	home, _ := os.UserHomeDir()
	if rest, ok := strings.CutPrefix(d, "~"); ok && home != "" {
		d = filepath.Join(home, rest)
	} else if d != "" && !filepath.IsAbs(d) {
		d = filepath.Join(paseoHome(), d)
	}
	if d != "" {
		dirs = append(dirs, filepath.Clean(d))
	}
	return dirs
}

// worktreeRepo returns <worktrees>/<repo> when dir is in a worktree in one
// of the folders bases, <worktrees>/<repo>/<branch>, or "".
func worktreeRepo(bases []string, dir string) string {
	for _, base := range bases {
		rel, err := filepath.Rel(base, dir)
		if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
			continue
		}
		parts := strings.Split(filepath.ToSlash(rel), "/")
		if len(parts) >= 2 {
			return filepath.Join(base, parts[0])
		}
	}
	return ""
}
