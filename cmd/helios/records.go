package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/part-avocado/helios/internal/sources"
	"github.com/part-avocado/helios/internal/timeline"
)

// What `helios sync` sends: records, not a report. The site works out the
// hours from them (worker/src/hub.ts) and keeps them in R2.
//
//   - Every journal event, as its hook wrote it. The site already has the
//     ones each hook sent as it happened, and drops a record it is sent twice.
//   - For each transcript turn that no hook saw, such as from before the hooks
//     were set up, a prompt and a turn end at the transcript's times. They
//     reach the site late, so they count as unwitnessed.
//   - For every transcript turn, a usage record with the tokens, lines, and
//     skills loaded that the transcript shows, which earns no time. It is keyed by the turn's
//     prompt, so sending a growing turn again replaces it.

// A transcript prompt this close to a hook's prompt in the same session is the same prompt.
const sameTurn = 2 * time.Minute

// syncRecords builds the records for transcripts and journal events after
// cutoff. resolve names a log's project; only its key leaves the computer.
func syncRecords(transcripts []sources.Raw, journal []sources.JournalEvent, resolve func(sources.Raw) (timeline.Project, string), cutoff time.Time) []sources.JournalEvent {
	var out []sources.JournalEvent
	type key struct{ tool, session string }
	hooked := map[key][]sources.JournalEvent{}
	// journal may start before cutoff, so a turn that began earlier still finds its hook.
	for _, ev := range journal {
		hooked[key{ev.Tool, ev.Session}] = append(hooked[key{ev.Tool, ev.Session}], ev)
		if !ev.Time.After(cutoff) {
			continue
		}
		p, _ := resolve(sources.Raw{Tool: ev.Tool, ID: ev.Session, Cwd: ev.Cwd, GitURL: ev.Git})
		ev.Git, ev.Cwd = p.Key, ""
		// Before v0.12 a Copilot CLI session was named by its folder's path.
		if folder, ok := strings.CutPrefix(ev.Session, "cwd:"); ok {
			ev.Session = folderSession(folder)
		}
		out = append(out, ev)
	}
	// The saved words of the last project, as transcripts of one project
	// mostly come together. Keeping one bounds the memory they take.
	vocabRoot, vocab := "", ""
	bar := newBar(txtBarPreparing, int64(len(transcripts)), txtBarSessions)
	defer bar.done()
	for i, r := range transcripts {
		bar.set(int64(i))
		p, root := resolve(r)
		hooks := hooked[key{r.Tool, r.ID}]
		// hookSaw reports whether a hook recorded a prompt near t, and a turn end after it before the next prompt.
		hookSaw := func(t time.Time) (prompt, end bool) {
			for i, ev := range hooks {
				if !ev.Human || ev.Time.Sub(t).Abs() > sameTurn {
					continue
				}
				for _, later := range hooks[i+1:] {
					if later.Human {
						break
					}
					if k := kindOf(later.Tool, later.Event); k == "turn_end" || k == "session_end" {
						return true, true
					}
				}
				return true, false
			}
			return false, false
		}
		ev := slices.Clone(r.Events)
		idx := make([]int, len(ev)) // where each event sits in r.Events, for its score
		for i := range idx {
			idx[i] = i
		}
		slices.SortStableFunc(idx, func(a, b int) int { return r.Events[a].Time.Compare(r.Events[b].Time) })
		for i, j := range idx {
			ev[i] = r.Events[j]
		}
		base := sources.JournalEvent{Tool: r.Tool, Session: r.ID, Git: p.Key}
		for start := 0; start < len(ev); {
			end := start + 1
			for end < len(ev) && ev[end].Kind != timeline.Human {
				end++
			}
			turn := ev[start:end]
			human := turn[0].Kind == timeline.Human
			at := turn[0].Time
			if turn[len(turn)-1].Time.After(cutoff) {
				prompt, ended := false, false
				if human {
					prompt, ended = hookSaw(at)
				}
				if human && !prompt {
					rec := base
					rec.Time, rec.Event, rec.Human = at, "prompt", true
					if s, ok := r.Scores[idx[start]]; ok {
						if len(s.Unknown) > 0 && root != vocabRoot {
							vocabRoot, vocab = root, savedVocab(root)
						}
						rec.Judged, rec.Real, rec.Sim, rec.Low = s.Judged, s.Real+vocabHits(vocab, s.Unknown), uint64(s.Sim), s.Low
					} else {
						rec.Judged, rec.Real = 1, 1 // a prompt the transcript holds no words of, such as an image
					}
					out = append(out, rec)
				}
				var use sources.JournalEvent
				for _, e := range turn[1:] {
					use.In, use.Out, use.Cached, use.Added, use.Removed = use.In+e.In, use.Out+e.Out, use.Cached+e.Cached, use.Added+e.Added, use.Removed+e.Removed
				}
				if !human {
					use.In, use.Out, use.Cached, use.Added, use.Removed = use.In+turn[0].In, use.Out+turn[0].Out, use.Cached+turn[0].Cached, use.Added+turn[0].Added, use.Removed+turn[0].Removed
				}
				for _, e := range turn {
					use.Skills = append(use.Skills, e.Skills...)
				}
				if len(turn) > 1 && !ended {
					rec := base
					rec.Time, rec.Event = turn[len(turn)-1].Time, "turn_end"
					out = append(out, rec)
				}
				if use.In+use.Out+use.Cached > 0 || use.Added+use.Removed > 0 || len(use.Skills) > 0 {
					rec := base
					rec.Time, rec.Event = at, "usage"
					rec.In, rec.Out, rec.Cached, rec.Added, rec.Removed, rec.Skills = use.In, use.Out, use.Cached, use.Added, use.Removed, use.Skills
					out = append(out, rec)
				}
			}
			start = end
		}
	}
	return out
}

// eventsReply is the site's answer to records: how many were new, how
// many it refused because they say they happened in its future, and, for a
// forced sync, how many replaced a record it had and how many it kept as
// they were because submitted hours cover them. A site from before forced
// syncs leaves Replaced out.
type eventsReply struct {
	Records  int  `json:"records"`
	Future   int  `json:"dropped_future"`
	Replaced *int `json:"replaced"`
	Locked   int  `json:"locked"`
}

// sendRecords posts records to the site's events API in batches, as from
// this computer, and adds up the site's answers.
func sendRecords(client *http.Client, server, key string, lines []byte, header http.Header) (sum eventsReply, err error) {
	bar := newBar(txtBarSending, int64(bytes.Count(lines, []byte("\n"))), txtBarRecords)
	defer bar.done()
	done := int64(0)
	err = sendLines(lines, func(batch []byte) (int, error) {
		var r eventsReply
		status, err := relayRequestWith(client, "POST", server+"/api/v1/events", key, batch, &r, header)
		sum.Records += r.Records
		sum.Future += r.Future
		sum.Locked += r.Locked
		if r.Replaced != nil {
			if sum.Replaced == nil {
				sum.Replaced = new(int)
			}
			*sum.Replaced += *r.Replaced
		}
		done += int64(bytes.Count(batch, []byte("\n")))
		bar.set(done)
		return status, err
	})
	return sum, err
}

// account is who a sync key belongs to, as the site's whoami answers.
type account struct {
	Name   string    `json:"name"`
	Handle string    `json:"handle"`
	Time   time.Time `json:"time"` // the site's clock
	Key    string    `json:"key"`  // the sync key's name, from ping
	// Skew is how far this computer's clock is ahead of the site's; behind is negative.
	Skew time.Duration `json:"-"`
}

// whoami asks the site whose key this is, and its time. It returns the HTTP
// status too: 401 for a key the site doesn't know, 403 for a ban, and 404
// from a site older than whoami.
func whoami(client *http.Client, server, key string) (account, int, error) {
	return askAccount(client, "GET", server+"/api/v1/whoami", key)
}

// ping is whoami that the site also notes as the key's latest use, so the
// Settings page sees that this machine reached it. A site from before ping
// answers 404, and then whoami answers instead.
func ping(client *http.Client, server, key string) (account, int, error) {
	who, status, err := askAccount(client, "POST", server+"/api/v1/ping", key)
	if status == http.StatusNotFound {
		return whoami(client, server, key)
	}
	return who, status, err
}

// askAccount asks the site at address whose key this is, and its time.
func askAccount(client *http.Client, method, address, key string) (account, int, error) {
	var who account
	start := time.Now()
	status, err := relayRequest(client, method, address, key, nil, &who)
	if err != nil {
		return who, status, err
	}
	if who.Time.IsZero() {
		return who, status, errors.New(txtNoSiteTime)
	}
	who.Skew = start.Add(time.Since(start) / 2).Sub(who.Time)
	return who, status, nil
}

// clockWarning says what a clock skew does to the person's time, or is ""
// when it is too small to matter. The site refuses records dated more than 5
// minutes ahead of it, and credits only records that reach it within 5
// minutes of when they say they happened. A site that corrects clocks pins
// one offset per computer, follows a change only after it holds for a day,
// and moves that computer's records by the pin, but by 5 minutes at most
// (MOST_CORRECTED in worker/src/timeline.ts): a clock further off is not
// made whole.
func clockWarning(skew time.Duration) string {
	off := plural(int(skew.Abs().Round(time.Minute)/time.Minute), txtNounMinute)
	if skew.Abs() < 2*time.Minute {
		return ""
	}
	if skew.Abs() <= 5*time.Minute {
		dir := txtClockAhead
		if skew < 0 {
			dir = txtClockBehind
		}
		return fmt.Sprintf(txtClockSmallSkew, off, dir)
	}
	if skew > 0 {
		return fmt.Sprintf(txtClockFarAhead, off)
	}
	return fmt.Sprintf(txtClockFarBehind, off)
}

// computerHeader names this computer and its clock's UTC offset, which decides its records' days.
func computerHeader() (http.Header, error) {
	_, offset := time.Now().Zone()
	header := http.Header{"X-Helios-Utc-Offset": {fmt.Sprint(offset / 60)}}
	id, err := thisComputer()
	if err != nil {
		return nil, err
	}
	header.Set("X-Helios-Computer", id)
	return header, nil
}

// thisComputer is this install's td- ID.
func thisComputer() (string, error) {
	priv, err := accountKey()
	if err != nil {
		return "", err
	}
	return accountID(priv.Public().(ed25519.PublicKey)), nil
}

// accountKey loads this install's signing key, creating it on first use.
func accountKey() (ed25519.PrivateKey, error) {
	path := filepath.Join(dataDir(), "account.key")
	if b, err := os.ReadFile(path); err == nil {
		seed, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(string(b)))
		if err != nil || len(seed) != ed25519.SeedSize {
			return nil, fmt.Errorf(txtKeyDamaged, path)
		}
		return ed25519.NewKeyFromSeed(seed), nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err := os.MkdirAll(dataDir(), 0o700); err != nil {
		return nil, err
	}
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return accountKey() // another helios created it first
	}
	if err != nil {
		return nil, err
	}
	_, err = f.WriteString(base64.RawURLEncoding.EncodeToString(priv.Seed()) + "\n")
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return priv, err
}

// accountID is a short, readable name for a public key, such as td-3f9a1c0b77e2.
func accountID(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(pub)
	return "td-" + hex.EncodeToString(sum[:6])
}
