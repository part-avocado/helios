package main

import (
	"encoding/json"
	"os"
	"path/filepath"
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

// Setup wraps an ACP agent added in Paseo's settings, leaves agents counted
// elsewhere and Paseo's own providers, and undoes its change exactly. A
// provider's own Claude Code home is read too.
func TestSetPaseoAcp(t *testing.T) {
	orig := `{"version":1,"agents":{"providers":{
		"devin":{"extends":"acp","label":"Devin","command":["dsh","--profile","acp"]},
		"gemini":{"extends":"acp","label":"Google Gemini","command":["npx","-y","@google/gemini-cli@0.65.0","--acp"],"env":{}},
		"claude-work":{"extends":"claude","label":"Claude (Work)","env":{"CLAUDE_CONFIG_DIR":"~/.claude-work"}},
		"copilot":{"enabled":false},"bad":false}},"daemon":{"listen":"127.0.0.1:6767"}}`
	var config map[string]json.RawMessage
	json.Unmarshal([]byte(orig), &config)
	if changed, err := setPaseoAcp(config, "/opt/helios", true); err != nil || changed != 1 {
		t.Fatalf("install: changed %d, %v", changed, err)
	}
	providers, _ := paseoProviders(config)
	cmd := func(id string) string {
		var p map[string]json.RawMessage
		json.Unmarshal(providers[id], &p)
		return string(p["command"])
	}
	if got := cmd("devin"); got != `["/opt/helios","acp","--","dsh","--profile","acp"]` {
		t.Errorf("devin: %s", got)
	}
	if got := cmd("gemini"); !strings.HasPrefix(got, `["npx"`) {
		t.Errorf("gemini, which its own hooks count, was wrapped: %s", got)
	}
	if changed, _ := setPaseoAcp(config, "/opt/helios", true); changed != 0 {
		t.Errorf("a second install changed %d", changed)
	}
	if changed, _ := setPaseoAcp(config, "/usr/bin/helios", true); changed != 1 {
		t.Errorf("after helios moved, install changed %d", changed)
	}
	if changed, _ := setPaseoAcp(config, "", false); changed != 1 {
		t.Errorf("remove changed %d", changed)
	}
	out, _ := json.Marshal(config)
	if !sameJSON([]byte(orig), out) {
		t.Errorf("remove left %s", out)
	}

	// Paseo drops extends from some agents it saves, such as goose: one
	// helios wrapped is still put back.
	var goose map[string]json.RawMessage
	json.Unmarshal([]byte(`{"agents":{"providers":{"goose":{"command":["/opt/helios","acp","--","goose","acp"]}}}}`), &goose)
	if changed, _ := setPaseoAcp(goose, "", false); changed != 1 {
		t.Errorf("remove changed %d of a wrapped agent without extends", changed)
	}
	if out, _ := json.Marshal(goose); !sameJSON([]byte(`{"agents":{"providers":{"goose":{"command":["goose","acp"]}}}}`), out) {
		t.Errorf("remove left %s", out)
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("PASEO_HOME", filepath.Join(home, ".paseo"))
	os.MkdirAll(paseoHome(), 0o700)
	os.WriteFile(paseoConfigPath(), []byte(orig), 0o600)
	if claude, codex := paseoHomes(); len(claude) != 1 || claude[0] != filepath.Join(home, ".claude-work") || len(codex) != 0 {
		t.Errorf("homes: claude %v, codex %v", claude, codex)
	}
}
