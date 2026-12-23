// f0742 AC4: modelstep classifies stop_reason refusal (on assistant or result events, even
// on exit 0 or with quota words) as outcome refusal rather than ok or quota, preserves
// "stop_reason: refusal" detail on benign trailing results, and FinalAnswer returns empty.
// SEQUESTERED: check.sh overlays this into internal/modelstep.
package modelstep

import (
	"strings"
	"testing"
)

func TestF0742AC4_RefusalClassification(t *testing.T) {
	t.Parallel()

	// Result event with stop_reason=refusal, subtype=success, is_error=false, exit 0, and quota words.
	refusalStream := `{"type":"assistant","message":{"id":"m1","stop_reason":"refusal","content":[{"type":"text","text":"draft before refusal"}],"usage":{"input_tokens":5,"output_tokens":2}}}
{"type":"result","subtype":"success","is_error":false,"stop_reason":"refusal","result":"Refused; rate limit 429 try again","usage":{"input_tokens":5,"output_tokens":2}}`

	acc := feedAll(t, "claude-cli", strings.Split(refusalStream, "\n")...)
	got, why := Finish(acc, true, "", "claude-cli")
	if got != OutcomeRefusal {
		t.Fatalf("Finish(refusal stream) = (%q, %q), want %q", got, why, OutcomeRefusal)
	}
	if ans := FinalAnswer(refusalStream); ans != "" {
		t.Fatalf("FinalAnswer(refusal stream) = %q, want empty", ans)
	}

	// Assistant event with stop_reason=refusal followed by benign success result.
	latchedStream := `{"type":"assistant","message":{"id":"m1","stop_reason":"refusal","content":[{"type":"text","text":"nope"}],"usage":{"input_tokens":3,"output_tokens":1}}}
{"type":"result","subtype":"success","is_error":false,"result":"done","usage":{"input_tokens":3,"output_tokens":1}}`
	acc2 := feedAll(t, "claude-cli", strings.Split(latchedStream, "\n")...)
	got2, why2 := Finish(acc2, true, "", "claude-cli")
	if got2 != OutcomeRefusal || why2 != "stop_reason: refusal" {
		t.Fatalf("Finish(latched refusal) = (%q, %q), want (%q, %q)", got2, why2, OutcomeRefusal, "stop_reason: refusal")
	}
	if ans2 := FinalAnswer(latchedStream); ans2 != "" {
		t.Fatalf("FinalAnswer(latched refusal) = %q, want empty", ans2)
	}
}
