package query_test

import (
	"slices"
	"strings"
	"testing"

	"znile/internal/cmd/query"
	"znile/internal/store"
)

func TestCanRaftContain(t *testing.T) {
	t.Parallel()
	cases := []struct {
		raft, issue string
		want        bool
	}{
		{"feature", "feature", true},
		{"defect", "defect", true},
		{"chore", "chore", true},
		{"feature", "chore", true},
		{"defect", "chore", true},
		{"chore", "feature", false},
		{"chore", "defect", false},
		{"feature", "defect", false},
		{"defect", "feature", false},
	}
	for _, tc := range cases {
		if got := store.CanRaftContain(tc.raft, tc.issue); got != tc.want {
			t.Errorf("CanRaftContain(%q, %q) = %v, want %v", tc.raft, tc.issue, got, tc.want)
		}
	}
}

func TestValidCohortAndCouplingRules(t *testing.T) {
	t.Parallel()
	for _, ok := range []string{"", "maze", "maze-core", "salvage-r0010", "a1"} {
		if !query.ValidCohort(ok) {
			t.Errorf("ValidCohort(%q) = false, want true", ok)
		}
	}
	for _, bad := range []string{"BAD", "maze_core", "-lead", "1num", "has space"} {
		if query.ValidCohort(bad) {
			t.Errorf("ValidCohort(%q) = true, want false", bad)
		}
	}

	a := query.ClusterIssue{ID: "f0010", Root: ".trackers/pickman", Type: "feature", Status: "prepared", DesignReady: true, Tributary: "maze", Touched: []string{"pickman/src/Maze"}}
	b := query.ClusterIssue{ID: "f0011", Root: ".trackers/pickman", Type: "feature", Status: "prepared", DesignReady: true, Tributary: "maze", Touched: []string{"pickman/src/Maze/wall.luau"}}
	if got := query.CoupledReason(a, b); got != "tributary:maze+overlap" {
		t.Errorf("CoupledReason(trib overlap) = %q", got)
	}

	// Salvage cohort isolation blocks depends_on and tributary+overlap edges outside the cohort.
	s1 := a
	s1.Cohort = "salvage-r0010"
	s2 := b
	s2.Cohort = "salvage-r0010"
	if got := query.CoupledReason(s1, s2); got != "cohort:salvage-r0010" {
		t.Errorf("CoupledReason(same salvage) = %q", got)
	}
	other := b
	other.Deps = []string{"f0010"}
	if got := query.CoupledReason(s1, other); got != "" {
		t.Errorf("CoupledReason(salvage vs non-salvage) = %q, want empty", got)
	}

	// Implicit tributaries, solo, and cross-root never couple.
	imp1, imp2 := a, b
	imp1.Tributary, imp2.Tributary = "unsorted", "unsorted"
	if got := query.CoupledReason(imp1, imp2); got != "" {
		t.Errorf("CoupledReason(unsorted) = %q, want empty", got)
	}
	solo := a
	solo.Solo = true
	if got := query.CoupledReason(solo, b); got != "" {
		t.Errorf("CoupledReason(solo) = %q, want empty", got)
	}
	cross := b
	cross.Root = ".trackers/z-nile"
	if got := query.CoupledReason(a, cross); got != "" {
		t.Errorf("CoupledReason(cross root) = %q, want empty", got)
	}
}

func TestPartitionMixedComponentAndCycles(t *testing.T) {
	t.Parallel()
	issues := []query.ClusterIssue{
		{ID: "f0010", Root: ".trackers/z-nile", Project: "z-nile", Type: "feature", Status: "prepared", DesignReady: true, Cohort: "mix"},
		{ID: "d0011", Root: ".trackers/z-nile", Project: "z-nile", Type: "defect", Status: "prepared", DesignReady: true, Cohort: "mix"},
		{ID: "c0012", Root: ".trackers/z-nile", Project: "z-nile", Type: "chore", Status: "prepared", DesignReady: true, Cohort: "mix", Deps: []string{"d0011"}},
		{ID: "c0013", Root: ".trackers/z-nile", Project: "z-nile", Type: "chore", Status: "prepared", DesignReady: true, Cohort: "mix"},
	}
	plan := query.PlanCoupledRafts(issues, nil)
	if len(plan.Proposals) != 1 || len(plan.Skips) != 1 {
		t.Fatalf("expected 1 proposal and 1 standalone skip (d0011 < f0010 pulls c0013 into defect), got proposals=%+v skips=%+v", plan.Proposals, plan.Skips)
	}
	if got := query.FormatProposal(plan.Proposals[0]); got != "new raft defect coupled-c0013 c0013 d0011 c0012 --project z-nile" {
		t.Fatalf("unexpected mixed split proposal: %s", got)
	}
	if !strings.HasPrefix(plan.Skips[0].Reason, "skip f0010: standalone") {
		t.Fatalf("unexpected skip: %+v", plan.Skips[0])
	}

	// Chore connected only through chores ties and goes to feature before defect.
	tieIssues := []query.ClusterIssue{
		{ID: "d0010", Root: ".trackers/z-nile", Project: "z-nile", Type: "defect", Status: "prepared", DesignReady: true, Cohort: "t1"},
		{ID: "f0011", Root: ".trackers/z-nile", Project: "z-nile", Type: "feature", Status: "prepared", DesignReady: true, Cohort: "t1"},
		{ID: "c0012", Root: ".trackers/z-nile", Project: "z-nile", Type: "chore", Status: "prepared", DesignReady: true, Cohort: "t2"},
		{ID: "c0013", Root: ".trackers/z-nile", Project: "z-nile", Type: "chore", Status: "prepared", DesignReady: true, Cohort: "t2", Deps: []string{"d0010", "f0011"}},
	}
	// c0012 has no direct non-chore neighbor (only coupled to c0013 via t2), so feature wins.
	tieIssues[0].Deps = []string{"c0013"}
	tieIssues[1].Deps = []string{"c0013"}
	tiePlan := query.PlanCoupledRafts(tieIssues, nil)
	var tieGot []string
	for _, p := range tiePlan.Proposals {
		tieGot = append(tieGot, query.FormatProposal(p))
	}
	if !slices.Contains(tieGot, "new raft defect coupled-c0013 c0013 d0010 --project z-nile") {
		t.Fatalf("expected connected defect+chore c0013+d0010, got %v (skips=%v)", tieGot, tiePlan.Skips)
	}
	if slices.Contains(tieGot, "new raft feature coupled-c0012 c0012 f0011 --project z-nile") {
		t.Fatalf("disconnected c0012 and f0011 must not be grouped after cross-type split: %v", tieGot)
	}

	// F8: two unrelated features sharing only a prerequisite defect must split into standalone skips.
	sharedDef := []query.ClusterIssue{
		{ID: "f0010", Root: ".trackers/z-nile", Project: "z-nile", Type: "feature", Status: "prepared", DesignReady: true, Deps: []string{"d0012"}},
		{ID: "f0011", Root: ".trackers/z-nile", Project: "z-nile", Type: "feature", Status: "prepared", DesignReady: true, Deps: []string{"d0012"}},
		{ID: "d0012", Root: ".trackers/z-nile", Project: "z-nile", Type: "defect", Status: "prepared", DesignReady: true},
	}
	sdPlan := query.PlanCoupledRafts(sharedDef, nil)
	if len(sdPlan.Proposals) != 0 || len(sdPlan.Skips) != 3 {
		t.Fatalf("expected 0 proposals and 3 standalone skips after splitting cross-type edges, got proposals=%+v skips=%+v", sdPlan.Proposals, sdPlan.Skips)
	}

	// Cycle fallback orders deterministically by ascending ID.
	cyc := []query.ClusterIssue{
		{ID: "f0021", Deps: []string{"f0020"}},
		{ID: "f0020", Deps: []string{"f0021"}},
	}
	if ord := query.OrderClusterMembers(cyc); !slices.Equal(ord, []string{"f0020", "f0021"}) {
		t.Fatalf("cycle OrderClusterMembers = %v, want [f0020 f0021]", ord)
	}
}

func TestOpenTributarySiblings(t *testing.T) {
	t.Parallel()
	issues := []query.ClusterIssue{
		{ID: "f0010", Root: ".trackers/z-nile", Status: "new", Tributary: "velocity"},
		{ID: "c0012", Root: ".trackers/z-nile", Status: "preparing", Tributary: "velocity"},
		{ID: "f0011", Root: ".trackers/z-nile", Status: "prepared", Tributary: "velocity"},
		{ID: "f0013", Root: ".trackers/z-nile", Status: "done", Tributary: "velocity"},
		{ID: "f0014", Root: ".trackers/z-nile", Status: "closed", Tributary: "velocity"},
		{ID: "f0015", Root: ".trackers/z-nile", Status: "active", Tributary: "velocity"},
		{ID: "f0016", Root: ".trackers/pickman", Status: "new", Tributary: "velocity"},
		{ID: "f0017", Root: ".trackers/z-nile", Status: "new", Tributary: "other"},
	}
	got := query.OpenTributarySiblings("velocity", ".trackers/z-nile", "f0010", issues)
	var ids []string
	for _, it := range got {
		ids = append(ids, it.ID)
	}
	if !slices.Equal(ids, []string{"c0012", "f0011"}) {
		t.Fatalf("OpenTributarySiblings = %v, want [c0012 f0011]", ids)
	}
	for _, implicit := range []string{"", "unsorted", "earlier-work"} {
		if got := query.OpenTributarySiblings(implicit, ".trackers/z-nile", "f0010", issues); got != nil {
			t.Errorf("OpenTributarySiblings(%q) = %v, want nil", implicit, got)
		}
	}
	// Ensure proposal ordering / fold target lowest-ID tie-break.
	plan := query.PlanCoupledRafts(
		[]query.ClusterIssue{
			{ID: "c0030", Root: ".trackers/z-nile", Project: "z-nile", Type: "chore", Status: "prepared", DesignReady: true, Cohort: "fold-me"},
			{ID: "f0031", Root: ".trackers/z-nile", Project: "z-nile", Type: "feature", Status: "prepared", DesignReady: true, Raft: "R0020", Cohort: "fold-me"},
			{ID: "f0032", Root: ".trackers/z-nile", Project: "z-nile", Type: "feature", Status: "prepared", DesignReady: true, Raft: "R0010", Cohort: "fold-me"},
		},
		[]query.ClusterRaft{
			{ID: "R0020", Root: ".trackers/z-nile", Type: "feature", Status: "prepared", Members: []string{"f0031"}},
			{ID: "R0010", Root: ".trackers/z-nile", Type: "feature", Status: "prepared", Members: []string{"f0032"}},
		},
	)
	if len(plan.Proposals) != 1 || !strings.HasPrefix(query.FormatProposal(plan.Proposals[0]), "fold R0010 c0030") {
		t.Fatalf("expected fold into lowest-ID R0010, got %+v", plan.Proposals)
	}
}

func TestClosureOfAndPlanCoupledRaftsScoped(t *testing.T) {
	t.Parallel()
	issues := []query.ClusterIssue{
		{ID: "f0010", Root: ".trackers/z-nile", Project: "z-nile", Type: "feature", Status: "prepared", DesignReady: true, Tributary: "pipeline", Touched: []string{"a.go"}},
		{ID: "f0020", Root: ".trackers/z-nile", Project: "z-nile", Type: "feature", Status: "prepared", DesignReady: true, Deps: []string{"f0010"}, Tributary: "pipeline", Touched: []string{"a.go"}},
		{ID: "f0030", Root: ".trackers/z-nile", Project: "z-nile", Type: "feature", Status: "prepared", DesignReady: true, Raft: "R0010", Tributary: "pipeline", Touched: []string{"a.go"}},
	}
	rafts := []query.ClusterRaft{
		{ID: "R0010", Root: ".trackers/z-nile", Type: "feature", Status: "prepared", Members: []string{"f0030"}},
	}
	cl := query.ClosureOf(issues, rafts, "f0020")
	if !cl["f0010"] || !cl["f0020"] || cl["f0030"] {
		t.Fatalf("ClosureOf(f0020) = %v, want {f0010, f0020}", cl)
	}
	plan := query.PlanCoupledRaftsScoped(issues, rafts, cl)
	if len(plan.Proposals) != 1 || plan.Proposals[0].Action != "new-raft" || !slices.Equal(plan.Proposals[0].Members, []string{"f0010", "f0020"}) {
		t.Fatalf("PlanCoupledRaftsScoped = %+v, want new-raft [f0010 f0020]", plan.Proposals)
	}
	if rcl := query.ClosureOf(issues, rafts, "R0010"); !rcl["f0030"] || len(rcl) != 1 {
		t.Fatalf("ClosureOf(R0010) = %v, want {f0030}", rcl)
	}
	if miss := query.ClosureOf(issues, rafts, "f9999"); miss != nil {
		t.Fatalf("ClosureOf(f9999) = %v, want nil", miss)
	}
}

func TestPlanCoupledRaftsScopedWithSlugs(t *testing.T) {
	t.Parallel()
	issues := []query.ClusterIssue{
		{ID: "c0010", Root: ".trackers/z-nile", Project: "z-nile", Type: "chore", Status: "prepared", DesignReady: true, Cohort: "a"},
		{ID: "c0011", Root: ".trackers/z-nile", Project: "z-nile", Type: "chore", Status: "prepared", DesignReady: true, Cohort: "a"},
	}
	taken := map[string]bool{
		"coupled-c0010":   true,
		"coupled-c0010-2": true,
	}
	plan := query.PlanCoupledRaftsScopedWithSlugs(issues, nil, nil, taken)
	if len(plan.Proposals) != 1 || plan.Proposals[0].Slug != "coupled-c0010-3" {
		t.Fatalf("got proposals %+v, want coupled-c0010-3", plan.Proposals)
	}
	if taken["coupled-c0010-3"] {
		t.Fatal("PlanCoupledRaftsScopedWithSlugs must not mutate caller's taken map")
	}
}
