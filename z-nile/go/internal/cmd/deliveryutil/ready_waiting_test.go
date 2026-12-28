package deliveryutil

import (
	"testing"
)

func TestReadyCheckReason_AcceptsDraftWaitingMember(t *testing.T) {
	t.Parallel()
	raft := ReadyRaft{
		ID:     "R0010",
		Where:  "backlog",
		Status: "prepared",
		Design: "ready",
		Listed: []string{"c0010", "c0100"},
		Doc:    "---\nid: R0010\ntype: chore\ndesign: ready\nissues: [c0010, c0100]\n---\n\n# R0010\n\n## Order & dependencies\nc0010\n",
		Files: map[string]string{
			"check.sh": "#!/usr/bin/env bash\ncheck \"RC0: ok\" true\n",
		},
		Members: []ReadyMember{
			{
				ID:     "c0010",
				Design: "ready",
				Doc:    "---\nid: c0010\ntype: chore\nraft: R0010\ndesign: ready\nrisk: easy\n---\n\n## Problem\np\n\n## Solution\ns\n\n## Design\nd\n\n## Acceptance criteria\n- AC1: ok\n\n## Test plan\nt\n",
				Files: map[string]string{
					"check.sh": "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\n",
				},
			},
			{
				ID:     "c0100",
				Design: "draft",
				Doc:    "---\nid: c0100\ntype: chore\nraft: R0010\ndesign: draft\nwaits: approval\nfound: rev\nbefore: c0010\nrisk: normal\n---\n\n## Problem\np\n",
			},
		},
		Loaded: true,
	}
	if why, ok := ReadyCheckReason(raft); !ok || why != "" {
		t.Fatalf("expected stopped raft with draft waiting member to be accepted by ready, got (%q, %v)", why, ok)
	}
}
