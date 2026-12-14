package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/part-avocado/helios/internal/sources"
)

// An Amp thread that runs in Amp's cloud has no computer of the person's to
// keep a journal on. There, the cloud plugin runs `helios hook amp -relay`,
// which hands each event to the person's helios site. The site keeps them,
// and a thread that finishes a turn counts them all (cloud.go).

const (
	// relayOutbox holds cloud events that are waiting to go to the site.
	relayOutbox = "relay-outbox.jsonl"
	// localOutbox holds this computer's hook records that are waiting to go to the site.
	localOutbox = "local-outbox.jsonl"
	// The outbox stops growing here, such as in an orb without a sync key.
	maxOutboxBytes = 4 << 20
	// One upload holds at most this much, which the site accepts.
	relayBatchBytes = 200 << 10
	// A plugin may hand an event over this long after it happened.
	relayLateness = time.Hour
)

// happenedAt returns when an event the plugin hands over at now happened:
// the time the plugin gives, if that is at most relayLateness ago, else now.
func happenedAt(now time.Time, given string) time.Time {
	if t, err := time.Parse(time.RFC3339Nano, given); err == nil && t.Before(now) && now.Sub(t) < relayLateness {
		return t.UTC()
	}
	return now
}

// queueRelay adds ev to an outbox with one append, so parallel hooks don't interleave.
func queueRelay(outbox string, ev sources.JournalEvent) error {
	if err := os.MkdirAll(dataDir(), 0o700); err != nil {
		return err
	}
	path := filepath.Join(dataDir(), outbox)
	if st, err := os.Stat(path); err == nil && st.Size() > maxOutboxBytes {
		return nil
	}
	b, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(append(b, '\n'))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// relaySoon sends the outbox in the background, and with count, because a
// turn ended, counts the person's cloud threads after. Hooks call it, so it
// never waits.
func relaySoon(count bool) {
	if !count && relayBusy() {
		return // the relay running sends this event too, once it is done (runRelay)
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	cmd := exec.Command(exe, "relay")
	if count {
		cmd.Args = append(cmd.Args, "-count")
	}
	detach(cmd)
	if cmd.Start() == nil {
		cmd.Process.Release()
	}
}

// relayLock is held by the `helios relay` that is sending the outboxes. A
// hook that finds it held starts no relay, so a burst of hooks, such as one
// per file an agent edits, starts one relay rather than one each.
const relayLock = "relay.lock"

// relayLockLife is how long the lock lasts without being renewed, in case
// its relay died.
const relayLockLife = time.Minute

// relayBusy reports whether a relay holds the lock.
func relayBusy() bool {
	info, err := os.Stat(filepath.Join(dataDir(), relayLock))
	if err != nil {
		return false
	}
	age := time.Since(info.ModTime())
	return age < relayLockLife && age > -relayLockLife
}

// holdRelayLock takes the relay lock unless a live relay holds it, and
// keeps it fresh until release is called.
func holdRelayLock() (release func(), ok bool) {
	path := filepath.Join(dataDir(), relayLock)
	if !relayBusy() {
		os.Remove(path) // left by a relay that died
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, false
	}
	f.Close()
	stop := make(chan struct{})
	go func() {
		tick := time.NewTicker(relayLockLife / 4)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case now := <-tick.C:
				os.Chtimes(path, now, now)
			}
		}
	}()
	return func() { close(stop); os.Remove(path) }, true
}

// runRelay sends the outbox to the site named by $HELIOS_SERVER, as the
// person whose sync key is in $HELIOS_KEY. Without both it does nothing,
// and the events wait. With -count it then counts the person's cloud threads
// and syncs the result.
func runRelay(args []string) {
	fs := flag.NewFlagSet("relay", flag.ExitOnError)
	count := fs.Bool("count", false, txtFlagCount)
	verbose := fs.Bool("verbose", false, txtFlagRelayVerbose)
	fs.Parse(args)
	// A relay that hooks started leaves the sending to one that is running.
	release, held := holdRelayLock()
	if !held && relayBusy() && !*count && !*verbose {
		return
	}
	future := 0 // this computer's records the site refused as dated in its future
	send := func(count bool) (bool, error) {
		server, err := serverURL("")
		if err != nil {
			return false, err
		}
		key, err := syncKey("", server)
		if err != nil {
			return false, err
		}
		if key == "" {
			return false, errors.New(txtRelayNoKey)
		}
		client := &http.Client{Timeout: time.Minute}
		header := http.Header{}
		if hasFile(localOutbox) {
			if header, err = computerHeader(); err != nil {
				return false, err
			}
			if err := sendOutbox(dataDir(), localOutbox, func(lines []byte) (int, error) {
				var r eventsReply
				status, err := relayRequestWith(client, "POST", server+"/api/v1/events", key, lines, &r, header)
				future += r.Future
				return status, err
			}); err != nil {
				return false, err
			}
		}
		header.Set("X-Helios-Computer", "cloud")
		err = sendOutbox(dataDir(), relayOutbox, func(lines []byte) (int, error) {
			return relayRequestWith(client, "POST", server+"/api/v1/events", key, lines, nil, header)
		})
		if err != nil || !count {
			return false, err
		}
		return true, countCloud(client, server, key, time.Now())
	}
	counted, err := send(*count)
	// Hooks that found the lock held while this sent started no relay, so
	// their events wait in the outboxes. They wrote them before looking at
	// the lock, and this looks after letting it go, so it finds them.
	for held {
		release()
		if err != nil || !hasFile(localOutbox) && !hasFile(relayOutbox) {
			break
		}
		if release, held = holdRelayLock(); held {
			_, err = send(false)
		}
	}
	keepError("relay", err)
	upgradeIfRefused(err, &http.Client{Timeout: 5 * time.Minute}, releasesURL)
	if *verbose {
		check(err)
		fmt.Print(txtRelaySent)
		if future > 0 {
			fmt.Printf(txtRelayFuture, plural(future, txtNounRecord))
		}
		if counted {
			fmt.Print(txtRelayCounted)
		}
	}
}

// hasFile reports whether dataDir holds an outbox, or one being sent.
func hasFile(outbox string) bool {
	files, _ := filepath.Glob(filepath.Join(dataDir(), strings.TrimSuffix(outbox, "-outbox.jsonl")+"-*.jsonl"))
	return len(files) > 0
}

// sendOutbox uploads the events waiting in one outbox in dir, in batches,
// through send, which returns the site's HTTP status. Events it could not
// upload stay for the next run; the site drops any it is sent twice.
func sendOutbox(dir, outbox string, send func(lines []byte) (int, error)) error {
	// Take what is waiting, so events that arrive meanwhile start a new file.
	// The name is random as well as timed: Windows' clock can give two runs
	// the same time, and a rename there replaces a file not yet sent.
	sending := strings.TrimSuffix(outbox, "-outbox.jsonl") + "-sending-"
	os.Rename(filepath.Join(dir, outbox), filepath.Join(dir, fmt.Sprintf("%s%d-%s.jsonl", sending, time.Now().UnixNano(), rand.Text())))
	files, _ := filepath.Glob(filepath.Join(dir, sending+"*.jsonl"))
	for _, path := range files {
		b, err := os.ReadFile(path)
		if err != nil {
			continue // another run sent it first
		}
		if err := sendLines(b, send); err != nil {
			return err
		}
		os.Remove(path)
	}
	return nil
}

// sendLines uploads JSON lines in batches of whole lines through send, which
// returns the site's HTTP status. It stops at the first batch the site may
// take later; a batch it will never take is dropped, so it can't block the rest.
func sendLines(b []byte, send func(lines []byte) (int, error)) error {
	for len(b) > 0 {
		n := len(b)
		if n > relayBatchBytes {
			n = bytes.LastIndexByte(b[:relayBatchBytes], '\n') + 1
			if n == 0 {
				n = len(b)
			}
		}
		status, err := send(b[:n])
		if err != nil && status != http.StatusBadRequest && status != http.StatusRequestEntityTooLarge {
			return err
		}
		b = b[n:]
	}
	return nil
}

// serverError is the site answering with a status other than 200.
type serverError struct {
	Status  int
	Message string
}

func (e *serverError) Error() string { return e.Message }

// upgradeRequired reports whether err is the site refusing this version of
// helios, as older than its MIN_VERSION.
func upgradeRequired(err error) bool {
	var e *serverError
	return errors.As(err, &e) && e.Status == http.StatusUpgradeRequired
}

// relayRequest calls the site's events API with the sync key. It decodes a
// JSON answer into out, when given one, and returns the HTTP status.
func relayRequest(client *http.Client, method, address, key string, body []byte, out any) (int, error) {
	return relayRequestWith(client, method, address, key, body, out, nil)
}

// relayRequestWith is relayRequest with more request headers.
func relayRequestWith(client *http.Client, method, address, key string, body []byte, out any, header http.Header) (int, error) {
	req, err := http.NewRequest(method, address, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	for k, v := range header {
		req.Header[k] = v
	}
	req.Header.Set("Authorization", "Bearer "+key)
	// The site may refuse versions older than its MIN_VERSION.
	req.Header.Set("X-Helios-Version", version)
	// When this computer sent it, by its clock, from which the site measures
	// how far the clock is off and pins one correction for this computer.
	req.Header.Set("X-Helios-Sent-At", time.Now().UTC().Format(time.RFC3339Nano))
	res, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if res.StatusCode != http.StatusOK {
		return res.StatusCode, &serverError{res.StatusCode, fmt.Sprintf(txtServerSaid, res.Status, strings.TrimSpace(string(b)))}
	}
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			return res.StatusCode, fmt.Errorf(txtServerUnreadable, err)
		}
	}
	return res.StatusCode, nil
}
