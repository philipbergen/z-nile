package work

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/gitx"
	"znile/internal/live"
	"znile/internal/statebus"
	"znile/internal/trackerindex"
	"znile/internal/wire"
)

func TestPickTributaryUnitAndOptimistic(t *testing.T) {
	t.Parallel()
	in := Input{
		Scope: ".trackers/z-nile",
		Plans: map[string][]string{
			PlanKey(".trackers/z-nile", "alpha"): {"f0050", "f0070", "f0060"},
		},
		Rafts: []RaftFact{
			{ID: "R0020", Where: "backlog", Status: "prepared", Root: ".trackers/z-nile", Tributary: "alpha", DesignReady: true, DepsMet: true, Issues: []string{"f0021"}},
		},
		Issues: []IssueFact{
			{ID: "f0010", Root: ".trackers/z-nile", Status: "prepared", DesignReady: true, Solo: true, Tributary: "alpha", Type: "feature"},
			{ID: "f0021", Root: ".trackers/z-nile", Status: "prepared", DesignReady: true, Raft: "R0020", Tributary: "alpha", Type: "feature"},
			{ID: "f0030", Root: ".trackers/z-nile", Status: "new", Tributary: "alpha", Deps: []string{"f0010"}, Type: "feature"},
			{ID: "f0040", Root: ".trackers/z-nile", Status: "new", Tributary: "alpha", Deps: []string{"f0010"}, Type: "feature"},
			{ID: "f0050", Root: ".trackers/z-nile", Status: "new", Tributary: "alpha", Deps: []string{"f0010"}, Type: "feature"},
			{ID: "f0060", Root: ".trackers/z-nile", Status: "new", Tributary: "alpha", Type: "feature"},
			{ID: "f0070", Root: ".trackers/z-nile", Status: "preparing", Mine: false, Tributary: "alpha", Type: "feature"},
		},
	}

	d, ok, err := PickTributaryUnit(in, "alpha")
	if err != nil || !ok || d.Ticket != "f0060" {
		t.Fatalf("PickTributaryUnit(alpha) = (%+v, %v, %v), want f0060", d, ok, err)
	}

	// Empty plan: raftless f0010 (unblocks=3) beats raft R0020 (unblocks=0).
	inEmpty := in
	inEmpty.Plans = nil
	d, ok, err = PickTributaryUnit(inEmpty, "alpha")
	if err != nil || !ok || d.Ticket != "f0010" {
		t.Fatalf("PickTributaryUnit(empty) = (%+v, %v, %v), want f0010", d, ok, err)
	}

	// Plan error fails closed in PickTributaryUnit and Decide (both normal and optimistic).
	inErr := in
	inErr.PlanErrors = map[string]error{PlanKey(".trackers/z-nile", "alpha"): errors.New("bad plan")}
	if _, _, err := PickTributaryUnit(inErr, "alpha"); err == nil || !strings.Contains(err.Error(), "bad plan") {
		t.Fatalf("PickTributaryUnit err = %v, want bad plan", err)
	}
	inErr.Tributary = "alpha"
	if dec := Decide(inErr); dec.Action != "wait" || !strings.Contains(dec.Why, "bad plan") {
		t.Fatalf("Decide(plan err) = %+v, want wait/bad plan", dec)
	}
	inErr.Optimistic = true
	if dec := Decide(inErr); dec.Action != "wait" || !strings.Contains(dec.Why, "bad plan") {
		t.Fatalf("Decide(optimistic plan err) = %+v, want wait/bad plan", dec)
	}

	// Direct CLI capability evaluation inside PickTributaryUnit.
	inCap := in
	inCap.Plans = map[string][]string{PlanKey(".trackers/z-nile", "alpha"): {"f0060", "f0010"}}
	inCap.Capable = &Capability{
		CLI: "kimi",
		Lacks: func(activity, level string, _ int) string {
			if activity == "design" {
				return "xlight"
			}
			return ""
		},
	}
	d, ok, err = PickTributaryUnit(inCap, "alpha")
	if err != nil || !ok || d.Ticket != "f0010" {
		t.Fatalf("PickTributaryUnit(capable) = (%+v, %v, %v), want f0010", d, ok, err)
	}

	// Scope == "" repo-root ambiguity fails closed when two roots have plans for same tributary.
	inAmb := Input{
		Plans: map[string][]string{
			PlanKey(".trackers/a", "shared"): {"f0010"},
			PlanKey(".trackers/b", "shared"): {"f0020"},
		},
	}
	if _, _, err := PickTributaryUnit(inAmb, "shared"); err == nil || !strings.Contains(err.Error(), "multiple projects") {
		t.Fatalf("ambiguity err = %v, want multiple projects", err)
	}
}

func TestPickTributaryClusterSuppression(t *testing.T) {
	t.Parallel()
	// f0010 (prepared) and f0020 (preparing, not mine) share cohort "coh" -> coupled cluster handled=true with Action=="" -> f0010 must NOT fall through to issuePick.
	in := Input{
		Scope: ".trackers/z-nile",
		Plans: map[string][]string{PlanKey(".trackers/z-nile", "alpha"): {"f0010", "f0030"}},
		Issues: []IssueFact{
			{ID: "f0010", Root: ".trackers/z-nile", Project: "z-nile", Status: "prepared", DesignReady: true, Tributary: "alpha", Type: "feature", Cohort: "coh"},
			{ID: "f0020", Root: ".trackers/z-nile", Project: "z-nile", Status: "preparing", Mine: false, Tributary: "alpha", Type: "feature", Cohort: "coh"},
			{ID: "f0030", Root: ".trackers/z-nile", Project: "z-nile", Status: "prepared", DesignReady: true, Tributary: "alpha", Type: "feature"},
		},
	}
	d, ok, err := PickTributaryUnit(in, "alpha")
	if err != nil || !ok || d.Ticket != "f0030" {
		t.Fatalf("PickTributaryUnit(cluster suppressed) = (%+v, %v, %v), want f0030", d, ok, err)
	}
}

func TestDecideOptimisticMergedRaftAndIssue(t *testing.T) {
	t.Parallel()
	tipDone := true
	in := Input{
		Scope:      ".trackers/z-nile",
		Tributary:  "alpha",
		Optimistic: true,
		Plans:      map[string][]string{PlanKey(".trackers/z-nile", "alpha"): {"f0030", "R0020"}},
		Rafts: []RaftFact{
			{
				ID: "R0010", Where: "active", Status: "active", Root: ".trackers/z-nile", Tributary: "alpha",
				Issues: []string{"f0011"},
				Layers: []LayerFact{{Position: 1, Issue: "f0011", Finished: true}},
				Staged: &tipDone, FinalReview: "approved", Trace: true, TraceOK: true, Stacked: true,
				Unapproved: []string{"f0011 (needs approval)"},
			},
			{
				ID: "R0020", Where: "backlog", Status: "prepared", Root: ".trackers/z-nile", Tributary: "alpha",
				DesignReady: true, DepsMet: true, Issues: []string{"f0021"},
			},
		},
		Issues: []IssueFact{
			{ID: "f0011", Root: ".trackers/z-nile", Status: "active", Raft: "R0010", Tributary: "alpha", Type: "feature"},
			{ID: "f0021", Root: ".trackers/z-nile", Status: "prepared", DesignReady: true, Raft: "R0020", Tributary: "alpha", Type: "feature"},
			{ID: "f0030", Root: ".trackers/z-nile", Status: "prepared", DesignReady: true, Tributary: "alpha", Type: "feature"},
		},
	}
	d := Decide(in)
	if d.Action != "ready" || d.Ticket != "f0030" {
		t.Fatalf("Decide(optimistic merged) = %+v, want ready f0030", d)
	}
}

func TestDecideResumeOwnActiveRaftInTributary(t *testing.T) {
	t.Parallel()
	const me = "Alice <alice@example.invalid>"
	base := Input{
		Scope:     ".trackers/z-nile",
		Tributary: "alpha",
		Author:    me,
		Session:   "s1",
		Rafts: []RaftFact{
			{
				ID: "R0010", Where: "active", Status: "active", Root: ".trackers/z-nile", Tributary: "alpha",
				Holder: me, Issues: []string{"f0011"},
				Layers: []LayerFact{{Position: 1, Issue: "f0011"}},
			},
		},
		Issues: []IssueFact{
			{ID: "f0011", Root: ".trackers/z-nile", Status: "active", Raft: "R0010", Tributary: "alpha", Type: "feature"},
		},
	}

	d := Decide(base)
	if d.Raft != "R0010" || d.Action != "implement" {
		t.Fatalf("resume alone: got %+v, want R0010 implement", d)
	}
	if strings.Contains(d.Why, "you hold R0010") {
		t.Fatalf("resume alone should not tell caller to name R0010: %q", d.Why)
	}
	if !strings.HasPrefix(d.Why, "Resuming R0010: you hold it and no live session carries it. ") {
		t.Fatalf("resume alone missing Resuming prefix: %q", d.Why)
	}

	withOther := base
	withOther.Rafts = append(slices.Clone(base.Rafts), RaftFact{
		ID: "R0020", Where: "active", Status: "active", Root: ".trackers/z-nile", Tributary: "beta",
		Holder: me, Issues: []string{"f0021"},
		Layers: []LayerFact{{Position: 1, Issue: "f0021"}},
	})
	withOther.Issues = append(slices.Clone(base.Issues), IssueFact{
		ID: "f0021", Root: ".trackers/z-nile", Status: "active", Raft: "R0020", Tributary: "beta", Type: "feature",
	})
	d2 := Decide(withOther)
	if d2.Raft != "R0010" || !strings.Contains(d2.Why, "you hold R0020: name one to resume it.") || strings.Contains(d2.Why, "you hold R0010") {
		t.Fatalf("resume with second held raft: got %+v", d2)
	}
}

func TestCollectAndCollectHotPlanParityAndIsolation(t *testing.T) {
	t.Parallel()
	issue := func(id, trib string) string {
		return "---\nid: " + id + "\ntype: feature\ntitle: " + id + "\nslug: " + id + "\ntributary: " + trib + "\nidea: challenged\ndesign: draft\ncreated: 2026-12-20\nstatus: new-a-b-c\n---\n"
	}
	c := gittest.NewCheckouts(t, map[string]string{
		"z-nile/projects.toml":                             "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		".trackers/z-nile/tributaries.toml":                "[[tributary]]\nname = \"alpha\"\npurpose = \"Alpha.\"\n\n[[tributary]]\nname = \"beta\"\npurpose = \"Beta.\"\n",
		".trackers/z-nile/issues/f0010/f0010.md":           issue("f0010", "alpha"),
		".trackers/z-nile/issues/f0010/idea-review-001.md": "# Idea review\n## Verdict\napprove\n",
		".trackers/z-nile/issues/f0020/f0020.md":           issue("f0020", "alpha"),
		".trackers/z-nile/issues/f0020/idea-review-001.md": "# Idea review\n## Verdict\napprove\n",
		".trackers/z-nile/issues/f0030/f0030.md":           issue("f0030", "beta"),
		".trackers/z-nile/issues/f0030/idea-review-001.md": "# Idea review\n## Verdict\napprove\n",
		".trackers/z-nile/plans/alpha.toml":                "order = [\"f0020\", \"f0010\"]\n",
		".trackers/z-nile/plans/beta.toml":                 "order = [\"bad\n",
	})
	// Start in-process wire.Server backed by trackerindex so CollectHot executes without gitx.StartSession.
	liveDir := filepath.Join(t.TempDir(), "live")
	if err := os.MkdirAll(liveDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if realLive, err := filepath.EvalSymlinks(liveDir); err == nil {
		liveDir = realLive
	}
	bus := &statebus.Bus{RepoRoot: c.Work, Remote: "origin", Env: c.Env}
	idx := trackerindex.New(trackerindex.Config{RepoRoot: c.Work, Bus: bus, Env: c.Env})
	if _, _, err := idx.Get(context.Background()); err != nil {
		t.Fatalf("idx.Get warm: %v", err)
	}
	core := live.New(live.Config{Host: "test"})
	ln, sock := listenTempSocket(t, liveDir)
	srv := &wire.Server{
		Core:     core,
		Dir:      liveDir,
		SockPath: sock,
		IndexWork: func(ctx context.Context, r live.Request) live.Reply {
			snap, hit, err := idx.Get(ctx)
			if err != nil {
				return live.Reply{"ok": false, "why": err.Error()}
			}
			res, err := trackerindex.QueryWorkSummary(snap, trackerindex.WorkQuery{
				Project: r.Project, Tributary: r.Tributary, Unit: r.Unit,
			})
			if err != nil {
				return live.Reply{"ok": false, "why": err.Error()}
			}
			return live.Reply{
				"ok":                    true,
				"hit":                   hit,
				"main_commit":           res.MainCommitSHA,
				"tracker_tree":          res.TrackerTreeSHA,
				"pre_code_approval_off": res.PreCodeApprovalOff,
				"done_deps":             res.DoneDeps,
				"taken_raft_slugs":      res.TakenRaftSlugs,
				"items":                 res.ItemsRaw,
				"rafts":                 res.RaftsRaw,
				"claims":                res.ClaimsRaw,
				"ready_holders":         res.ReadyHoldersRaw,
			}
		},
	}
	srvCtx, cancelSrv := context.WithCancel(context.Background())
	srvDone := make(chan struct{})
	go func() {
		defer close(srvDone)
		_ = srv.Serve(srvCtx, ln)
	}()
	defer func() {
		cancelSrv()
		_ = ln.Close()
		<-srvDone
	}()
	hotEnvVars := append(slices.DeleteFunc(slices.Clone(c.Env), func(kv string) bool {
		return strings.HasPrefix(kv, "ZN_LIVE=") || strings.HasPrefix(kv, "ZN_LIVE_DIR=")
	}), "ZN_LIVE=", "ZN_LIVE_DIR="+liveDir)
	hotEnv := guardutil.Env{RepoRoot: c.Work, Environ: hotEnvVars}
	env := guardutil.Env{RepoRoot: c.Work, Environ: c.Env}

	// Without gitx.StartSession: exercises sr == nil fallback in loadPlans for both Collect and CollectHot.
	inCol, err := Collect(context.Background(), env, "")
	if err != nil {
		t.Fatalf("Collect (no session) failed: %v", err)
	}
	inHot, ok := CollectHot(context.Background(), hotEnv, "")
	if !ok {
		t.Fatal("CollectHot (no session) returned ok=false")
	}
	keyA := PlanKey(".trackers/z-nile", "alpha")
	keyB := PlanKey(".trackers/z-nile", "beta")
	if !slices.Equal(inCol.Plans[keyA], []string{"f0020", "f0010"}) || !slices.Equal(inHot.Plans[keyA], inCol.Plans[keyA]) {
		t.Fatalf("no-session plan parity mismatch: collect=%v hot=%v", inCol.Plans[keyA], inHot.Plans[keyA])
	}
	if inCol.PlanErrors[keyB] == nil || inHot.PlanErrors[keyB] == nil {
		t.Fatalf("no-session malformed beta plan error missing: collect=%v hot=%v", inCol.PlanErrors[keyB], inHot.PlanErrors[keyB])
	}

	// With gitx.StartSession: exercises sr != nil path.
	sctx, end := gitx.StartSession(context.Background())
	defer end()
	inSess, err := Collect(sctx, env, "")
	if err != nil {
		t.Fatalf("Collect (with session) failed: %v", err)
	}
	if !slices.Equal(inSess.Plans[keyA], []string{"f0020", "f0010"}) || inSess.PlanErrors[keyB] == nil {
		t.Fatalf("session plan load mismatch: plans=%v errs=%v", inSess.Plans, inSess.PlanErrors)
	}

	// work.Run isolation: malformed beta fails exit 1 for normal and --optimistic, while alpha and queue exit 0.
	runW := func(args ...string) (int, string, string) {
		var out, errOut bytes.Buffer
		code := Run(context.Background(), guardutil.Env{RepoRoot: c.Work, Environ: c.Env, Stdout: &out, Stderr: &errOut}, args)
		return code, out.String(), errOut.String()
	}
	if code, _, errOut := runW("next", "beta"); code == 0 || !strings.Contains(errOut, "beta.toml") {
		t.Fatalf("work next beta: exit %d err=%q (want exit 1 naming beta.toml)", code, errOut)
	}
	if code, _, errOut := runW("next", "beta", "--optimistic"); code == 0 || !strings.Contains(errOut, "beta.toml") {
		t.Fatalf("work next beta --optimistic: exit %d err=%q (want exit 1 naming beta.toml)", code, errOut)
	}
	if code, out, errOut := runW("next", "alpha"); code != 0 || !strings.HasPrefix(out, "f0020:") {
		t.Fatalf("work next alpha: exit %d out=%q err=%q (want f0020:)", code, out, errOut)
	}
	if code, _, errOut := runW("queue"); code != 0 {
		t.Fatalf("work queue: exit %d err=%q (want 0)", code, errOut)
	}
}

func TestPickTributaryActiveOwnership(t *testing.T) {
	t.Parallel()
	in := Input{
		Scope:   ".trackers/z-nile",
		Author:  "Alice <alice@example.invalid>",
		Session: "s1",
		Rafts: []RaftFact{
			{
				ID: "R0010", Where: "active", Status: "active", Root: ".trackers/z-nile", Tributary: "alpha",
				Holder: "Bob <bob@example.invalid>", Issues: []string{"f0011"},
			},
		},
		Issues: []IssueFact{
			{ID: "f0011", Root: ".trackers/z-nile", Status: "active", Raft: "R0010", Tributary: "alpha", Type: "feature"},
		},
	}
	if d, ok, err := PickTributaryUnit(in, "alpha"); err != nil || ok {
		t.Fatalf("another author's active raft should not be eligible: (%+v, %v, %v)", d, ok, err)
	}
}
