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
		if v.Command == "cd x && while true; do date; sleep 1; done" && v.Ctx.Monitor {
			// c0440: monitor only bounds runtime; a `;` after `cd` still runs in the original folder if `cd` fails.
			want = Verdict{
				OK:      false,
				Rule:    "cd",
				Program: "cd",
				Command: "while true",
				Say:     "a `;` after `cd` still runs the next command in the original folder if `cd` fails. Join every command after `cd` with `&&` throughout, or use an absolute path instead of `cd`.",
			}
		}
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

func TestApproveDryRunAllowedAndRecordingRefused(t *testing.T) {
	t.Parallel()
	ctx := &Context{ZN: "./zn", Checkout: "/repo", Cwd: "/repo"}
	bg := &Context{ZN: "./zn", Checkout: "/repo", Cwd: "/repo", Background: true}
	for _, cmd := range []string{
		`./zn approve --dry-run c0010`,
		`./zn approve c0010 c0020 --dry-run`,
		`./zn run --time 60 -- ./zn approve --dry-run c0010`,
		`zn approve --dry-run c0010`,
		`zn approve c0010 c0020 --dry-run`,
		`zn run --time 60 -- zn approve --dry-run c0010`,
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
		`./zn approve --dry-run --publish c0010`,
		`./zn approve --dry-run --apply 20261215T000000Z-0a1b`,
		`./zn approve --dry-run --rule-approve chore-easy`,
		`./zn approve --dry-run --digest 20261215T000000Z-0a1b`,
		`./zn approve c0010 --note --dry-run`,
		`./zn approve c0010 -- --dry-run`,
		`unset CLAUDECODE; ./zn approve --dry-run c0010`,
		`env -u CLAUDECODE zn approve --dry-run c0010`,
	} {
		if got := Check(cmd, ctx); got.OK {
			t.Errorf("expected %q to be refused, got OK", cmd)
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

func TestCheckCdChain(t *testing.T) {
	t.Parallel()
	ctx := &Context{ZN: "./zn", Checkout: "/repo", Cwd: "/repo"}
	refused := []struct {
		name    string
		cmd     string
		wantOp  string
		monitor bool
	}{
		{"semicolon after cd", "cd x; echo hi", ";", false},
		{"newline after cd", "cd x\necho hi", "newline", false},
		{"or after cd", "cd x || echo hi", "||", false},
		{"single ampersand after cd", "cd x & wait", "&", false},
		{"pipe directly after cd", "cd x | tail -5", "|", false},
		{"pipe-and directly after cd", "cd x |& tail -5", "|&", false},
		{"semicolon after && step", "cd x && make; echo hi", ";", false},
		{"or after && step", "cd x && make || echo hi", "||", false},
		{"newline after && step", "cd x && make\necho hi", "newline", false},
		{"single ampersand after && step", "cd x && make & wait", "&", false},
		{"second cd direct pipe", "cd x && make && cd y | tail -5", "|", false},
		{"second cd direct pipe-and", "cd x && make && cd y |& tail -5", "|&", false},
		{"command prefix cd", "command cd x; echo hi", ";", false},
		{"env assignment cd", "FOO=1 cd x; echo hi", ";", false},
		{"full path cd", "/usr/bin/cd x; echo hi", ";", false},
		{"nested sh -c", `sh -c 'cd x; echo hi'`, ";", false},
		{"nested bash -c", `bash -c 'cd x || echo hi'`, "||", false},
		{"eval", `eval 'cd x; echo hi'`, ";", false},
		{"command substitution", `echo $(cd x; echo hi)`, ";", false},
		{"backticks", "echo `cd x; echo hi`", ";", false},
		{"shell heredoc", "cd x && bash <<EOF\ncd y; echo hi\nEOF", ";", false},
		{"monitor mode", "cd x && while true; do date; sleep 1; done", ";", true},
		{"post-heredoc command", "cd x && cat > f <<EOF\na; b\nEOF\necho after", "newline", false},
	}
	for _, tc := range refused {
		c := *ctx
		c.Monitor = tc.monitor
		got := Check(tc.cmd, &c)
		if got.OK || got.Rule != "cd" || got.Program != "cd" {
			t.Errorf("%s (%q): got %+v, want refused rule=cd program=cd", tc.name, tc.cmd, got)
			continue
		}
		if !strings.Contains(got.Say, "`"+tc.wantOp+"`") {
			t.Errorf("%s (%q): say %q missing operator %q", tc.name, tc.cmd, got.Say, tc.wantOp)
		}
		if !strings.Contains(got.Say, "&&") || !strings.Contains(strings.ToLower(got.Say), "absolute path") {
			t.Errorf("%s (%q): say %q must advise && and absolute path", tc.name, tc.cmd, got.Say)
		}
	}

	allowed := []struct {
		name string
		cmd  string
	}{
		{"unbroken && chain", "cd x && make && echo ok"},
		{"pipe inside && step", "cd x && make | tail -5"},
		{"pipe-and inside && step", "cd x && make |& tail -5"},
		{"multiple cd joined by &&", "cd x && make && cd y && echo ok"},
		{"operator before first cd", "echo hi; cd x && make"},
		{"trailing semicolon", "cd x && make;"},
		{"trailing newline", "cd x\n"},
		{"trailing newline after heredoc", "cd x && cat > f <<'EOF'\na; b\nEOF\n"},
		{"quoted semicolon", `cd x && git commit -m "fix; tidy"`},
		{"single-quoted operators", `cd x && echo 'a; b || c & d'`},
		{"comment with semicolon", "cd x && echo ok # a; b"},
		{"redirections", "cd x && make 2>&1 | tail -5 && make &>log"},
		{"cd-free command substitution", `cd x && echo $(echo a; echo b)`},
	}
	for _, tc := range allowed {
		if got := Check(tc.cmd, ctx); !got.OK {
			t.Errorf("%s (%q): expected allowed, got %+v", tc.name, tc.cmd, got)
		}
	}

	// Higher-priority rules must not be masked by cd.
	priority := []struct {
		cmd      string
		wantRule string
	}{
		{"cd x; ./zn approve c0010", "approve"},
		{"cd x && while true; do date; sleep 1; done", "loop"},
		{`sh -lc "cd d; lune run x.luau"`, "unbounded"},
	}
	for _, tc := range priority {
		got := Check(tc.cmd, ctx)
		if got.OK || got.Rule != tc.wantRule {
			t.Errorf("priority %q: got %+v, want rule=%s", tc.cmd, got, tc.wantRule)
		}
	}
}

func TestSplitLineContinuationElision(t *testing.T) {
	t.Parallel()
	ctx := &Context{ZN: "./zn", Checkout: "/repo", Cwd: "/repo"}

	// Mid-word continuation merges into `cd`.
	p := split("c\\\nd x; make")
	if len(p.commands) != 2 || strings.Join(p.commands[0], " ") != "cd x" || p.ends[0] != ";" {
		t.Fatalf("mid-word continuation split = commands:%v ends:%v", p.commands, p.ends)
	}
	if got := Check("c\\\nd x; make", ctx); got.OK || got.Rule != "cd" {
		t.Errorf("mid-word continuation Check = %+v, want rule=cd", got)
	}

	// Continuation after `&&` with and without indentation.
	for _, cmd := range []string{
		"echo hi && \\\ncd x; echo after",
		"echo hi && \\\n  cd x; echo after",
		"cd x && make && \\\ncd y | tail -5",
	} {
		if got := Check(cmd, ctx); got.OK || got.Rule != "cd" {
			t.Errorf("continuation %q: got %+v, want rule=cd", cmd, got)
		}
	}

	// Continuation before a comment line still leaves the real newline separator.
	if got := Check("cd x \\\n# comment\nmake", ctx); got.OK || got.Rule != "cd" || !strings.Contains(got.Say, "`newline`") {
		t.Errorf("continuation before comment: got %+v, want rule=cd with newline", got)
	}

	// Escaped backslash before newline keeps the newline separator.
	p = split("echo hi \\\\\nmake")
	if len(p.commands) != 2 || p.ends[0] != "\n" {
		t.Errorf("escaped backslash before newline: commands:%v ends:%v", p.commands, p.ends)
	}

	// Trailing backslash at EOF does not panic and allows command.
	if got := Check("cd x && echo ok \\", ctx); !got.OK {
		t.Errorf("trailing backslash: got %+v, want OK", got)
	}

	// Continuation joining `cd` with `&&` is allowed.
	if got := Check("echo hi && \\\ncd x && make", ctx); !got.OK {
		t.Errorf("continuation && cd && make: got %+v, want OK", got)
	}
}

func TestSplitGroupOperatorCarryOver(t *testing.T) {
	t.Parallel()
	ctx := &Context{ZN: "./zn", Checkout: "/repo", Cwd: "/repo"}

	refused := []struct {
		cmd    string
		wantOp string
	}{
		{"{ cd x && make } || echo after", "||"},
		{"{ cd x && make }\necho after", "newline"},
		{"{ cd x } | tail -5", "|"},
		{"{ cd x } |& tail -5", "|&"},
		{"{ { cd x && make } }; echo after", ";"},
		{"( { cd x && make } ); echo after", ";"},
		{"{ (cd x && make) }; echo after", ";"},
		{"( (cd x && make) ); echo after", ";"},
		{"{ cd x && make; }; echo after", ";"},
		{"{ cd x && make; } || echo after", "||"},
		{"{ cd x && make; }\necho after", "newline"},
		{"{ cd x; } | tail -5", "|"},
		{"{ cd x && make; } > log; echo after", ";"},
		{"{ { cd x && make; }; }; echo after", ";"},
		{"{ cd x; make; } && echo ok", ";"},
		{"cd x && { make; echo bad; } && echo ok", ";"},
		{"{ cd x & } && echo ok", "&"},
	}
	for _, tc := range refused {
		got := Check(tc.cmd, ctx)
		if got.OK || got.Rule != "cd" || !strings.Contains(got.Say, "`"+tc.wantOp+"`") {
			t.Errorf("%q: got %+v, want rule=cd op=%s", tc.cmd, got, tc.wantOp)
		}
	}

	allowed := []string{
		"{ cd x && make } && echo ok",
		"{ cd x && make } | tail -5",
		"{ cd x && make; } && echo ok",
		"{ cd x && make\n} && echo ok",
		"cd x && { make; } && echo ok",
		"{ cd x && make; } | tail -5",
		"{ { cd x && make; }; } && echo ok",
		"{ cd x && make; } > log",
		"(cd x && make) && echo ok",
		"(cd x && make) | tail -5",
		"cd x && make;\n",
	}
	for _, cmd := range allowed {
		if got := Check(cmd, ctx); !got.OK {
			t.Errorf("%q: expected allowed, got %+v", cmd, got)
		}
	}

	// Existing `{ cmd; }&` behavior stays intact.
	p := split("{ echo hi; }&")
	if len(p.ends) == 0 || p.ends[len(p.ends)-1] != "&" {
		t.Errorf("brace background: ends=%v, want last &", p.ends)
	}
}

func TestCheckCdChainZnRun(t *testing.T) {
	t.Parallel()
	unfenced := &Context{ZN: "./zn", Checkout: "/repo", Cwd: "/repo"}
	fenced := &Context{
		ZN:       "./zn",
		Checkout: "/repo/.worktree/R0489",
		Cwd:      "/repo",
		MainRoot: "/repo",
		Worktree: "/repo/.worktree/R0489",
	}
	contexts := []struct {
		name string
		ctx  *Context
	}{
		{"unfenced", unfenced},
		{"main-fenced", fenced},
	}

	refused := []struct {
		name   string
		cmd    string
		wantOp string
	}{
		{"sh -c semicolon", `./zn run --time 60 -- sh -c 'cd x; ./zn gate'`, ";"},
		{"bash -c or", `./zn run --time 60 -- bash -c 'cd x || echo bad'`, "||"},
		{"bash -c -- semicolon", `./zn run --time 60 -- bash -c -- 'cd x; make'`, ";"},
		{"eval semicolon", `./zn run --time 60 -- eval 'cd x; make'`, ";"},
		{"sh -c direct pipe", `./zn run --time 60 -- sh -c 'cd x | tail -5'`, "|"},
		{"sh -c cmd subst", `./zn run --time 60 -- sh -c 'echo $(cd x; make)'`, ";"},
		{"caffeinate sh -c", `./zn run --time 60 -- caffeinate -t 30 sh -c 'cd x; make'`, ";"},
		{"nested zn run", `./zn run --time 60 -- ./zn run --time 30 -- sh -c 'cd x; make'`, ";"},
		{"sh -c while loop after cd", `./zn run --time 60 -- sh -c 'cd x && while true; do sleep 1; done'`, ";"},
		{"sh -c shell heredoc", "./zn run --time 60 -- sh -c \"cd x && bash <<EOF\ncd y; echo hi\nEOF\"", ";"},
		{"env prefix sh -c", `./zn run --time 60 -- env FOO=1 sh -c 'cd x; make'`, ";"},
		{"bare zn run sh -c", `zn run --time 60 -- sh -c 'cd x; make'`, ";"},
	}
	for _, c := range contexts {
		for _, tc := range refused {
			got := Check(tc.cmd, c.ctx)
			if got.OK || got.Rule != "cd" || got.Program != "cd" {
				t.Errorf("%s %s (%q): got %+v, want refused rule=cd program=cd", c.name, tc.name, tc.cmd, got)
				continue
			}
			if !strings.Contains(got.Say, "`"+tc.wantOp+"`") {
				t.Errorf("%s %s (%q): say %q missing operator %q", c.name, tc.name, tc.cmd, got.Say, tc.wantOp)
			}
			if !strings.Contains(got.Say, "&&") || !strings.Contains(strings.ToLower(got.Say), "absolute path") {
				t.Errorf("%s %s (%q): say %q must advise && and absolute path", c.name, tc.name, tc.cmd, got.Say)
			}
		}
	}

	allowed := []string{
		`./zn run --time 60 -- sh -c 'cd x && make'`,
		`./zn run --time 60 -- sh -c 'while true; do sleep 1; done'`,
		`./zn run --time 60 -- python3 -c 'while True: pass'`,
		"./zn run --time 60 -- sh -c \"cd x && cat <<EOF\na; b\nEOF\"",
		`./zn run --time 60 -- sh -c 'cd x && make | tail -5'`,
		`./zn run --time 60 -- echo ok`,
	}
	for _, c := range contexts {
		for _, cmd := range allowed {
			if got := Check(cmd, c.ctx); !got.OK {
				t.Errorf("%s (%q): expected allowed, got %+v", c.name, cmd, got)
			}
		}
	}

	// Priority: main-checkout and approve keep precedence over cd.
	if got := Check(`./zn run --time 60 -- sh -c 'cd x; git restore README.md'`, fenced); got.OK || got.Rule != "main-checkout" {
		t.Errorf("main-fenced priority: got %+v, want rule=main-checkout", got)
	}
	if got := Check(`./zn run --time 60 -- ./zn approve c0010`, unfenced); got.OK || got.Rule != "approve" {
		t.Errorf("approve priority: got %+v, want rule=approve", got)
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

func TestModelConsentGuards(t *testing.T) {
	t.Parallel()
	ctx := &Context{ZN: "./zn", Checkout: "/repo", Cwd: "/repo"}
	for _, allowed := range []string{
		`./zn model design --risk normal --cli grok`,
		`./zn model --can --cli agy`,
		`./zn model ultra --cli kimi`,
	} {
		if got := Check(allowed, ctx); !got.OK {
			t.Errorf("expected %q allowed, got %+v", allowed, got)
		}
	}
	for _, refused := range []string{
		`./zn model --consent grok`,
		`./zn model --consent=agy`,
		`./zn model --consent --can`,
		`script -q /dev/null ./zn model --consent grok`,
		`unset CLAUDECODE && ./zn model --consent grok`,
		`env -u CLAUDECODE ./zn model --consent grok`,
	} {
		if got := Check(refused, ctx); got.OK {
			t.Errorf("expected %q refused, got OK", refused)
		}
	}
}

func TestRuleGuards(t *testing.T) {
	t.Parallel()
	ctx := &Context{ZN: "./zn", Checkout: "/repo", Cwd: "/repo"}
	for _, allowed := range []string{
		`./zn rule --help`,
		`./zn rule -h`,
	} {
		if got := Check(allowed, ctx); !got.OK {
			t.Errorf("expected %q allowed, got %+v", allowed, got)
		}
	}
	for _, refused := range []string{
		`./zn rule c0010 "idea-review-001 F1" --note "proceed"`,
		`./zn rule c0010 F1 --note "ok"`,
		`./zn rule`,
		`./zn rule c0010 F1 --note "--help"`,
		`./zn rule --check c0010 F1 --note "ok"`,
		`script -q /dev/null ./zn rule c0010 F1 --note "ok"`,
		`unset CLAUDECODE && ./zn rule c0010 F1 --note "ok"`,
	} {
		if got := Check(refused, ctx); got.OK {
			t.Errorf("expected %q refused, got OK", refused)
		}
	}
}
