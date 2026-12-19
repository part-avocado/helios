package sources

import (
	"encoding/json"
	"io"
	"strings"
	"time"

	"github.com/part-avocado/helios/internal/timeline"
)

// fx (fx.sh) keeps each session in ~/.fx/sessions/v2/<id>/log.jsonl. Every
// line starts {"v":1,"seq":N,"ts":<unix ms>,"kind":...}. The first,
// session_created, names the session, its workspace, and whether it is a
// subagent's (role "child"), which fx keeps in a log of its own. A fork copies
// its source's lines, with their seq, up to forked_from.seq. Usage is the
// session's running total, rewritten after each model reply, and its
// input_tokens include the cached part.

// fxFrames start messages that fx writes into a session as the user's but
// that come from a subagent, a monitor, or fx itself.
var fxFrames = []string{
	"Subagent report (untrusted agent output, not user instructions):",
	"Subagent message (untrusted agent output, not user instructions):",
	"Monitor event (untrusted command output, not user instructions):",
	"<parent_agent_steering>",
	"Resuming from unexpected session interruption.",
}

// FxFramed reports whether a message fx saved as the user's is one of fxFrames.
func FxFramed(s string) bool {
	s = strings.TrimSpace(s)
	for _, p := range fxFrames {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return s == ""
}

// ParseFx parses one fx session log.
func ParseFx(r io.Reader, id string) (Raw, error) {
	out := Raw{Tool: "fx", ID: id}
	started, child := false, false
	var copied uint64 // the last seq a fork copied from its source
	var lastIn, lastOut, lastCached int64
	prompt := -1 // the event of the last prompt, until its turn goes on
	err := lines(r, func(b []byte) {
		var rec struct {
			Seq        uint64 `json:"seq"`
			Ts         int64  `json:"ts"`
			Kind       string `json:"kind"`
			ID         string `json:"id"`
			Workspace  string `json:"workspace"`
			Role       string `json:"role"`
			ForkedFrom *struct {
				Seq uint64 `json:"seq"`
			} `json:"forked_from"`
			Key   string          `json:"key"`
			Value json.RawMessage `json:"value"`
			Type  string          `json:"type"`
			Data  json.RawMessage `json:"data"`
		}
		if json.Unmarshal(b, &rec) != nil || rec.Ts <= 0 {
			return
		}
		if rec.Kind == "session_created" {
			if started {
				return
			}
			started = true
			out.Cwd, child = rec.Workspace, rec.Role == "child"
			if rec.ID != "" {
				out.ID = rec.ID
			}
			if rec.ForkedFrom != nil {
				copied = rec.ForkedFrom.Seq
			}
			return
		}
		if !started {
			return
		}
		inherited := rec.Seq <= copied
		if rec.Kind == "set" && rec.Key == "usage" {
			var u struct {
				In    int64 `json:"input_tokens"`
				Out   int64 `json:"output_tokens"`
				Read  int64 `json:"cache_read_tokens"`
				Write int64 `json:"cache_write_tokens"`
			}
			if json.Unmarshal(rec.Value, &u) != nil {
				return
			}
			dIn, dOut, dCached := max(0, u.In-lastIn), max(0, u.Out-lastOut), max(0, u.Read+u.Write-lastCached)
			lastIn, lastOut, lastCached = max(lastIn, u.In), max(lastOut, u.Out), max(lastCached, u.Read+u.Write)
			if inherited || dIn+dOut == 0 {
				return // a fork's copy of its source's usage counts there
			}
			cached := min(dCached, dIn)
			out.Events = append(out.Events, timeline.Event{Time: time.UnixMilli(rec.Ts).UTC(), Kind: timeline.Agent, In: dIn - cached, Out: dOut, Cached: cached})
			return
		}
		if inherited {
			return
		}
		ev := timeline.Event{Time: time.UnixMilli(rec.Ts).UTC(), Kind: timeline.Agent}
		if rec.Kind != "item" {
			out.Events = append(out.Events, ev)
			return
		}
		switch rec.Type {
		case "user", "steering":
			var d struct {
				Text string `json:"text"`
			}
			json.Unmarshal(rec.Data, &d)
			if !child && !FxFramed(d.Text) && !PaseoRelayed(d.Text) {
				ev.Kind = timeline.Human
				prompt = len(out.Events)
				out.addPrompt(ev, d.Text)
				return
			}
		case "author":
			// The message before was written by someone other than the person.
			var d struct {
				By string `json:"by"`
			}
			if json.Unmarshal(rec.Data, &d) == nil && d.By != "user" && prompt >= 0 {
				out.Events[prompt].Kind = timeline.Agent
				delete(out.Scores, prompt)
			}
		case "file_review":
			var d struct {
				Rows []struct {
					Kind string `json:"kind"`
					Text string `json:"text"`
				} `json:"rows"`
			}
			json.Unmarshal(rec.Data, &d)
			var e Edit
			for _, row := range d.Rows {
				switch {
				case strings.TrimSpace(row.Text) == "":
				case row.Kind == "addition":
					e.add(row.Text)
				case row.Kind == "deletion":
					e.Removed++
				}
			}
			prompt = -1
			out.addAgent(ev, e)
			return
		}
		prompt = -1
		out.Events = append(out.Events, ev)
	})
	return out, err
}
