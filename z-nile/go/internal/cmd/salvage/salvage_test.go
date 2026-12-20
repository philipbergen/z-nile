package salvage

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

func TestSalvagePlanPure(t *testing.T) {
	t.Parallel()
	beforeRaft := "---\nid: R0001\nissues: [c0001, c0002]\n---\n"
	afterRaft := "---\nid: R0001\nissues: []\n---\n"
	members := []StopMember{
		{ID: "c0001", BeforeDoc: "---\nid: c0001\n---\n", HasBefore: true, AfterDoc: "---\nid: c0001\ndesign: ready\n---\n", HasAfter: true},
		{ID: "c0002", BeforeDoc: "---\nid: c0002\n---\n", HasBefore: true, AfterDoc: "---\nid: c0002\ndesign: draft\nrisk: risky\n---\n", HasAfter: true},
	}
	info, msg := ParseStopCommit("R0001", "tracker: stop R0001 raise", beforeRaft, true, afterRaft, true, members)
	if info == nil || msg != "" {
		t.Fatalf("ParseStopCommit failed: %s", msg)
	}
	if info.Raised["c0002"] != "risky" || len(info.Unraised) != 1 || info.Unraised[0] != "c0001" {
		t.Fatalf("unexpected stop info: %+v", info)
	}
	plan := PlanSalvage("R0002", info, []TargetMember{
		{ID: "c0001", Position: 1, Branch: "R0002/1/c0001", FromBranch: "R0001/1/c0001", FromFinishSHA: "deadbeef"},
	}, nil)
	if plan.Refusal != "" || plan.SalvageCount != 1 {
		t.Fatalf("unexpected plan: %+v", plan)
	}
	if !IsExcludedPath(".tracker/issues/active/c0001/check.sh", "R0001", "c0001", []string{".tracker"}) {
		t.Fatal("expected check.sh to be excluded")
	}
	if IsExcludedPath(".tracker/issues/active/c0001/c0001.md", "R0001", "c0001", []string{".tracker"}) {
		t.Fatal("expected own issue doc not to be excluded")
	}
	if !IsEmptyStartOnly(1, "tracker: start R0002", nil, "R0002") {
		t.Fatal("expected empty start commit to match")
	}
}

func TestSalvageUsageAndValidation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	var out, errBuf bytes.Buffer
	code := Run(ctx, guardutil.Env{RepoRoot: t.TempDir(), Stdout: &out, Stderr: &errBuf}, []string{"R0002"})
	if code != 1 || !strings.Contains(errBuf.String(), "usage: salvage") {
		t.Fatalf("expected usage error, got code=%d err=%q", code, errBuf.String())
	}
}
