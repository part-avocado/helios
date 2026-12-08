package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

// A progressBar shows how far along a slow step is, on standard error, so it never
// mixes into what a command prints on standard output (-json, a pipe). It
// draws only on a terminal, and only for steps that run long enough to
// notice: a command that finishes in a blink prints nothing. Once drawn, it
// redraws every second with the time the step has taken, so a step that
// waits, such as on a slow site, still shows it is working.
type progressBar struct {
	mu     sync.Mutex
	label  string
	n      int64
	total  int64
	unit   string // "files", or "bytes" for sizes shown as MB
	began  time.Time
	drawn  time.Time
	width  int // characters on screen at the last draw
	shown  bool
	enable bool
	plain  bool // not a terminal: a line now and then instead of a bar
	ended  bool
	out    io.Writer
}

// quietProgress turns every bar off. Live mode and the dashboard server set
// it: they run the same steps over and over, and live mode owns the screen.
var quietProgress bool

// plainProgress has bars write plain lines where they can't draw, such as
// into a pipe, a log, or CI. sync sets it, as a step there can take minutes.
var plainProgress bool

// A progressBar waits this long before its first draw, draws at most this
// often, and redraws this often while nothing moves. Plain lines come at most
// plainEvery apart.
const (
	barDelay    = 300 * time.Millisecond
	barInterval = 60 * time.Millisecond
	barTick     = time.Second
	plainEvery  = 10 * time.Second
)

// newBar starts a progressBar for total units of work. It draws nothing when
// standard error isn't a terminal, when the terminal can't redraw a line
// (TERM=dumb), or when total is unknown; then with plainProgress it writes a
// line that the step started instead.
func newBar(label string, total int64, unit string) *progressBar {
	_, _, tty := console(os.Stderr)
	tty = tty && os.Getenv("TERM") != "dumb"
	on := total > 0 && !quietProgress
	b := &progressBar{label: label, total: total, unit: unit, began: time.Now(), out: os.Stderr,
		enable: tty && on, plain: !tty && on && plainProgress}
	if b.plain {
		b.drawn = b.began
		what := fmt.Sprintf("%d %s", total, unit)
		if unit == "bytes" {
			what = megabytes(total)
		}
		fmt.Fprintf(b.out, "%s: %s\n", label, what)
	}
	if b.enable {
		go b.tick()
	}
	return b
}

// tick redraws the bar while nothing moves, to show the time going by.
func (b *progressBar) tick() {
	time.Sleep(barDelay)
	for {
		b.mu.Lock()
		if b.ended {
			b.mu.Unlock()
			return
		}
		b.draw()
		b.mu.Unlock()
		time.Sleep(barTick)
	}
}

// set records that n units are done.
func (b *progressBar) set(n int64) {
	if !b.enable && !b.plain {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.n = n
	now := time.Now()
	if b.plain {
		if now.Sub(b.drawn) >= plainEvery {
			b.drawn = now
			fmt.Fprintf(b.out, "%s: %s (%s)\n", b.label, barCount(n, b.total, b.unit), elapsed(now.Sub(b.began)))
		}
		return
	}
	if b.ended || now.Sub(b.began) < barDelay || (n < b.total && now.Sub(b.drawn) < barInterval) {
		return
	}
	b.draw()
}

// draw writes the bar over the last one; the caller holds mu.
func (b *progressBar) draw() {
	b.drawn = time.Now()
	cols, _, _ := console(os.Stderr)
	line := renderBar(b.label, b.n, b.total, b.unit, cols, time.Since(b.began))
	pad := ""
	if extra := b.width - len([]rune(line)); extra > 0 {
		pad = strings.Repeat(" ", extra) // wipe what the longer last line left behind
	}
	fmt.Fprint(b.out, "\r"+line+pad)
	b.width, b.shown = len([]rune(line)), true
}

// done erases the bar, so the command's own output, or its error, starts on
// a clean line. Every step that draws one ends it, failed or not.
func (b *progressBar) done() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.ended = true
	if b.shown {
		fmt.Fprint(b.out, "\r"+strings.Repeat(" ", b.width)+"\r")
		b.shown = false
	}
}

// renderBar draws one line that fits cols characters (80 when unknown), such
// as "Reading logs  [██████████░░░░░░░░░░]  50%  65/131 files  3s". The time
// shows from the first second.
func renderBar(label string, done, total int64, unit string, cols int, took time.Duration) string {
	if cols <= 0 {
		cols = 80
	}
	done = max(0, min(done, total))
	pct := 0
	if total > 0 {
		pct = int(done * 100 / total)
	}
	tail := fmt.Sprintf("%3d%%  %s", pct, barCount(done, total, unit))
	if took >= time.Second {
		tail += "  " + elapsed(took)
	}
	room := cols - 1 - len([]rune(label)) - len([]rune(tail)) - 6 // the gaps and brackets
	if room < 10 {                                                // too narrow for a bar: just the numbers
		return fitLine(label+"  "+tail, cols-1)
	}
	room = min(room, 30)
	full := int(int64(room) * done / max(total, 1))
	return label + "  [" + strings.Repeat("█", full) + strings.Repeat("░", room-full) + "]  " + tail
}

// barCount is how much of total is done, such as "65/131 files" or "1.2 MB/3.4 MB".
func barCount(done, total int64, unit string) string {
	if unit == "bytes" {
		return fmt.Sprintf("%s/%s", megabytes(done), megabytes(total))
	}
	return fmt.Sprintf("%d/%d %s", done, total, unit)
}

// elapsed formats a step's time, such as 42s or 3m05s.
func elapsed(d time.Duration) string {
	s := int(d / time.Second)
	if s < 60 {
		return fmt.Sprintf("%ds", s)
	}
	return fmt.Sprintf("%dm%02ds", s/60, s%60)
}

func fitLine(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// megabytes formats a size such as 12.3 MB.
func megabytes(n int64) string {
	if n < 100_000 {
		return fmt.Sprintf(txtKilobytes, float64(n)/1e3)
	}
	return fmt.Sprintf(txtMegabytes, float64(n)/1e6)
}

// progressReader counts bytes read through it onto a bar.
type progressReader struct {
	r io.Reader
	n int64
	b *progressBar
}

func (p *progressReader) Read(buf []byte) (int, error) {
	n, err := p.r.Read(buf)
	p.n += int64(n)
	p.b.set(p.n)
	return n, err
}
