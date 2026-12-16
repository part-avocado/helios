package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/part-avocado/helios/internal/sources"
	"github.com/part-avocado/helios/internal/textscore"
	"github.com/part-avocado/helios/internal/timeline"
)

func TestHookRecord(t *testing.T) {
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name, tool, event, payload string
		kind, session, cwd         string
		human                      bool
		added, removed             int
		in, cached                 int64
	}{
		{name: "Claude Code prompt", tool: "claude-code", payload: `{"session_id":"abc","cwd":"/w","hook_event_name":"UserPromptSubmit","prompt":"add a login page with tests"}`, kind: "prompt", session: "abc", cwd: "/w", human: true},
		{name: "Claude Code task notice", tool: "claude-code", payload: `{"session_id":"abc","cwd":"/w","hook_event_name":"UserPromptSubmit","prompt":"<task-notification>\n<task-id>b1</task-id><status>completed</status>\n</task-notification>"}`, kind: "prompt", session: "abc", cwd: "/w"},
		{name: "Claude Code teammate message", tool: "claude-code", payload: `{"session_id":"abc","cwd":"/w","hook_event_name":"UserPromptSubmit","prompt":"  <teammate-message from=\"lead\">run the tests</teammate-message>"}`, kind: "prompt", session: "abc", cwd: "/w"},
		{name: "a person quoting a tag", tool: "claude-code", payload: `{"session_id":"abc","cwd":"/w","hook_event_name":"UserPromptSubmit","prompt":"why does the <task-notification> tag show up in my log?"}`, kind: "prompt", session: "abc", cwd: "/w", human: true},
		{name: "Codex hook", tool: "codex", payload: `{"session_id":"019a","cwd":"/w","hook_event_name":"Stop"}`, kind: "turn_end", session: "019a", cwd: "/w"},
		{name: "Codex notify", tool: "codex", payload: `{"type":"agent-turn-complete","thread-id":"019a","turn-id":"1","cwd":"/w","input-messages":["hi"]}`, kind: "turn_end", session: "019a", cwd: "/w"},
		{name: "Copilot CLI names no session or event", tool: "copilot", event: "userPromptSubmitted", payload: `{"timestamp":1704614400000,"cwd":"/w","prompt":"fix the flaky test"}`, kind: "prompt", session: folderSession("/w"), cwd: "/w", human: true},
		{name: "VS Code Copilot", tool: "copilot", payload: `{"sessionId":"s1","hookEventName":"Stop","cwd":"/w"}`, kind: "turn_end", session: "s1", cwd: "/w"},
		{name: "Cursor prompt", tool: "cursor", payload: `{"conversation_id":"c1","generation_id":"g1","hook_event_name":"beforeSubmitPrompt","workspace_roots":["/w"],"prompt":"refactor this"}`, kind: "prompt", session: "c1", cwd: "/w", human: true},
		{name: "Cursor edit", tool: "cursor", payload: `{"conversation_id":"c1","hook_event_name":"afterFileEdit","file_path":"/w/a.go","edits":[{"old_string":"a\nb","new_string":"a\nc\nd"}]}`, kind: "edit", session: "c1", added: 2, removed: 1},
		{name: "OpenCode prompt", tool: "opencode", event: "prompt", payload: `{"session_id":"ses_df60","cwd":"/w","prompt":"add a login page with tests"}`, kind: "prompt", session: "ses_df60", cwd: "/w", human: true},
		{name: "OpenCode turn end", tool: "opencode", event: "turn_end", payload: `{"session_id":"ses_df60","cwd":"/w","prompt":""}`, kind: "turn_end", session: "ses_df60", cwd: "/w"},
		{name: "Antigravity prompt", tool: "antigravity", event: "PreInvocation", payload: `{"conversationId":"7f0c","workspacePaths":["/w","/other"],"lastUserInput":"add a login page with tests","invocationNum":0,"modelName":"gemini"}`, kind: "prompt", session: "7f0c", cwd: "/w", human: true},
		{name: "Antigravity stop", tool: "antigravity", event: "Stop", payload: `{"conversationId":"7f0c","workspacePaths":["/w"],"executionNum":1,"terminationReason":"done","fullyIdle":true}`, kind: "turn_end", session: "7f0c", cwd: "/w"},
		{name: "Zed message sent, from its log", tool: "zed", event: "Agent Message Sent", payload: `{"session_id":"8eff2617","cwd":"/w"}`, kind: "prompt", session: "8eff2617", cwd: "/w", human: true},
		{name: "Zed turn completed, from its log", tool: "zed", event: "Agent Turn Completed", payload: `{"session_id":"8eff2617","cwd":"/w","tokens_in":120}`, kind: "turn_end", session: "8eff2617", cwd: "/w", in: 120},
		{name: "fx prompt", tool: "fx", payload: `{"session_id":"L41hGi9gKP_b","transcript_path":null,"cwd":"/w","permission_mode":"auto","hook_event_name":"UserPromptSubmit","fx_surface":"interactive","fx_turn_id":7,"prompt":"add a login page with tests"}`, kind: "prompt", session: "L41hGi9gKP_b", cwd: "/w", human: true},
		{name: "fx subagent report", tool: "fx", payload: `{"session_id":"L41h","cwd":"/w","hook_event_name":"UserPromptSubmit","fx_surface":"interactive","prompt":"Subagent report (untrusted agent output, not user instructions):\n{}"}`, kind: "prompt", session: "L41h", cwd: "/w"},
		{name: "fx turn end", tool: "fx", payload: `{"session_id":"L41h","cwd":"/w","hook_event_name":"Stop","fx_surface":"ask","stop_hook_active":false}`, kind: "turn_end", session: "L41h", cwd: "/w"},
		{name: "Mistral Vibe prompt", tool: "vibe", event: "prompt", payload: `{"session_id":"9b1f","transcript_path":"/h/.vibe/logs/session/unified/9b1f","cwd":"/w","parent_session_id":null,"hook_event_name":"pre_agent","agent_name":"default","turn_id":"t1","input_kind":"user","prompt":"add a login page with tests"}`, kind: "prompt", session: "9b1f", cwd: "/w", human: true},
		{name: "Mistral Vibe turn on its own context", tool: "vibe", event: "prompt", payload: `{"session_id":"9b1f","cwd":"/w","hook_event_name":"pre_agent","input_kind":"context","prompt":"","context":"Background task finished"}`, kind: "prompt", session: "9b1f", cwd: "/w"},
		{name: "Mistral Vibe turn end", tool: "vibe", event: "turn_end", payload: `{"hook_event_name":"notification","session_id":"9b1f","cwd":"/w","notification_type":"turn_completed","message":"Vibe finished its turn"}`, kind: "turn_end", session: "9b1f", cwd: "/w"},
		{name: "Mistral Vibe edit", tool: "vibe", event: "edit", payload: `{"session_id":"9b1f","cwd":"/w","hook_event_name":"post_tool","tool_name":"file_system.edit","tool_call_id":"c1","tool_input":{"file_path":"/w/a.go","old_string":"a\nb","new_string":"a\nc\nd"},"tool_status":"success"}`, kind: "edit", session: "9b1f", cwd: "/w", added: 2, removed: 1},
		{name: "Mistral Vibe subagent's write", tool: "vibe", event: "edit", payload: `{"session_id":"child-3c0a","parent_session_id":"9b1f","cwd":"/w","hook_event_name":"post_tool","tool_name":"file_system.write_file","tool_input":{"path":"/w/b.go","content":"x\ny\nz\n"},"tool_status":"success"}`, kind: "edit", session: "9b1f", cwd: "/w", added: 3},
		{name: "Gemini CLI prompt", tool: "gemini", payload: `{"session_id":"g1","transcript_path":"/h/.gemini/tmp/p/chats/s.jsonl","cwd":"/w","hook_event_name":"BeforeAgent","timestamp":"2026-11-22T12:00:00Z","prompt":"add a login page with tests"}`, kind: "prompt", session: "g1", cwd: "/w", human: true},
		{name: "Gemini CLI nudging the model", tool: "gemini", payload: `{"session_id":"g1","cwd":"/w","hook_event_name":"BeforeAgent","prompt":"[System: You successfully executed a tool but returned an empty response.]"}`, kind: "prompt", session: "g1", cwd: "/w"},
		{name: "Gemini CLI turn end", tool: "gemini", payload: `{"session_id":"g1","cwd":"/w","hook_event_name":"AfterAgent","prompt":"add a login page","prompt_response":"done","stop_hook_active":false}`, kind: "turn_end", session: "g1", cwd: "/w"},
		{name: "Qwen Code prompt", tool: "qwen", payload: `{"session_id":"q1","cwd":"/w","hook_event_name":"UserPromptSubmit","permission_mode":"default","prompt_id":"p1","prompt":"add a login page with tests","submitted_prompt":"add a login page with tests"}`, kind: "prompt", session: "q1", cwd: "/w", human: true},
		{name: "Qwen Code stop", tool: "qwen", payload: `{"session_id":"q1","cwd":"/w","hook_event_name":"Stop","prompt_id":"p1","stop_hook_active":false,"input_tokens":1200}`, kind: "turn_end", session: "q1", cwd: "/w"},
		{name: "Windsurf prompt", tool: "windsurf", payload: `{"agent_action_name":"pre_user_prompt","trajectory_id":"tr1","execution_id":"e1","timestamp":"2026-11-22T12:00:00Z","tool_info":{"user_prompt":"add a login page with tests"}}`, kind: "prompt", session: "tr1", human: true},
		{name: "Windsurf edit", tool: "windsurf", payload: `{"agent_action_name":"post_write_code","trajectory_id":"tr1","tool_info":{"file_path":"/w/a.go","edits":[{"old_string":"a\nb","new_string":"a\nc\nd"}]}}`, kind: "edit", session: "tr1", added: 2, removed: 1},
		{name: "Windsurf turn end", tool: "windsurf", payload: `{"agent_action_name":"post_cascade_response","trajectory_id":"tr1","tool_info":{"response":"done"}}`, kind: "turn_end", session: "tr1"},
		{name: "Cline prompt", tool: "cline", event: "UserPromptSubmit", payload: `{"clineVersion":"4.1.28","hookName":"UserPromptSubmit","timestamp":"1764000000000","taskId":"t1","workspaceRoots":["/w"],"userPromptSubmit":{"prompt":"add a login page with tests","attachments":[]}}`, kind: "prompt", session: "t1", cwd: "/w", human: true},
		{name: "Cline reminding the model", tool: "cline", event: "UserPromptSubmit", payload: `{"taskId":"t1","workspaceRoots":["/w"],"userPromptSubmit":{"prompt":"[SYSTEM] You have not called attempt_completion."}}`, kind: "prompt", session: "t1", cwd: "/w"},
		{name: "Cline turn end", tool: "cline", event: "TaskComplete", payload: `{"hookName":"agent_end","taskId":"t1","workspaceRoots":["/w"],"parent_agent_id":null}`, kind: "turn_end", session: "t1", cwd: "/w"},
		{name: "Trae prompt", tool: "trae", payload: `{"session_id":"tr1","cwd":"/w","hook_event_name":"UserPromptSubmit","workspace_roots":["/w"],"prompt":"add a login page with tests"}`, kind: "prompt", session: "tr1", cwd: "/w", human: true},
		{name: "Kiro CLI 2.x stop", tool: "kiro", payload: `{"hook_event_name":"stop","cwd":"/w","session_id":"k1"}`, kind: "turn_end", session: "k1", cwd: "/w"},
		{name: "Junie failed turn", tool: "junie", payload: `{"hook_event_name":"StopFailure","session_id":"j1","cwd":"/w","error":"rate_limit"}`, kind: "turn_end", session: "j1", cwd: "/w"},
		{name: "Augment prompt", tool: "augment", payload: `{"hook_event_name":"PromptSubmit","hook_type":"PromptSubmit","conversation_id":"a1","workspace_roots":["/w"],"user_prompt":"add a login page with tests"}`, kind: "prompt", session: "a1", cwd: "/w", human: true},
		{name: "Droid prompt", tool: "droid", payload: `{"session_id":"d1","transcript_path":"/x.jsonl","cwd":"/w","permission_mode":"off","hook_event_name":"UserPromptSubmit","prompt":"add a login page with tests","has_images":false}`, kind: "prompt", session: "d1", cwd: "/w", human: true},
		{name: "Crush interrupt", tool: "crush", payload: `{"event":"Interrupt","hook_event_name":"Interrupt","session_id":"c1","cwd":"/w"}`, kind: "turn_end", session: "c1", cwd: "/w"},
		{name: "any other harness", tool: "my-agent", event: "turn_end", payload: `{"session_id":"x","tokens_in":900,"tokens_out":40,"tokens_cached":70000}`, kind: "turn_end", session: "x", in: 900, cached: 70000},
	} {
		var in hookInput
		if err := json.Unmarshal([]byte(c.payload), &in); err != nil {
			t.Fatal(err)
		}
		ev, kind, ok := hookRecord(c.tool, c.event, in, now)
		if !ok || kind != c.kind || ev.Session != c.session || ev.Cwd != c.cwd || ev.Human != c.human || ev.Added != c.added || ev.Removed != c.removed || ev.In != c.in || ev.Cached != c.cached || ev.Tool != c.tool {
			t.Errorf("%s: got %+v kind %q ok %v", c.name, ev, kind, ok)
		}
		if b, _ := json.Marshal(ev); strings.Contains(string(b), "login") || strings.Contains(string(b), "flaky") {
			t.Errorf("%s: prompt text kept: %s", c.name, b)
		}
	}
	// fx's subagents, and the Claude Code hooks fx runs with claude_settings, record nothing.
	for _, c := range []struct{ tool, event, payload string }{
		{"fx", "", `{"session_id":"child","cwd":"/w","hook_event_name":"UserPromptSubmit","fx_surface":"subagent","agent_id":"1","prompt":"say hi to the user"}`},
		{"claude-code", "", `{"session_id":"L41h","cwd":"/w","hook_event_name":"UserPromptSubmit","fx_surface":"interactive","prompt":"add a login page"}`},
		// Mistral Vibe's failed edits and other tools change no lines, and T3 Code's chores aren't prompts.
		{"vibe", "edit", `{"session_id":"9b1f","cwd":"/w","tool_name":"file_system.edit","tool_input":{"old_string":"a","new_string":"b"},"tool_status":"failure"}`},
		{"vibe", "edit", `{"session_id":"9b1f","cwd":"/w","tool_name":"file_system.read_file","tool_input":{"file_path":"/w/a.go"},"tool_status":"success"}`},
		{"vibe", "prompt", `{"session_id":"9b1f","cwd":"/tmp/t3-acp-text-1a2b","input_kind":"user","prompt":"write a title for this thread"}`},
		// A Cline subagent's run is the agent's.
		{"cline", "UserPromptSubmit", `{"hookName":"prompt_submit","taskId":"t1","workspaceRoots":["/w"],"agent_id":"a2","parent_agent_id":"a1","userPromptSubmit":{"prompt":"look up the API"}}`},
	} {
		var in hookInput
		json.Unmarshal([]byte(c.payload), &in)
		if ev, _, ok := hookRecord(c.tool, c.event, in, now); ok {
			t.Errorf("%s: recorded %+v", c.tool, ev)
		}
	}
	// Another harness must name a kind of the contract; a built-in may use its own names.
	var in hookInput
	json.Unmarshal([]byte(`{"session_id":"x","hook_event_name":"Stop"}`), &in)
	if _, _, ok := hookRecord("my-agent", "", in, now); ok {
		t.Error("an unknown event of an unknown harness was recorded")
	}
	if h := harnessFor("cursor"); h.Reply["prompt"] != `{"continue":true}` || harnessFor("claude-code").Reply["prompt"] != "" {
		t.Error("Cursor needs its reply to beforeSubmitPrompt, and Claude Code must get none")
	}
	// A turn's end starts a sync, so its time reaches the site in time to be witnessed.
	if !turnEnds["opencode"]["turn_end"] {
		t.Error("an OpenCode turn end does not start a sync")
	}
}

func TestSetNotify(t *testing.T) {
	exe := "/opt/helios"
	plain := "model = \"gpt-5\"\n\n[profiles.fast]\nmodel = \"mini\"\n"
	got, note := setNotify(plain, exe, true)
	if note != "" || !strings.Contains(got, "model = \"gpt-5\"\n"+notifyMark+"\nnotify = [\"/opt/helios\", \"hook\", \"codex\", \"-notify\"]\n\n[profiles.fast]") {
		t.Errorf("notify not added above the first table:\n%s", got)
	}
	if again, _ := setNotify(got, exe, true); again != got {
		t.Errorf("rerunning setup changed config.toml again:\n%s", again)
	}
	if back, _ := setNotify(got, exe, false); back != plain {
		t.Errorf("removal left:\n%q", back)
	}
	theirs := "notify = [\"say\", \"done\"]\n"
	if got, note := setNotify(theirs, exe, true); got != theirs || note == "" {
		t.Error("a person's own notify was replaced")
	}
	if got, _ := setNotify("", exe, true); !strings.HasPrefix(got, notifyMark) {
		t.Errorf("empty config: %q", got)
	}
}

func TestSetCursorHooks(t *testing.T) {
	theirs := `{"version":1,"hooks":{"stop":[{"command":"say done"}],"beforeShellExecution":[{"command":"./guard.sh"}]}}`
	cmd := `"/opt/helios" hook cursor`
	next, changed, err := setCursorHooks([]byte(theirs), cmd, true)
	if err != nil || !changed {
		t.Fatal(changed, err)
	}
	var doc struct {
		Hooks map[string][]struct{ Command string } `json:"hooks"`
	}
	json.Unmarshal(next, &doc)
	if len(doc.Hooks["stop"]) != 2 || doc.Hooks["stop"][0].Command != "say done" || len(doc.Hooks["beforeSubmitPrompt"]) != 1 || len(doc.Hooks["beforeShellExecution"]) != 1 {
		t.Errorf("after install: %s", next)
	}
	if _, changed, _ := setCursorHooks(next, cmd, true); changed {
		t.Error("rerunning setup changed hooks.json again")
	}
	back, _, _ := setCursorHooks(next, "", false)
	if !sameJSON(back, []byte(theirs)) {
		t.Errorf("after removal: %s", back)
	}
	// Removing from a Cursor with no hooks file leaves it without one.
	if _, changed, _ := setCursorHooks(nil, "", false); changed {
		t.Error("removing hooks from no file would write one")
	}
	if _, _, err := setCursorHooks([]byte(`[1]`), cmd, true); err == nil {
		t.Error("an unrecognized file was overwritten")
	}
}

func TestLocalRecordsQueue(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HELIOS_DATA_DIR", dir)
	var in hookInput
	json.Unmarshal([]byte(`{"session_id":"s","hook_event_name":"UserPromptSubmit","prompt":"hello there friend"}`), &in)
	ev, _, _ := hookRecord("claude-code", "", in, time.Now())
	if err := queueRelay(localOutbox, ev); err != nil || !hasFile(localOutbox) || hasFile(relayOutbox) {
		t.Fatalf("local record not queued apart from cloud events: %v", err)
	}
	var sent int
	sendOutbox(dir, localOutbox, func(b []byte) (int, error) { sent += strings.Count(string(b), "\n"); return 200, nil })
	if sent != 1 || hasFile(localOutbox) {
		t.Errorf("sent %d, outbox left %v", sent, hasFile(localOutbox))
	}
}

func TestListCommits(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE=2026-11-20T10:00:00Z", "GIT_COMMITTER_DATE=2026-11-20T10:00:00Z")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	git("config", "user.email", "kid@example.com")
	git("config", "user.name", "Kid")
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\ntwo\nthree\n"), 0o600)
	git("add", ".")
	git("commit", "-qm", "first")
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\nTWO\n"), 0o600)
	git("commit", "-qam", "second")
	got := listCommits(dir, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	if len(got) != 2 || len(got[0].Sha) != 40 || !got[0].Time.Equal(time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("got %+v", got)
	}
	// Newest first: the second commit changed one line and dropped one; the first added three.
	if got[0].Added != 1 || got[0].Removed != 2 || got[1].Added != 3 || got[1].Removed != 0 {
		t.Errorf("line counts: %+v", got)
	}
}

// readCommits gives the time of each commit that changed a line, which
// proves the time before it (docs/time.md): one that only removes lines
// counts, and an empty one doesn't.
func TestReadCommitTimes(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := t.TempDir()
	git := func(at string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+at, "GIT_COMMITTER_DATE="+at)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("", "init", "-q")
	git("", "config", "user.email", "kid@example.com")
	git("", "config", "user.name", "Kid")
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\ntwo\n"), 0o600)
	git("", "add", ".")
	git("2026-11-20T10:00:00Z", "commit", "-qm", "add")
	git("2026-11-20T11:00:00Z", "commit", "-q", "--allow-empty", "-m", "empty")
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\n"), 0o600)
	git("2026-11-20T12:30:00Z", "commit", "-qam", "remove")
	c := readCommits(dir, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	var got []string
	for _, at := range c.times {
		got = append(got, at.UTC().Format("15:04"))
	}
	slices.Sort(got)
	if want := []string{"10:00", "12:30"}; !slices.Equal(got, want) {
		t.Errorf("commit times = %v, want %v", got, want)
	}
	if c.added != 2 {
		t.Errorf("added = %d, want 2", c.added)
	}
}

// A repository without a remote is keyed by its folder, which no host can
// check, so its commits stay on the computer, even keyed as ~/app.
func TestQueueCommitsNeedsARemote(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("HELIOS_DATA_DIR", t.TempDir())
	dir := filepath.Join(home, "app")
	os.MkdirAll(dir, 0o700)
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	git("-c", "user.email=kid@example.com", "-c", "user.name=Kid", "commit", "-q", "--allow-empty", "-m", "first")
	raws := []sources.Raw{{Tool: "claude-code", ID: "s", Cwd: dir}}
	if n := queueCommits(raws, time.Now()); n != 0 {
		t.Fatalf("queued %d commits of a repository with no remote", n)
	}
	// A remote that is a folder on this computer has no host to check against either.
	git("remote", "add", "origin", filepath.Join(home, "repos", "app.git"))
	os.Remove(filepath.Join(dataDir(), "last-commits"))
	if n := queueCommits(raws, time.Now()); n != 0 {
		t.Fatalf("queued %d commits of a repository whose remote is a local folder", n)
	}
	git("remote", "set-url", "origin", "git@github.com:kid/app.git")
	os.Remove(filepath.Join(dataDir(), "last-commits"))
	if n := queueCommits(raws, time.Now()); n != 1 {
		t.Errorf("queued %d commits once it has a remote, want 1", n)
	}
	// A cloud thread has no sync: its turn's end sends the commits to the relay outbox, keyed by the repository.
	if n := queueRelayCommits(dir, "~/app", time.Now()); n != 0 {
		t.Errorf("relayed %d commits of a folder key", n)
	}
	if n := queueRelayCommits(dir, "github.com/kid/app", time.Now()); n != 1 {
		t.Fatalf("relayed %d commits, want 1", n)
	}
	b, _ := os.ReadFile(filepath.Join(dataDir(), relayOutbox))
	if !strings.Contains(string(b), `"event":"commit"`) || !strings.Contains(string(b), `"git":"github.com/kid/app"`) {
		t.Errorf("relay outbox: %s", b)
	}
}

func TestCalibrate(t *testing.T) {
	at := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	ev := func(min int, k timeline.Kind) timeline.Event {
		return timeline.Event{Time: at.Add(time.Duration(min) * time.Minute), Kind: k}
	}
	// A prompt, the agent's reply 3 minutes later, and the next prompt 17 minutes after that.
	sessions := []timeline.Session{{Tool: "claude-code", ID: "s", Events: []timeline.Event{ev(0, timeline.Human), ev(3, timeline.Agent), ev(20, timeline.Human)}}}
	var b strings.Builder
	calibrate(&b, sessions)
	out := b.String()
	// Under 5m/5m: 3m watching plus the last 5m before the prompt. Under 2m/5m: 3m plus 2m.
	rows := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		if f := strings.Fields(l); len(f) == 5 {
			rows[f[0]] = strings.Join(f[1:], " ")
		}
	}
	if rows["5m*"] != "8m 8m 8m 8m" || rows["2m"] != "5m 5m 5m 5m" {
		t.Errorf("grid:\n%s", out)
	}
	if !strings.Contains(out, "a prompt") || !strings.Contains(out, "100%") {
		t.Errorf("the 17-minute gap before the prompt should be over the 5m cap:\n%s", out)
	}
}

func TestSyncRecords(t *testing.T) {
	at := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	m := func(min float64) time.Time { return at.Add(time.Duration(min * float64(time.Minute))) }
	// A transcript of two turns: hooks saw the first (prompt and Stop), not the second.
	transcript := sources.Raw{Tool: "claude-code", ID: "s", Cwd: "/w", Events: []timeline.Event{
		{Time: m(0), Kind: timeline.Human},
		{Time: m(1), Kind: timeline.Agent, In: 100, Cached: 9000},
		{Time: m(2), Kind: timeline.Agent, Out: 50, Added: 3},
		{Time: m(10), Kind: timeline.Human},
		{Time: m(11), Kind: timeline.Agent, Skills: []timeline.Skill{{Name: "review", Source: "project"}}},
	}, Scores: map[int]textscore.Score{3: {Judged: 7, Real: 6}}}
	journal := []sources.JournalEvent{
		{Time: m(0.1), Tool: "claude-code", Event: "UserPromptSubmit", Session: "s", Cwd: "/w", Human: true},
		{Time: m(2.02), Tool: "claude-code", Event: "Stop", Session: "s", Cwd: "/w"},
	}
	resolve := func(sources.Raw) (timeline.Project, string) {
		return timeline.Project{Key: "github.com/kid/site"}, "/w"
	}
	recs := syncRecords([]sources.Raw{transcript}, journal, resolve, at.Add(-time.Hour))
	var got []string
	for _, r := range recs {
		if r.Git != "github.com/kid/site" || r.Cwd != "" {
			t.Errorf("a record names its folder, or not its project: %+v", r)
		}
		got = append(got, fmt.Sprintf("%s@%v in%d out%d cached%d +%d judged%d%v", r.Event, r.Time.Sub(at), r.In, r.Out, r.Cached, r.Added, r.Judged, r.Skills))
	}
	want := []string{
		"UserPromptSubmit@6s in0 out0 cached0 +0 judged0[]", "Stop@2m1.2s in0 out0 cached0 +0 judged0[]", // the hooks' own, sent again
		"usage@0s in100 out50 cached9000 +3 judged0[]",                                               // the first turn's tokens and lines, and nothing the hooks sent
		"prompt@10m0s in0 out0 cached0 +0 judged7[]", "turn_end@11m0s in0 out0 cached0 +0 judged0[]", // the turn no hook saw
		"usage@10m0s in0 out0 cached0 +0 judged0[{review project}]", // its skill, though it used no tokens
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("records:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// A later sync sends only what is after its cutoff, but still finds the first turn's hooks.
	if later := syncRecords([]sources.Raw{transcript}, journal, resolve, m(5)); len(later) != 3 || later[0].Event != "prompt" {
		t.Errorf("after the cutoff: %+v", later)
	}
}

// Copilot CLI names no session, so its folder stands in for one. The
// session's name goes to the site, which must not learn the folder's path.
func TestFolderSessionHidesTheFolder(t *testing.T) {
	const folder = "/home/ada/secret-client/app"
	var in hookInput
	json.Unmarshal([]byte(`{"cwd":"`+folder+`","prompt":"fix the flaky test"}`), &in)
	ev, _, ok := hookRecord("copilot", "userPromptSubmitted", in, time.Now())
	if !ok || strings.Contains(ev.Session, "secret-client") || ev.Session != folderSession(folder) || ev.Session == folderSession(folder+"2") {
		t.Fatalf("session %q, ok %v", ev.Session, ok)
	}
	// A journal line from before sessions were hashed is sent hashed too.
	old := sources.JournalEvent{Time: time.Now(), Tool: "copilot", Event: "userPromptSubmitted", Human: true, Session: "cwd:" + folder, Cwd: folder}
	resolve := func(sources.Raw) (timeline.Project, string) { return timeline.Project{Key: "github.com/ada/app"}, "" }
	recs := syncRecords(nil, []sources.JournalEvent{old}, resolve, time.Now().Add(-time.Hour))
	if b, _ := json.Marshal(recs); len(recs) != 1 || strings.Contains(string(b), "secret-client") || recs[0].Session != folderSession(folder) {
		t.Errorf("sync would send %s", b)
	}
}

func TestCheckCopilot(t *testing.T) {
	dir := filepath.Join(t.TempDir(), ".copilot")
	os.MkdirAll(dir, 0o700)
	path := filepath.Join(dir, "hooks", "helios.json")
	checkCopilot(dir, "/opt/helios", true, false)
	if got := fileHookExes(path, "bash", "copilot"); len(got) != len(copilotEvents) || got[0] != "/opt/helios" {
		t.Fatalf("installed hooks run %v", got)
	}
	checkCopilot(dir, "/new/helios", false, false) // an update asks nothing
	if got := fileHookExes(path, "bash", "copilot"); len(got) != len(copilotEvents) || got[0] != "/new/helios" {
		t.Errorf("updated hooks run %v", got)
	}
	checkCopilot(dir, "", true, true)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("the hooks file was not removed")
	}
	checkCopilot(dir, "", true, true) // nothing to remove is no error
}

func TestSetVibeHooks(t *testing.T) {
	theirs := "# my hooks\n[[hooks]]\nname = \"lint\"\ntype = \"post_tool\"\ncommand = \"make lint\"\n"
	block := vibeHookBlock("/opt/helios")
	next, changed, err := setVibeHooks(theirs, block)
	if err != nil || !changed || !strings.HasPrefix(next, theirs) || strings.Count(next, vibeBegin) != 1 {
		t.Fatalf("install: %v %v\n%s", err, changed, next)
	}
	for _, want := range []string{
		`command = "/opt/helios hook vibe -event prompt"`,
		`match = "re:turn_completed|turn_failed"`,
		`match = "re:edit|write_file"`,
	} {
		if !strings.Contains(next, want) {
			t.Errorf("missing %s in:\n%s", want, next)
		}
	}
	if again, changed, _ := setVibeHooks(next, block); changed || again != next {
		t.Errorf("rerunning setup changed hooks.toml:\n%s", again)
	}
	moved, changed, _ := setVibeHooks(next, vibeHookBlock("/usr/bin/helios"))
	if !changed || strings.Contains(moved, "/opt/helios") || strings.Count(moved, vibeBegin) != 1 {
		t.Errorf("a moved helios:\n%s", moved)
	}
	if back, changed, _ := setVibeHooks(moved, ""); !changed || back != theirs {
		t.Errorf("removal left:\n%q", back)
	}
	if _, _, err := setVibeHooks("hooks = []\n", block); err == nil {
		t.Error("[[hooks]] added to a file with a hooks array, which Vibe can't read")
	}
	if got, changed, _ := setVibeHooks("", ""); changed || got != "" {
		t.Errorf("removing from no file: %q", got)
	}
	// A path with a space can't go unquoted, and a plain one stays plain for PowerShell.
	if p := hookProgram("/opt/my tools/helios"); p != `"/opt/my tools/helios"` {
		t.Errorf("spaced path: %s", p)
	}
	if p := hookProgram("/opt/helios"); p != "/opt/helios" {
		t.Errorf("plain path: %s", p)
	}
}

// A turn end that follows no prompt, as after Qwen Code's scheduled task or a
// Cline subagent, counts nothing; one after a prompt or its edits does.
func TestStrayTurnEnd(t *testing.T) {
	at := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	end := func(tool string) sources.JournalEvent { return sources.JournalEvent{Time: at, Tool: tool, Session: "s"} }
	prompt := sources.JournalEvent{Event: "UserPromptSubmit", Human: true}
	for _, c := range []struct {
		name  string
		ev    sources.JournalEvent
		kind  string
		last  sources.JournalEvent
		found bool
		stray bool
	}{
		{"after a prompt", end("qwen"), "turn_end", prompt, true, false},
		{"first in its session", end("qwen"), "turn_end", sources.JournalEvent{}, false, true},
		{"after another turn end", end("qwen"), "turn_end", sources.JournalEvent{Event: "Stop"}, true, true},
		{"after Windsurf's edit", end("windsurf"), "turn_end", sources.JournalEvent{Event: "post_write_code"}, true, false},
		{"after Gemini CLI's nudge", end("gemini"), "turn_end", sources.JournalEvent{Event: "BeforeAgent"}, true, true},
		{"Claude Code's are not gated", end("claude-code"), "turn_end", sources.JournalEvent{}, false, false},
		{"a prompt is never stray", end("qwen"), "prompt", sources.JournalEvent{}, false, false},
	} {
		if got := strayTurnEnd(c.ev, c.kind, c.last, c.found); got != c.stray {
			t.Errorf("%s: stray = %v", c.name, got)
		}
	}
}

// Hook commands start helios in sh, cmd, Git Bash, and PowerShell alike.
func TestHookProgram(t *testing.T) {
	for _, c := range []struct{ exe, plain, ps string }{
		{"/opt/helios", "/opt/helios", "/opt/helios"},
		{"/home/John Doe/.local/bin/helios", `"/home/John Doe/.local/bin/helios"`, `& "/home/John Doe/.local/bin/helios"`},
	} {
		if p := hookProgram(c.exe); p != c.plain {
			t.Errorf("hookProgram(%q) = %s", c.exe, p)
		}
		if p := powershellProgram(c.exe); p != c.ps {
			t.Errorf("powershellProgram(%q) = %s", c.exe, p)
		}
		// doctor reads the program back from either form.
		if got := commandExe(c.ps + " hook cursor"); got != c.exe {
			t.Errorf("commandExe of %q = %q", c.ps, got)
		}
	}
	// On Windows, Cline's script hands its stdin to helios, whatever the path.
	path, script := clineHookFile("C:/Users/O'Neil/Documents/Cline/Hooks", "C:/Users/O'Neil/helios.exe", "TaskComplete", "windows")
	if !strings.HasSuffix(path, "TaskComplete.ps1") || !strings.Contains(script, `$input | & 'C:/Users/O''Neil/helios.exe' hook cline -event TaskComplete`) {
		t.Errorf("Windows Cline hook %s:\n%s", path, script)
	}
}

func TestSetListHooks(t *testing.T) {
	theirs := `{"hooks":{"post_cascade_response":[{"command":"say done","show_output":true}]}}`
	add := windsurfHookEntries("/opt/helios")
	next, changed, err := setListHooks([]byte(theirs), "windsurf", add, nil)
	if err != nil || !changed {
		t.Fatal(changed, err)
	}
	var doc struct {
		Hooks map[string][]map[string]any `json:"hooks"`
	}
	json.Unmarshal(next, &doc)
	if len(doc.Hooks["post_cascade_response"]) != 2 || doc.Hooks["post_cascade_response"][0]["command"] != "say done" || doc.Hooks["pre_user_prompt"][0]["command"] != "/opt/helios hook windsurf" {
		t.Errorf("after install: %s", next)
	}
	if _, changed, _ := setListHooks(next, "windsurf", add, nil); changed {
		t.Error("rerunning setup changed hooks.json again")
	}
	if back, _, _ := setListHooks(next, "windsurf", nil, nil); !sameJSON(back, []byte(theirs)) {
		t.Errorf("after removal: %s", back)
	}
}
