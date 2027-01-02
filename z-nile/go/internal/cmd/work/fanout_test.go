package work

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"znile/internal/cmd/guardutil"
	"znile/internal/dispatch"
	"znile/internal/ideawork"
	"znile/internal/plumbing"
)

func fanoutTaskMap(p FanoutPlan) map[string]FanoutTask {
	out := make(map[string]FanoutTask, len(p.Tasks))
	for _, t := range p.Tasks {
		out[t.ID] = t
	}
	return out
}

func fanoutSkipMap(p FanoutPlan) map[string]string {
	out := make(map[string]string, len(p.Skips))
	for _, s := range p.Skips {
		out[s.ID] = s.Reason
	}
	return out
}

func TestNormalizeTouchedPaths(t *testing.T) {
	t.Parallel()
	homes := []string{"arcade", "pickman", "snake", "z-nile"}
	cases := []struct {
		name string
		home string
		raw  []string
		want []string
		ok   bool
	}{
		{"empty fails closed", "z-nile", nil, nil, false},
		{"blank entry fails closed", "z-nile", []string{"  "}, nil, false},
		{"absolute fails closed", "z-nile", []string{"/etc/passwd"}, nil, false},
		{"glob star fails closed", "z-nile", []string{"src/*.go"}, nil, false},
		{"glob qmark fails closed", "z-nile", []string{"src/a?.go"}, nil, false},
		{"glob bracket fails closed", "z-nile", []string{"src/[ab].go"}, nil, false},
		{"dot fails closed", "z-nile", []string{"."}, nil, false},
		{"dot in root fails closed", ".", []string{"."}, nil, false},
		{"dotdot fails closed", "z-nile", []string{".."}, nil, false},
		{"escaping root fails closed", "z-nile", []string{"../../outside"}, nil, false},
		{"escaping from dot home fails closed", ".", []string{"../arcade/src"}, nil, false},
		{"home relative single", "z-nile", []string{"src/alpha"}, []string{"z-nile/src/alpha"}, true},
		{"home relative dedup sort", "z-nile", []string{"src/beta", " src/alpha ", "src/alpha"}, []string{"z-nile/src/alpha", "z-nile/src/beta"}, true},
		{"repo relative cleaned before check", "z-nile", []string{"./z-nile/src/alpha"}, []string{"z-nile/src/alpha"}, true},
		{"whole list repo relative", "pickman", []string{"z-nile/src/a", "AGENTS.md"}, []string{"AGENTS.md", "z-nile/src/a"}, true},
		{"whole list trackers relative", "pickman", []string{".trackers/pickman/issues/f0001"}, []string{".trackers/pickman/issues/f0001"}, true},
		{"whole list scripts relative", "pickman", []string{"scripts/foo.sh"}, []string{"scripts/foo.sh"}, true},
		{"parent arcade home relative", "pickman", []string{"../arcade/src/shared"}, []string{"arcade/src/shared"}, true},
		{"root relative exact", "z-nile", []string{"zn"}, []string{"zn"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := NormalizeTouchedPaths(tc.home, tc.raw, homes)
			if ok != tc.ok || !slices.Equal(got, tc.want) {
				t.Fatalf("NormalizeTouchedPaths(%q, %v) = (%v, %v), want (%v, %v)", tc.home, tc.raw, got, ok, tc.want, tc.ok)
			}
		})
	}
	pA, okA := NormalizeTouchedPaths("pickman", []string{"src/shared/Score.luau"}, homes)
	pB, okB := NormalizeTouchedPaths("snake", []string{"src/shared/Score.luau"}, homes)
	if !okA || !okB || PathsConflict(pA, false, pB, false) {
		t.Fatalf("disjoint cross-project identical relative paths must not conflict: %v vs %v", pA, pB)
	}
}

func TestRaftPathsAndConflicts(t *testing.T) {
	t.Parallel()
	homes := []string{"arcade", "pickman", "z-nile"}
	homeOf := func(root string) string {
		if root == ".trackers/z-nile" {
			return "z-nile"
		}
		return "."
	}
	// Empty raft fails closed.
	if paths, unk := RaftPaths(RaftFact{ID: "R0001"}, nil, homeOf, homes); !unk || paths != nil {
		t.Fatalf("empty raft must be unknown, got (%v, %v)", paths, unk)
	}
	// Partially landed raft skips landed member absent from issues.
	r := RaftFact{
		ID:     "R0002",
		Where:  "active",
		Issues: []string{"f0001", "f0002"},
		Layers: []LayerFact{
			{Position: 1, Issue: "f0001", Landed: true},
			{Position: 2, Issue: "f0002", Finished: false},
		},
	}
	issues := []IssueFact{
		{ID: "f0002", Root: ".trackers/z-nile", Touched: []string{"go/a.go"}},
	}
	paths, unk := RaftPaths(r, issues, homeOf, homes)
	if unk || !slices.Equal(paths, []string{"z-nile/go/a.go"}) {
		t.Fatalf("partially landed raft got (%v, %v), want ([z-nile/go/a.go], false)", paths, unk)
	}
	// Missing non-landed member fails closed.
	rMiss := RaftFact{ID: "R0003", Where: "backlog", Issues: []string{"f0099"}}
	if _, unk := RaftPaths(rMiss, issues, homeOf, homes); !unk {
		t.Fatalf("missing non-landed member must fail closed as unknown")
	}
	// Unknown conflicts with known.
	if !PathsConflict([]string{"z-nile/a"}, false, nil, true) {
		t.Fatalf("unknown path must conflict with any raft")
	}
	if !PathsConflict([]string{"z-nile/src/alpha"}, false, []string{"z-nile/src/alpha/sub"}, false) {
		t.Fatalf("parent/child paths must conflict")
	}
	if PathsConflict([]string{"z-nile/src/alpha"}, false, []string{"z-nile/src/alpha2"}, false) {
		t.Fatalf("sibling prefix paths must not conflict")
	}
}

func TestHasUnapprovedUpstream(t *testing.T) {
	t.Parallel()
	in := Input{
		Rafts: []RaftFact{
			{ID: "R0001", Where: "done", Issues: []string{"f0001"}},
			{ID: "R0002", Where: "active", Issues: []string{"f0002"}, DispatchOutcome: dispatch.OutcomeAwaitingApproval},
			{ID: "R0003", Where: "backlog", Status: "prepared", DesignReady: true, Issues: []string{"f0003"}, Outside: []string{"f0002"}},
			{ID: "R0004", Where: "active", Issues: []string{"f0004"}, On: "R0001", OnLanded: true},
			{ID: "R0005", Where: "active", Issues: []string{"f0005"}, On: "R0006", OnLanded: false},
			{ID: "R0006", Where: "active", Issues: []string{"f0006"}},
			{ID: "R0007", Where: "backlog", Status: "prepared", DesignReady: true, Issues: []string{"f0007"}, Outside: []string{"f0008"}},
		},
		Issues: []IssueFact{
			{ID: "f0002", Raft: "R0002", Status: "active"},
			{ID: "f0003", Raft: "R0003", Status: "prepared", Deps: []string{"f0002"}},
			{ID: "f0004", Raft: "R0004", Status: "active"},
			{ID: "f0005", Raft: "R0005", Status: "active"},
			{ID: "f0006", Raft: "R0006", Status: "active"},
			{ID: "f0007", Raft: "R0007", Status: "prepared", Deps: []string{"f0008"}},
			{ID: "f0008", Status: "closed"},
		},
	}
	if bad, _ := HasUnapprovedUpstream(in, "R9999"); !bad {
		t.Fatalf("missing raft must fail closed")
	}
	if bad, why := HasUnapprovedUpstream(in, "R0003"); !bad || !strings.Contains(why, "awaiting approval") {
		t.Fatalf("R0003 upstream awaiting approval: got (%v, %q)", bad, why)
	}
	if bad, why := HasUnapprovedUpstream(in, "R0005"); !bad || !strings.Contains(why, "R0006") {
		t.Fatalf("R0005 on unlanded R0006: got (%v, %q)", bad, why)
	}
	if bad, why := HasUnapprovedUpstream(in, "R0004"); bad {
		t.Fatalf("R0004 on landed R0001 should pass, got %q", why)
	}
	if bad, why := HasUnapprovedUpstream(in, "R0007"); bad {
		t.Fatalf("R0007 on closed f0008 should pass, got %q", why)
	}
}

func TestIsolateDependentsBridgesRaftedMember(t *testing.T) {
	t.Parallel()
	in := Input{
		Rafts: []RaftFact{
			{ID: "R0010", Where: "active", Issues: []string{"f0010"}},
			{ID: "R0011", Where: "backlog", Status: "prepared", DesignReady: true, Issues: []string{"f0011"}, Outside: []string{"f0010"}},
			{ID: "R0012", Where: "backlog", Status: "prepared", DesignReady: true, Issues: []string{"f0012"}},
		},
		Issues: []IssueFact{
			{ID: "f0010", Raft: "R0010", Status: "active"},
			{ID: "f0011", Raft: "R0011", Status: "prepared", Deps: []string{"f0010"}},
			{ID: "f0012", Raft: "R0012", Status: "prepared"},
			{ID: "f0013", Status: "new", Deps: []string{"f0011"}},
		},
	}
	iso := IsolateDependents(in, map[string]string{"f0010": "questions.md"})
	if iso["f0010"] != "questions.md" {
		t.Fatalf("root f0010 must keep exact reason, got %+v", iso)
	}
	if !strings.Contains(iso["R0010"], "f0010") || !strings.Contains(iso["R0010"], "questions.md") {
		t.Fatalf("owning raft R0010 must be bridged, got %+v", iso)
	}
	if iso["R0011"] == "" || iso["f0013"] == "" {
		t.Fatalf("transitive dependents R0011 and f0013 must be isolated, got %+v", iso)
	}
	if iso["R0012"] != "" {
		t.Fatalf("unrelated R0012 must not be isolated, got %+v", iso)
	}
}

func TestPlanFanoutRulesScopeClaimsAndRouting(t *testing.T) {
	t.Parallel()
	in := Input{
		Scope: ".trackers/z-nile",
		Rafts: []RaftFact{
			// Out-of-scope active raft must STILL reserve its path!
			{ID: "R0001", Root: ".trackers/pickman", Where: "active", Status: "active", DesignReady: true, Issues: []string{"f0001"}, DispatchOutcome: dispatch.OutcomeAwaitingLand},
			// Overlapping with out-of-scope active raft R0001 (both resolve to z-nile/src/shared via repo-relative).
			{ID: "R0002", Root: ".trackers/z-nile", Where: "backlog", Status: "prepared", DesignReady: true, DepsMet: true, Issues: []string{"f0002"}},
			// Eligible unheld active raft with mechanical action (restack: activity == "") -> passes even when Capable rejects everything!
			{ID: "R0003", Root: ".trackers/z-nile", Where: "active", Status: "active", DesignReady: true, Issues: []string{"f0003"},
				Layers: []LayerFact{{Position: 1, Issue: "f0003", Name: "R0003/1/f0003", Commits: 1, Finished: true}}, Stacked: false},
			// Held by ActiveHeld lock -> skipped.
			{ID: "R0004", Root: ".trackers/z-nile", Where: "backlog", Status: "prepared", DesignReady: true, DepsMet: true, Issues: []string{"f0004"}},
			// Held by live Claims -> skipped.
			{ID: "R0005", Root: ".trackers/z-nile", Where: "backlog", Status: "prepared", DesignReady: true, DepsMet: true, Issues: []string{"f0005"}},
		},
		Issues: []IssueFact{
			{ID: "f0001", Root: ".trackers/pickman", Raft: "R0001", Status: "active", Touched: []string{"z-nile/src/shared"}},
			{ID: "f0002", Root: ".trackers/z-nile", Raft: "R0002", Status: "prepared", DesignReady: true, Touched: []string{"src/shared"}},
			{ID: "f0003", Root: ".trackers/z-nile", Raft: "R0003", Status: "active", Touched: []string{"src/mech"}},
			{ID: "f0004", Root: ".trackers/z-nile", Raft: "R0004", Status: "prepared", DesignReady: true, Touched: []string{"src/locked"}},
			{ID: "f0005", Root: ".trackers/z-nile", Raft: "R0005", Status: "prepared", DesignReady: true, Touched: []string{"src/claimed"}},
			// Standalone prepared raftless issue -> scheduled as mechanical ready task (bypassing Capable).
			{ID: "f0010", Root: ".trackers/z-nile", Status: "prepared", DesignReady: true},
			// Unchallenged idea -> skipped by strict Capable.
			{ID: "f0011", Root: ".trackers/z-nile", Status: "new", DraftBlock: "no idea-review-001.md"},
			// Disputed idea -> isolated (not classified as idea!).
			{ID: "f0012", Root: ".trackers/z-nile", Status: "new", DraftBlock: "open human bullet F1"},
			// Challenged design -> skipped by strict Capable.
			{ID: "f0013", Root: ".trackers/z-nile", Status: "new", DraftBlock: ""},
		},
		Claims: map[string]string{"R0005": "worker-1"},
		Capable: &Capability{
			CLI:   "tiny",
			Lacks: func(activity, level string, _ int) string { return "heavy model" },
		},
	}
	plan := PlanFanout(in, FanoutOpts{
		MaxConcurrency: 0, // must default to DefaultFanoutConcurrency (4)
		ActiveHeld:     []string{"R0004"},
		Homes:          []string{"pickman", "z-nile"},
		HomeOf: func(root string) string {
			if root == ".trackers/pickman" {
				return "pickman"
			}
			return "z-nile"
		},
	})
	if plan.MaxConcurrency != DefaultFanoutConcurrency {
		t.Fatalf("expected default concurrency %d, got %d", DefaultFanoutConcurrency, plan.MaxConcurrency)
	}
	tasks := fanoutTaskMap(plan)
	skips := fanoutSkipMap(plan)
	if tasks["R0003"].Kind != "raft" || tasks["R0003"].Activity != "" {
		t.Fatalf("mechanical active raft R0003 must bypass Capable filter, got tasks=%+v skips=%+v", plan.Tasks, plan.Skips)
	}
	if !strings.Contains(skips["R0002"], "R0001") {
		// When Capable rejects "code", R0002 is skipped by routing first; re-run with Capable nil to assert overlap reservation.
		inNoCap := in
		inNoCap.Capable = nil
		planNoCap := PlanFanout(inNoCap, FanoutOpts{
			MaxConcurrency: 0,
			ActiveHeld:     []string{"R0004"},
			Homes:          []string{"pickman", "z-nile"},
			HomeOf: func(root string) string {
				if root == ".trackers/pickman" {
					return "pickman"
				}
				return "z-nile"
			},
		})
		if !strings.Contains(fanoutSkipMap(planNoCap)["R0002"], "R0001") {
			t.Fatalf("R0002 must be skipped due to out-of-scope active raft R0001 reservation, got skips=%+v", fanoutSkipMap(planNoCap))
		}
	}
	if !strings.Contains(skips["R0004"], "claim") && !strings.Contains(skips["R0004"], "lock") {
		t.Fatalf("R0004 must be skipped due to ActiveHeld lock, got %q", skips["R0004"])
	}
	if skips["R0005"] == "" {
		t.Fatalf("R0005 must be skipped due to live Claims, got %+v", skips)
	}
	if tasks["f0010"].Kind != "ready" || !slices.Equal(tasks["f0010"].Argv, []string{"zn", "ready", "f0010"}) {
		t.Fatalf("standalone prepared issue f0010 must be scheduled as ready task, got tasks=%+v skips=%+v", plan.Tasks, plan.Skips)
	}
	if plan.Isolated["R0001"] != "pending land" {
		t.Fatalf("R0001 awaiting-land must isolate as pending land, got %q", plan.Isolated["R0001"])
	}
	if !strings.Contains(plan.Isolated["f0012"], "idea needs human") {
		t.Fatalf("disputed idea f0012 must be isolated, got %+v", plan.Isolated)
	}
	if !strings.Contains(skips["f0011"], WaitingWords) || !strings.Contains(skips["f0013"], WaitingWords) {
		t.Fatalf("model-needing f0011/f0013 must be skipped by Capable, got %+v", skips)
	}
}

func TestClassifyStop(t *testing.T) {
	t.Parallel()
	cases := []struct {
		code   int
		out    string
		reason string
		global bool
	}{
		{0, "ok", "", false},
		{dispatch.ExitUser, "questions.md", "questions.md", false},
		{dispatch.ExitGate, "ready to land R0010", "pending land", false},
		{dispatch.ExitGate, "outcome awaiting-land", "pending land", false},
		{dispatch.ExitGate, "auto_merge leaves prep to a human", "pending merge gate", false},
		{dispatch.ExitGate, "waits for a merge gate", "pending merge gate", false},
		{dispatch.ExitGate, "awaiting approval", "pending approval", false},
		{dispatch.ExitTripwire, "wire tripped", "tripwire", true},
		{dispatch.ExitPaused, "external commit", "paused-main", true},
		{1, "check.sh failed", "failing check.sh", false},
		{2, "boom", "failed (exit 2)", false},
	}
	for _, tc := range cases {
		r, g := ClassifyStop(tc.code, tc.out)
		if r != tc.reason || g != tc.global {
			t.Fatalf("ClassifyStop(%d, %q) = (%q, %v), want (%q, %v)", tc.code, tc.out, r, g, tc.reason, tc.global)
		}
	}
}

func TestExecuteFanoutTaskLanding(t *testing.T) {
	t.Parallel()
	t.Run("idea then land capture", func(t *testing.T) {
		t.Parallel()
		var calls []string
		code, reason, global := executeFanoutTask(
			context.Background(),
			FanoutTask{ID: "f0010", Kind: "idea", Argv: []string{"./zn", "idea", "f0010"}},
			func(_ context.Context, argv []string) (int, string) {
				calls = append(calls, strings.Join(argv, " "))
				return 0, "ok"
			},
			func(string, string) (bool, bool) { return false, false },
		)
		if code != 0 || reason != "" || global {
			t.Fatalf("unexpected stop: %d %q %v", code, reason, global)
		}
		want := []string{"zn idea f0010", "zn publish --capture f0010"}
		if !slices.Equal(calls, want) {
			t.Fatalf("calls = %v, want %v", calls, want)
		}
	})
	t.Run("existing capture stage with review skips idea", func(t *testing.T) {
		t.Parallel()
		var calls []string
		code, _, _ := executeFanoutTask(
			context.Background(),
			FanoutTask{ID: "f0010", Kind: "idea", Argv: []string{"./zn", "idea", "f0010"}},
			func(_ context.Context, argv []string) (int, string) {
				calls = append(calls, strings.Join(argv, " "))
				return 0, "ok"
			},
			func(id, kind string) (bool, bool) { return id == "f0010" && kind == "capture", true },
		)
		if code != 0 || !slices.Equal(calls, []string{"zn publish --capture f0010"}) {
			t.Fatalf("expected only publish --capture, got code=%d calls=%v", code, calls)
		}
	})
	t.Run("publish capture failure stops and isolates", func(t *testing.T) {
		t.Parallel()
		code, reason, global := executeFanoutTask(
			context.Background(),
			FanoutTask{ID: "f0010", Kind: "idea", Argv: []string{"./zn", "idea", "f0010"}},
			func(_ context.Context, argv []string) (int, string) {
				if argv[1] == "publish" {
					return 1, "check.sh failed"
				}
				return 0, "ok"
			},
			func(string, string) (bool, bool) { return false, false },
		)
		if code != 1 || reason != "failing check.sh" || global {
			t.Fatalf("got (%d, %q, %v), want (1, failing check.sh, false)", code, reason, global)
		}
	})
	t.Run("existing prep stage skips z-design", func(t *testing.T) {
		t.Parallel()
		called := false
		code, reason, _ := executeFanoutTask(
			context.Background(),
			FanoutTask{ID: "f0011", Kind: "design", Argv: []string{"./zn", "dispatch", "z-design", "f0011"}},
			func(context.Context, []string) (int, string) {
				called = true
				return 0, "ok"
			},
			func(id, kind string) (bool, bool) { return id == "f0011" && kind == "prep", false },
		)
		if called || code != dispatch.ExitGate || reason != "pending prep publish" {
			t.Fatalf("got called=%v code=%d reason=%q", called, code, reason)
		}
	})
	t.Run("unlanded prep stage after z-design isolates", func(t *testing.T) {
		t.Parallel()
		runs := 0
		code, reason, _ := executeFanoutTask(
			context.Background(),
			FanoutTask{ID: "f0011", Kind: "design", Argv: []string{"./zn", "dispatch", "z-design", "f0011"}},
			func(context.Context, []string) (int, string) {
				runs++
				return 0, "ok"
			},
			func(id, kind string) (bool, bool) { return runs > 0 && kind == "prep", false },
		)
		if runs != 1 || code != dispatch.ExitGate || reason != "pending prep publish" {
			t.Fatalf("got runs=%d code=%d reason=%q", runs, code, reason)
		}
	})
}

func TestRunFanoutLoopConcurrencyGlobalStopAndMaxWavesOne(t *testing.T) {
	t.Parallel()
	t.Run("maxWaves=1 computes transitive dependents in Isolated", func(t *testing.T) {
		t.Parallel()
		in := Input{
			Issues: []IssueFact{
				{ID: "f0001", Status: "new"},
				{ID: "f0002", Status: "new", Deps: []string{"f0001"}},
				{ID: "f0003", Status: "new"},
			},
		}
		res, err := RunFanoutLoop(
			context.Background(),
			func(context.Context) (Input, error) { return in, nil },
			func(_ context.Context, argv []string) (int, string) {
				if argv[len(argv)-1] == "f0001" {
					return dispatch.ExitUser, "questions.md"
				}
				return 0, "ok"
			},
			nil,
			FanoutOpts{MaxConcurrency: 2},
			1,
		)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if res.Isolated["f0001"] != "questions.md" || res.Isolated["f0002"] == "" {
			t.Fatalf("expected f0001 and transitive dependent f0002 isolated, got %+v", res.Isolated)
		}
		if !slices.Contains(res.Completed, "f0003") {
			t.Fatalf("expected unrelated f0003 completed, got %+v", res)
		}
	})
	t.Run("global stop halts subsequent waves and bounds concurrency", func(t *testing.T) {
		t.Parallel()
		var inflight, maxSeen atomic.Int32
		var mu sync.Mutex
		var ran []string
		waves := 0
		in := Input{
			Issues: []IssueFact{
				{ID: "f0001", Status: "new"},
				{ID: "f0002", Status: "new"},
				{ID: "f0003", Status: "new"},
				{ID: "f0004", Status: "new"},
			},
		}
		res, err := RunFanoutLoop(
			context.Background(),
			func(context.Context) (Input, error) {
				waves++
				return in, nil
			},
			func(_ context.Context, argv []string) (int, string) {
				cur := inflight.Add(1)
				for {
					prev := maxSeen.Load()
					if cur <= prev || maxSeen.CompareAndSwap(prev, cur) {
						break
					}
				}
				time.Sleep(15 * time.Millisecond)
				id := argv[len(argv)-1]
				mu.Lock()
				ran = append(ran, id)
				mu.Unlock()
				inflight.Add(-1)
				if id == "f0001" {
					return dispatch.ExitTripwire, "tripwire"
				}
				return 0, "ok"
			},
			nil,
			FanoutOpts{MaxConcurrency: 2},
			3,
		)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if res.GlobalStop != "tripwire" || waves != 1 {
			t.Fatalf("expected global stop tripwire after 1 wave, got res=%+v waves=%d", res, waves)
		}
		if maxSeen.Load() > 2 || inflight.Load() != 0 {
			t.Fatalf("maxSeen=%d (want <=2), inflight=%d (want 0)", maxSeen.Load(), inflight.Load())
		}
		if len(ran) == 0 {
			t.Fatalf("expected tasks executed")
		}
	})
}

func TestResolveZNExecutable(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	// Fallback when <mainRoot>/zn does not exist.
	got := ResolveZNExecutable(dir)
	if got == "" {
		t.Fatalf("ResolveZNExecutable must fall back when zn is missing")
	}
	// Prefers executable <mainRoot>/zn when present.
	znPath := filepath.Join(dir, "zn")
	if err := os.WriteFile(znPath, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := ResolveZNExecutable(dir); got != znPath {
		t.Fatalf("got %q, want %q", got, znPath)
	}
}

func TestDispatchQuestionsParityAndFanoutCLIFlags(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	origin := filepath.Join(base, "origin.git")
	repo := filepath.Join(base, "repo")
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_CONFIG_GLOBAL=/dev/null",
			"GIT_CONFIG_NOSYSTEM=1",
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git(base, "init", "--bare", "-b", "main", origin)
	git(base, "init", "-b", "main", repo)
	git(repo, "remote", "add", "origin", "file:///nonexistent/unreachable.git")
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write(".trackers/z-nile/issues/f0010/f0010.md", "---\nid: f0010\ntype: feature\ntitle: A\nslug: a\nraft:\ndepends_on: []\ndesign: draft\nrisk: normal\nidea: challenged\nstatus: new-a-b-c\n---\n\n# f0010\n")
	write(".trackers/z-nile/issues/f0010/idea-review-001.md", "# review\nVerdict: approve\n")
	write(".trackers/z-nile/rafts/R0010/R0010.md", "---\nid: R0010\ntype: feature\ntitle: R\nslug: r\nissues: [f0011]\ndesign: ready\nrisk: normal\nstatus: prepared-a-b-c\n---\n")
	write(".trackers/z-nile/issues/f0011/f0011.md", "---\nid: f0011\ntype: feature\ntitle: B\nslug: b\nraft: R0010\ndepends_on: []\ndesign: ready\nrisk: normal\nstatus: prepared-a-b-c\n---\n")
	git(repo, "add", ".")
	git(repo, "commit", "-q", "-m", "seed")
	git(repo, "update-ref", "refs/remotes/origin/main", "HEAD")

	// Dispatch-side questions.md for both issue and raft (absent from origin/main).
	write(".cache/dispatch/f0010/questions.md", "## Q1\nBlocked.\n")
	write(".cache/dispatch/R0010/questions.md", "## Q1\nBlocked raft.\n")

	env := guardutil.Env{
		RepoRoot: repo,
		Environ:  []string{"ZN_LIVE=off", "PICKMAN_PUBLISH=0", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"},
	}
	// Verify Collect reads dispatch-side questions.md without touching unreachable origin.
	in, err := Collect(context.Background(), env, "")
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if iss := issueOf(in.Issues, "f0010"); iss == nil || !iss.Questions {
		t.Fatalf("expected f0010.Questions=true from .cache/dispatch, got %+v", iss)
	}
	if rf := find(in.Rafts, "R0010"); rf == nil || !rf.Questions {
		t.Fatalf("expected R0010.Questions=true from .cache/dispatch, got %+v", rf)
	}

	// Verify offline --dry-run --json succeeds even with unreachable origin and isolates both.
	var stdout, stderr bytes.Buffer
	e := env
	e.Stdout, e.Stderr = &stdout, &stderr
	if code := Run(context.Background(), e, []string{"fanout", "--dry-run", "--json", "--concurrency", "4"}); code != 0 {
		t.Fatalf("fanout --dry-run failed (%d): stderr=%s", code, stderr.String())
	}
	var plan FanoutPlan
	if err := json.Unmarshal(stdout.Bytes(), &plan); err != nil {
		t.Fatalf("unmarshal plan: %v\n%s", err, stdout.String())
	}
	if plan.Isolated["f0010"] == "" || plan.Isolated["R0010"] == "" {
		t.Fatalf("expected f0010 and R0010 isolated, got %+v", plan.Isolated)
	}

	// Verify --fresh --dry-run attempts to fetch unreachable origin (and fails or returns error).
	// Wait: `git fetch` errors are ignored on origin/main in collectWith? FetchAllBus(required=true) returns error.
	stdout.Reset()
	stderr.Reset()
	if code := Run(context.Background(), e, []string{"fanout", "--fresh", "--dry-run"}); code == 0 {
		t.Fatalf("expected --fresh --dry-run to fail against unreachable origin")
	}

	// Verify invalid flags and cross-subcommand flags are refused.
	badArgs := [][]string{
		{"fanout", "--concurrency", "0"},
		{"fanout", "--concurrency", "abc"},
		{"fanout", "--max-waves", "0"},
		{"fanout", "--one"},
		{"fanout", "--released", "1"},
		{"fanout", "--ui"},
		{"fanout", "--optimistic"},
		{"fanout", "extra"},
		{"next", "--dry-run"},
		{"next", "--json"},
		{"queue", "--concurrency", "2"},
		{"status", "--max-waves", "2"},
		{"graph", "R0010", "--json"},
		{"--dry-run"},
	}
	for _, args := range badArgs {
		stdout.Reset()
		stderr.Reset()
		if code := Run(context.Background(), e, args); code == 0 {
			t.Errorf("expected zn work %v to fail, got exit 0", args)
		}
	}

	// Verify defaultStageProbe reads meta.ItemDir/idea-review-001.md.
	stageDir := plumbing.StageDirOf(repo, "f0010")
	write(".cache/plumbing/f0010/"+plumbing.StageMetaFile, `{"version":1,"kind":"capture","id":"f0010","base_sha":"0123456789abcdef0123456789abcdef01234567","root":".trackers/z-nile","item_dir":".trackers/z-nile/issues/f0010","stage_ref":"refs/zn/stage/f0010"}`)
	if exists, hasRev := defaultStageProbe(repo)("f0010", "capture"); !exists || hasRev {
		t.Fatalf("expected capture stage without review, got (%v, %v) at %s", exists, hasRev, stageDir)
	}
	write(".cache/plumbing/f0010/.trackers/z-nile/issues/f0010/idea-review-001.md", "# review\n")
	if exists, hasRev := defaultStageProbe(repo)("f0010", "capture"); !exists || !hasRev {
		t.Fatalf("expected capture stage with review, got (%v, %v)", exists, hasRev)
	}
}

func TestReview001Fixes(t *testing.T) {
	t.Parallel()
	homes := []string{"z-nile"}
	homeOf := func(string) string { return "z-nile" }

	t.Run("F1 active unknown-path raft runs solo without deadlocking", func(t *testing.T) {
		t.Parallel()
		in := Input{
			Rafts: []RaftFact{
				{ID: "R0013", Root: ".trackers/z-nile", Where: "active", Status: "active", DesignReady: true, Issues: []string{"f0013"}},
				{ID: "R0010", Root: ".trackers/z-nile", Where: "backlog", Status: "prepared", DesignReady: true, DepsMet: true, Issues: []string{"f0010"}},
			},
			Issues: []IssueFact{
				{ID: "f0013", Root: ".trackers/z-nile", Raft: "R0013", Status: "active"}, // missing Touched -> unknown
				{ID: "f0010", Root: ".trackers/z-nile", Raft: "R0010", Status: "prepared", DesignReady: true, Touched: []string{"src/alpha"}},
			},
		}
		plan := PlanFanout(in, FanoutOpts{MaxConcurrency: 4, Homes: homes, HomeOf: homeOf})
		tasks := fanoutTaskMap(plan)
		if len(plan.Tasks) != 1 || tasks["R0013"].Kind != "raft" {
			t.Fatalf("expected active unknown-path R0013 scheduled solo, got tasks=%+v skips=%+v", plan.Tasks, plan.Skips)
		}
		if !strings.Contains(fanoutSkipMap(plan)["R0010"], "R0013") {
			t.Fatalf("expected backlog R0010 skipped due to R0013, got skips=%+v", plan.Skips)
		}
	})

	t.Run("F1 sole ready backlog unknown-path raft runs solo while second is skipped", func(t *testing.T) {
		t.Parallel()
		in := Input{
			Rafts: []RaftFact{
				{ID: "R0010", Root: ".trackers/z-nile", Where: "backlog", Status: "prepared", DesignReady: true, DepsMet: true, Issues: []string{"f0010"}},
				{ID: "R0011", Root: ".trackers/z-nile", Where: "backlog", Status: "prepared", DesignReady: true, DepsMet: true, Issues: []string{"f0011"}},
			},
			Issues: []IssueFact{
				{ID: "f0010", Root: ".trackers/z-nile", Raft: "R0010", Status: "prepared", DesignReady: true},
				{ID: "f0011", Root: ".trackers/z-nile", Raft: "R0011", Status: "prepared", DesignReady: true},
			},
		}
		plan := PlanFanout(in, FanoutOpts{MaxConcurrency: 4, Homes: homes, HomeOf: homeOf})
		if len(plan.Tasks) != 1 || plan.Tasks[0].ID != "R0010" {
			t.Fatalf("expected sole unknown-path R0010 selected, got tasks=%+v skips=%+v", plan.Tasks, plan.Skips)
		}
		if !strings.Contains(fanoutSkipMap(plan)["R0011"], "unknown Touched modules") {
			t.Fatalf("expected second unknown-path R0011 skipped, got skips=%+v", plan.Skips)
		}
	})

	t.Run("F1 unknown-path raft ranking ahead of disjoint known-path rafts still runs known rafts in parallel", func(t *testing.T) {
		t.Parallel()
		in := Input{
			Rafts: []RaftFact{
				// R0001 unblocks R0002? No, simply lowest ID so Order puts R0001 before R0010/R0011.
				{ID: "R0001", Root: ".trackers/z-nile", Where: "backlog", Status: "prepared", DesignReady: true, DepsMet: true, Issues: []string{"f0001"}},
				{ID: "R0010", Root: ".trackers/z-nile", Where: "backlog", Status: "prepared", DesignReady: true, DepsMet: true, Issues: []string{"f0010"}},
				{ID: "R0011", Root: ".trackers/z-nile", Where: "backlog", Status: "prepared", DesignReady: true, DepsMet: true, Issues: []string{"f0011"}},
			},
			Issues: []IssueFact{
				{ID: "f0001", Root: ".trackers/z-nile", Raft: "R0001", Status: "prepared", DesignReady: true}, // unknown
				{ID: "f0010", Root: ".trackers/z-nile", Raft: "R0010", Status: "prepared", DesignReady: true, Touched: []string{"src/a"}},
				{ID: "f0011", Root: ".trackers/z-nile", Raft: "R0011", Status: "prepared", DesignReady: true, Touched: []string{"src/b"}},
			},
		}
		plan := PlanFanout(in, FanoutOpts{MaxConcurrency: 4, Homes: homes, HomeOf: homeOf})
		tasks := fanoutTaskMap(plan)
		if len(plan.Tasks) != 2 || tasks["R0010"].Kind != "raft" || tasks["R0011"].Kind != "raft" {
			t.Fatalf("expected disjoint known-path R0010 and R0011 in parallel, got tasks=%+v skips=%+v", plan.Tasks, plan.Skips)
		}
		if !strings.Contains(fanoutSkipMap(plan)["R0001"], "unknown Touched modules") {
			t.Fatalf("expected R0001 skipped when known rafts selected, got skips=%+v", plan.Skips)
		}
	})

	t.Run("F2 execution from linked worktree runs child in mainRoot", func(t *testing.T) {
		t.Parallel()
		base := t.TempDir()
		repo := filepath.Join(base, "repo")
		wt := filepath.Join(base, "wt")
		git := func(dir string, args ...string) {
			t.Helper()
			cmd := exec.Command("git", args...)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(),
				"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
				"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid",
				"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid",
			)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
		}
		git(base, "init", "-b", "main", repo)
		write := func(rel, body string, perm os.FileMode) {
			p := filepath.Join(repo, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(body), perm); err != nil {
				t.Fatal(err)
			}
		}
		write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
		write(".trackers/z-nile/issues/f0010/f0010.md", "---\nid: f0010\ntype: feature\ntitle: A\nslug: a\nraft:\ndepends_on: []\ndesign: draft\nrisk: normal\nidea: challenged\nstatus: new-a-b-c\n---\n\n# f0010\n", 0o644)
		write(".trackers/z-nile/issues/f0010/idea-review-001.md", "# review\nVerdict: approve\n", 0o644)
		pwdFile := filepath.Join(base, "child.pwd")
		write("zn", "#!/bin/sh\npwd > \""+pwdFile+"\"\nexit 0\n", 0o755)
		git(repo, "add", ".")
		git(repo, "commit", "-q", "-m", "seed")
		git(repo, "update-ref", "refs/remotes/origin/main", "HEAD")
		git(repo, "worktree", "add", "-q", "-b", "feature", wt, "HEAD")

		var stdout, stderr bytes.Buffer
		env := guardutil.Env{
			RepoRoot: wt,
			Stdout:   &stdout,
			Stderr:   &stderr,
			Environ:  []string{"ZN_LIVE=off", "PICKMAN_PUBLISH=0", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"},
		}
		if code := Run(context.Background(), env, []string{"fanout", "--max-waves", "1", "--json"}); code != 0 {
			t.Fatalf("fanout from linked worktree failed (%d): %s", code, stderr.String())
		}
		rawPwd, err := os.ReadFile(pwdFile)
		if err != nil {
			t.Fatalf("read child.pwd: %v", err)
		}
		gotDir, _ := filepath.EvalSymlinks(strings.TrimSpace(string(rawPwd)))
		wantDir, _ := filepath.EvalSymlinks(repo)
		if gotDir != wantDir {
			t.Fatalf("child ran in %q, want mainRoot %q", gotDir, wantDir)
		}
	})

	t.Run("F3 idea advances to design across waves while completed id+kind never repeats", func(t *testing.T) {
		t.Parallel()
		wave := 0
		var calls []string
		var mu sync.Mutex
		res, err := RunFanoutLoop(
			context.Background(),
			func(context.Context) (Input, error) {
				wave++
				if wave == 1 {
					return Input{Issues: []IssueFact{
						{ID: "f0001", Status: "new", DraftBlock: "no idea-review-001.md"},
						{ID: "f0002", Status: "new", DraftBlock: ""},
					}}, nil
				}
				// Wave 2: f0001 progressed to design, f0002 stayed unchanged (must not re-run!).
				return Input{Issues: []IssueFact{
					{ID: "f0001", Status: "new", DraftBlock: ""},
					{ID: "f0002", Status: "new", DraftBlock: ""},
				}}, nil
			},
			func(_ context.Context, argv []string) (int, string) {
				mu.Lock()
				calls = append(calls, strings.Join(argv, " "))
				mu.Unlock()
				return 0, "ok"
			},
			nil,
			FanoutOpts{MaxConcurrency: 2},
			3,
		)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if res.Waves != 2 {
			t.Fatalf("expected 2 waves (stopping once nothing runnable remains in wave 3), got %d (calls=%v)", res.Waves, calls)
		}
		if !slices.Equal(res.Completed, []string{"f0001", "f0002"}) {
			t.Fatalf("expected deduplicated Completed [f0001 f0002], got %+v", res.Completed)
		}
		f0002Designs := 0
		f0001Designs := 0
		for _, c := range calls {
			if c == "zn dispatch z-design f0002" {
				f0002Designs++
			}
			if c == "zn dispatch z-design f0001" {
				f0001Designs++
			}
		}
		if f0002Designs != 1 || f0001Designs != 1 {
			t.Fatalf("expected f0001 and f0002 each designed once, calls=%v", calls)
		}
	})

	t.Run("F4 open idea rework skipped instead of dispatching z-design", func(t *testing.T) {
		t.Parallel()
		in := Input{
			Issues: []IssueFact{
				{
					ID:         "f0050",
					Root:       ".trackers/z-nile",
					Status:     "new",
					DraftBlock: "",
					ReworkOpen: &ReworkOpen{NeedsIdea: true, IdeaRecaptured: false, Summary: "W1 idea"},
				},
			},
		}
		plan := PlanFanout(in, FanoutOpts{MaxConcurrency: 4, Homes: homes, HomeOf: homeOf})
		if len(plan.Tasks) != 0 {
			t.Fatalf("expected open idea rework not dispatched, got tasks=%+v", plan.Tasks)
		}
		if !strings.Contains(fanoutSkipMap(plan)["f0050"], "recapture") {
			t.Fatalf("expected recapture skip reason, got skips=%+v", plan.Skips)
		}
	})

	t.Run("F5 wave 1 collect error preserves wave 0 static stops", func(t *testing.T) {
		t.Parallel()
		wave := 0
		res, err := RunFanoutLoop(
			context.Background(),
			func(context.Context) (Input, error) {
				wave++
				if wave == 1 {
					return Input{Issues: []IssueFact{
						{ID: "f0001", Status: "new", Questions: true},
						{ID: "f0002", Status: "new", Deps: []string{"f0001"}},
						{ID: "f0003", Status: "new"},
					}}, nil
				}
				return Input{}, context.DeadlineExceeded
			},
			func(context.Context, []string) (int, string) { return 0, "ok" },
			nil,
			FanoutOpts{MaxConcurrency: 2},
			2,
		)
		if err == nil {
			t.Fatalf("expected error from wave 2 collect")
		}
		if res.Isolated["f0001"] != "questions.md" || res.Isolated["f0002"] == "" {
			t.Fatalf("expected static stops preserved on wave 2 collect error, got %+v", res.Isolated)
		}
	})

	t.Run("F6 done rafts and closed issues excluded from isolated", func(t *testing.T) {
		t.Parallel()
		in := Input{
			Rafts: []RaftFact{
				{ID: "R0001", Where: "done", Questions: true, Issues: []string{"f0001"}},
			},
			Issues: []IssueFact{
				{ID: "f0002", Status: "closed", Questions: true},
				{ID: "f0003", Status: "new", Deps: []string{"f0002"}},
			},
		}
		plan := PlanFanout(in, FanoutOpts{MaxConcurrency: 4, Homes: homes, HomeOf: homeOf})
		if len(plan.Isolated) != 0 {
			t.Fatalf("finished units must not enter Isolated, got %+v", plan.Isolated)
		}
	})
}

func TestQueuedIdeaFanoutAndWorkWalk(t *testing.T) {
	t.Parallel()
	homes := []string{"z-nile"}
	homeOf := func(string) string { return "z-nile" }
	const draftBlock = "no idea-review-001.md (the idea was not challenged): zn idea f0010"

	in := Input{
		Issues: []IssueFact{
			{ID: "f0010", Status: "new", DesignReady: false, IdeaState: "queued", DraftBlock: draftBlock, Tributary: "ui"},
			{ID: "f0011", Status: "new", DesignReady: false, IdeaState: "unchallenged", DraftBlock: draftBlock, Tributary: "ui"},
			{ID: "f0012", Status: "new", DesignReady: false, Deps: []string{"f0010"}, Tributary: "ui"},
		},
	}
	plan := PlanFanout(in, FanoutOpts{MaxConcurrency: 4, Homes: homes, HomeOf: homeOf})
	tasks := fanoutTaskMap(plan)
	if got := tasks["f0010"].Argv; !slices.Equal(got, []string{"zn", "idea", "f0010", "--mature"}) {
		t.Fatalf("queued fanout argv = %v, want [zn idea f0010 --mature]", got)
	}
	var ran [][]string
	code, reason, _ := executeFanoutTask(context.Background(), tasks["f0010"], func(_ context.Context, argv []string) (int, string) {
		ran = append(ran, slices.Clone(argv))
		return 0, ""
	}, nil)
	if code != 0 || reason != "" {
		t.Fatalf("executeFanoutTask queued failed: code=%d reason=%q", code, reason)
	}
	if len(ran) != 2 || !slices.Equal(ran[0], []string{"zn", "idea", "f0010", "--mature"}) || !slices.Equal(ran[1], []string{"zn", "publish", "--capture", "f0010", "-m", "tracker: new f0010"}) {
		t.Fatalf("unexpected fanout commands: %v", ran)
	}

	// Named walk (One: false) on queued idea returns action "idea".
	inQ := in
	inQ.Asked = "f0010"
	inQ.One = false
	if d := Decide(inQ); d.Action != "idea" || d.Ticket != "f0010" {
		t.Fatalf("Decide(f0010, One=false) = %+v, want idea f0010", d)
	}
	// Dependent walk on f0012 (depends on queued f0010) returns action "idea" for f0010.
	inDep := in
	inDep.Asked = "f0012"
	inDep.One = false
	if d := Decide(inDep); d.Action != "idea" || d.Ticket != "f0010" {
		t.Fatalf("Decide(f0012, One=false) = %+v, want idea f0010", d)
	}
	// Unchallenged idea still waits for the person.
	inU := in
	inU.Asked = "f0011"
	inU.One = false
	if d := Decide(inU); d.Action != "wait" {
		t.Fatalf("Decide(f0011 unchallenged) = %+v, want wait", d)
	}
	// PickTributaryUnit skips queued idea when Capable has "idea" but lacks "idea-challenge".
	inTrib := Input{
		Issues: []IssueFact{{ID: "f0010", Status: "new", IdeaState: "queued", DraftBlock: draftBlock, Tributary: "ui"}},
		Capable: &Capability{
			CLI: "test",
			Lacks: func(activity, _ string, _ int) string {
				if activity == "idea-challenge" {
					return "ultra"
				}
				return ""
			},
		},
	}
	if d, ok, err := PickTributaryUnit(inTrib, "ui"); err != nil || ok {
		t.Fatalf("PickTributaryUnit should skip queued idea lacking idea-challenge: d=%+v ok=%v err=%v", d, ok, err)
	}
}

func TestDefaultStageProbeQueuedRechallenge(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		cmd.Env = append(os.Environ(),
			"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid",
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const itemDir = ".trackers/z-nile/issues/f0042"
	baseDoc := "---\nid: f0042\ntype: feature\ntitle: Requeued\nslug: requeued\ndesign: draft\nidea: queued\nstatus: new-a-b-c\n---\n\n# f0042: Requeued\n\n## Problem\n- p\n"
	challengedDoc := strings.Replace(baseDoc, "idea: queued", "idea: challenged", 1)
	freshRev := "# Idea review 001\nBasis: " + ideawork.BasisDigest(baseDoc) + "\n\n## Verdict\napprove\n"
	staleRev := "# Idea review 001\nBasis: 0000000000000000000000000000000000000000000000000000000000000000\n\n## Verdict\napprove\n"

	git("init", "-b", "main")
	write(itemDir+"/f0042.md", baseDoc)
	write(itemDir+"/idea-review-001.md", staleRev)
	git("add", ".")
	git("commit", "-q", "-m", "seed")
	baseSHA := git("rev-parse", "HEAD")

	meta := `{"version":1,"kind":"capture","id":"f0042","base_sha":"` + baseSHA + `","root":".trackers/z-nile","item_dir":"` + itemDir + `","stage_ref":"refs/zn/stage/f0042"}`
	write(".cache/plumbing/f0042/"+plumbing.StageMetaFile, meta)
	// Case 1: unmatured stage (idea: queued) carrying pre-existing review file must NOT skip --mature.
	write(".cache/plumbing/f0042/"+itemDir+"/f0042.md", baseDoc)
	write(".cache/plumbing/f0042/"+itemDir+"/idea-review-001.md", freshRev)
	var ran []string
	code, reason, _ := executeFanoutTask(
		context.Background(),
		FanoutTask{ID: "f0042", Kind: "idea", Argv: []string{"zn", "idea", "f0042", "--mature"}},
		func(_ context.Context, argv []string) (int, string) {
			ran = append(ran, strings.Join(argv, " "))
			return 0, ""
		},
		defaultStageProbe(repo),
	)
	if code != 0 || reason != "" || !slices.Equal(ran, []string{"zn idea f0042 --mature", "zn publish --capture f0042 -m tracker: new f0042"}) {
		t.Fatalf("unmatured queued stage must run --mature then land, got code=%d reason=%q ran=%v", code, reason, ran)
	}
	// Case 2: challenged stage with stale Basis: review must NOT skip --mature.
	write(".cache/plumbing/f0042/"+itemDir+"/f0042.md", challengedDoc)
	write(".cache/plumbing/f0042/"+itemDir+"/idea-review-001.md", staleRev)
	if exists, hasRev := defaultStageProbe(repo)("f0042", "capture"); !exists || hasRev {
		t.Fatalf("stale Basis: review on queued base must return (true, false), got (%v, %v)", exists, hasRev)
	}
	// Case 3: challenged stage with fresh Basis: review skips --mature.
	write(".cache/plumbing/f0042/"+itemDir+"/idea-review-001.md", freshRev)
	if exists, hasRev := defaultStageProbe(repo)("f0042", "capture"); !exists || !hasRev {
		t.Fatalf("fresh Basis: review on queued base must return (true, true), got (%v, %v)", exists, hasRev)
	}
}

func TestFanoutEagerUnblockingAndBlockers(t *testing.T) {
	t.Parallel()
	in := Input{
		Rafts: []RaftFact{
			// Empty backlog raft with Questions=true must be completely ignored.
			{ID: "R0080", Root: ".trackers/z-nile", Where: "backlog", Status: "prepared", DesignReady: true, Questions: true, QuestionsPath: ".cache/dispatch/R0080/questions.md"},
		},
		Issues: []IssueFact{
			// Standalone prepared ready -> scheduled as ready task.
			{ID: "f0010", Root: ".trackers/z-nile", DocPath: ".trackers/z-nile/issues/f0010/f0010.md", Status: "prepared", DesignReady: true},
			// Standalone prepared but grouped -> skipped with blocker_kind=grouped, blocked_by=R0010.
			{ID: "f0011", Root: ".trackers/z-nile", DocPath: ".trackers/z-nile/issues/f0011/f0011.md", Status: "prepared", DesignReady: true, GroupedBy: "R0010"},
			// Standalone prepared but pre-code approval required -> skipped with blocker_kind=approval.
			{ID: "f0012", Root: ".trackers/z-nile", DocPath: ".trackers/z-nile/issues/f0012/f0012.md", Status: "prepared", DesignReady: true, ReadyWhy: "f0012 has no approval: run zn approve f0012"},
			// Standalone prepared with unmet dep on f0010 -> skipped with blocker_kind=upstream, blocked_by=f0010.
			{ID: "f0013", Root: ".trackers/z-nile", DocPath: ".trackers/z-nile/issues/f0013/f0013.md", Status: "prepared", DesignReady: true, Deps: []string{"f0010"}},
			// Genuine questions.md issue + dependent.
			{ID: "f0020", Root: ".trackers/z-nile", DocPath: ".trackers/z-nile/issues/f0020/f0020.md", Status: "new", Questions: true, QuestionsPath: ".cache/dispatch/f0020/questions.md"},
			{ID: "f0021", Root: ".trackers/z-nile", DocPath: ".trackers/z-nile/issues/f0021/f0021.md", Status: "new", Deps: []string{"f0020"}},
		},
	}
	plan := PlanFanout(in, FanoutOpts{MaxConcurrency: 4})
	tasks := fanoutTaskMap(plan)
	skips := make(map[string]FanoutSkip, len(plan.Skips))
	for _, s := range plan.Skips {
		skips[s.ID] = s
	}

	if _, ok := tasks["R0080"]; ok {
		t.Fatalf("empty backlog raft R0080 must not be in tasks")
	}
	if _, ok := skips["R0080"]; ok {
		t.Fatalf("empty backlog raft R0080 must not be in skips")
	}
	if _, ok := plan.Isolated["R0080"]; ok {
		t.Fatalf("empty backlog raft R0080 must not be in isolated")
	}
	if _, ok := plan.IsolatedDetails["R0080"]; ok {
		t.Fatalf("empty backlog raft R0080 must not be in isolated_details")
	}

	if tasks["f0010"].Kind != "ready" || !slices.Equal(tasks["f0010"].Argv, []string{"zn", "ready", "f0010"}) {
		t.Fatalf("expected f0010 scheduled as ready, got %+v", tasks["f0010"])
	}
	if skips["f0011"].BlockerKind != "grouped" || skips["f0011"].BlockedBy != "R0010" || skips["f0011"].NextAction == "" {
		t.Fatalf("unexpected skip for grouped f0011: %+v", skips["f0011"])
	}
	if skips["f0012"].BlockerKind != "approval" || skips["f0012"].BlockerPath != ".trackers/z-nile/issues/f0012/f0012.md" || !strings.Contains(skips["f0012"].NextAction, "zn approve f0012") {
		t.Fatalf("unexpected skip for approval-blocked f0012: %+v", skips["f0012"])
	}
	if skips["f0013"].BlockerKind != "upstream" || skips["f0013"].BlockedBy != "f0010" || skips["f0013"].NextAction == "" {
		t.Fatalf("unexpected skip for dep-blocked f0013: %+v", skips["f0013"])
	}
	if iso20 := plan.IsolatedDetails["f0020"]; iso20.BlockerKind != "questions" || iso20.BlockerPath != ".cache/dispatch/f0020/questions.md" || iso20.NextAction == "" {
		t.Fatalf("unexpected isolated_details for f0020: %+v", iso20)
	}
	if iso21 := plan.IsolatedDetails["f0021"]; iso21.BlockerKind != "upstream" || iso21.BlockedBy != "f0020" || iso21.NextAction == "" {
		t.Fatalf("unexpected isolated_details for f0021: %+v", iso21)
	}
	for _, s := range plan.Skips {
		if s.BlockerKind == "" || s.NextAction == "" {
			t.Errorf("skip %s missing blocker_kind or next_action: %+v", s.ID, s)
		}
	}
	formatted := FormatFanoutPlan(plan)
	if !strings.Contains(formatted, "kind=questions") || !strings.Contains(formatted, "path=.cache/dispatch/f0020/questions.md") {
		t.Fatalf("FormatFanoutPlan missing file-backed blocker fields:\n%s", formatted)
	}
	if !strings.Contains(formatted, "kind=upstream") || !strings.Contains(formatted, "blocked_by=f0020") {
		t.Fatalf("FormatFanoutPlan missing upstream blocker fields:\n%s", formatted)
	}
}
