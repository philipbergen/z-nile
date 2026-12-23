package modelstep

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestParsePostureRecordAndOpusGate(t *testing.T) {
	t.Parallel()

	base := "# Claude 5.6 Posture Record\n\nopus_56_posture: %s\nopus_56_evidence: %s\nopus_56_pins: claude-opus-5-5\nsonnet_56_pins: claude-sonnet-5-6\nrefusal_failover: %s\n\n## Notes\nextra_body_line: ignored\n"

	for _, tc := range []struct {
		name     string
		posture  string
		evidence string
		failover string
		wantOK   bool
	}{
		{"blocked", "blocked", "none", "undecided", false},
		{"unrecorded", "unrecorded", "none", "neither", false},
		{"30-day no evidence", "30-day", "none", "older-claude", false},
		{"30-day NONE uppercase", "30-day", "NONE", "older-claude", false},
		{"30-day with evidence", "30-day", "acct-2026-12-22", "both", true},
		{"zdr with evidence", "zdr", "zdr-ticket-42", "cross-cli", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rec, err := ParsePostureRecord(fmt.Sprintf(base, tc.posture, tc.evidence, tc.failover), "posture.md")
			if err != nil {
				t.Fatalf("ParsePostureRecord(%s): unexpected err: %v", tc.name, err)
			}
			if got := rec.Opus56Allowed(); got != tc.wantOK {
				t.Fatalf("Opus56Allowed(%s) = %v, want %v (%+v)", tc.name, got, tc.wantOK, rec)
			}
		})
	}

	for _, tc := range []struct {
		name string
		text string
	}{
		{"whitespace evidence", "# H\n\nopus_56_posture: 30-day\nopus_56_evidence:    \nopus_56_pins: a\nsonnet_56_pins: b\nrefusal_failover: neither\n"},
		{"unknown header key", "# H\n\nfoo: bar\nopus_56_posture: blocked\nopus_56_evidence: none\nopus_56_pins: a\nsonnet_56_pins: b\nrefusal_failover: neither\n"},
		{"duplicate key", "# H\n\nopus_56_posture: blocked\nopus_56_posture: zdr\nopus_56_evidence: ev\nopus_56_pins: a\nsonnet_56_pins: b\nrefusal_failover: neither\n"},
		{"missing key", "# H\n\nopus_56_posture: blocked\nopus_56_evidence: none\nopus_56_pins: a\nrefusal_failover: neither\n"},
		{"out of set posture", "# H\n\nopus_56_posture: forever\nopus_56_evidence: ev\nopus_56_pins: a\nsonnet_56_pins: b\nrefusal_failover: neither\n"},
		{"out of set failover", "# H\n\nopus_56_posture: blocked\nopus_56_evidence: none\nopus_56_pins: a\nsonnet_56_pins: b\nrefusal_failover: auto\n"},
	} {
		t.Run("reject "+tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := ParsePostureRecord(tc.text, "posture.md"); err == nil {
				t.Fatalf("ParsePostureRecord(%s) succeeded, want error", tc.name)
			}
		})
	}

	// Zero-value PostureRecord fails closed.
	if (PostureRecord{}).Opus56Allowed() {
		t.Fatal("zero PostureRecord must fail closed")
	}
}

func TestSanitizeClaudeExtraBodyAndEnv(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name        string
		raw         string
		wantCleaned string
		wantChanged bool
	}{
		{"between_tools only", `{"thinking":{"type":"between_tools"}}`, "", true},
		{"disabled with extra key", `{"thinking":{"type":"disabled"},"foo":1}`, `{"foo":1}`, true},
		{"enabled untouched", `{"thinking":{"type":"enabled","budget_tokens":100}}`, `{"thinking":{"type":"enabled","budget_tokens":100}}`, false},
		{"adaptive untouched", `{"thinking":{"type":"adaptive"}}`, `{"thinking":{"type":"adaptive"}}`, false},
		{"invalid json untouched", `{not-json`, `{not-json`, false},
		{"json array untouched", `[1,2,3]`, `[1,2,3]`, false},
		{"thinking non-object untouched", `{"thinking":"disabled"}`, `{"thinking":"disabled"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ch := SanitizeClaudeExtraBody(tc.raw)
			if ch != tc.wantChanged {
				t.Fatalf("changed = %v, want %v (got %q)", ch, tc.wantChanged, got)
			}
			if tc.wantCleaned == "" {
				if got != "" {
					t.Fatalf("cleaned = %q, want empty", got)
				}
				return
			}
			if !tc.wantChanged {
				if got != tc.wantCleaned {
					t.Fatalf("cleaned = %q, want %q", got, tc.wantCleaned)
				}
				return
			}
			var gotMap, wantMap map[string]any
			if err := json.Unmarshal([]byte(got), &gotMap); err != nil {
				t.Fatalf("invalid cleaned json %q: %v", got, err)
			}
			_ = json.Unmarshal([]byte(tc.wantCleaned), &wantMap)
			if _, ok := gotMap["thinking"]; ok || gotMap["foo"] != wantMap["foo"] {
				t.Fatalf("got map %v, want %v", gotMap, wantMap)
			}
		})
	}

	orig := []string{
		"FOO=bar",
		`CLAUDE_CODE_EXTRA_BODY={"thinking":{"type":"between_tools"}}`,
		`CLAUDE_CODE_EXTRA_BODY={"thinking":{"type":"disabled"},"k":"v"}`,
		`CLAUDE_CODE_EXTRA_BODY={"thinking":{"type":"adaptive"}}`,
		"BAZ=qux",
	}
	snapshot := slices.Clone(orig)
	got, changed := SanitizeClaudeEnv(orig)
	if !changed {
		t.Fatal("expected SanitizeClaudeEnv to report changed=true")
	}
	if !slices.Equal(orig, snapshot) {
		t.Fatalf("SanitizeClaudeEnv mutated input slice: %v", orig)
	}
	want := []string{
		"FOO=bar",
		`CLAUDE_CODE_EXTRA_BODY={"k":"v"}`,
		`CLAUDE_CODE_EXTRA_BODY={"thinking":{"type":"adaptive"}}`,
		"BAZ=qux",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("SanitizeClaudeEnv = %v, want %v", got, want)
	}
}

func TestIsSchemaEnforcementFailure(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		stopReason string
		text       string
		want       bool
	}{
		{"schema_enforcement_failed", "", true},
		{"", "Error: SCHEMA_ENFORCEMENT_FAILED on output", true},
		{"", "schema enforcement failed for turn", true},
		{"", "HTTP 400: output schema mismatch", true},
		{"", "ValidationException: structured output invalid", true},
		{"", "400 json schema check failed", true},
		{"", "HTTP 400: invalid model id", false},
		{"", "HTTP 400: authentication failed", false},
		{"", "output schema looks fine", false},
		{"refusal", "output schema 400", true}, // text matches Bedrock schema text; caller checks refusal first
	} {
		if got := IsSchemaEnforcementFailure(tc.stopReason, tc.text); got != tc.want {
			t.Errorf("IsSchemaEnforcementFailure(%q, %q) = %v, want %v", tc.stopReason, tc.text, got, tc.want)
		}
	}
}

func TestClaude56StreamPrecedenceAndFinalAnswer(t *testing.T) {
	t.Parallel()

	// Assistant refusal with no trailing result line.
	noResultRefusal := `{"type":"assistant","message":{"id":"m1","stop_reason":"refusal","content":[{"type":"text","text":"draft"}],"usage":{"input_tokens":5,"output_tokens":2}}}`
	acc := feedAll(t, "claude-cli", noResultRefusal)
	if out, why := Finish(acc, true, "", "claude-cli"); out != OutcomeRefusal || why != "stop_reason: refusal" {
		t.Fatalf("no-result refusal = (%q, %q)", out, why)
	}
	if ans := FinalAnswer(noResultRefusal); ans != "" {
		t.Fatalf("FinalAnswer(no-result refusal) = %q, want empty", ans)
	}

	// Assistant schema_enforcement_failed followed by benign result preserves latched detail and blanks FinalAnswer.
	latchedSchema := `{"type":"assistant","message":{"id":"m1","stop_reason":"schema_enforcement_failed","content":[{"type":"text","text":"partial"}],"usage":{"input_tokens":5,"output_tokens":2}}}
{"type":"result","subtype":"success","is_error":false,"result":"done","modelUsage":{"claude-sonnet-5-6":{"inputTokens":11,"cacheCreationInputTokens":3,"outputTokens":4}}}`
	accS := feedAll(t, "claude-cli", strings.Split(latchedSchema, "\n")...)
	if out, why := Finish(accS, true, "", "claude-cli"); out != OutcomeSchemaEnforcementFailed || why != "stop_reason: schema_enforcement_failed" {
		t.Fatalf("latched schema = (%q, %q)", out, why)
	}
	if Tokens(accS) != 18 {
		t.Fatalf("Tokens(latched schema) = %d, want 18", Tokens(accS))
	}
	if ans := FinalAnswer(latchedSchema); ans != "" {
		t.Fatalf("FinalAnswer(latched schema) = %q, want empty", ans)
	}

	// Refusal wins over earlier schema_enforcement_failed and over quota words.
	refusalWins := `{"type":"assistant","message":{"id":"m1","stop_reason":"schema_enforcement_failed","content":[{"type":"text","text":"bad"}]}}
{"type":"result","subtype":"success","is_error":false,"stop_reason":"refusal","result":"rate limit 429 try again"}`
	accR := feedAll(t, "claude-cli", strings.Split(refusalWins, "\n")...)
	if out, _ := Finish(accR, true, "", "claude-cli"); out != OutcomeRefusal || accR.Quota != "" {
		t.Fatalf("refusalWins = (%q, quota=%q), want (refusal, quota=\"\")", out, accR.Quota)
	}

	// Error event with Bedrock 400 schema failure classifies cleanly without setting Quota.
	errEvent := `{"type":"assistant","message":{"id":"m1","content":[{"type":"text","text":"ok draft"}]}}
{"type":"error","error":"HTTP 400 ValidationException: json schema invalid"}`
	accE := feedAll(t, "claude-cli", strings.Split(errEvent, "\n")...)
	if out, _ := Finish(accE, false, "", "claude-cli"); out != OutcomeSchemaEnforcementFailed || accE.Quota != "" {
		t.Fatalf("error event schema = (%q, quota=%q)", out, accE.Quota)
	}
	if ans := FinalAnswer(errEvent); ans != "" {
		t.Fatalf("FinalAnswer(error event schema) = %q, want empty", ans)
	}

	// Normal assistant prose mentioning schema_enforcement_failed stays ok and keeps prose.
	normalProse := `{"type":"assistant","message":{"id":"m1","content":[{"type":"text","text":"handling schema_enforcement_failed errors"}]}}
{"type":"result","subtype":"success","is_error":false,"result":"handling schema_enforcement_failed errors","usage":{"input_tokens":5,"output_tokens":3}}`
	accN := feedAll(t, "claude-cli", strings.Split(normalProse, "\n")...)
	if out, _ := Finish(accN, true, "", "claude-cli"); out != "ok" {
		t.Fatalf("normal prose = %q, want ok", out)
	}
	if ans := FinalAnswer(normalProse); !strings.Contains(ans, "schema_enforcement_failed") {
		t.Fatalf("FinalAnswer(normal prose) = %q, want prose kept", ans)
	}

	// reader.limit must not return quota when StopReason is latched.
	r := &reader{
		req:     &RunRequest{Cap: 1000, StallSeconds: 10, ToolSeconds: 10, QuotaWaitSeconds: 5},
		acc:     &Acc{StopReason: OutcomeRefusal, Quota: "rate limit"},
		waiting: "try again",
		waited:  10 * time.Second,
		quiet:   20 * time.Second,
	}
	if out, why := r.limit(0, filepath.Join(t.TempDir(), "missing")); out != "stalled" {
		t.Fatalf("reader.limit with StopReason latched = (%q, %q), want stalled (never quota)", out, why)
	}
}

func TestFinishStderrBedrockAndRuntimeGuard(t *testing.T) {
	t.Parallel()
	if got, why := Finish(NewAcc(), false, "HTTP 400 ValidationException: output schema validation failed\n", "claude-cli"); got != OutcomeSchemaEnforcementFailed {
		t.Fatalf("Finish(claude bedrock stderr) = (%q, %q), want %q", got, why, OutcomeSchemaEnforcementFailed)
	}
	if got, why := Finish(NewAcc(), false, "HTTP 400: invalid model id\n", "claude-cli"); got != "failed" {
		t.Fatalf("Finish(claude unrelated 400 stderr) = (%q, %q), want failed", got, why)
	}
	if got, why := Finish(NewAcc(), false, "HTTP 400 ValidationException: output schema validation failed\n", "grok-cli"); got != "failed" {
		t.Fatalf("Finish(grok bedrock stderr) = (%q, %q), want failed", got, why)
	}
}

func TestDriveClaudeSchemaRetryAndRefusal(t *testing.T) {
	t.Parallel()

	// Retry once on claude-cli schema_enforcement_failed -> ok, with isolated state dirs "1" and "2".
	stateRoot := t.TempDir()
	counter := filepath.Join(t.TempDir(), "count")
	retryScript := fmt.Sprintf(`n=$(cat %s 2>/dev/null || echo 0); n=$((n+1)); echo "$n" > %s
if [ "$n" = "1" ]; then
  echo '{"type":"result","subtype":"success","is_error":false,"stop_reason":"schema_enforcement_failed","result":"bad"}'
else
  echo '{"type":"result","subtype":"success","result":"good","usage":{"input_tokens":4,"output_tokens":1}}'
fi
`, counter, counter)
	d := drive(t, "claude", "claude-cli", retryScript, func(req *DriveRequest) { req.StateDir = stateRoot })
	if d.Outcome != "ok" || len(d.Attempts) != 2 {
		t.Fatalf("Drive retry-to-ok = (%q, %d attempts), want (ok, 2)", d.Outcome, len(d.Attempts))
	}
	for _, sub := range []string{"1", "2"} {
		if _, err := os.Stat(filepath.Join(stateRoot, sub, "stdin")); err != nil {
			t.Fatalf("expected isolated state dir %s: %v", sub, err)
		}
	}

	// Persistent schema_enforcement_failed stops after 2 attempts.
	d2 := drive(t, "claude", "claude-cli", `echo '{"type":"result","subtype":"success","is_error":false,"stop_reason":"schema_enforcement_failed","result":"still bad"}'`, nil)
	if d2.Outcome != OutcomeSchemaEnforcementFailed || len(d2.Attempts) != 2 {
		t.Fatalf("Drive persistent schema failure = (%q, %d attempts), want (%q, 2)", d2.Outcome, len(d2.Attempts), OutcomeSchemaEnforcementFailed)
	}

	// Refusal never retries.
	d3 := drive(t, "claude", "claude-cli", `echo '{"type":"result","subtype":"success","is_error":false,"stop_reason":"refusal","result":"cannot comply"}'`, nil)
	if d3.Outcome != OutcomeRefusal || len(d3.Attempts) != 1 {
		t.Fatalf("Drive refusal = (%q, %d attempts), want (%q, 1)", d3.Outcome, len(d3.Attempts), OutcomeRefusal)
	}
}

func TestDriveSchemaRetryNonClaudeUntouched(t *testing.T) {
	t.Parallel()
	// Non-claude-cli runtime returning a real schema/error stream never retries.
	d := drive(t, "grok", "grok-cli", `echo '{"type":"error","error":"HTTP 400 ValidationException: output schema validation failed"}'; exit 1`+"\n", nil)
	if d.Outcome != "failed" || len(d.Attempts) != 1 {
		t.Fatalf("grok drive error = (%q, %d), want (failed, 1)", d.Outcome, len(d.Attempts))
	}

	// Verify Run passes sanitized env without mutating caller slice when extra key remains.
	adapter, err := Get("claude-cli")
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "extra.txt")
	binDir := fakeCLI(t, "claude", "printf '%s' \"${CLAUDE_CODE_EXTRA_BODY-UNSET}\" > "+out+"\necho '{\"type\":\"result\",\"subtype\":\"success\",\"result\":\"ok\"}'\n")
	callerEnv := []string{"HOME=" + t.TempDir(), "PATH=" + binDir + ":/usr/bin:/bin", `CLAUDE_CODE_EXTRA_BODY={"thinking":{"type":"disabled"},"foo":1}`}
	res := Run(context.Background(), RunRequest{
		Argv:         adapter.Argv(Request{Prompt: "hi", Model: "claude-sonnet-5-6", Effort: "medium", Session: "s-keep"}),
		Program:      filepath.Join(binDir, "claude"),
		Cwd:          t.TempDir(),
		Env:          callerEnv,
		Adapter:      adapter,
		Cap:          1000,
		StallSeconds: 30,
		ToolSeconds:  30,
		StateDir:     t.TempDir(),
	})
	if res.Outcome != "ok" {
		t.Fatalf("Run = %+v", res)
	}
	got, _ := os.ReadFile(out)
	if string(got) != `{"foo":1}` {
		t.Fatalf("child extra body = %q, want {\"foo\":1}", string(got))
	}
	if !strings.Contains(callerEnv[2], "disabled") {
		t.Fatal("Run mutated caller env slice")
	}

	// Verify non-claude-cli runtime (grok-cli) leaves CLAUDE_CODE_EXTRA_BODY untouched.
	grokAdapter, err := Get("grok-cli")
	if err != nil {
		t.Fatal(err)
	}
	grokOut := filepath.Join(t.TempDir(), "grok-extra.txt")
	grokBinDir := fakeCLI(t, "grok", "printf '%s' \"${CLAUDE_CODE_EXTRA_BODY-UNSET}\" > "+grokOut+"\necho '{\"type\":\"end\",\"usage\":{\"input_tokens\":1,\"output_tokens\":1}}'\n")
	rawExtra := `{"thinking":{"type":"between_tools"}}`
	grokEnv := []string{"HOME=" + t.TempDir(), "PATH=" + grokBinDir + ":/usr/bin:/bin", "CLAUDE_CODE_EXTRA_BODY=" + rawExtra}
	grokRes := Run(context.Background(), RunRequest{
		Argv:         grokAdapter.Argv(Request{Prompt: "hi", Model: "grok-4.7", Cwd: t.TempDir(), Session: "s-grok"}),
		Program:      filepath.Join(grokBinDir, "grok"),
		Cwd:          t.TempDir(),
		Env:          grokEnv,
		Adapter:      grokAdapter,
		Cap:          1000,
		StallSeconds: 30,
		ToolSeconds:  30,
		StateDir:     t.TempDir(),
	})
	if grokRes.Outcome != "ok" {
		t.Fatalf("grok Run = %+v", grokRes)
	}
	grokGot, _ := os.ReadFile(grokOut)
	if string(grokGot) != rawExtra {
		t.Fatalf("grok child extra body = %q, want %q", string(grokGot), rawExtra)
	}
}
