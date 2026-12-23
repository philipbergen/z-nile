// f0742 AC5: modelstep classifies schema_enforcement_failed and Bedrock 400 equivalents
// end-to-end (feedAll, Finish on stderr, and FinalAnswer), returns empty FinalAnswer, and
// Drive retries at most ClaudeSchemaRetryLimit (1) time without retrying refusal.
// SEQUESTERED: check.sh overlays this into internal/modelstep.
package modelstep

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestF0742AC5_SchemaFailureRetry(t *testing.T) {
	t.Parallel()

	if ClaudeSchemaRetryLimit != 1 {
		t.Fatalf("ClaudeSchemaRetryLimit = %d, want 1", ClaudeSchemaRetryLimit)
	}

	// Stream with stop_reason=schema_enforcement_failed on exit 0.
	badStream := `{"type":"result","subtype":"success","is_error":false,"stop_reason":"schema_enforcement_failed","result":"invalid json output"}`
	acc := feedAll(t, "claude-cli", strings.Split(badStream, "\n")...)
	if got, why := Finish(acc, true, "", "claude-cli"); got != OutcomeSchemaEnforcementFailed {
		t.Fatalf("Finish(schema_enforcement_failed) = (%q, %q), want %q", got, why, OutcomeSchemaEnforcementFailed)
	}
	if ans := FinalAnswer(badStream); ans != "" {
		t.Fatalf("FinalAnswer(schema_enforcement_failed) = %q, want empty", ans)
	}

	// End-to-end Bedrock 400 error-result stream (after assistant turn, subtype != "success", is_error: false).
	bedrockStream := `{"type":"assistant","message":{"id":"m1","content":[{"type":"text","text":"partial text"}],"usage":{"input_tokens":2,"output_tokens":1}}}
{"type":"result","subtype":"error_during_execution","is_error":false,"result":"HTTP 400 ValidationException: output schema validation failed"}`
	accB := feedAll(t, "claude-cli", strings.Split(bedrockStream, "\n")...)
	if gotB, whyB := Finish(accB, false, "", "claude-cli"); gotB != OutcomeSchemaEnforcementFailed {
		t.Fatalf("Finish(bedrock stream) = (%q, %q), want %q", gotB, whyB, OutcomeSchemaEnforcementFailed)
	}
	if ansB := FinalAnswer(bedrockStream); ansB != "" {
		t.Fatalf("FinalAnswer(bedrock stream) = %q, want empty", ansB)
	}

	// End-to-end Bedrock 400 on stderr vs unrelated HTTP 400.
	if gotS, whyS := Finish(NewAcc(), false, "HTTP 400 ValidationException: output schema validation failed\n", "claude-cli"); gotS != OutcomeSchemaEnforcementFailed {
		t.Fatalf("Finish(bedrock stderr) = (%q, %q), want %q", gotS, whyS, OutcomeSchemaEnforcementFailed)
	}
	if gotU, whyU := Finish(NewAcc(), false, "HTTP 400: invalid model id\n", "claude-cli"); gotU != "failed" {
		t.Fatalf("Finish(unrelated 400 stderr) = (%q, %q), want failed", gotU, whyU)
	}

	// Drive retries once and succeeds on attempt 2.
	counter := filepath.Join(t.TempDir(), "count")
	script := fmt.Sprintf(`n=$(cat %s 2>/dev/null || echo 0); n=$((n+1)); echo "$n" > %s
if [ "$n" = "1" ]; then
  echo '{"type":"result","subtype":"success","is_error":false,"stop_reason":"schema_enforcement_failed","result":"bad"}'
else
  echo '{"type":"result","subtype":"success","result":"good","usage":{"input_tokens":4,"output_tokens":1}}'
fi
`, counter, counter)
	d := drive(t, "claude", "claude-cli", script, nil)
	if d.Outcome != "ok" || len(d.Attempts) != 2 {
		t.Fatalf("Drive retry-to-ok = (%q, %d attempts), want (ok, 2)", d.Outcome, len(d.Attempts))
	}

	// Drive stops after 2 failed attempts on persistent schema_enforcement_failed.
	d2 := drive(t, "claude", "claude-cli", `echo '{"type":"result","subtype":"success","is_error":false,"stop_reason":"schema_enforcement_failed","result":"still bad"}'`, nil)
	if d2.Outcome != OutcomeSchemaEnforcementFailed || len(d2.Attempts) != 2 {
		t.Fatalf("Drive persistent schema failure = (%q, %d attempts), want (%q, 2)", d2.Outcome, len(d2.Attempts), OutcomeSchemaEnforcementFailed)
	}

	// Drive never retries refusal.
	d3 := drive(t, "claude", "claude-cli", `echo '{"type":"result","subtype":"success","is_error":false,"stop_reason":"refusal","result":"cannot comply"}'`, nil)
	if d3.Outcome != OutcomeRefusal || len(d3.Attempts) != 1 {
		t.Fatalf("Drive refusal = (%q, %d attempts), want (%q, 1)", d3.Outcome, len(d3.Attempts), OutcomeRefusal)
	}
	_ = os.Remove(counter)
}
