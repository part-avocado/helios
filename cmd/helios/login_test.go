package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// login shows the code and the site's own page, waits while the login is
// pending, and returns the key once it is allowed; anything else is an
// error that says what happened.
func TestLogin(t *testing.T) {
	cases := []struct {
		name    string
		url     string   // the page the site says to open; "" for its own /connect
		polls   []string // the site's answers to each poll, in order
		key     string
		wantErr string
		polls3  bool // it takes three polls, not two
	}{
		{name: "allowed after a wait", polls: []string{`{"status":"pending"}`, `{"status":"done","key":"tdk_abc","name":"Ada"}`}, key: "tdk_abc"},
		// A site that hiccups while the person types is asked again.
		{name: "a 502 and a 429 on the way", polls: []string{"502 Bad gateway", "429 Slow down", `{"status":"done","key":"tdk_abc","name":"Ada"}`}, key: "tdk_abc", polls3: true},
		{name: "cancelled", polls: []string{`{"status":"denied"}`}, wantErr: "cancelled on the site"},
		{name: "refused", polls: []string{"410 That login has expired or was used already."}, wantErr: "That login has expired"},
		{name: "a page elsewhere", url: "https://evil.example/connect", wantErr: "unexpected page"},
		{name: "a site without login", url: "404", wantErr: "doesn't support `helios login`"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var polled atomic.Int32
			var computer string
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == "POST" && r.URL.Path == "/api/v1/login":
					if c.url == "404" {
						http.NotFound(w, r)
						return
					}
					var b struct{ Computer string }
					json.NewDecoder(r.Body).Decode(&b)
					computer = b.Computer
					page := c.url
					if page == "" {
						page = "http://" + r.Host + "/connect"
					}
					fmt.Fprintf(w, `{"code":"tdl_secret","user_code":"BCDF-GH23","url":%q,"expires_in":30,"interval":1}`, page)
				case r.URL.Path == "/api/v1/login/tdl_secret":
					a := c.polls[min(int(polled.Add(1))-1, len(c.polls)-1)]
					if code, msg, ok := strings.Cut(a, " "); ok && (code == "410" || code == "502" || code == "429") {
						status := map[string]int{"410": http.StatusGone, "502": http.StatusBadGateway, "429": http.StatusTooManyRequests}[code]
						http.Error(w, msg, status)
						return
					}
					io.WriteString(w, a)
				default:
					http.NotFound(w, r)
				}
			}))
			defer ts.Close()
			var out bytes.Buffer
			opened := ""
			key, name, err := login(ts.Client(), ts.URL, "td-abcdef012345", &out, func(u string) { opened = u })
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Fatalf("err %v, want %q", err, c.wantErr)
				}
				return
			}
			if err != nil || key != c.key || name != "Ada" {
				t.Fatalf("got %q %q %v", key, name, err)
			}
			if computer != "td-abcdef012345" || opened != ts.URL+"/connect" || !strings.Contains(out.String(), "BCDF-GH23") || strings.Contains(out.String(), "tdl_secret") {
				t.Errorf("computer %q, opened %q, printed:\n%s", computer, opened, &out)
			}
			if want := map[bool]int32{false: 2, true: 3}[c.polls3]; polled.Load() != want {
				t.Errorf("polled %d times, want %d", polled.Load(), want)
			}
		})
	}
}

// Setup changes nothing until this computer is signed in: with no site set,
// it picks defaultSite (and here stops, with no terminal), but a key in the
// environment, which may be another site's, needs HELIOS_SERVER; with a site
// and no key, it signs in there and remembers the key, unless no one is at a
// terminal to allow it, when it stops at once rather than wait for the code
// to expire; with a key, it goes on without asking the site.
func TestSetupSignsIn(t *testing.T) {
	t.Setenv("HELIOS_NO_LOGIN", "")
	t.Setenv("HELIOS_DATA_DIR", t.TempDir())
	stdin, _ := os.CreateTemp(t.TempDir(), "stdin") // not a terminal
	defer stdin.Close()                             // Windows can't delete the temp folder while it is open
	defer func(old *os.File) { os.Stdin = old }(os.Stdin)
	os.Stdin = stdin

	if signed, err := signIn("", nil); signed || err == nil || !strings.Contains(err.Error(), defaultSite) {
		t.Fatalf("no site: signed=%v err=%v, want a refusal naming %s", signed, err, defaultSite)
	}
	t.Setenv("HELIOS_KEY", "tdk_env")
	if signed, err := signIn("", nil); signed || err == nil || !strings.Contains(err.Error(), "HELIOS_SERVER") {
		t.Fatalf("no site, key in env: signed=%v err=%v, want a refusal asking for HELIOS_SERVER", signed, err)
	}
	if _, err := os.Stat(filepath.Join(dataDir(), "server")); err == nil {
		t.Fatal("no site, key in env: remembered a site, so the key would go to it")
	}
	t.Setenv("HELIOS_KEY", "")

	var logins atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/login":
			logins.Add(1)
			fmt.Fprintf(w, `{"code":"tdl_c","user_code":"BCDF-GH23","url":"http://%s/connect","expires_in":30,"interval":1}`, r.Host)
		case "/api/v1/login/tdl_c":
			io.WriteString(w, `{"status":"done","key":"tdk_new","name":"Ada"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	if _, err := signIn(ts.URL, nil); err == nil || logins.Load() != 0 {
		t.Fatalf("no terminal: err=%v logins=%d, want a refusal before any login", err, logins.Load())
	}
	t.Setenv("HELIOS_CLOUD", "1")
	defer func(old func() bool) { terminal = old }(terminal)
	terminal = func() bool { return true }
	if _, err := signIn(ts.URL, nil); err == nil || logins.Load() != 0 {
		t.Fatalf("cloud machine: err=%v logins=%d, want a refusal before any login", err, logins.Load())
	}
	t.Setenv("HELIOS_CLOUD", "")
	opened := ""
	if signed, err := signIn(ts.URL+"/", func(u string) { opened = u }); !signed || err != nil || opened != ts.URL+"/connect" {
		t.Fatalf("site without a key: signed=%v err=%v opened %q", signed, err, opened)
	}
	if srv, _ := serverURL(""); srv != ts.URL {
		t.Errorf("remembered site %q, want %q", srv, ts.URL)
	}
	if key, _ := syncKey("", ts.URL); key != "tdk_new" {
		t.Errorf("remembered key %q, want tdk_new", key)
	}
	if signed, err := signIn("", nil); signed || err != nil || logins.Load() != 1 {
		t.Errorf("signed in already: signed=%v err=%v logins=%d, want no new login", signed, err, logins.Load())
	}
}
