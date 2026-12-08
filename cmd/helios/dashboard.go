package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"time"

	"github.com/part-avocado/helios/internal/timeline"
	"github.com/part-avocado/helios/site"
)

// timelineYear is how many days back the dashboard reads, enough for its year of days.
const timelineYear = 372

// runDashboard serves the website's dashboard on this machine, with live data
// from this machine's logs at /api/dashboard. It listens on localhost only.
func runDashboard(args []string) {
	fs := flag.NewFlagSet("dashboard", flag.ExitOnError)
	fs.Usage = func() {
		fmt.Fprint(os.Stderr, txtDashboardUsage)
		fs.PrintDefaults()
	}
	addr := fs.String("addr", "127.0.0.1:7878", txtFlagAddr)
	noOpen := fs.Bool("no-open", false, txtFlagNoOpen)
	claudeDir := fs.String("claude-dir", "", txtFlagClaudeDirs)
	codexDir := fs.String("codex-dir", "", txtFlagCodexDirs)
	fs.Parse(args)
	quietProgress = true // each refresh would draw one over the server's messages

	host, port, err := net.SplitHostPort(*addr)
	check(err)
	if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		check(fmt.Errorf(txtDashboardNotLocal, *addr))
	}

	mux := http.NewServeMux()
	mux.Handle("/", http.FileServerFS(site.FS))
	// Every number the dashboard and projects pages show, for what they
	// picked, added up here as the site adds up synced reports.
	mux.HandleFunc("/api/dashboard", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		now := time.Now()
		raws, _ := loadAll(*claudeDir, *codexDir)
		rep, _ := buildReport(raws, now.AddDate(0, 0, -timelineYear), timeline.DefaultRules)
		totals := map[string]int64{}
		for _, d := range rep.Days {
			totals[d.Date] = int64(time.Duration(d.Engaged) / time.Second)
		}
		days, _ := strconv.Atoi(q.Get("days"))
		span, _ := strconv.Atoi(q.Get("span"))
		// The report's days are this computer's, which is where the page runs.
		sum := timeline.Summarize(rep.Blocks, totals, timeline.SummaryOptions{Range: days, Project: q.Get("project"), PickDate: q.Get("pick"), PickSpan: span}, time.Local, now)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(sum)
	})

	ln, err := net.Listen("tcp", *addr)
	check(err)
	url := "http://localhost:" + port + "/dashboard.html"
	fmt.Printf(txtDashboardURL, url)
	fmt.Print(txtDashboardUpdates)
	if !*noOpen {
		openBrowser(url)
	}
	check(http.Serve(ln, localOnly(mux)))
}

// localOnly refuses requests whose Host is not localhost, so a web page that
// rebinds its own domain to 127.0.0.1 can't read your stats.
func localOnly(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			http.Error(w, txtForbidden, http.StatusForbidden)
			return
		}
		h.ServeHTTP(w, r)
	})
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	cmd.Stdout, cmd.Stderr = nil, nil
	if cmd.Start() != nil {
		fmt.Fprint(os.Stderr, txtOpenLinkYourself)
	}
}
