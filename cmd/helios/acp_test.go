package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/part-avocado/helios/internal/sources"
)

func TestAcpToolName(t *testing.T) {
	for cmd, want := range map[string]string{
		"/usr/local/bin/devin --profile acp":           "devin",
		`C:\Tools\Gemini.exe --experimental-acp`:       "gemini",
		"npx -y @zed-industries/claude-code-acp@0.5.1": "claude-code-acp",
		"bunx":           "bunx",
		"/opt/my_agent!": "my-agent",
	} {
		args := strings.Fields(cmd)
		if got := acpToolName(args[0], args[1:]); got != want {
			t.Errorf("%q: %q, want %q", cmd, got, want)
		}
	}
}

// A connection records a person's prompt and the end of its turn, in ACP v1
// and v2, and nothing for an open session nobody prompts, a client's own
// chores, or an idle repeated before the work began.
func TestAcpWatch(t *testing.T) {
	for _, v2 := range []bool{false, true} {
		dir := t.TempDir()
		t.Setenv("HELIOS_DATA_DIR", dir)
		w := newAcpWatch("devin")
		c := func(s string) { w.fromClient([]byte(s)) }
		a := func(s string) { w.fromAgent([]byte(s)) }
		up := func(sid, u string) {
			a(`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"` + sid + `","update":` + u + `}}`)
		}
		c(`{"jsonrpc":"2.0","id":1,"method":"session/new","params":{"cwd":"/w/app"}}`)
		a(`{"jsonrpc":"2.0","id":1,"result":{"sessionId":"s1"}}`)
		c(`{"jsonrpc":"2.0","id":2,"method":"session/new","params":{"cwd":"/tmp/t3-acp-text-x1"}}`)
		a(`{"jsonrpc":"2.0","id":2,"result":{"sessionId":"chore"}}`)
		c(`{"jsonrpc":"2.0","id":3,"method":"session/new","params":{"cwd":"/w/idle"}}`)
		a(`{"jsonrpc":"2.0","id":3,"result":{"sessionId":"quiet"}}`)
		up("quiet", `{"sessionUpdate":"state_update","state":"idle"}`)
		c(`{"jsonrpc":"2.0","id":4,"method":"session/prompt","params":{"sessionId":"chore","prompt":[{"type":"text","text":"write a title"}]}}`)
		c(`{"jsonrpc":"2.0","id":5,"method":"session/prompt","params":{"sessionId":"s1","prompt":[{"type":"text","text":"fix the login form"}]}}`)
		if v2 {
			a(`{"jsonrpc":"2.0","id":5,"result":{"messageId":"m"}}`)
			up("s1", `{"sessionUpdate":"state_update","state":"idle"}`) // before the work began
		}
		up("s1", `{"sessionUpdate":"tool_call","toolCallId":"t","status":"in_progress","content":[{"type":"diff","path":"/w/app/a","oldText":"a\n","newText":"b\nc\n"}]}`)
		up("s1", `{"sessionUpdate":"tool_call_update","toolCallId":"t","status":"completed"}`)
		up("s1", `{"sessionUpdate":"tool_call_update","toolCallId":"t","status":"completed"}`) // counted once
		if v2 {
			up("s1", `{"sessionUpdate":"state_update","state":"running"}`)
			up("s1", `{"sessionUpdate":"state_update","state":"idle","stopReason":"end_turn","usage":{"inputTokens":7,"outputTokens":3}}`)
		} else {
			a(`{"jsonrpc":"2.0","id":5,"result":{"stopReason":"end_turn","usage":{"inputTokens":7,"outputTokens":3}}}`)
		}
		w.close()
		var got []string
		for _, ev := range sources.ReadJournalEvents(dir, time.Time{}) {
			b, _ := json.Marshal(map[string]any{"e": ev.Event, "s": ev.Session, "cwd": ev.Cwd, "h": ev.Human, "a": ev.Added, "r": ev.Removed, "in": ev.In})
			got = append(got, string(b))
		}
		want := []string{
			`{"a":0,"cwd":"/w/app","e":"prompt","h":true,"in":0,"r":0,"s":"s1"}`,
			`{"a":2,"cwd":"/w/app","e":"edit","h":false,"in":0,"r":1,"s":"s1"}`,
			`{"a":0,"cwd":"/w/app","e":"turn_end","h":false,"in":7,"r":0,"s":"s1"}`,
		}
		if len(got) != len(want) {
			t.Fatalf("v2=%v: got %v", v2, got)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("v2=%v event %d: %s, want %s", v2, i, got[i], want[i])
			}
		}
	}
}

// Setup wraps a local ACP command, leaves registry agents and agents counted
// elsewhere, and undoes its change exactly.
func TestSetT3Acp(t *testing.T) {
	orig := `{"providerInstances":{
		"devin":{"driver":"acpRegistry","config":{"source":"local","commandPath":"dsh","commandArgs":["--profile","acp"]}},
		"codex-acp":{"driver":"acpRegistry","config":{"source":"local","commandPath":"/bin/codex-acp","commandArgs":[]}},
		"reg":{"driver":"acpRegistry","config":{"source":"registry","agentId":"kimi"}},
		"claude":{"driver":"claudeAgent","config":{"homePath":"~/.claude-work"}}},"other":1}`
	var settings map[string]json.RawMessage
	json.Unmarshal([]byte(orig), &settings)
	changed, registry, err := setT3Acp(settings, "/opt/helios", true)
	if err != nil || changed != 1 || registry != 1 {
		t.Fatalf("install: changed %d, registry %d, %v", changed, registry, err)
	}
	p := map[string]t3Provider{}
	json.Unmarshal(settings["providerInstances"], &p)
	if c := p["devin"].Config; c.CommandPath != "/opt/helios" || len(c.CommandArgs) != 5 || c.CommandArgs[2] != "dsh" || c.CommandArgs[4] != "acp" {
		t.Errorf("devin: %+v", c)
	}
	if c := p["codex-acp"].Config; c.CommandPath != "/bin/codex-acp" {
		t.Errorf("codex-acp, which Codex's logs count, was wrapped: %+v", c)
	}
	if changed, _, _ := setT3Acp(settings, "/opt/helios", true); changed != 0 {
		t.Errorf("a second install changed %d", changed)
	}
	if changed, _, _ := setT3Acp(settings, "", false); changed != 1 {
		t.Errorf("remove changed %d", changed)
	}
	out, _ := json.Marshal(settings)
	if !sameJSON([]byte(orig), out) {
		t.Errorf("remove left %s", out)
	}
}
