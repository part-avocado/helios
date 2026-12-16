package main

import (
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/part-avocado/helios/internal/sources"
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
	mux.Handle("/", withLook(http.FileServerFS(site.FS)))
	// The theme experiment picked on this computer, which the site keeps
	// per account (site/themes). The pages are marked with it as they are served.
	mux.HandleFunc("/api/look", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			// Only a page of this site can send JSON here: another site's form can't set this type.
			if r.Header.Get("Content-Type") != "application/json" {
				http.Error(w, "Send the look as JSON.", http.StatusUnsupportedMediaType)
				return
			}
			var body struct{ Look string }
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body) != nil || !slices.Contains(looks, body.Look) {
				http.Error(w, "Set look to one of: \"\", current, sato, product.", http.StatusBadRequest)
				return
			}
			if os.MkdirAll(dataDir(), 0o755) != nil || os.WriteFile(lookFile(), []byte(body.Look), 0o644) != nil {
				http.Error(w, "Could not save the theme.", http.StatusInternalServerError)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(map[string]string{"look": readLook()})
	})
	// Every number the dashboard and projects pages show, for what they
	// picked, added up here as the site adds up synced reports.
	// The desktop app asks again a few seconds after each hook event, so
	// answers reuse what earlier ones read, as live mode does: the files
	// that haven't changed, and for lookupLife, what git and the projects'
	// files said, though a repository's commits only until its refs move.
	// Only a year's files are read, with the slack live mode gives them;
	// older ones hold no time the dashboard shows. One answer is worked out
	// at a time, which also keeps an old laptop from doing it twice.
	// The parses are saved too, so the next start reads only what changed.
	var mu sync.Mutex
	cache := sources.Load(parseCacheFile(), parseCacheStamp())
	var look *lookups
	var lookRead time.Time
	report := func() (timeline.Report, time.Time) {
		mu.Lock()
		defer mu.Unlock()
		now := time.Now()
		if look == nil || now.Sub(lookRead) > lookupLife {
			look, lookRead = newLookups(localProjects()), now
		}
		look.forgetMoved()
		cutoff := now.AddDate(0, 0, -timelineYear)
		raws, _ := loadSince(*claudeDir, *codexDir, cutoff.Add(-liveSlack), cache)
		rep, _ := buildReportWith(look, raws, cutoff, timeline.DefaultRules)
		go cache.Save(parseCacheFile(), parseCacheStamp())
		return rep, now
	}
	// Start on the first answer now, while the page that asks for it loads.
	go report()
	mux.HandleFunc("/api/dashboard", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		rep, now := report()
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

// parseCacheFile is where the dashboard keeps the transcripts it parsed.
func parseCacheFile() string { return filepath.Join(dataDir(), "cache", "parsed.gob") }

// parseCacheStamp names this build, so a saved parse is only reused by the
// parser that made it. A development build names itself by its contents.
func parseCacheStamp() string {
	if version != "dev" {
		return version
	}
	exe, _ := os.Executable()
	b, err := os.ReadFile(exe)
	if err != nil {
		return "dev"
	}
	return fmt.Sprintf("dev %x", sha256.Sum256(b))
}

// looks are the theme experiments, as the site names them (Profile::LOOKS):
// "" is none picked, which shows sato (site/theme.js), "current" is the
// site's own look, and each other one is a folder in site/themes.
var looks = []string{"", "current", "sato", "product"}

func lookFile() string { return filepath.Join(dataDir(), "look") }

// readLook is the theme experiment picked on this computer, or "".
func readLook() string {
	b, _ := os.ReadFile(lookFile())
	if l := strings.TrimSpace(string(b)); slices.Contains(looks, l) {
		return l
	}
	return ""
}

// withLook marks each page with the theme experiment picked, as data-look on
// its <html>, as the site does for an account (server/app/models/pages.rb).
// Everything else, and every page with none picked, is served as it is.
func withLook(files http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name == "" {
			name = "index.html"
		}
		look := readLook()
		if look == "" || !strings.HasSuffix(name, ".html") {
			files.ServeHTTP(w, r)
			return
		}
		page, err := site.FS.ReadFile(name)
		if err != nil {
			files.ServeHTTP(w, r)
			return
		}
		html := strings.Replace(string(page), "<html", `<html data-look="`+look+`"`, 1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write([]byte(html))
	})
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
