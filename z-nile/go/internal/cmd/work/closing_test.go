package work

import (
	"strings"
	"testing"
)

func TestForRaftFailsClosedOnClosesProblem(t *testing.T) {
	t.Parallel()

	r := RaftFact{
		ID:            "R0502",
		Where:         "active",
		Issues:        []string{"f0450"},
		ClosesProblem: "R0502: invalid Closes: line: empty value",
		Layers:        []LayerFact{{Position: 1, Issue: "f0450", Name: "R0502/1/f0450", Finished: true}},
	}
	d := ForRaft(r, nil)
	if d.Action != "none" || !strings.Contains(d.Why, "invalid Closes:") {
		t.Fatalf("ForRaft with ClosesProblem = (%q, %q), want (none, containing 'invalid Closes:')", d.Action, d.Why)
	}
}
