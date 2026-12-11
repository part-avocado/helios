package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A session in a worktree counts toward its repository, named after the main
// checkout, and still does once the worktree's folder is deleted, as T3 Code
// deletes a thread's worktree when the thread is done.
func TestWorktreeIsItsRepository(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	home, _ := filepath.EvalSymlinks(t.TempDir())
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("HELIOS_DATA_DIR", t.TempDir())
	t.Setenv("T3CODE_HOME", filepath.Join(home, ".t3"))
	main := filepath.Join(home, "code", "app")
	os.MkdirAll(main, 0o700)
	git := func(dir string, args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git(main, "init", "-q")
	git(main, "-c", "user.email=kid@example.com", "-c", "user.name=Kid", "commit", "-q", "--allow-empty", "-m", "first")

	// T3 Code's layout, <t3 home>/worktrees/<repo>/<branch>-<hash>, and a person's own.
	t3a := filepath.Join(home, ".t3", "worktrees", "app", "fix-login-0123456789abcdef")
	t3b := filepath.Join(home, ".t3", "worktrees", "app", "add-tests-fedcba9876543210")
	own := filepath.Join(home, "code", "app-feature")
	for i, wt := range []string{t3a, t3b, own} {
		git(main, "worktree", "add", "-q", "-b", "b"+string(rune('0'+i)), wt)
	}
	os.MkdirAll(filepath.Join(t3a, "pkg"), 0o700)

	want := "~/code/app"
	for _, cwd := range []string{main, filepath.Join(t3a, "pkg"), own} {
		if p, root := resolveProject(cwd, ""); p.Key != want || p.Name != "app" || root != main {
			t.Errorf("%s: project %+v in %s, want %s in %s", cwd, p, root, want, main)
		}
	}
	// The worktrees are deleted. The two helios saw are still the repository,
	// and so is a sibling it never saw, which T3 Code made for the same repository.
	git(main, "worktree", "remove", "--force", t3a)
	git(main, "worktree", "remove", "--force", t3b)
	git(main, "worktree", "remove", "--force", own)
	notesFrom = "" // as a later run of helios reads them
	for _, cwd := range []string{filepath.Join(t3a, "pkg"), own, t3b} {
		if p, _ := resolveProject(cwd, ""); p.Key != want {
			t.Errorf("deleted %s: project %+v, want %s", cwd, p, want)
		}
	}
	// With nothing noted, a T3 Code worktree is at least its repository's name, not its branch's.
	os.Remove(worktreesFile())
	notesFrom = ""
	if p, _ := resolveProject(t3b, ""); p.Name != "app" {
		t.Errorf("unnoted T3 Code worktree: project %+v, want app", p)
	}
	// A folder that never was a worktree keeps its own name.
	gone := filepath.Join(home, "code", "gone")
	if p, _ := resolveProject(gone, ""); p.Key != "~/code/gone" {
		t.Errorf("deleted plain folder: project %+v", p)
	}
}
