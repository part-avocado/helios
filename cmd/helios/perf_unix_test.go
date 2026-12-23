//go:build perf && unix

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// On Unix, wait4's rusage gives the peak resident set and the blocks read
// and written, 512 bytes each; writes that stay in the page cache may not
// count. Linux keeps a parent's peak in a child it starts with vfork and
// exec, and the test's own is large from making the data, so each run goes
// through a small launcher that starts helios, waits, and reports helios's
// rusage. A child's peak is never below the launcher's, its floor.
const (
	probeHasRSS   = true
	probeIOSource = "rusage_blocks_x512"
)

const launcherSource = `package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"syscall"
	"time"
)

func main() {
	if len(os.Args) < 2 {
		os.Exit(0) // the floor's run: nothing to start
	}
	syscall.CloseOnExec(3) // or helios, and what it starts in the background, would hold the report open
	cmd := exec.Command(os.Args[1], os.Args[2:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	start := time.Now()
	cmd.Run()
	wall := time.Since(start)
	if cmd.ProcessState == nil {
		os.Exit(127)
	}
	ru := cmd.ProcessState.SysUsage().(*syscall.Rusage)
	json.NewEncoder(os.NewFile(3, "report")).Encode(map[string]int64{
		"wall_ns": int64(wall), "cpu_ns": int64(cmd.ProcessState.UserTime() + cmd.ProcessState.SystemTime()),
		"maxrss": int64(ru.Maxrss), "inblock": int64(ru.Inblock), "oublock": int64(ru.Oublock),
	})
	os.Exit(cmd.ProcessState.ExitCode())
}
`

var launcher string

// prepareProbe builds the launcher, and returns its floor: the peak a run
// through it reports for a child that does nothing.
func prepareProbe(t *testing.T, root string) int64 {
	dir := filepath.Join(root, "launcher")
	os.MkdirAll(dir, 0o700)
	os.WriteFile(filepath.Join(dir, "main.go"), []byte(launcherSource), 0o600)
	launcher = filepath.Join(root, "bin", "perf-launcher")
	build := exec.Command("go", "build", "-o", launcher, "main.go")
	build.Dir = dir
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building the launcher: %v\n%s", err, out)
	}
	return perfRun(t, exec.Command(launcher)).rss
}

type perfProbe struct{ r, w *os.File }

func newProbe(t *testing.T, cmd *exec.Cmd) *perfProbe {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Args = append([]string{launcher}, append([]string{cmd.Path}, cmd.Args[1:]...)...)
	cmd.Path = launcher
	cmd.ExtraFiles = []*os.File{w}
	return &perfProbe{r, w}
}

func (p *perfProbe) started(*os.Process) { p.w.Close() }

func (p *perfProbe) finish(s *perfSample) {
	var b bytes.Buffer
	b.ReadFrom(p.r)
	p.r.Close()
	var rep struct {
		Wall    int64 `json:"wall_ns"`
		CPU     int64 `json:"cpu_ns"`
		MaxRSS  int64 `json:"maxrss"`
		Inblock int64 `json:"inblock"`
		Oublock int64 `json:"oublock"`
	}
	if json.Unmarshal(b.Bytes(), &rep) != nil {
		return
	}
	s.wall, s.cpu = time.Duration(rep.Wall), time.Duration(rep.CPU)
	s.rss = rep.MaxRSS
	if runtime.GOOS != "darwin" { // Linux and the BSDs count kilobytes; macOS, bytes
		s.rss *= 1024
	}
	s.read, s.write = rep.Inblock*512, rep.Oublock*512
}
