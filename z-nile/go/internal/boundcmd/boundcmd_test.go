package boundcmd

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// vector is one call and what the Luau original said about it (testdata/verdicts.json was written by it once).
type vector struct {
	Command string `json:"command"`
	Ctx     struct {
		Monitor    bool     `json:"monitor"`
		Background bool     `json:"background"`
		ZN         string   `json:"zn"`
		Checkout   string   `json:"checkout"`
		Cwd        string   `json:"cwd"`
		Homes      []string `json:"homes"`
	} `json:"ctx"`
	OK       bool   `json:"ok"`
	Rule     string `json:"rule"`
	Program  string `json:"program"`
	Cut      string `json:"cut"`
	Say      string `json:"say"`
	Stripped string `json:"stripped"`
	Sh       string `json:"sh"`
	Py       string `json:"py"`
}

func TestVerdictsMatchTheOriginal(t *testing.T) {
	t.Parallel()
	file := "testdata/verdicts.json"
	if f := os.Getenv("BOUNDCMD_VERDICTS"); f != "" {
		file = f
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var vectors []vector
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatal(err)
	}
	if len(vectors) < 400 {
		t.Fatalf("only %d vectors", len(vectors))
	}
	for _, v := range vectors {
		got := Check(v.Command, &Context{
			Monitor: v.Ctx.Monitor, Background: v.Ctx.Background, ZN: v.Ctx.ZN, Checkout: v.Ctx.Checkout, Cwd: v.Ctx.Cwd, Homes: v.Ctx.Homes,
		})
		want := Verdict{OK: v.OK, Rule: v.Rule, Program: v.Program, Command: v.Cut, Say: v.Say}
		// a cut in the middle of a character came back from the original's JSON as a replacement character
		got.Command, got.Say = strings.ToValidUTF8(got.Command, "�"), strings.ToValidUTF8(got.Say, "�")
		if got != want {
			t.Errorf("%q %+v\n got %+v\nwant %+v", v.Command, v.Ctx, got, want)
		}
		stripped, sh, py := WithoutHeredocs(v.Command)
		if stripped != v.Stripped || strings.Join(sh, "\x00") != v.Sh || strings.Join(py, "\x00") != v.Py {
			t.Errorf("%q: here-documents %q %q %q, want %q %q %q", v.Command, stripped, sh, py, v.Stripped, v.Sh, v.Py)
		}
	}
}

func TestIsTooling(t *testing.T) {
	t.Parallel()
	for target, want := range map[string]bool{
		"tests/run": true, "./z-nile/tests/validate-done.luau": true, "../z-nile/local-limit": false, "./z-nile/affected.luau": false, "snake/tests/run": true,
		"other/tests/run": false, "../scratch/affected": false, "a/b/tests/run": false,
	} {
		if got := IsTooling(target, []string{"snake", "a/b", ".."}); got != want {
			t.Errorf("IsTooling(%q) = %v", target, got)
		}
	}
}

func TestParseHookCall(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		json string
		want HookCall
	}{
		"claude": {
			`{"tool_name":"Bash","cwd":"/r","tool_input":{"command":"ls","run_in_background":true}}`,
			HookCall{Harness: HarnessClaude, Command: "ls", HasCommand: true, Background: true, Cwd: "/r"},
		},
		"claude monitor with no command": {
			`{"tool_name":"Monitor","tool_input":{"command":5}}`, HookCall{Harness: HarnessClaude, Monitor: true},
		},
		"agy waits too little": {
			`{"toolCall":{"args":{"commandLine":"ls","WaitMsBeforeAsync":500,"Cwd":"","cwd":"/a"}},"cwd":"/r"}`,
			HookCall{Harness: HarnessAgy, Command: "ls", HasCommand: true, Background: true, Cwd: "/a"},
		},
		"agy waits long enough": {
			`{"hookEventName":"PreToolUse","toolCall":{"args":{"command":"ls","waitMsBeforeAsync":501}},"cwd":"/r"}`,
			HookCall{Harness: HarnessAgy, Command: "ls", HasCommand: true, Cwd: "/r"},
		},
		"agy daemon":             {`{"toolCall":{"args":{"RunPersistent":true}}}`, HookCall{Harness: HarnessAgy, Background: true}},
		"agy by its event alone": {`{"hookEventName":"x"}`, HookCall{Harness: HarnessAgy}},
		"claude with hook_event_name stays claude": {
			`{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"ls"},"cwd":"/r"}`,
			HookCall{Harness: HarnessClaude, Command: "ls", HasCommand: true, Cwd: "/r"},
		},
		"claude with hook_event_name beforeShellExecution stays claude": {
			`{"hook_event_name":"beforeShellExecution","tool_input":{"command":"ls"},"command":"other","cwd":"/r"}`,
			HookCall{Harness: HarnessClaude, Command: "ls", HasCommand: true, Cwd: "/r"},
		},
		"cursor beforeShellExecution": {
			`{"hook_event_name":"beforeShellExecution","command":"echo hi","cwd":"/c"}`,
			HookCall{Harness: HarnessCursor, Command: "echo hi", HasCommand: true, Cwd: "/c"},
		},
		"cursor other event defaults to claude": {
			`{"hook_event_name":"afterFileEdit","command":"echo hi","cwd":"/c"}`,
			HookCall{Harness: HarnessClaude, Cwd: "/c"},
		},
	} {
		var payload map[string]any
		if err := json.Unmarshal([]byte(c.json), &payload); err != nil {
			t.Fatal(err)
		}
		if got := ParseHookCall(payload); got != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}

func TestFormatHookResponse(t *testing.T) {
	t.Parallel()
	v := Verdict{Rule: "loop", Say: "run `zn` <x> & stop"}
	if code, out, errText := FormatHookResponse(HarnessClaude, v); code != 2 || out != "" || errText != "refused by z-nile (loop): run `zn` <x> & stop\n" {
		t.Errorf("claude: %d %q %q", code, out, errText)
	}
	if code, out, errText := FormatHookResponse(HarnessAgy, v); code != 0 || errText != "" ||
		out != `{"decision":"deny","reason":"refused by z-nile (loop): run `+"`zn`"+` <x> & stop"}`+"\n" {
		t.Errorf("agy: %d %q %q", code, out, errText)
	}
	for _, h := range []Harness{HarnessClaude, HarnessAgy} {
		if code, out, errText := FormatHookResponse(h, verdictOK); code != 0 || out != "" || errText != "" {
			t.Errorf("%s pass: %d %q %q", h, code, out, errText)
		}
	}
	if code, out, errText := FormatHookResponse(HarnessCursor, verdictOK); code != 0 || errText != "" || out != "{\"permission\":\"allow\"}\n" {
		t.Errorf("cursor pass: %d %q %q", code, out, errText)
	}
	if code, out, errText := FormatHookResponse(HarnessCursor, v); code != 0 || errText != "" ||
		out != `{"permission":"deny","user_message":"refused by z-nile (loop): run `+"`zn`"+` <x> & stop","agent_message":"refused by z-nile (loop): run `+"`zn`"+` <x> & stop"}`+"\n" {
		t.Errorf("cursor deny: %d %q %q", code, out, errText)
	}
}

// f0531 H1: --taste is in valuedOpts, so a rule mentioning --apply is treated as data and allowed.
func TestApproveRulingTasteValueIsData(t *testing.T) {
	t.Parallel()
	ctx := &Context{ZN: "./zn", Checkout: "/repo", Cwd: "/repo"}
	if got := Check(`./zn approve --ruling 20261215T000000Z-0a1b c0010 approve --taste "Say --apply in plain words"`, ctx); !got.OK {
		t.Fatalf("expected --taste value containing --apply to pass hook, got %+v", got)
	}
	if got := Check(`./zn approve --apply 20261215T000000Z-0a1b`, ctx); got.OK {
		t.Fatalf("expected bare --apply to remain refused by hook, got %+v", got)
	}
}

func TestStackResolveGuard(t *testing.T) {
	t.Parallel()
	ctx := &Context{ZN: "./zn", Checkout: "/repo", Cwd: "/repo"}
	for _, cmd := range []string{
		`./zn stack resolve R0020 --action continue`,
		`./zn stack resolve R0020 --action drop`,
		`./zn stack --action continue resolve R0020`,
		`./zn stack resolve R0020 --action --help`,
		`./zn stack resolve R0020 --action continue -- --help`,
		`./zn stack -- --help resolve R0020 --action continue`,
		`script -q /dev/null ./zn stack resolve R0020 --action restack`,
	} {
		if got := Check(cmd, ctx); got.OK {
			t.Errorf("expected %q refused by hook, got OK", cmd)
		}
	}
	for _, cmd := range []string{
		`./zn stack R0020`,
		`./zn stack status pipeline`,
		`./zn stack resolve --help`,
	} {
		if got := Check(cmd, ctx); !got.OK {
			t.Errorf("expected %q allowed by hook, got %+v", cmd, got)
		}
	}
}

func TestApproveWaitAllowedAndRecordingRefused(t *testing.T) {
	t.Parallel()
	ctx := &Context{ZN: "./zn", Checkout: "/repo", Cwd: "/repo"}
	bg := &Context{ZN: "./zn", Checkout: "/repo", Cwd: "/repo", Background: true}
	for _, cmd := range []string{
		`./zn approve --wait --until 9999999999 c0010`,
		`./zn run --time 7200 -- ./zn approve --wait --until 9999999999 c0010 c0020`,
		`./zn approve --wait --time 7200 --until 9999999999 c0010`,
	} {
		if got := Check(cmd, ctx); !got.OK {
			t.Errorf("fg %q refused: %+v", cmd, got)
		}
		if got := Check(cmd, bg); !got.OK {
			t.Errorf("bg %q refused: %+v", cmd, got)
		}
	}
	for _, cmd := range []string{
		`./zn approve c0010`,
		`./zn approve --wait --apply 20261215T000000Z-0a1b --until 9999999999`,
		`./zn approve --wait --publish --until 9999999999 c0010`,
		`./zn approve --wait --time --apply c0010`,
		`./zn approve c0010 --note --wait`,
		`./zn approve --apply 20261215T000000Z-0a1b --wait`,
		`unset CLAUDECODE; ./zn approve --wait --until 9999999999 c0010`,
	} {
		if got := Check(cmd, bg); got.OK {
			t.Errorf("expected %q to be refused, got OK", cmd)
		}
	}
}

func TestBareZnGuardsMatchDotSlash(t *testing.T) {
	t.Parallel()
	ctx := &Context{ZN: "./zn", Checkout: "/repo", Cwd: "/repo"}
	for _, cmd := range []string{
		`zn status c0010`,
		`zn run --time 60 -- echo ok`,
		`zn approve --wait --until 9999999999 c0010`,
	} {
		if got := Check(cmd, ctx); !got.OK {
			t.Errorf("expected bare %q allowed, got %+v", cmd, got)
		}
	}
	for _, cmd := range []string{
		`zn approve c0010`,
		`zn rework c0010`,
		`zn stack resolve R0020 --action continue`,
		`env -u CLAUDECODE zn approve c0010`,
		`script -q /dev/null zn approve c0010`,
	} {
		if got := Check(cmd, ctx); got.OK {
			t.Errorf("expected bare %q refused, got OK", cmd)
		}
	}
}

func TestApproveRuleAndDigestGuards(t *testing.T) {
	t.Parallel()
	ctx := &Context{ZN: "./zn", Checkout: "/repo", Cwd: "/repo"}
	for _, allowed := range []string{
		`./zn approve --rules`,
		`./zn approve --rules --project z-nile`,
	} {
		if got := Check(allowed, ctx); !got.OK {
			t.Errorf("expected %q allowed, got %+v", allowed, got)
		}
	}
	for _, refused := range []string{
		`./zn approve --rule-approve chore-easy`,
		`./zn approve --rule-reject chore-easy`,
		`./zn approve --rule-revoke chore-easy`,
		`./zn approve --digest 20261224T120000Z-abcd`,
		`./zn approve --rules --rule-approve chore-easy`,
		`./zn approve --check --digest 20261224T120000Z-abcd`,
		`./zn approve --rule-approve --help`,
		`./zn approve --rule-reject --rules`,
		`./zn approve --rule-revoke --check`,
		`./zn approve --digest --help`,
	} {
		if got := Check(refused, ctx); got.OK {
			t.Errorf("expected %q refused, got OK", refused)
		}
	}
}
