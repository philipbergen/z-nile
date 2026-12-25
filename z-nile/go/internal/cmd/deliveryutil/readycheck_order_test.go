package deliveryutil_test

import (
	"strings"
	"testing"

	"znile/internal/cmd/deliveryutil"
)

func TestReadyCheckReasonOrderProblem(t *testing.T) {
	t.Parallel()
	baseRaft := func(loaded bool, doc string, members []deliveryutil.ReadyMember) deliveryutil.ReadyRaft {
		listed := make([]string, 0, len(members))
		for _, m := range members {
			listed = append(listed, m.ID)
		}
		return deliveryutil.ReadyRaft{
			ID:      "R0030",
			Where:   "backlog",
			Status:  "prepared",
			Design:  "ready",
			Loaded:  loaded,
			Doc:     doc,
			Listed:  listed,
			Members: members,
		}
	}

	for _, loaded := range []bool{false, true} {
		name := "unloaded"
		if loaded {
			name = "loaded"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := baseRaft(loaded, "## Order & dependencies\nc0030 and c0099\n", []deliveryutil.ReadyMember{
				{ID: "c0030", Design: "ready"},
			})
			why, _ := deliveryutil.ReadyCheckReason(r)
			if !strings.Contains(why, "c0099 is in R0030's Order and is not a member") ||
				!strings.Contains(why, "## Cross-raft waits") ||
				!strings.Contains(why, "./zn stack <R-id>") {
				t.Fatalf("ReadyCheckReason(%s) = %q", name, why)
			}
		})
	}

	// Unnamed depends_on cycle is still accepted by ReadyCheckReason (c0067 R0060 contract).
	cyclic := baseRaft(false, "## Order & dependencies\nBy id.\n", []deliveryutil.ReadyMember{
		{ID: "c0070", Design: "ready", Deps: []deliveryutil.ReadyDep{{ID: "c0080", State: "backlog"}}},
		{ID: "c0080", Design: "ready", Deps: []deliveryutil.ReadyDep{{ID: "c0070", State: "backlog"}}},
	})
	if why, complete := deliveryutil.ReadyCheckReason(cyclic); why != "" || complete {
		t.Fatalf("ReadyCheckReason(cyclic unloaded) = (%q, %v), want (\"\", false)", why, complete)
	}
}
