package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/part-avocado/helios/internal/sources"
	"github.com/part-avocado/helios/internal/textscore"
	"github.com/part-avocado/helios/internal/timeline"
)

// hookEvents are the Claude Code events helios records. Tool calls are left
// out on purpose: a hook on every tool call would slow Claude Code down on old
// laptops, and the gap between a prompt and Stop already covers agent work.
var hookEvents = []string{"SessionStart", "UserPromptSubmit", "Stop", "SessionEnd"}

const hookArgs = "hook claude-code"

// A committed project hook is told apart from a person's own by this flag.
const projectFlag = "-project"

// sameHook is how close two records of one event of one session must be to
// be one event that two hooks reported.
const sameHook = 2 * time.Second

// userHooked reports whether the person's own Claude Code settings, in any of
// its config folders, already run helios's hook. A repository's committed
// hook then stands down, or each event would be recorded twice.
func userHooked() bool {
	for _, loc := range locations("", "") {
		if loc.Tool != "Claude Code" {
			continue
		}
		settings, err := readSettings(filepath.Join(loc.Dir, "settings.json"))
		if err != nil {
			continue
		}
		var hooks map[string][]struct {
			Hooks []struct {
				Command string `json:"command"`
			} `json:"hooks"`
		}
		if json.Unmarshal(settings["hooks"], &hooks) != nil {
			continue
		}
		for _, groups := range hooks {
			for _, g := range groups {
				for _, h := range g.Hooks {
					// A repository in the home folder has its own hooks in ~/.claude; those are not the person's.
					if ourCommand(h.Command, "claude-code") && !strings.Contains(h.Command, " "+projectFlag) {
						return true
					}
				}
			}
		}
	}
	return false
}

// turnLeftOpen reports whether the last thing the journal holds for a session
// is a prompt. When the next event is a prompt too, the turn between them
// ended without a hook saying so: it was interrupted, or it failed.
func turnLeftOpen(dir, tool, session string, now time.Time) bool {
	last, found := sources.LastJournalEvent(dir, now, tool, session)
	return found && last.Human
}

// hookInput is what a harness hands a hook on stdin: the contract's fields,
// and the names the built-in harnesses use for them.
type hookInput struct {
	SessionID    string   `json:"session_id"`
	SessionID2   string   `json:"sessionId"`
	Conversation string   `json:"conversation_id"` // Cursor
	Thread       string   `json:"thread-id"`       // Codex notify
	Cwd          string   `json:"cwd"`
	Roots        []string `json:"workspace_roots"` // Cursor
	AgyID        string   `json:"conversationId"`  // Antigravity
	Workspaces   []string `json:"workspacePaths"`  // Antigravity
	LastInput    string   `json:"lastUserInput"`   // Antigravity
	Invocation   *int     `json:"invocationNum"`   // Antigravity's PreInvocation: which model call of the execution
	FxSurface    string   `json:"fx_surface"`      // fx: interactive, ask, acp, libfx, or subagent
	Event        string   `json:"hook_event_name"`
	Event2       string   `json:"hookEventName"`
	Type         string   `json:"type"` // Codex notify
	Prompt       string   `json:"prompt"`
	Time         string   `json:"time"`            // when it happened, if the plugin hands it over late
	Transcript   string   `json:"transcript_path"` // Claude Code's: the session file, read in the cloud for the turn's usage
	Transcript2  string   `json:"transcriptPath"`  // Copilot CLI's
	// The names of the skills the turn loaded, from a harness that knows
	// them, such as helios's Amp and OpenCode plugins. Read leniently: a
	// tool may send something else under this name.
	Skills json.RawMessage `json:"skills"`
	// Mistral Vibe's: whether pre_agent's turn is on its own context, and
	// post_tool's call, which vibeEdit reads (vibe.go).
	InputKind  string          `json:"input_kind"`
	Parent     string          `json:"parent_session_id"`
	ToolName   string          `json:"tool_name"`
	ToolStatus string          `json:"tool_status"`
	ToolInput  json.RawMessage `json:"tool_input"`
	// What the model read and wrote in the turn that this event ends.
	TokensIn     int64 `json:"tokens_in"`
	TokensOut    int64 `json:"tokens_out"`
	TokensCached int64 `json:"tokens_cached"` // input read back from the prompt cache, apart from tokens_in
	LinesAdded   int   `json:"lines_added"`
	LinesRemoved int   `json:"lines_removed"`
	Edits        []struct {
		Old string `json:"old_string"`
		New string `json:"new_string"`
	} `json:"edits"` // Cursor's afterFileEdit
	// Windsurf's Cascade names its event and conversation this way, and puts
	// a prompt's text, an edit's changes, and the transcript under tool_info (windsurf.go).
	Action     string `json:"agent_action_name"`
	Trajectory string `json:"trajectory_id"`
	ToolInfo   struct {
		UserPrompt     string `json:"user_prompt"`
		TranscriptPath string `json:"transcript_path"`
		Edits          []struct {
			Old string `json:"old_string"`
			New string `json:"new_string"`
		} `json:"edits"`
	} `json:"tool_info"`
	// Cline's (cline.go): parent_agent_id is set for a subagent's run, in its CLI.
	TaskID      string   `json:"taskId"`
	ClineRoots  []string `json:"workspaceRoots"`
	ParentAgent string   `json:"parent_agent_id"`
	ClinePrompt struct {
		Prompt string `json:"prompt"`
	} `json:"userPromptSubmit"`
	UserPrompt string `json:"user_prompt"` // Augment's PromptSubmit
	// Set when Cursor or Copilot runs the hooks in Claude Code's settings
	// (claudeHost); Claude Code sends neither.
	CursorVersion string          `json:"cursor_version"`
	Timestamp     json.RawMessage `json:"timestamp"`
}

// claudeHost names the tool that ran a Claude Code hook when that tool isn't
// Claude Code: Cursor and Devin (Devin Local in Devin Desktop, and Devin CLI)
// run the hooks in ~/.claude/settings.json by default, Trae does once its
// "Import Hook configuration in CLAUDE" is on, and Copilot runs those in a
// repository's .claude/settings.json. Claude Code itself, in its CLI or any
// editor's extension, sends transcript_path and none of these.
func claudeHost(in hookInput) string {
	switch {
	case in.CursorVersion != "":
		return "cursor"
	case len(in.Timestamp) > 0 || in.SessionID2 != "":
		return "copilot"
	case in.Transcript != "": // Claude Code's own
	case os.Getenv("DEVIN_PROJECT_DIR") != "":
		return "devin"
	case os.Getenv("TRAE_PROJECT_DIR") != "":
		return "trae"
	}
	return ""
}

// hostHooked reports whether host's own helios hooks record its turns, so the
// copy of them it runs from Claude Code's settings would count them twice.
// Devin's are Claude Code's: it has none of its own.
func hostHooked(host string) bool {
	switch host {
	case "cursor":
		return len(fileHookExes(filepath.Join(cursorDir(), "hooks.json"), "command", "cursor")) > 0
	case "copilot":
		return fileExists(copilotHooksPath())
	}
	if c := connectorFor(host); c != nil {
		return len(c.hookExes()) > 0
	}
	return false
}

// hookRecord turns one hook payload into a journal event and its kind. ok is
// false for a payload that is not an event of the contract.
func hookRecord(tool, event string, in hookInput, now time.Time) (ev sources.JournalEvent, kind string, ok bool) {
	if event == "" {
		event = first(in.Event, in.Event2, in.Type, in.Action)
	}
	kind = kindOf(tool, event)
	if harnessFor(tool) == nil && kind == "" || event == "" {
		return ev, "", false
	}
	// Antigravity runs PreInvocation before every model call; only the first
	// of an execution follows a person's prompt.
	if tool == "antigravity" && kind == "prompt" && in.Invocation != nil && *in.Invocation > 0 {
		return ev, "", false
	}
	// fx runs a person's Claude Code hooks too when its hooks.json says
	// "claude_settings": true. Its own hooks record its sessions, and a
	// subagent's prompts come from the agent.
	if in.FxSurface != "" && (tool != "fx" || in.FxSurface == "subagent") {
		return ev, "", false
	}
	if tool == "vibe" && kind == "edit" && !vibeEdit(&in) {
		return ev, "", false
	}
	// A Cline subagent's run is the agent's work, not a person's.
	if tool == "cline" && in.ParentAgent != "" {
		return ev, "", false
	}
	if in.Prompt == "" && kind == "prompt" {
		in.Prompt = first(in.LastInput, in.ToolInfo.UserPrompt, in.ClinePrompt.Prompt, in.UserPrompt)
	}
	in.Edits = append(in.Edits, in.ToolInfo.Edits...)
	if len(in.Roots) == 0 {
		in.Roots = in.ClineRoots
	}
	cwd := in.Cwd
	if cwd == "" && len(in.Roots) > 0 {
		cwd = in.Roots[0]
	}
	if cwd == "" && len(in.Workspaces) > 0 {
		cwd = in.Workspaces[0]
	}
	// An ACP client's housekeeping session, run by an agent with hooks of its own.
	if acpScratch(cwd) {
		return ev, "", false
	}
	session := first(in.SessionID, in.SessionID2, in.Conversation, in.AgyID, in.Thread, in.Trajectory, in.TaskID)
	if session == "" && cwd != "" {
		// Copilot CLI's payload names no session, so its folder stands in for
		// one: hashed, since the session's name goes to the site.
		session = folderSession(cwd)
	}
	if session == "" {
		return ev, "", false
	}
	// Claude Code may hand its prompt hook text it wrote itself, such as a
	// background task's notice: that is the agent at work, not a prompt.
	// Mistral Vibe says so when it starts a turn on its own context.
	ev = sources.JournalEvent{Time: now.UTC(), Tool: tool, Event: event, Session: session, Cwd: cwd, Human: kind == "prompt" && !sources.Injected(in.Prompt) && !(tool == "fx" && sources.FxFramed(in.Prompt)) && in.InputKind != "context" && !systemNudge(tool, in.Prompt)}
	if ev.Human {
		s := textscore.Analyze(in.Prompt)
		ev.Judged, ev.Real, ev.Sim, ev.Low = s.Judged, s.Real, uint64(s.Sim), s.Low
		// Words the dictionary lacks may be the project's own, if a sync saved them.
		if len(s.Unknown) > 0 {
			ev.Real += vocabHits(savedVocab(savedRoot(cwd)), s.Unknown)
		}
	} else {
		ev.In, ev.Out, ev.Cached = max(0, in.TokensIn), max(0, in.TokensOut), max(0, in.TokensCached)
		ev.Added, ev.Removed = max(0, in.LinesAdded), max(0, in.LinesRemoved)
		for _, e := range in.Edits {
			a, r := sources.CountLines(e.Old, e.New)
			ev.Added, ev.Removed = ev.Added+a, ev.Removed+r
		}
	}
	return ev, kind, true
}

// systemNudge reports whether a prompt is text Gemini CLI or Cline sends on
// its own, as when Gemini CLI asks the model to go on after an empty reply
// ("[System: ...") or Cline reminds it to finish ("[SYSTEM] ..."): both run
// the prompt hook, but no person typed them.
func systemNudge(tool, prompt string) bool {
	return (tool == "gemini" || tool == "cline") && strings.HasPrefix(strings.ToLower(strings.TrimSpace(prompt)), "[system")
}

// gatedTurnEnds are the tools whose turn-end hook also runs for turns no
// person started, such as Qwen Code's scheduled tasks, Gemini CLI's retries,
// Cline's subagents and retries, and Droid's background task results, or
// more than once a turn, as Crush's Interrupt and TurnEnd may. Their turn end
// counts only when the session's last event is a person's prompt or an edit
// of that turn. Every connector's tool is gated: a stray turn end is never
// time a person spent.
var gatedTurnEnds = func() map[string]bool {
	out := map[string]bool{"gemini": true, "qwen": true, "cline": true, "windsurf": true, "devin": true, "zed": true}
	for _, c := range connectors {
		out[c.Tool] = true
	}
	return out
}()

// strayTurnEnd reports whether ev is a gated tool's turn end that follows no
// prompt, given the session's last event in the journal.
func strayTurnEnd(ev sources.JournalEvent, kind string, last sources.JournalEvent, found bool) bool {
	if !gatedTurnEnds[ev.Tool] || kind != "turn_end" {
		return false
	}
	return !found || !last.Human && kindOf(ev.Tool, last.Event) != "edit"
}

// skillMarksDir is where hooks remember how far they read each transcript
// for skills: a file per transcript, named by a hash of its path, so hooks
// of two sessions that end at once never write over each other's.
const skillMarksDir = "skill-marks"

// turnSkills returns the skills a tool's turn loaded: those its payload
// names, found on this computer, and those its transcript shows loaded
// since a hook last read it. Claude Code's and Codex's transcripts are read
// at sync (internal/sources) instead. With save, it notes how far it read.
func turnSkills(tool string, in hookInput, cwd string, save bool) []timeline.Skill {
	var out []timeline.Skill
	var names []string
	json.Unmarshal(in.Skills, &names)
	for _, n := range names {
		if s, ok := sources.SkillNamed(n, cwd); ok && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	transcript := first(in.Transcript, in.Transcript2, in.ToolInfo.TranscriptPath)
	if tool == "claude-code" || tool == "codex" || transcript == "" {
		return out
	}
	dir := filepath.Join(dataDir(), skillMarksDir)
	sum := sha256.Sum256([]byte(transcript))
	path := filepath.Join(dir, hex.EncodeToString(sum[:8])+".json")
	var old sources.SkillMark
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &old)
	}
	found, mark := sources.TranscriptSkills(transcript, cwd, old)
	for _, s := range found {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	if !save || mark == old {
		return out
	}
	if b, err := json.Marshal(mark); err == nil && os.MkdirAll(dir, 0o700) == nil {
		// Written whole and renamed into place, so a parallel hook never reads half of it.
		tmp := path + "." + rand.Text()
		if os.WriteFile(tmp, b, 0o600) != nil || os.Rename(tmp, path) != nil {
			os.Remove(tmp)
		}
	}
	// Marks untouched for a week are of sessions long over.
	if entries, _ := os.ReadDir(dir); len(entries) > 500 {
		for _, e := range entries {
			if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > 7*24*time.Hour {
				os.Remove(filepath.Join(dir, e.Name()))
			}
		}
	}
	return out
}

// folderSession names the session of a harness that names none, by the folder
// it runs in.
func folderSession(cwd string) string {
	sum := sha256.Sum256([]byte(cwd))
	return "cwd-" + hex.EncodeToString(sum[:8])
}

func first(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}

// runHook records one hook event (see the contract in adapters.go). It must
// never get in the tool's way: it prints only what the harness needs (on
// Claude Code's UserPromptSubmit anything would reach the model), always
// exits 0, and keeps no prompt text.
//
// The event goes to this machine's journal and, when a site is set, to the
// relay outbox, which `helios relay` sends in the background. With -relay,
// the event goes only to the site; Amp's cloud plugin uses it. With -notify
// (Codex's notify program), the payload is the last argument. With -check,
// it prints the record a payload makes and writes nothing. With -project,
// which a repository's committed hooks pass, it does nothing where the
// person's own Claude Code settings already run helios's hook.
func runHook(args []string) { runHookFrom(args, os.Stdin) }

// runHookFrom is runHook reading the payload from stdin, which `helios acp`
// sets to the events it sees.
func runHookFrom(args []string, stdin io.Reader) {
	check := false
	defer func() {
		if r := recover(); r != nil && check {
			fmt.Println(txtHookPrefix, r)
		}
	}()
	var tool, event, payload string
	relay, notify, project := false, false, false
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == projectFlag:
			project = true
		case a == "-relay":
			relay = true
		case a == "-notify":
			notify = true
		case a == "-check":
			check = true
		case a == "-event" && i+1 < len(args):
			i++
			event = args[i]
		case tool == "":
			tool = a
		default:
			payload = a
		}
	}
	if cloudEnv() {
		relay = true
	}
	if !toolName.MatchString(tool) {
		if check {
			fmt.Printf(txtHookBadTool, tool)
		}
		return
	}
	// A harness that needs an answer on every run gets it, whatever happens next.
	if h := harnessFor(tool); h != nil && h.Ack != "" && !check {
		fmt.Println(h.Ack)
	}
	// A repository's hook, where the person's own settings run helios too:
	// theirs records the event. For Claude Code that is told from its settings
	// (userHooked). Another tool's repository hooks record only on a cloud
	// machine, since on a person's computers that tool's own hooks do.
	if project && !check && (tool == "claude-code" && userHooked() || tool != "claude-code" && !cloudEnv()) {
		return
	}
	var b []byte
	if notify {
		b = []byte(payload)
	} else {
		b, _ = io.ReadAll(io.LimitReader(stdin, 32<<20))
	}
	var in hookInput
	if json.Unmarshal(b, &in) != nil {
		if check {
			fmt.Print(txtHookNotJSON)
		}
		return
	}
	// Another tool running Claude Code's hooks counts under its own name, and
	// only once: not at all here when its own hooks record the turn.
	if host := claudeHost(in); tool == "claude-code" && host != "" {
		if hostHooked(host) {
			if check {
				fmt.Print(txtHookNotRecorded)
			}
			return
		}
		tool = host
	}
	// Windsurf's payload has no folder; its hooks run in the workspace's.
	if tool == "windsurf" && in.Cwd == "" {
		in.Cwd, _ = os.Getwd()
	}
	// Devin names its project only in the environment.
	if tool == "devin" && in.Cwd == "" {
		in.Cwd = os.Getenv("DEVIN_PROJECT_DIR")
	}
	ev, kind, ok := hookRecord(tool, event, in, time.Now())
	// An excluded project's events are neither kept nor sent (exclude.go).
	excluded := ok && hookExcluded(ev.Cwd)
	ok = ok && !excluded
	if ok && (kind == "turn_end" || kind == "skills") {
		ev.Skills = turnSkills(tool, in, ev.Cwd, !check)
	}
	// Windsurf names its turn's transcript in a hook of its own, after the
	// turn's end. Its skills go as a usage record, which earns no time, at
	// the turn end's time when the journal has it.
	if ok && kind == "skills" {
		ok = len(ev.Skills) > 0
		ev.Event = "usage"
		if last, found := sources.LastJournalEvent(dataDir(), ev.Time, tool, ev.Session); found && !relay && kindOf(tool, last.Event) == "turn_end" && ev.Time.Sub(last.Time) < 10*time.Minute {
			ev.Time = last.Time
		}
	}
	// There is no sync in the cloud to read the transcript later, so the turn's
	// end sends the turn's usage. It goes as a usage record at the time of the
	// turn's prompt, which the site replaces when it is sent again: a turn that
	// stops twice, as after a background task's notice or a Stop hook that
	// sends it on, is counted once. The turn end itself carries no tokens.
	var usage *sources.JournalEvent
	if ok && kind == "turn_end" && !check && cloudEnv() && tool == "claude-code" && in.Transcript != "" && ev.In+ev.Out == 0 {
		if at, use := lastTurnUsage(in.Transcript); !at.IsZero() && (use.In+use.Out+use.Cached > 0 || use.Added+use.Removed > 0 || len(use.Skills) > 0) {
			usage = &sources.JournalEvent{Time: at.UTC(), Tool: tool, Event: "usage", Session: ev.Session, In: use.In, Out: use.Out, Cached: use.Cached, Added: use.Added, Removed: use.Removed, Skills: use.Skills}
		}
	}
	if check {
		if excluded {
			fmt.Printf(txtHookExcluded, ev.Cwd)
			return
		}
		if !ok {
			fmt.Print(txtHookNotRecorded)
			return
		}
		rec, _ := json.Marshal(ev)
		fmt.Printf(txtHookCheck, kind, rec)
		if h := harnessFor(tool); h != nil && h.Reply[kind] != "" {
			fmt.Printf(txtHookCheckStdout, h.Reply[kind])
		}
		return
	}
	if h := harnessFor(tool); h != nil && h.Reply[kind] != "" {
		fmt.Println(h.Reply[kind])
	}
	if !ok {
		return
	}
	ended := kind == "turn_end" || kind == "session_end"
	markHook(tool)
	if relay {
		ev.Time = happenedAt(ev.Time, in.Time)
		// The thread that counts this event may run on another machine, which
		// can't look the folder up, so the repository goes with it, without
		// any sign-in the remote holds.
		if remote := gitOut(ev.Cwd, "config", "--get", "remote.origin.url"); remote != "" {
			ev.Git = nameProject(ev.Cwd, remote).Key
		}
		// The repository's key says which project it is; the folder's path on
		// this machine goes only when there is no key.
		root := ev.Cwd
		if ev.Git != "" {
			ev.Cwd = ""
		}
		if err := queueRelay(relayOutbox, ev); err != nil {
			fmt.Fprintln(os.Stderr, txtHookPrefix, err)
		}
		if usage != nil {
			usage.Cwd, usage.Git = ev.Cwd, ev.Git
			if err := queueRelay(relayOutbox, *usage); err != nil {
				fmt.Fprintln(os.Stderr, txtHookPrefix, err)
			}
		}
		// There is no sync in the cloud to send commits, so the turn's end does.
		if ended {
			queueRelayCommits(root, ev.Git, time.Now())
		}
		relaySoon()
		return
	}
	recorded, queued, urgent := journalHook(tool, ev, kind)
	if !recorded {
		return
	}
	if queued {
		relaySoon()
	}
	syncSoon(urgent || notify)
	updateSoon()
}

// journalHook writes one event of this computer's to the journal and, when
// a site is set, to the outbox that `helios relay` sends. It reports whether
// it recorded the event, whether it queued it for the site, and whether the
// event is one the site should hear of at once: a turn that ended or was
// interrupted. It starts nothing itself, so that a reader of another tool's
// log (zed.go) can record what it finds with the event's own time.
func journalHook(tool string, ev sources.JournalEvent, kind string) (recorded, queued, urgent bool) {
	ended := kind == "turn_end" || kind == "session_end"
	// Looked up before this event is written, which would otherwise be the last.
	last, found := sources.LastJournalEvent(dataDir(), ev.Time, tool, ev.Session)
	// The same event again within moments is a second hook reporting it, such
	// as a repository's hooks from before they stood down for the person's own.
	// Only Claude Code's: its events come one to a turn, where another
	// harness may report several edits in a moment.
	if tool == "claude-code" && repeatedHook(last, found, ev) || strayTurnEnd(ev, kind, last, found) {
		return false, false, false
	}
	interrupted := ev.Human && found && last.Human
	// A worktree's project is noted while its folder is there to tell (worktree.go).
	if top, _ := worktreeOf(ev.Cwd); top != "" && !siteSet() {
		if _, ok := notedWorktree(ev.Cwd); !ok {
			resolveProject(ev.Cwd, "")
		}
	}
	urgent = turnEnds[tool][ev.Event] || ended || interrupted
	// An event the journal can't keep, as when the data folder can't be
	// written, is not recorded: there is nothing for the site or a sync to
	// send, and naming its project and starting a sync would only slow the
	// tool down.
	if err := sources.AppendJournal(dataDir(), ev); err != nil {
		fmt.Fprintln(os.Stderr, txtHookPrefix, err)
		return false, false, false
	}
	// The site gets the record as it happens, so it can witness it: with the
	// project's key in place of the folder.
	if siteSet() {
		p := hookProject(ev.Cwd)
		ev.Git, ev.Cwd = p.Key, ""
		queued = queueRelay(localOutbox, ev) == nil
	}
	return true, queued, urgent
}

// hookProjectsFile is where hooks remember each folder's project.
const hookProjectsFile = "hook-projects.json"

type hookProjectNote struct {
	Stamp   string           `json:"stamp"`
	Project timeline.Project `json:"project"`
}

// hookProject is resolveProject(cwd, "")'s project. Hooks run on every
// prompt, and in some tools on every file edit, and git is slow to start on
// an old Windows laptop, so this asks git only when cwd is new or its git
// config changed since a hook last asked (gitStamp).
func hookProject(cwd string) timeline.Project {
	stamp, ok := gitStamp(cwd)
	if !ok {
		p, _ := resolveProject(cwd, "")
		return p
	}
	path := filepath.Join(dataDir(), hookProjectsFile)
	notes := map[string]hookProjectNote{}
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &notes)
	}
	if n, found := notes[cwd]; found && n.Stamp == stamp {
		return n.Project
	}
	p, _ := resolveProject(cwd, "")
	if len(notes) >= 500 {
		clear(notes) // folders long gone; the ones in use are noted again
	}
	notes[cwd] = hookProjectNote{stamp, p}
	if b, err := json.Marshal(notes); err == nil {
		// Written whole and renamed into place, so a parallel hook never reads half of it.
		tmp := path + "." + rand.Text()
		if os.WriteFile(tmp, b, 0o600) != nil || os.Rename(tmp, path) != nil {
			os.Remove(tmp)
		}
	}
	return p
}

// gitStamp names the git config that decides cwd's project, as its path,
// size, and time, or "none" when cwd is in no repository. ok is false when
// that can't be told without git: then the project is looked up every time.
func gitStamp(cwd string) (stamp string, ok bool) {
	if cwd == "" || !exists(cwd) || os.Getenv("GIT_DIR") != "" {
		return "", false
	}
	for d := filepath.Clean(cwd); ; {
		_, err := os.Stat(filepath.Join(d, ".git"))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", false
		}
		if err == nil {
			_, common, found := gitDirs(d)
			if !found {
				return "", false
			}
			config := filepath.Join(common, "config")
			st, err := os.Stat(config)
			if err != nil {
				return "", false
			}
			return fmt.Sprintf("%s %d %d", config, st.Size(), st.ModTime().UnixNano()), true
		}
		parent := filepath.Dir(d)
		if parent == d {
			return "none", true
		}
		d = parent
	}
}

// repeatedHook reports whether ev is the event the journal last holds for its
// session, reported again within sameHook.
func repeatedHook(last sources.JournalEvent, found bool, ev sources.JournalEvent) bool {
	d := ev.Time.Sub(last.Time)
	return found && last.Event == ev.Event && d >= 0 && d < sameHook
}

// siteSet reports whether this machine has a site to send to: one remembered
// by `helios login` or `sync -server`, or one named, with its key, by
// HELIOS_SERVER and HELIOS_KEY, as on an SSH box or in a dev container.
func siteSet() bool {
	if os.Getenv("HELIOS_SERVER") != "" && os.Getenv("HELIOS_KEY") != "" {
		return true
	}
	_, err := os.Stat(filepath.Join(dataDir(), "server"))
	return err == nil
}

// usageTail is how much of the end of a transcript lastTurnUsage reads. A
// hook must be quick, and a long session's file runs to hundreds of megabytes.
const usageTail = 8 << 20

// lastTurnUsage returns the tokens, lines, and skills of the latest turn of a Claude
// Code transcript: everything after the last prompt a person typed, and when
// that prompt was sent, which names the turn. Subagent records are not
// counted (see sources.ClaudeParser). It returns zeros when the file can't be
// read, or when what it read of it holds no prompt: then there is no telling
// where the turn began, and the whole file is not a turn.
func lastTurnUsage(path string) (at time.Time, use timeline.Event) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	var r io.Reader = f
	if info, err := f.Stat(); err == nil && info.Size() > usageTail {
		if _, err := f.Seek(-usageTail, io.SeekEnd); err != nil {
			return
		}
		// The read starts mid-line, so the first line goes unread.
		b, err := io.ReadAll(f)
		if err != nil {
			return
		}
		_, rest, _ := bytes.Cut(b, []byte("\n"))
		r = bytes.NewReader(rest)
	}
	raw, _ := sources.ClaudeParser()(r, "")
	start := -1
	for i, e := range raw.Events {
		if e.Kind == timeline.Human {
			start = i
		}
	}
	if start < 0 {
		return
	}
	at = raw.Events[start].Time
	for _, e := range raw.Events[start:] {
		use.In, use.Out, use.Cached = use.In+e.In, use.Out+e.Out, use.Cached+e.Cached
		use.Added, use.Removed = use.Added+e.Added, use.Removed+e.Removed
		use.Skills = append(use.Skills, e.Skills...)
	}
	return
}

// cloudEnv reports whether this is a disposable machine set up with a site and
// a key in the environment: a Claude Code cloud environment, a Codespace, or
// anything with HELIOS_CLOUD=1. Its hooks send events straight to the site,
// as the stable "cloud" computer, rather than journaling on a machine that
// will be gone, and no sign-in or per-container key is needed.
func cloudEnv() bool {
	return os.Getenv("HELIOS_SERVER") != "" && os.Getenv("HELIOS_KEY") != "" && cloudFlag() != ""
}

// cloudFlag names the environment variable that marks this machine as a
// disposable one, or is "" on a machine that has none.
func cloudFlag() string {
	for _, v := range []string{"HELIOS_CLOUD", "CLAUDE_CODE_REMOTE", "CODESPACES"} {
		if s := strings.ToLower(os.Getenv(v)); s == "1" || s == "true" {
			return v
		}
	}
	return ""
}

// dataDir is where helios keeps its own records, such as the hook journal.
func dataDir() string {
	if d := os.Getenv("HELIOS_DATA_DIR"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		if d := os.Getenv("LOCALAPPDATA"); d != "" {
			return filepath.Join(d, "helios")
		}
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "helios")
	}
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "helios")
	}
	return filepath.Join(home, ".local", "share", "helios")
}

// hookCommand is the command Claude Code runs: this binary's absolute path,
// as hookProgram writes it.
func hookCommand() (string, error) {
	exe, err := heliosPath()
	if err != nil {
		return "", err
	}
	return hookProgram(exe) + " " + hookArgs, nil
}

// isOurs reports whether a hook entry runs helios's hook command.
func isOurs(h map[string]json.RawMessage, tool string) bool {
	var c string
	json.Unmarshal(h["command"], &c)
	return ourCommand(c, tool)
}

// setHooks updates the "hooks" setting so it holds helios's hooks with
// command when install is true, or none when it is false, keeping every other
// hook as it was. It reports whether the setting changed.
func setHooks(settings map[string]json.RawMessage, command string, install bool) (bool, error) {
	return setHooksFor(settings, command, "claude-code", hookEvents, install)
}

// setHooksFor does what setHooks does, for a harness whose hooks file has
// Claude Code's shape, such as Codex's hooks.json.
func setHooksFor(settings map[string]json.RawMessage, command, tool string, events []string, install bool) (bool, error) {
	add := map[string]map[string]any{}
	if install {
		for _, e := range events {
			add[e] = map[string]any{"type": "command", "command": command, "timeout": 10}
		}
	}
	return setHookEntries(settings, tool, add)
}

// setHookEntries takes tool's helios hooks out of the "hooks" setting and
// puts in add's, one hook per event, keeping every other hook as it was. It
// reports whether the setting changed.
func setHookEntries(settings map[string]json.RawMessage, tool string, add map[string]map[string]any) (bool, error) {
	hooks := map[string][]map[string]json.RawMessage{}
	raw, had := settings["hooks"]
	if had && string(raw) != "null" {
		if err := json.Unmarshal(raw, &hooks); err != nil {
			return false, errors.New(txtUnknownHooksSetting)
		}
	}
	for event, groups := range hooks {
		var kept []map[string]json.RawMessage
		for _, g := range groups {
			var hs []map[string]json.RawMessage
			if json.Unmarshal(g["hooks"], &hs) != nil {
				kept = append(kept, g)
				continue
			}
			var others []map[string]json.RawMessage
			for _, h := range hs {
				if !isOurs(h, tool) {
					others = append(others, h)
				}
			}
			if len(others) == len(hs) {
				kept = append(kept, g)
			} else if len(others) > 0 {
				g["hooks"], _ = json.Marshal(others)
				kept = append(kept, g)
			}
		}
		if len(kept) > 0 {
			hooks[event] = kept
		} else {
			delete(hooks, event)
		}
	}
	for e, h := range add {
		ours, _ := json.Marshal([]map[string]any{h})
		hooks[e] = append(hooks[e], map[string]json.RawMessage{"hooks": ours})
	}
	if len(hooks) == 0 && !had {
		return false, nil
	}
	next, err := json.Marshal(hooks)
	if err != nil {
		return false, err
	}
	changed := !sameJSON(raw, next)
	settings["hooks"] = next
	return changed, nil
}

func sameJSON(a, b []byte) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}

// checkHooks installs, updates, or removes helios's hooks in one Claude Code config dir.
func checkHooks(dir string, yes, remove bool) {
	path := filepath.Join(dir, "settings.json")
	settings, err := readSettings(path)
	if err != nil {
		fmt.Printf(txtClaudeUnreadable, path, err)
		return
	}
	hadOurs, _ := setHooks(maps.Clone(settings), "", false)
	command := ""
	if !remove {
		if command, err = hookCommand(); err != nil {
			fmt.Printf(txtClaudeSkipped, err)
			return
		}
	}
	changed, err := setHooks(settings, command, !remove)
	if err != nil {
		fmt.Printf(txtClaudeSetupFailed, path, err)
		return
	}
	switch {
	case !changed && !remove:
		fmt.Printf(txtClaudeInstalled, path)
		return
	case !changed:
		return
	case !remove && !hadOurs:
		fmt.Printf(txtClaudeAsk, dataDir())
		if !yes && !confirm(fmt.Sprintf(txtEditsConfirm, path)) {
			fmt.Print(txtSkippedRerun)
			return
		}
	}
	if err := writeSettings(path, settings); err != nil {
		fmt.Printf(txtCouldNotUpdate, path, err)
		return
	}
	switch {
	case remove:
		fmt.Printf(txtRemovedHooksFromNL, path)
	case hadOurs:
		fmt.Printf(txtUpdatedHookPath, path)
	default:
		fmt.Print(txtClaudeAdded)
	}
}
