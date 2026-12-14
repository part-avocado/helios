package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// `helios report` sends a problem to the helios team through the person's
// site (POST /api/v1/problems), which files it in the team's tracker. With
// it goes a trace of this computer: helios's version, the OS, what doctor
// finds, the kept background errors, and the end of sync.log. -dry-run
// prints it instead. It never sends prompt text, keys, or file contents,
// and it writes the home folder as ~.

// problemTrace is what `helios report` sends besides what the person wrote.
type problemTrace struct {
	Version  string            `json:"version"`
	OS       string            `json:"os"`
	Doctor   []problemFinding  `json:"doctor"`
	Errors   []lastError       `json:"errors,omitempty"`
	SyncLog  []string          `json:"sync_log,omitempty"`
	Settings map[string]string `json:"settings"`
}

type problemFinding struct {
	Check  string `json:"check"`
	Level  string `json:"level"`
	Detail string `json:"detail"`
}

// syncLogLines is how much of the end of sync.log a report carries.
const syncLogLines = 20

func runReport(args []string) {
	fs := flag.NewFlagSet("report", flag.ExitOnError)
	fs.Usage = func() {
		fmt.Fprint(os.Stderr, txtReportUsage)
		fs.PrintDefaults()
	}
	message := fs.String("m", "", txtFlagReportMessage)
	dryRun := fs.Bool("dry-run", false, txtFlagReportDryRun)
	fs.Parse(args)

	terminal := false
	if st, err := os.Stdin.Stat(); err == nil && st.Mode()&os.ModeCharDevice != 0 {
		terminal = true
	}
	text := strings.TrimSpace(*message)
	if text == "" && !*dryRun {
		if !terminal {
			check(errors.New(txtReportNoTerminal))
		}
		fmt.Print(txtReportAsk)
		text = readParagraph(bufio.NewReader(os.Stdin))
		if text == "" {
			check(errors.New(txtReportEmpty))
		}
	}
	client := &http.Client{Timeout: 10 * time.Second}
	body, err := json.MarshalIndent(map[string]any{"description": text, "trace": buildProblemTrace(diagnose("", "", client, releasesURL))}, "", "  ")
	check(err)
	server, serverErr := serverURL("")
	if *dryRun {
		os.Stdout.Write(append(body, '\n'))
		return
	}
	check(serverErr)
	key, err := syncKey("", server)
	check(err)
	if key == "" {
		check(fmt.Errorf(txtSiteNoKey+". "+txtSiteFixLogin, server, server))
	}
	status, err := relayRequest(&http.Client{Timeout: 30 * time.Second}, "POST", server+"/api/v1/problems", key, body, nil)
	if status == http.StatusNotFound || status == http.StatusServiceUnavailable {
		check(fmt.Errorf(txtReportOff, server)) // a site from before reports, or one without Linear
	}
	check(err)
	fmt.Print(txtReportSent)
}

// readParagraph reads lines until an empty one or the end of input.
func readParagraph(in *bufio.Reader) string {
	var lines []string
	for {
		line, err := in.ReadString('\n')
		line = strings.TrimRight(line, "\r\n")
		if strings.TrimSpace(line) == "" && (len(lines) > 0 || err != nil) {
			break
		}
		if strings.TrimSpace(line) != "" {
			lines = append(lines, line)
		}
		if err != nil {
			break
		}
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// buildProblemTrace gathers the trace from doctor's findings and the data folder.
func buildProblemTrace(findings []finding) problemTrace {
	levels := []string{"ok", "note", "fix"}
	d := thisDevice()
	tr := problemTrace{
		Version: version,
		OS:      strings.TrimSpace(fmt.Sprintf("%s %s %s", d.OS, d.OSVersion, runtime.GOARCH)),
		Settings: map[string]string{
			"auto_sync":   fmt.Sprint(autoSyncOn()),
			"auto_update": fmt.Sprint(autoUpdateOn()),
			"cloud":       fmt.Sprint(cloudEnv()),
		},
	}
	for _, f := range findings {
		tr.Doctor = append(tr.Doctor, problemFinding{f.Name, levels[f.Level], f.Detail})
	}
	paths, _ := filepath.Glob(filepath.Join(dataDir(), lastErrorPrefix+"*"))
	for _, p := range paths {
		var e lastError
		if b, err := os.ReadFile(p); err == nil && json.Unmarshal(b, &e) == nil {
			tr.Errors = append(tr.Errors, e)
		}
	}
	if b, err := os.ReadFile(filepath.Join(dataDir(), "sync.log")); err == nil {
		lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
		for _, l := range lines[max(0, len(lines)-syncLogLines):] {
			if l = strings.TrimSpace(l); l != "" {
				tr.SyncLog = append(tr.SyncLog, l[:min(len(l), 300)])
			}
		}
	}
	return homeless(tr)
}

// homeless writes the home folder as ~ throughout the trace, so paths don't name the person.
func homeless(tr problemTrace) problemTrace {
	home, err := os.UserHomeDir()
	if err != nil || len(home) < 2 {
		return tr
	}
	b, _ := json.Marshal(tr)
	quoted, _ := json.Marshal(home)
	var out problemTrace
	if json.Unmarshal([]byte(strings.ReplaceAll(string(b), strings.Trim(string(quoted), `"`), "~")), &out) != nil {
		return tr
	}
	return out
}
