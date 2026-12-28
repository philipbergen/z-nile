package work

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"znile/internal/cmd/board"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/stageproof"
)

// recorded is one call of the Luau original's work.decide, as its specs made it, with what it answered.
type recorded struct {
	Input    Input
	Keeper   map[string]string
	Claim    map[string]*ClaimFact
	CLI      string
	Lacks    map[string]string // "<activity>/<level>" -> the need
	Decision Decision
	Activity [3]string
	Report   string
	Queue    []string
	Status   []string
}

func (c *recorded) input() Input {
	in := c.Input
	in.KeeperProblem = func(r RaftFact) string { return c.Keeper[r.ID] }
	if c.Claim != nil {
		in.ClaimOf = func(r RaftFact) *ClaimFact { return c.Claim[r.ID] }
	}
	if c.CLI != "" {
		in.Capable = &Capability{CLI: c.CLI, Lacks: func(activity, level string, _ int) string { return c.Lacks[activity+"/"+level] }}
	}
	return in
}

// TestRecordedDecisions replays what the Luau original decided for every state its specs describe.
func TestRecordedDecisions(t *testing.T) {
	t.Parallel()
	file, err := os.Open("testdata/decisions.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	lines := bufio.NewScanner(file)
	lines.Buffer(nil, 1<<20)
	count, actions := 0, map[string]bool{}
	for lines.Scan() {
		count++
		var c recorded
		if err := json.Unmarshal(lines.Bytes(), &c); err != nil {
			t.Fatalf("line %d: %v", count, err)
		}
		in := c.input()
		d := Decide(in)
		actions[d.Action] = true
		same := d
		if len(d.Owed) == 0 {
			same.Owed = nil // the recording leaves an empty list out
		}
		same.CLIGap = false // historical decisions.jsonl predates f0803's CLIGap/Gaps fields
		same.Gaps = nil
		if !reflect.DeepEqual(same, c.Decision) {
			t.Errorf("line %d: decided\n%+v, want\n%+v", count, d, c.Decision)
			continue
		}
		activity, unit, level := ActivityOf(in, d)
		if got := [3]string{activity, unit, level}; got != c.Activity {
			t.Errorf("line %d: activity %v, want %v", count, got, c.Activity)
		}
		if got := Report(in, d, nil); got != c.Report {
			t.Errorf("line %d: reports\n%s\nwant\n%s", count, got, c.Report)
		}
		if got := Queue(in); !slices.Equal(got, c.Queue) {
			t.Errorf("line %d: queue\n%s\nwant\n%s", count, strings.Join(got, "\n"), strings.Join(c.Queue, "\n"))
		}
		if got := Status(in.Rafts); !slices.Equal(got, c.Status) {
			t.Errorf("line %d: status\n%s\nwant\n%s", count, strings.Join(got, "\n"), strings.Join(c.Status, "\n"))
		}
	}
	if err := lines.Err(); err != nil || count < 300 || len(actions) < 15 {
		t.Errorf("%d decisions with %d actions (%v): the recording is cut short", count, len(actions), err)
	}
}

func TestForRaftStageTransitionsAndResumed(t *testing.T) {
	t.Parallel()
	if !slices.Contains(resumed, "stage") {
		t.Fatalf("resumed must contain stage, got %v", resumed)
	}
	stagedFalse := false
	stagedTrue := true
	base := RaftFact{
		ID:          "R0010",
		Where:       "active",
		Issues:      []string{"c0010"},
		Layers:      []LayerFact{{Position: 1, Issue: "c0010", Name: "R0010/1/c0010", Commits: 1, Finished: true}},
		Stacked:     true,
		Trace:       true,
		TraceOK:     true,
		FinalReview: "approved",
		Lands:       true,
	}

	// Unstaged + unapproved -> stage before wait
	r := base
	r.Staged = &stagedFalse
	r.Unapproved = []string{"c0010 (no approval)"}
	if d := ForRaft(r, nil); d.Action != "stage" || !strings.Contains(d.Why, "zn done R0010 --stage") {
		t.Fatalf("expected stage for unstaged unapproved raft, got %+v", d)
	}

	// Unstaged + dispatched + approved -> stage
	r = base
	r.Staged = &stagedFalse
	r.Dispatched = true
	if d := ForRaft(r, nil); d.Action != "stage" {
		t.Fatalf("expected stage for unstaged dispatched raft, got %+v", d)
	}

	// Staged + unapproved -> wait for approve
	r = base
	r.Staged = &stagedTrue
	r.Unapproved = []string{"c0010 (no approval)"}
	if d := ForRaft(r, nil); d.Action != "wait" || !strings.Contains(d.Why, "zn approve c0010") {
		t.Fatalf("expected wait for staged unapproved raft, got %+v", d)
	}

	// Staged + approved + dispatched -> wait for person to run done
	r = base
	r.Staged = &stagedTrue
	r.Dispatched = true
	if d := ForRaft(r, nil); d.Action != "wait" || !strings.Contains(d.Why, "zn done R0010") {
		t.Fatalf("expected wait for staged dispatched raft, got %+v", d)
	}

	// Staged + approved + interactive -> done
	r = base
	r.Staged = &stagedTrue
	if d := ForRaft(r, nil); d.Action != "done" {
		t.Fatalf("expected done for staged approved interactive raft, got %+v", d)
	}

	// Built on unlanded raft -> skip stage and wait
	r = base
	r.Staged = &stagedFalse
	r.On = "R0005"
	r.OnLanded = false
	r.Dispatched = true
	if d := ForRaft(r, nil); d.Action != "wait" || !strings.Contains(d.Why, "built on R0005") {
		t.Fatalf("expected wait on unlanded base raft, got %+v", d)
	}
}

func TestStagedOfRequiresPublishedOriginCommit(t *testing.T) {
	t.Parallel()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	origin := filepath.Join(base, "origin.git")
	root := filepath.Join(base, "main")
	env := gittest.Env(t, "PICKMAN_DONE_GATE=", "ZN_LIVE=off")
	runGit := func(dir string, args ...string) string {
		t.Helper()
		out, errOut, code, gerr := cli.GitRun(context.Background(), dir, env, args...)
		if gerr != nil || code != 0 {
			t.Fatalf("git %v failed (%d, %v):\n%s\n%s", args, code, gerr, out, errOut)
		}
		return strings.TrimSpace(out)
	}
	write := func(rel, content string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	runGit(base, "init", "-q", "--bare", "-b", "main", origin)
	runGit(base, "init", "-q", "-b", "main", root)
	runGit(root, "config", "user.name", gittest.Name)
	runGit(root, "config", "user.email", gittest.Email)
	runGit(root, "remote", "add", "origin", origin)

	const (
		raftDir  = ".trackers/z-nile/rafts/active/R0010"
		issueDir = ".trackers/z-nile/issues/active/c0010"
	)
	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write(raftDir+"/R0010.md", "---\nid: R0010\ntype: chore\ntitle: One\nslug: one\nissues: [c0010]\ndesign: ready\nstatus: active-a-b-c\n---\n")
	write(issueDir+"/c0010.md", "---\nid: c0010\ntype: chore\ntitle: One\nslug: one\nraft: R0010\ndesign: ready\nstatus: active-a-b-c\n---\n")
	write("z-nile/src.txt", "base\n")
	runGit(root, "add", "-A")
	runGit(root, "commit", "-q", "-m", "seed")
	runGit(root, "push", "-q", "-u", "origin", "main")
	mainSHA := runGit(root, "rev-parse", "HEAD")

	runGit(root, "checkout", "-q", "-b", "R0010/1/c0010")
	write("z-nile/src.txt", "change\n")
	runGit(root, "add", "-A")
	runGit(root, "commit", "-q", "-m", "c0010: One")
	runGit(root, "push", "-q", "-u", "origin", "R0010/1/c0010")

	lsTree, errOut, code, gerr := cli.GitRun(context.Background(), root, env, "ls-tree", "-r", "-z", "--full-tree", "HEAD")
	if gerr != nil || code != 0 {
		t.Fatalf("ls-tree failed (%d, %v): %s", code, gerr, errOut)
	}
	treeHash, err := stageproof.NonApprovalTreeHash(lsTree, raftDir, []string{issueDir})
	if err != nil {
		t.Fatalf("NonApprovalTreeHash: %v", err)
	}
	write(raftDir+"/"+stageproof.File, stageproof.Render(stageproof.Proof{
		Raft: "R0010",
		Main: mainSHA,
		Tree: treeHash,
		Gate: stageproof.GateAffected,
		When: "2026-12-19T18:00:00Z",
	}))
	runGit(root, "add", raftDir+"/"+stageproof.File)
	runGit(root, "commit", "-q", "-m", "R0010: stage")
	localSHA := runGit(root, "rev-parse", "HEAD")

	r := &reader{ctx: context.Background(), env: guardutil.Env{RepoRoot: root, Environ: env}}
	fact := RaftFact{ID: "R0010", Root: ".trackers/z-nile"}
	tips := map[int]tip{1: {layer: guardutil.Layer{Raft: "R0010", Position: 1, Issue: "c0010", Name: "R0010/1/c0010"}, sha: localSHA}}

	// Committed locally only -> must report unstaged (false).
	if r.stagedOf(fact, raftDir, tips) {
		t.Fatal("stagedOf must return false when staged.md is only in an unpushed local commit")
	}

	// Push and fetch -> must report staged (true).
	runGit(root, "push", "-q", "origin", "R0010/1/c0010")
	runGit(root, "fetch", "-q", "origin")
	if !r.stagedOf(fact, raftDir, tips) {
		t.Fatal("stagedOf must return true once staged.md is pushed to origin/<topLayer>")
	}
}

func TestOptimisticNonTipUnstagedAndFork(t *testing.T) {
	t.Parallel()
	falseVal := false
	// (a) Non-tip R0010 with Staged == false beneath held active R0020 must advance past R0010 and wait on held R0020.
	inHeld := Input{
		Tributary:  "pipeline",
		Optimistic: true,
		Rafts: []RaftFact{
			{
				ID: "R0010", Tributary: "pipeline", Where: "active", Issues: []string{"c0010"},
				Layers:  []LayerFact{{Position: 1, Issue: "c0010", Name: "R0010/1/c0010", Finished: true}},
				Stacked: true, Trace: true, TraceOK: true, FinalReview: "approved",
				Lands: true, Unapproved: []string{"c0010 (no approval)"}, Staged: &falseVal,
			},
			{
				ID: "R0020", Tributary: "pipeline", Where: "active", On: "R0010", Optimistic: true,
				Issues:  []string{"c0020"},
				Layers:  []LayerFact{{Position: 1, Issue: "c0020", Name: "R0020/1/c0020", Finished: true}},
				Stacked: true, Trace: true, TraceOK: true, FinalReview: "approved",
				Lands:     true,
				StackHold: "R0020 held on R0010 (rework: fix base) — run ./zn stack resolve R0020 --action continue|restack|drop",
			},
		},
	}
	dHeld := Decide(inHeld)
	if dHeld.Action != "wait" || dHeld.Raft != "R0020" || !strings.Contains(dHeld.Why, "stack resolve") {
		t.Fatalf("expected wait on held R0020 (never re-staging non-tip R0010); got %+v", dHeld)
	}
	inNamed := inHeld
	inNamed.Optimistic = false
	inNamed.Asked = "R0020"
	dNamed := Decide(inNamed)
	if dNamed.Action != "wait" || dNamed.Raft != "R0020" || !strings.Contains(dNamed.Why, "stack resolve") {
		t.Fatalf("expected named work next R0020 to wait naming stack resolve instead of walking to R0010; got %+v", dNamed)
	}

	// (b) Forked tributary with one Staged == false raft must return wait on fork before per-raft actions.
	inFork := Input{
		Tributary:  "pipeline",
		Optimistic: true,
		Rafts: []RaftFact{
			{
				ID: "R0010", Tributary: "pipeline", Where: "active", Issues: []string{"c0010"},
				Layers:  []LayerFact{{Position: 1, Issue: "c0010", Name: "R0010/1/c0010", Finished: true}},
				Stacked: true, Trace: true, TraceOK: true, FinalReview: "approved",
				Lands: true, Unapproved: []string{"c0010 (no approval)"}, Staged: &falseVal,
			},
			{
				ID: "R0020", Tributary: "pipeline", Where: "active", Issues: []string{"c0020"},
				Layers:  []LayerFact{{Position: 1, Issue: "c0020", Name: "R0020/1/c0020", Finished: true}},
				Stacked: true, Trace: true, TraceOK: true, FinalReview: "approved",
				Lands: true,
			},
		},
	}
	dFork := Decide(inFork)
	if dFork.Action != "wait" || !strings.Contains(dFork.Why, "fork") || !strings.Contains(dFork.Why, "R0010") || !strings.Contains(dFork.Why, "R0020") {
		t.Fatalf("expected wait on forked tributary naming R0010 and R0020; got %+v", dFork)
	}
}

func TestOptimisticScopeCandidatesAndDerivedHold(t *testing.T) {
	t.Parallel()
	// (a) Scope isolates two projects sharing tributary "pipeline".
	inScoped := Input{
		Scope:      ".trackers/pickman",
		Tributary:  "pipeline",
		Optimistic: true,
		Rafts: []RaftFact{
			{
				ID: "R0010", Root: ".trackers/pickman", Tributary: "pipeline", Where: "active", Issues: []string{"c0010"},
				Layers:  []LayerFact{{Position: 1, Issue: "c0010", Name: "R0010/1/c0010", Finished: true}},
				Stacked: true, Trace: true, TraceOK: true, FinalReview: "approved", Lands: true,
				Unapproved: []string{"c0010 (no approval)"},
			},
			{
				ID: "R0020", Root: ".trackers/z-nile", Tributary: "pipeline", Where: "active", Issues: []string{"c0020"},
				Layers:  []LayerFact{{Position: 1, Issue: "c0020", Name: "R0020/1/c0020", Finished: true}},
				Stacked: true, Trace: true, TraceOK: true, FinalReview: "approved", Lands: true,
				Unapproved: []string{"c0020 (no approval)"},
			},
			{
				ID: "R0030", Root: ".trackers/z-nile", Tributary: "pipeline", Where: "backlog", Status: "prepared",
				DesignReady: true, Issues: []string{"c0030"},
			},
			{
				ID: "R0040", Root: ".trackers/pickman", Tributary: "pipeline", Where: "backlog", Status: "prepared",
				DesignReady: true, Issues: []string{"c0040"},
			},
		},
	}
	dScoped := Decide(inScoped)
	if dScoped.Action != "ready" || dScoped.Raft != "R0040" || !strings.Contains(dScoped.Why, "--on R0010 --optimistic") {
		t.Fatalf("expected scoped pickman ready R0040 --on R0010 --optimistic; got %+v", dScoped)
	}

	// (b) Unclaimable candidates (empty, Questions, closed dep, non-dep Block) are skipped in favor of R0050.
	nonDepBlock := "missing coherence review"
	inCands := Input{
		Tributary:  "pipeline",
		Optimistic: true,
		Issues: []IssueFact{
			{ID: "c0099", Status: "closed"},
			{ID: "c0043", Status: "prepared", Raft: "R0043", Deps: []string{"c0099"}},
		},
		Rafts: []RaftFact{
			{
				ID: "R0010", Tributary: "pipeline", Where: "active", Issues: []string{"c0010"},
				Layers:  []LayerFact{{Position: 1, Issue: "c0010", Name: "R0010/1/c0010", Finished: true}},
				Stacked: true, Trace: true, TraceOK: true, FinalReview: "approved", Lands: true,
				Unapproved: []string{"c0010 (no approval)"},
			},
			{ID: "R0041", Tributary: "pipeline", Where: "backlog", Status: "prepared", DesignReady: true, Issues: nil},
			{ID: "R0042", Tributary: "pipeline", Where: "backlog", Status: "prepared", DesignReady: true, Issues: []string{"c0042"}, Questions: true},
			{ID: "R0043", Tributary: "pipeline", Where: "backlog", Status: "prepared", DesignReady: true, Issues: []string{"c0043"}, Outside: []string{"c0099"}},
			{ID: "R0044", Tributary: "pipeline", Where: "backlog", Status: "prepared", DesignReady: true, Issues: []string{"c0044"}, Block: &nonDepBlock},
			{ID: "R0050", Tributary: "pipeline", Where: "backlog", Status: "prepared", DesignReady: true, Issues: []string{"c0050"}},
		},
	}
	dCands := Decide(inCands)
	if dCands.Action != "ready" || dCands.Raft != "R0050" {
		t.Fatalf("expected valid candidate R0050 after skipping unclaimable rafts; got %+v", dCands)
	}

	// (c) Active unfinished R0020 on backlog R0010 with empty StackHold returns wait (derived stopped hold).
	inDerived := Input{
		Tributary:  "pipeline",
		Optimistic: true,
		Rafts: []RaftFact{
			{ID: "R0010", Tributary: "pipeline", Where: "backlog", Status: "prepared", Issues: []string{"c0010"}},
			{
				ID: "R0020", Tributary: "pipeline", Where: "active", On: "R0010", Optimistic: true,
				Issues: []string{"c0020"},
				Layers: []LayerFact{{Position: 1, Issue: "c0020", Name: "R0020/1/c0020", Finished: false}},
			},
		},
	}
	dDerived := Decide(inDerived)
	if dDerived.Action != "wait" || !strings.Contains(dDerived.Why, "R0010") || !strings.Contains(dDerived.Why, "stopped") {
		t.Fatalf("expected wait on derived stopped hold from R0010; got %+v", dDerived)
	}
}

func TestApplyDispatchOutcomesAndStatus(t *testing.T) {
	t.Parallel()
	runs := map[string]*board.Dispatch{
		"R0010": {Outcome: "awaiting-approval"},
		"R0011": {Outcome: "awaiting-land"},
		"R0012": {Outcome: "awaiting-land", Questions: true},
		"R0013": {Outcome: "ok"},
	}
	rafts := []RaftFact{
		{ID: "R0010", Where: "active", Issues: []string{"c0010"}, Stacked: true, FinalReview: "approved", Trace: true, TraceOK: true, Unapproved: []string{"c0010 (no approval)"}, Layers: []LayerFact{{Position: 1, Issue: "c0010", Finished: true}}},
		{ID: "R0011", Where: "active", Layers: []LayerFact{{Position: 1, Issue: "c0011", Finished: true}}},
		{ID: "R0012", Where: "active", Layers: []LayerFact{{Position: 1, Issue: "c0012", Finished: true}}},
		{ID: "R0013", Where: "active", Layers: []LayerFact{{Position: 1, Issue: "c0013", Finished: true}}},
	}
	lines := Status(ApplyDispatchOutcomes(rafts, runs))
	if len(lines) != 4 {
		t.Fatalf("Status len = %d: %v", len(lines), lines)
	}
	if !strings.Contains(lines[0], "waits for approval: c0010") || !strings.Contains(lines[0], "(dispatch: awaiting-approval)") {
		t.Errorf("R0010 = %q", lines[0])
	}
	if !strings.Contains(lines[1], "dispatch: awaiting-land") {
		t.Errorf("R0011 = %q", lines[1])
	}
	if strings.Contains(lines[2], "awaiting-") {
		t.Errorf("R0012 with questions.md must omit awaiting: %q", lines[2])
	}
	if strings.Contains(lines[3], "dispatch:") {
		t.Errorf("R0013 with outcome=ok must stay unchanged: %q", lines[3])
	}
}

func TestForRaftLanding2RebasedFinalMax(t *testing.T) {
	t.Parallel()
	base := RaftFact{
		ID:         "R0010",
		Where:      "active",
		Marked:     true,
		TraceName:  "trace-002.md",
		Issues:     []string{"c0010", "c0020"},
		Layers:     []LayerFact{{Position: 1, Issue: "c0010", Landed: true}, {Position: 2, Issue: "c0020", Name: "R0010/2/c0020", Commits: 1, Finished: true}},
		Stacked:    true,
		Trace:      true,
		FinalRound: 2,
		FinalMax:   3,
	}
	open := base
	open.FinalReview = "open"
	dOpen := ForRaft(open, nil)
	if strings.Contains(dOpen.Why, "the last:") || !strings.Contains(dOpen.Why, "final-review-002.md") {
		t.Errorf("open landing 2 round 1 (2 of 3) must not warn lastRound: %q", dOpen.Why)
	}
	due := base
	due.FinalReview = "due"
	dDue := ForRaft(due, nil)
	if !strings.Contains(dDue.Why, "round 3 of at most 3") {
		t.Errorf("due landing 2 round 2 must say 'round 3 of at most 3': %q", dDue.Why)
	}
}

func TestApprovalOwedBareAndDotSlashZn(t *testing.T) {
	t.Parallel()
	gotDot := approvalOwed("c0010 has no approval. Run ./zn approve c0010 first.", "fallback")
	if gotDot.Command != "./zn approve c0010" || gotDot.Note != "c0010 has no approval." {
		t.Fatalf("dot-slash approvalOwed = %+v", gotDot)
	}
	gotBare := approvalOwed("c0010 has no approval. Run zn approve c0010 first.", "fallback")
	if gotBare.Command != "zn approve c0010" || gotBare.Note != "c0010 has no approval." {
		t.Fatalf("bare approvalOwed = %+v", gotBare)
	}
	gotPrefix := approvalOwed("needs approval. Run xzn approve c0010 first.", "fallback")
	if gotPrefix.Command != "fallback" || !strings.Contains(gotPrefix.Note, "xzn approve c0010") {
		t.Fatalf("non-zn prefix approvalOwed = %+v", gotPrefix)
	}
}

func TestRaftFactDetectsZeroByteAndNestedDispatchQuestions(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	origin := filepath.Join(base, "origin.git")
	root := filepath.Join(base, "repo")
	env := gittest.Env(t)
	runGit := func(dir string, args ...string) {
		t.Helper()
		_, errOut, code, err := cli.GitRun(context.Background(), dir, env, args...)
		if err != nil || code != 0 {
			t.Fatalf("git %v failed (%d, %v): %s", args, code, err, errOut)
		}
	}
	write := func(rel, content string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	runGit(base, "init", "-q", "--bare", "-b", "main", origin)
	runGit(base, "init", "-q", "-b", "main", root)
	runGit(root, "config", "user.name", gittest.Name)
	runGit(root, "config", "user.email", gittest.Email)
	runGit(root, "remote", "add", "origin", origin)

	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write(".trackers/z-nile/rafts/active/R0020/R0020.md", "---\nid: R0020\ntype: chore\ntitle: Empty Q\nslug: empty-q\nissues: [c0020]\ndesign: ready\nstatus: active-a-b-c\n---\n")
	write(".trackers/z-nile/rafts/active/R0020/questions.md", "")
	write(".trackers/z-nile/issues/active/c0020/c0020.md", "---\nid: c0020\ntype: chore\ntitle: M\nslug: m\nraft: R0020\ndesign: ready\nrisk: easy\nstatus: active-a-b-c\n---\n")
	write(".trackers/z-nile/rafts/active/R0021/R0021.md", "---\nid: R0021\ntype: chore\ntitle: Nested Q\nslug: nested-q\nissues: [c0021]\ndesign: ready\nstatus: active-a-b-c\n---\n")
	write(".trackers/z-nile/issues/active/c0021/c0021.md", "---\nid: c0021\ntype: chore\ntitle: M2\nslug: m2\nraft: R0021\ndesign: ready\nrisk: easy\nstatus: active-a-b-c\n---\n")
	runGit(root, "add", "-A")
	runGit(root, "commit", "-q", "-m", "seed")
	runGit(root, "push", "-q", "-u", "origin", "main")

	// Nested dispatch questions.md for R0021 (no top-level questions.md).
	write(".cache/dispatch/R0021/z-code-R0021-1/questions.md", "## Q1: Pick?\n")

	reader, err := newReader(context.Background(), guardutil.Env{RepoRoot: root, Environ: env})
	if err != nil {
		t.Fatal(err)
	}
	f20, err := reader.raftFact("R0020")
	if err != nil {
		t.Fatal(err)
	}
	if !f20.Questions {
		t.Fatalf("expected 0-byte raft questions.md to set R0020 Questions=true")
	}
	f21, err := reader.raftFact("R0021")
	if err != nil {
		t.Fatal(err)
	}
	if !f21.Questions {
		t.Fatalf("expected nested dispatch questions.md to set R0021 Questions=true")
	}
}

func TestForBuiltRaftGuessUnapproved(t *testing.T) {
	t.Parallel()
	base := RaftFact{
		ID:          "R0099",
		Issues:      []string{"f0099"},
		Stacked:     true,
		Trace:       true,
		FinalReview: "missing",
	}

	waiting := base
	waiting.GuessUnapproved = []string{"f0099 (no approval (1 guesses))"}
	actWait := forBuiltRaft(waiting)
	if actWait.Action != "wait" || !strings.Contains(actWait.Why, "before final review") || !strings.Contains(actWait.Why, "f0099") {
		t.Fatalf("expected wait before final review when GuessUnapproved is non-empty, got %+v", actWait)
	}

	approved := base
	approved.GuessUnapproved = nil
	actGo := forBuiltRaft(approved)
	if actGo.Action != "final-review" {
		t.Fatalf("expected final-review when guesses are approved (GuessUnapproved empty), got %+v", actGo)
	}
}
