package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/part-avocado/helios/internal/sources"
)

// excludeEnv lists project folders helios skips, one absolute path per line:
// their hooks record nothing, and the timeline and sync leave out their
// logs, so nothing of theirs is kept or sent. A folder inside one, or a git
// worktree of one, is skipped too.
const excludeEnv = "HELIOS_EXCLUDE_PROJECTS"

// excludedFolders is excludeEnv's folders, cleaned. A line that isn't an
// absolute path, or ~/ and a path, is ignored.
func excludedFolders() []string {
	home, _ := os.UserHomeDir()
	var folders []string
	for _, line := range strings.Split(os.Getenv(excludeEnv), "\n") {
		p := strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(p, "~/"); ok && home != "" {
			p = filepath.Join(home, rest)
		}
		if filepath.IsAbs(p) {
			folders = append(folders, filepath.Clean(p))
		}
	}
	return folders
}

// projectFilter reads excludeEnv once and returns a func that reports whether
// any of dirs, such as a log's folder and its project's root, is one of those
// folders or inside one. Symlinks count either way: a folder listed by a
// link matches the folder it points to, and a link to a listed folder
// matches it too.
func projectFilter() func(dirs ...string) bool {
	var folders []string
	for _, f := range excludedFolders() {
		folders = append(folders, f)
		if real, err := filepath.EvalSymlinks(f); err == nil && real != f {
			folders = append(folders, real)
		}
	}
	if len(folders) == 0 {
		return func(...string) bool { return false }
	}
	// Windows's and macOS's file systems ignore case.
	fold := runtime.GOOS == "windows" || runtime.GOOS == "darwin"
	sep := string(filepath.Separator)
	within := func(d string) bool {
		for _, f := range folders {
			prefix := f
			if !strings.HasSuffix(prefix, sep) {
				prefix += sep
			}
			if fold {
				d, f, prefix = strings.ToLower(d), strings.ToLower(f), strings.ToLower(prefix)
			}
			if d == f || strings.HasPrefix(d, prefix) {
				return true
			}
		}
		return false
	}
	resolved := map[string]string{} // each folder as its symlinks resolve, as looked up
	return func(dirs ...string) bool {
		for _, d := range dirs {
			if d == "" {
				continue
			}
			d = filepath.Clean(d)
			if within(d) {
				return true
			}
			real, ok := resolved[d]
			if !ok {
				real, _ = filepath.EvalSymlinks(d)
				resolved[d] = real
			}
			if real != "" && real != d && within(real) {
				return true
			}
		}
		return false
	}
}

// hookExcluded reports whether a hook's folder is in an excluded project. It
// reads the folder's .git file only when there are exclusions, so a hook
// stays quick.
func hookExcluded(cwd string) bool {
	if os.Getenv(excludeEnv) == "" || cwd == "" {
		return false
	}
	_, main := worktreeOf(cwd)
	return projectFilter()(cwd, main)
}

// withoutExcluded drops from outbox lines the events of excluded projects,
// such as ones queued before the project was excluded. A queued event names
// its folder, or only its project's key: a folder's key, such as ~/code/app,
// names the folder, and a repository's, such as github.com/ada/app, is
// excluded when an excluded folder holds that repository's checkout.
func withoutExcluded(lines []byte) []byte {
	folders := excludedFolders()
	if len(folders) == 0 {
		return lines
	}
	excluded := projectFilter()
	keys := map[string]bool{}
	for _, f := range folders {
		if p, root := resolveProject(f, ""); root != "" && excluded(root) {
			keys[p.Key] = true
		}
	}
	var out []byte
	for line := range bytes.Lines(lines) {
		var ev sources.JournalEvent
		if json.Unmarshal(line, &ev) == nil {
			dir, _ := localRemote(ev.Git)
			if keys[ev.Git] || excluded(ev.Cwd, dir) {
				continue
			}
		}
		out = append(out, line...)
	}
	return out
}
