package rebalance_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/rebalance"
	"znile/internal/cmd/stateutil"
	"znile/internal/gittest"
	"znile/internal/statebus"
)

func TestTokenizeFiltersStopwordsAndKeepsTwoLetterDomainTerms(t *testing.T) {
	t.Parallel()
	got := rebalance.Tokenize("UI routing, queue, and dispatch workers for a/b!")
	for _, want := range []string{"ui", "routing", "queue", "dispatch", "workers"} {
		if !got[want] {
			t.Errorf("Tokenize missing %q in %v", want, got)
		}
	}
	for _, drop := range []string{"and", "for", "a", "b"} {
		if got[drop] {
			t.Errorf("Tokenize kept stopword/short token %q in %v", drop, got)
		}
	}
}

func TestPlanProjectSelectionAndSkips(t *testing.T) {
	t.Parallel()
	defined := []query.Tributary{
		{Name: "alpha", Purpose: "Routing and queue workers."},
		{Name: "beta", Purpose: "Board views and charts."},
	}
	in := rebalance.ProjectInput{
		Name:    "demo",
		Root:    ".trackers/demo",
		Defined: defined,
		Tickets: []rebalance.Ticket{
			{ID: "f0001", FolderState: "active", Status: "active", Tributary: ""},
			{ID: "f0002", FolderState: "done", Status: "done", Tributary: ""},
			{ID: "f0003", FolderState: "retired", Status: "new", Tributary: ""},
			{ID: "f0004", FolderState: "backlog", Status: "closed", Tributary: ""},
			{ID: "f0005", FolderState: "backlog", Status: "preparing", Tributary: ""},
			{ID: "f0006", FolderState: "backlog", Status: "new", Raft: "R0010", HasLiveRaft: true, Tributary: ""},
			{ID: "f0007", FolderState: "backlog", Status: "new", Tributary: "removed", Pinned: true},
			{ID: "f0008", FolderState: "backlog", Status: "new", Tributary: "beta"},
			{ID: "f0009", FolderState: "backlog", Status: "new", Raft: "R0099", HasLiveRaft: false, Tributary: "", Title: "Routing queue"},
			{ID: "f0010", FolderState: "backlog", Status: "new", Tributary: "unsorted", Title: "Board charts", Pinned: false},
			{ID: "f0011", FolderState: "backlog", Status: "new", Tributary: "old-trib", Title: "Queue"},
		},
	}
	plan, err := rebalance.PlanProject(in)
	if err != nil {
		t.Fatalf("PlanProject error: %v", err)
	}
	if len(plan.Assignments) != 3 {
		t.Fatalf("got %d assignments (%+v), want 3", len(plan.Assignments), plan.Assignments)
	}
	if plan.Assignments[0].ID != "f0009" || plan.Assignments[0].From != "unsorted" || plan.Assignments[0].To != "alpha" {
		t.Errorf("assignment 0 = %+v", plan.Assignments[0])
	}
	if plan.Assignments[1].ID != "f0010" || plan.Assignments[1].From != "unsorted" || plan.Assignments[1].To != "beta" {
		t.Errorf("assignment 1 = %+v", plan.Assignments[1])
	}
	if plan.Assignments[2].ID != "f0011" || plan.Assignments[2].From != "old-trib" || plan.Assignments[2].To != "alpha" {
		t.Errorf("assignment 2 = %+v", plan.Assignments[2])
	}
	// Open backlog non-eligible: f0005 (preparing), f0006 (live raft), f0007 (pinned), f0008 (valid).
	if plan.Skipped != 4 {
		t.Errorf("Skipped = %d, want 4", plan.Skipped)
	}
}

func TestPlanProjectPrecedenceAndTieBreaking(t *testing.T) {
	t.Parallel()
	defined := []query.Tributary{
		{Name: "alpha", Purpose: "Routing, queue, and dispatch workers."},
		{Name: "beta", Purpose: "Board views, charts, and visual layouts."},
		{Name: "ui", Purpose: "Two-letter domain name."},
	}
	in := rebalance.ProjectInput{
		Name:    "demo",
		Root:    ".trackers/demo",
		Defined: defined,
		RaftUnits: []rebalance.Ticket{
			{ID: "R0001", FolderState: "backlog", Status: "new", Cohort: "grp-r", Tributary: "beta"},
		},
		Tickets: []rebalance.Ticket{
			{ID: "f0001", FolderState: "backlog", Status: "new", Cohort: "grp-a", Tributary: "beta"},
			{ID: "f0002", FolderState: "backlog", Status: "new", Tributary: "alpha"},
			{ID: "f0003", FolderState: "backlog", Status: "new", Tributary: "beta"},
			// Cohort tie (f0002 alpha? no, grp-tie has alpha and beta -> file order alpha wins).
			{ID: "f0004", FolderState: "backlog", Status: "new", Cohort: "grp-tie", Tributary: "alpha"},
			{ID: "f0005", FolderState: "backlog", Status: "new", Cohort: "grp-tie", Tributary: "beta"},
			// Eligible tickets:
			{ID: "f0010", FolderState: "backlog", Status: "new", Cohort: "grp-r", Title: "Dispatch queue"},
			{ID: "f0011", FolderState: "backlog", Status: "new", Cohort: "grp-a", DependsOn: []string{"f0002"}, Title: "Dispatch queue"},
			{ID: "f0012", FolderState: "backlog", Status: "new", Cohort: "grp-tie", Title: "Board charts"},
			{ID: "f0013", FolderState: "backlog", Status: "new", DependsOn: []string{"f0003", "f0002"}, Title: "Nothing"},
			{ID: "f0014", FolderState: "backlog", Status: "new", Title: "UI polish", Problem: "Update UI."},
			{ID: "f0015", FolderState: "backlog", Status: "new", Title: "Plain item"},
			{ID: "f0016", FolderState: "backlog", Status: "new", DependsOn: []string{"f0015"}, Title: "Charts and layouts"},
			{ID: "f0017", FolderState: "backlog", Status: "new", Title: "Plain item"},
		},
	}
	plan, err := rebalance.PlanProject(in)
	if err != nil {
		t.Fatalf("PlanProject error: %v", err)
	}
	byID := make(map[string]rebalance.Assignment, len(plan.Assignments))
	for _, a := range plan.Assignments {
		byID[a.ID] = a
	}
	checks := []struct {
		id, to, reason string
	}{
		{"f0010", "beta", "cohort:grp-r"},
		{"f0011", "beta", "cohort:grp-a"},
		{"f0012", "alpha", "cohort:grp-tie"},
		{"f0013", "alpha", "depends_on:f0002"},
		{"f0014", "ui", "similarity:"},
		{"f0015", "beta", "depends_on:f0016"},
		{"f0016", "beta", "similarity:"},
		{"f0017", "ui", "fallback"},
	}
	for _, c := range checks {
		got, ok := byID[c.id]
		if !ok {
			t.Errorf("missing assignment for %s", c.id)
			continue
		}
		reasonOK := got.Reason == c.reason
		if strings.HasSuffix(c.reason, ":") {
			reasonOK = strings.HasPrefix(got.Reason, c.reason)
		}
		if got.To != c.to || !reasonOK {
			t.Errorf("%s: got (%s, %s), want (%s, %s)", c.id, got.To, got.Reason, c.to, c.reason)
		}
	}
}

func TestTokenizeCounts(t *testing.T) {
	t.Parallel()
	got := rebalance.TokenizeCounts("UI queue, queue and UI queue for a/b!")
	if got["ui"] != 2 || got["queue"] != 3 {
		t.Errorf("TokenizeCounts = %v, want ui=2 queue=3", got)
	}
	for _, drop := range []string{"and", "for", "a", "b"} {
		if _, ok := got[drop]; ok {
			t.Errorf("TokenizeCounts kept stopword/short token %q in %v", drop, got)
		}
	}
}

func TestPlanProjectDistinctiveHighIDFBeatsGenericPurpose(t *testing.T) {
	t.Parallel()
	defined := []query.Tributary{
		{Name: "generic", Purpose: "One go tool app in the real repository for tickets and board."},
		{Name: "specific", Purpose: "Heartbeat claims."},
	}
	tickets := []rebalance.Ticket{
		{ID: "c0001", FolderState: "done", Status: "done", Title: "General tool app", Problem: "One go tool app real repository tickets board."},
		{ID: "c0002", FolderState: "done", Status: "done", Title: "General tool app", Problem: "One go tool app real repository tickets board."},
		{ID: "c0003", FolderState: "done", Status: "done", Title: "General tool app", Problem: "One go tool app real repository tickets board."},
		{ID: "c0004", FolderState: "done", Status: "done", Title: "General tool app", Problem: "One go tool app real repository tickets board."},
		{ID: "c0005", FolderState: "done", Status: "done", Title: "General tool app", Problem: "One go tool app real repository tickets board."},
		{ID: "c0006", FolderState: "backlog", Status: "new", Tributary: "generic", Title: "Public github bridge", Problem: "One go tool app."},
		{ID: "f0001", FolderState: "backlog", Status: "new", Title: "Heartbeat claims", Problem: "One go tool app in real repository.", Solution: "Track heartbeat claims."},
	}
	plan, err := rebalance.PlanProject(rebalance.ProjectInput{
		Name:    "demo",
		Root:    ".trackers/demo",
		Defined: defined,
		Tickets: tickets,
	})
	if err != nil {
		t.Fatalf("PlanProject: %v", err)
	}
	if len(plan.Assignments) != 1 || plan.Assignments[0].To != "specific" || !strings.HasPrefix(plan.Assignments[0].Reason, "similarity:") {
		t.Fatalf("got %+v, want f0001 -> specific (similarity:...)", plan.Assignments)
	}
}

func TestPlanProjectMemberCentroidAndRaftInheritance(t *testing.T) {
	t.Parallel()
	defined := []query.Tributary{
		{Name: "alpha", Purpose: "Unrelated alpha wording."},
		{Name: "beta", Purpose: "Completely separate beta wording."},
	}
	// One direct member and two raft-inherited members define beta's centroid.
	rafts := []rebalance.Ticket{
		{ID: "R0001", FolderState: "active", Status: "active", Tributary: "beta"},
		{ID: "R0002", FolderState: "retired", Status: "new", Tributary: "alpha"},
	}
	tickets := []rebalance.Ticket{
		{ID: "c0001", FolderState: "backlog", Status: "new", Tributary: "beta", Title: "Bubblewrap linux sandbox", Problem: "Run bubblewrap jail on linux."},
		{ID: "c0002", FolderState: "done", Status: "done", Raft: "R0001", Title: "Bubblewrap linux sandbox", Problem: "Isolate sandbox on linux."},
		{ID: "c0003", FolderState: "done", Status: "done", Raft: "R0001", Title: "Linux bubblewrap jail", Problem: "Sandbox jail."},
		{ID: "c0004", FolderState: "done", Status: "done", Raft: "R0002", Title: "Bubblewrap linux sandbox", Problem: "Should be ignored because R0002 is retired."},
		{ID: "f0001", FolderState: "backlog", Status: "new", Title: "Bubblewrap jail", Problem: "Sandbox on linux.", Solution: "Use bubblewrap."},
	}
	plan, err := rebalance.PlanProject(rebalance.ProjectInput{
		Name:      "demo",
		Root:      ".trackers/demo",
		Defined:   defined,
		Tickets:   tickets,
		RaftUnits: rafts,
	})
	if err != nil {
		t.Fatalf("PlanProject: %v", err)
	}
	if len(plan.Assignments) != 1 || plan.Assignments[0].To != "beta" || !strings.HasPrefix(plan.Assignments[0].Reason, "similarity:") {
		t.Fatalf("got %+v, want f0001 -> beta (similarity:...)", plan.Assignments)
	}
}

func TestPlanProjectColdStartTieBreaksByFileOrder(t *testing.T) {
	t.Parallel()
	defined := []query.Tributary{
		{Name: "first", Purpose: "Widget gizmo."},
		{Name: "second", Purpose: "Widget gizmo."},
	}
	plan, err := rebalance.PlanProject(rebalance.ProjectInput{
		Name:    "demo",
		Root:    ".trackers/demo",
		Defined: defined,
		Tickets: []rebalance.Ticket{
			{ID: "f0001", FolderState: "backlog", Status: "new", Title: "Widget gizmo"},
		},
	})
	if err != nil {
		t.Fatalf("PlanProject: %v", err)
	}
	if len(plan.Assignments) != 1 || plan.Assignments[0].To != "first" || !strings.HasPrefix(plan.Assignments[0].Reason, "similarity:") {
		t.Fatalf("got %+v, want f0001 -> first (similarity:...)", plan.Assignments)
	}
}

func TestFormatLinesAndSummary(t *testing.T) {
	t.Parallel()
	empty := rebalance.Plan{}
	if got := rebalance.FormatSummary(empty, false); got != "rebalance-tributaries: nothing to rebalance" {
		t.Errorf("empty preview summary = %q", got)
	}
	if got := rebalance.FormatSummary(empty, true); got != "rebalance-tributaries: nothing to rebalance" {
		t.Errorf("empty apply summary = %q", got)
	}
	a := rebalance.Assignment{Project: "demo", ID: "f0001", From: "", To: "alpha", Reason: "keyword:3"}
	if got := rebalance.FormatLine(a); got != "demo: f0001 unsorted -> alpha (keyword:3)" {
		t.Errorf("FormatLine = %q", got)
	}
	p := rebalance.Plan{Assignments: []rebalance.Assignment{a}, Skipped: 2}
	if got := rebalance.FormatSummary(p, false); got != "rebalance-tributaries: 1 proposed (2 skipped); re-run with --apply in a worktree to write" {
		t.Errorf("preview summary = %q", got)
	}
	if got := rebalance.FormatSummary(p, true); got != "rebalance-tributaries: 1 applied (2 skipped)" {
		t.Errorf("apply summary = %q", got)
	}
}

func TestPlanProjectEmptyTributariesFailsClosed(t *testing.T) {
	t.Parallel()
	in := rebalance.ProjectInput{
		Name: "demo",
		Root: ".trackers/demo",
		Tickets: []rebalance.Ticket{
			{ID: "f0001", FolderState: "backlog", Status: "new"},
		},
	}
	if _, err := rebalance.PlanProject(in); err == nil || !strings.Contains(err.Error(), "tributaries.toml") {
		t.Fatalf("expected tributaries.toml error, got %v", err)
	}
}

func writeFixture(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRunStatebusOverlayAndConfigEdgeCases(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := t.TempDir()
	env := gittest.Env(t)
	gittest.Run(t, repo, env, "init", "-q", "-b", "main")

	writeFixture(t, repo, "z-nile/projects.toml",
		"[[project]]\nname = \"demo\"\nroot = \".trackers/demo\"\n"+
			"[[project]]\nname = \"noconf\"\nroot = \".trackers/noconf\"\n")
	writeFixture(t, repo, ".trackers/demo/tributaries.toml",
		"[[tributary]]\nname = \"alpha\"\npurpose = \"Routing workers.\"\n\n"+
			"[[tributary]]\nname = \"beta\"\npurpose = \"Board views.\"\n")
	writeFixture(t, repo, ".trackers/demo/issues/f0001/f0001.md",
		"---\nid: f0001\ntype: feature\ntitle: Routing\nslug: routing\ndesign: draft\ncreated: 2026-12-21\nstatus: new-a-b-c\ntributary: \n---\n\n# f0001\n")
	writeFixture(t, repo, ".trackers/demo/issues/f0002/f0002.md",
		"---\nid: f0002\ntype: feature\ntitle: Board\nslug: board\ndesign: draft\ncreated: 2026-12-21\nstatus: new-a-b-c\n---\n\n# f0002\n")
	writeFixture(t, repo, ".trackers/demo/issues/f0003/f0003.md",
		"---\nid: f0003\ntype: feature\ntitle: Closed item\nslug: closed-ov\ndesign: draft\ncreated: 2026-12-21\nstatus: new-a-b-c\nwont_do: obsolete\n---\n\n# f0003\n")
	writeFixture(t, repo, ".trackers/demo/issues/f0005/f0005.md",
		"---\nid: f0005\ntype: feature\ntitle: Stale overlay\nslug: stale-ov\ndesign: draft\ncreated: 2026-12-21\nstatus: new-a-b-c\ntributary: \n---\n\n# f0005\n")
	writeFixture(t, repo, ".trackers/demo/issues/f0006/f0006.md",
		"---\nid: f0006\ntype: feature\ntitle: Invalid overlay\nslug: invalid-ov\ndesign: draft\ncreated: 2026-12-21\nstatus: new-a-b-c\ntributary: \n---\n\n# f0006\n")
	// Raft in preparing holding f0007 (issue has empty raft:).
	writeFixture(t, repo, ".trackers/demo/rafts/R0001/R0001.md",
		"---\nid: R0001\ntype: feature\ntitle: Preparing raft\nslug: prep-raft\nissues: [f0007]\ndesign: draft\ncreated: 2026-12-21\nstatus: preparing-x-y-z\n---\n\n# R0001\n")
	writeFixture(t, repo, ".trackers/demo/issues/f0007/f0007.md",
		"---\nid: f0007\ntype: feature\ntitle: In preparing raft\nslug: in-prep-raft\ndesign: draft\ncreated: 2026-12-21\nstatus: new-a-b-c\n---\n\n# f0007\n")
	// Done, retired, and closed rafts whose members remain eligible.
	writeFixture(t, repo, ".trackers/demo/rafts/done/R0002/R0002.md",
		"---\nid: R0002\ntype: feature\ntitle: Done raft\nslug: done-raft\nissues: [f0008]\ndesign: ready\ncreated: 2026-12-21\nstatus: done-x-y-z\n---\n\n# R0002\n")
	writeFixture(t, repo, ".trackers/demo/issues/f0008/f0008.md",
		"---\nid: f0008\ntype: feature\ntitle: Done raft member\nslug: done-mem\nraft: R0002\ndesign: draft\ncreated: 2026-12-21\nstatus: new-a-b-c\n---\n\n# f0008\n")
	writeFixture(t, repo, ".trackers/demo/rafts/retired/R0003/R0003.md",
		"---\nid: R0003\ntype: feature\ntitle: Retired raft\nslug: ret-raft\nissues: [f0009]\ndesign: draft\ncreated: 2026-12-21\nstatus: new-x-y-z\n---\n\n# R0003\n")
	writeFixture(t, repo, ".trackers/demo/issues/f0009/f0009.md",
		"---\nid: f0009\ntype: feature\ntitle: Retired raft member\nslug: ret-mem\nraft: R0003\ndesign: draft\ncreated: 2026-12-21\nstatus: new-a-b-c\n---\n\n# f0009\n")
	writeFixture(t, repo, ".trackers/demo/rafts/R0004/R0004.md",
		"---\nid: R0004\ntype: feature\ntitle: Closed raft\nslug: closed-raft\nissues: [f0010]\ndesign: draft\ncreated: 2026-12-21\nstatus: closed-x-y-z\n---\n\n# R0004\n")
	writeFixture(t, repo, ".trackers/demo/issues/f0010/f0010.md",
		"---\nid: f0010\ntype: feature\ntitle: Closed raft member\nslug: closed-mem\nraft: R0004\ndesign: draft\ncreated: 2026-12-21\nstatus: new-a-b-c\n---\n\n# f0010\n")
	writeFixture(t, repo, ".trackers/noconf/issues/f0004/f0004.md",
		"---\nid: f0004\ntype: feature\ntitle: No config\nslug: no-conf\ndesign: draft\ncreated: 2026-12-21\nstatus: new-a-b-c\n---\n\n# f0004\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "seed")
	gittest.Run(t, repo, env, "update-ref", "refs/remotes/origin/main", "HEAD")

	f0001Blob := strings.TrimSpace(gittest.Run(t, repo, env, "rev-parse", "origin/main:.trackers/demo/issues/f0001/f0001.md"))
	f0006Blob := strings.TrimSpace(gittest.Run(t, repo, env, "rev-parse", "origin/main:.trackers/demo/issues/f0006/f0006.md"))
	staleBlob := strings.Repeat("0", 40)
	bus := statebus.Bus{RepoRoot: repo, Env: env, AuthorName: "Fixture", AuthorEmail: "fixture@example.invalid"}
	if _, err := bus.MutateStatusCAS(ctx, false, func(cur map[string]statebus.StatusRecord) (map[string]statebus.StatusRecord, string, error) {
		cur["f0001"] = statebus.StatusRecord{Version: 1, ID: "f0001", State: "preparing", Stamp: "preparing-x-y-z", BaseDocBlob: f0001Blob}
		cur["f0005"] = statebus.StatusRecord{Version: 1, ID: "f0005", State: "preparing", Stamp: "preparing-x-y-z", BaseDocBlob: staleBlob}
		return cur, "seed status overlay", nil
	}); err != nil {
		t.Fatalf("MutateStatusCAS: %v", err)
	}
	// Verify invalid state overlay record is ignored by the shared helper (ReadStatusAll/MutateStatusCAS reject invalid states on the ref).
	if eff, _, applied := stateutil.EffectiveStatusOverlayFor(
		map[string]string{"status": "new-a-b-c"}, "backlog", f0006Blob,
		map[string]statebus.StatusRecord{"f0006": {Version: 1, ID: "f0006", State: "bogus", Stamp: "bogus-x-y-z", BaseDocBlob: f0006Blob}},
		"f0006",
	); applied || eff != "new" {
		t.Fatalf("invalid overlay state: got eff=%q applied=%v, want new/false", eff, applied)
	}

	var out, errOut bytes.Buffer
	code := rebalance.Run(ctx, guardutil.Env{RepoRoot: repo, Environ: env, Stdout: &out, Stderr: &errOut}, []string{"--apply"})
	if code != 0 {
		t.Fatalf("Run --apply exit %d: stderr=%s stdout=%s", code, errOut.String(), out.String())
	}
	if strings.Contains(out.String(), "f0001") || strings.Contains(out.String(), "f0003") || strings.Contains(out.String(), "f0004") || strings.Contains(out.String(), "f0007") {
		t.Errorf("unexpected item in output:\n%s", out.String())
	}
	for _, want := range []string{"demo: f0002 unsorted -> beta", "demo: f0005 unsorted ->", "demo: f0006 unsorted ->", "demo: f0008 unsorted ->", "demo: f0009 unsorted ->", "demo: f0010 unsorted ->"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in output:\n%s", want, out.String())
		}
	}
	// Missing tributary: key was inserted cleanly preserving body and other keys.
	updated, err := os.ReadFile(filepath.Join(repo, ".trackers/demo/issues/f0002/f0002.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(updated), "\ntributary: beta\n---\n\n# f0002\n") {
		t.Errorf("unexpected updated f0002.md:\n%s", string(updated))
	}

	// Duplicate tributary name in tributaries.toml fails closed.
	writeFixture(t, repo, ".trackers/demo/tributaries.toml",
		"[[tributary]]\nname = \"alpha\"\npurpose = \"One.\"\n[[tributary]]\nname = \"alpha\"\npurpose = \"Two.\"\n")
	out.Reset()
	errOut.Reset()
	if code := rebalance.Run(ctx, guardutil.Env{RepoRoot: repo, Environ: env, Stdout: &out, Stderr: &errOut}, []string{"--project", "demo"}); code == 0 || !strings.Contains(errOut.String(), "tributaries.toml") {
		t.Errorf("duplicate tributary: exit=%d stderr=%q", code, errOut.String())
	}

	// Reserved tributary name in tributaries.toml fails closed.
	writeFixture(t, repo, ".trackers/demo/tributaries.toml",
		"[[tributary]]\nname = \"unsorted\"\npurpose = \"Reserved.\"\n")
	out.Reset()
	errOut.Reset()
	if code := rebalance.Run(ctx, guardutil.Env{RepoRoot: repo, Environ: env, Stdout: &out, Stderr: &errOut}, []string{"--project", "demo"}); code == 0 || !strings.Contains(errOut.String(), "tributaries.toml") {
		t.Errorf("reserved tributary: exit=%d stderr=%q", code, errOut.String())
	}

	// Duplicate --project flag fails closed.
	out.Reset()
	errOut.Reset()
	if code := rebalance.Run(ctx, guardutil.Env{RepoRoot: repo, Environ: env, Stdout: &out, Stderr: &errOut}, []string{"--project", "demo", "--project", "demo"}); code == 0 || !strings.Contains(errOut.String(), "usage:") {
		t.Errorf("duplicate --project: exit=%d stderr=%q", code, errOut.String())
	}

	// Missing value starting with '-' fails closed.
	out.Reset()
	errOut.Reset()
	if code := rebalance.Run(ctx, guardutil.Env{RepoRoot: repo, Environ: env, Stdout: &out, Stderr: &errOut}, []string{"--project", "--apply"}); code == 0 || !strings.Contains(errOut.String(), "usage:") {
		t.Errorf("--project --apply: exit=%d stderr=%q", code, errOut.String())
	}
}
