package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// `helios ping` checks, end to end, that this machine's time reaches the
// site: which computer its records go to, that the site knows the sync key
// (the site notes the ping as the key's latest use, which the Settings page
// waits for), that the clocks agree, and that the agent's hooks have run
// here. Run by an agent in a cloud session, the hook of the prompt that asked
// for it has just run, so a hook that never runs shows.

// hookMark is the file in the data folder that each recorded hook event
// touches, holding the tool's name.
const hookMark = "last-hook"

// hookFresh is how recently a hook must have run to show that hooks run here.
const hookFresh = 15 * time.Minute

// markHook notes that tool's hook just recorded an event, for `helios ping`.
func markHook(tool string) {
	if os.MkdirAll(dataDir(), 0o700) == nil {
		os.WriteFile(filepath.Join(dataDir(), hookMark), []byte(tool), 0o600)
	}
}

func runPing(args []string) {
	fs := flag.NewFlagSet("ping", flag.ExitOnError)
	fs.Usage = func() {
		fmt.Fprint(os.Stderr, txtPingUsage)
		fs.PrintDefaults()
	}
	fs.Parse(args)
	findings, key := pingFindings(&http.Client{Timeout: 10 * time.Second}, time.Now())
	if printDoctor(os.Stdout, findings) {
		os.Exit(1)
	}
	if key != "" {
		fmt.Printf(txtPingSeen, key)
	}
}

// pingFindings runs ping's checks at now, and returns the name of the sync
// key the site saw, when it saw one.
func pingFindings(client *http.Client, now time.Time) ([]finding, string) {
	var out []finding
	add := func(f finding) { out = append(out, f) }

	flag := cloudFlag()
	switch {
	case cloudEnv():
		add(finding{txtCheckSendsAs, levelOK, fmt.Sprintf(txtSendsAsCloud, flag), ""})
	case flag != "":
		var missing []string
		for _, v := range []string{"HELIOS_SERVER", "HELIOS_KEY"} {
			if os.Getenv(v) == "" {
				missing = append(missing, v)
			}
		}
		names := strings.Join(missing, txtAnd)
		add(finding{txtCheckCloud, levelNote, fmt.Sprintf(txtCloudOff, flag, names, map[bool]string{false: txtIsNot, true: txtAreNot}[len(missing) > 1]), fmt.Sprintf(txtCloudOffFix, names)})
	default:
		if id, err := thisComputer(); err == nil {
			add(finding{txtCheckSendsAs, levelOK, fmt.Sprintf(txtSendsAsComputer, id), ""})
		}
	}

	seen := ""
	server, err := serverURL("")
	key := ""
	if err == nil {
		key, err = syncKey("", server)
	}
	switch {
	case err != nil:
		add(finding{txtCheckSite, levelFix, err.Error(), ""})
	case key == "" && flag != "":
		add(finding{txtCheckSite, levelFix, fmt.Sprintf(txtSiteNoKey, server), txtSiteNoKeyCloud})
	case key == "":
		add(finding{txtCheckSite, levelFix, fmt.Sprintf(txtSiteNoKey, server), fmt.Sprintf(txtSiteFixLogin, server)})
	default:
		who, status, err := ping(client, server, key)
		out = append(out, siteFindings(server, who, status, err)...)
		if err == nil {
			seen = who.Key
		}
	}

	// Whether the agent's hooks run here. In the cloud, the hooks may be the
	// repository's or the setup script's, so only their running tells.
	cloud := flag != ""
	if info, err := os.Stat(filepath.Join(dataDir(), hookMark)); err == nil {
		tool, _ := os.ReadFile(filepath.Join(dataDir(), hookMark))
		when := txtJustNow
		if now.Sub(info.ModTime()) >= time.Minute {
			when = ago(info.ModTime())
		}
		if now.Sub(info.ModTime()) < hookFresh {
			add(finding{txtCheckHooksRan, levelOK, fmt.Sprintf(txtHooksRan, tool, when), ""})
		} else {
			add(finding{txtCheckHooksRan, levelNote, fmt.Sprintf(txtHooksRan, tool, when), txtHooksAgain})
		}
	} else if cloud {
		add(finding{txtCheckHooksRan, levelFix, txtHooksNeverCloud, txtHooksNeverCloudFix})
	} else {
		add(finding{txtCheckHooksRan, levelNote, txtHooksNever, txtHooksAgain})
	}
	if !cloud {
		exe, _ := heliosPath()
		out = append(out, hookFindings("", "", exe)...)
	}
	if waiting := waitingRecords(); waiting > 0 {
		add(finding{txtCheckWaiting, levelNote, fmt.Sprintf(txtWaitingRecords, plural(waiting, txtNounRecord)), txtWaitingFix})
	}
	return out, seen
}
