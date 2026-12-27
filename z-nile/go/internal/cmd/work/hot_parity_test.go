package work

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/live"
	"znile/internal/statebus"
	"znile/internal/trackerfmt"
	"znile/internal/trackerindex"
	"znile/internal/wire"
)

func listenTempSocket(t *testing.T, liveDir string) (net.Listener, string) {
	t.Helper()
	base := filepath.Clean(os.TempDir())
	if strings.HasPrefix(base, "/private/var/") {
		base = strings.TrimPrefix(base, "/private")
	}
	var ln net.Listener
	var sock string
	var err error
	for range 16 {
		var b [4]byte
		if _, rerr := rand.Read(b[:]); rerr != nil {
			t.Fatalf("rand: %v", rerr)
		}
		sock = filepath.Join(base, "s"+hex.EncodeToString(b[:]))
		if len(sock) > 100 {
			t.Fatalf("socket path too long (%d bytes): %s", len(sock), sock)
		}
		ln, err = net.Listen("unix", sock)
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.EADDRINUSE) {
			t.Fatalf("listen %s: %v", sock, err)
		}
	}
	if err != nil {
		t.Fatalf("listen after 16 attempts: %v", err)
	}
	t.Cleanup(func() { _ = os.Remove(sock) })
	if err := os.WriteFile(filepath.Join(liveDir, "socket"), []byte(sock+"\n"), 0o600); err != nil {
		_ = ln.Close()
		t.Fatalf("write socket pointer: %v", err)
	}
	return ln, sock
}

func TestCollectHotParityWithCollect(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	repo := filepath.Join(tmp, "repo")
	liveDir := filepath.Join(tmp, "live")
	if err := os.MkdirAll(liveDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if realLive, err := filepath.EvalSymlinks(liveDir); err == nil {
		liveDir = realLive
	}
	env := gittest.Env(t, "ZN_LIVE=", "ZN_LIVE_DIR="+liveDir) // a live-layer test opts in: the check fence exports ZN_LIVE=off (f0424)

	gittest.Run(t, tmp, env, "init", "-q", "--bare", "-b", "main", origin)
	gittest.Run(t, tmp, env, "clone", "-q", origin, repo)

	writeFile := func(rel, body string) {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	writeFile("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile("z-nile/templates/raft/check.sh", "#!/usr/bin/env bash\ncheck \"RC0: light\" true\n")

	// 1. Active raft R0010 with landed member c0009 (done/) and active member c0010 (F4).
	writeFile(".trackers/z-nile/rafts/active/R0010/R0010.md", "---\nid: R0010\ntype: chore\ntitle: Active raft\nslug: active-raft\nlayers: reviewed\nissues: [c0009, c0010]\ndesign: ready\ncreated: 2026-12-18\nstatus: active\n---\n\n# R0010\n\n## Order & dependencies\n1. c0009\n2. c0010\n")
	writeFile(".trackers/z-nile/rafts/active/R0010/check.sh", "#!/usr/bin/env bash\ncheck \"RC0\" true\n")
	writeFile(".trackers/z-nile/issues/done/c0009/c0009.md", "---\nid: c0009\ntype: chore\ntitle: Landed member\nslug: landed-member\nraft: R0010\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-12-18\nidea: challenged\nrisk: easy\nsize: 10\nstatus: done\n---\n\n# c0009\n")
	writeFile(".trackers/z-nile/issues/done/c0009/check.sh", "#!/usr/bin/env bash\ncheck \"AC1\" true\n")
	writeFile(".trackers/z-nile/issues/active/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: Active member\nslug: active-member\nraft: R0010\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-12-18\nidea: challenged\nrisk: easy\nsize: 20\nstatus: active\n---\n\n# c0010\n")
	writeFile(".trackers/z-nile/issues/active/c0010/check.sh", "#!/usr/bin/env bash\ncheck \"AC1\" true\n")

	// 2. Backlog issue c0012 with OPEN design rework.md.
	writeFile(".trackers/z-nile/issues/c0012/c0012.md", "---\nid: c0012\ntype: chore\ntitle: Open rework\nslug: open-rework\nraft:\ndepends_on: []\nemergent: false\ndesign: draft\ncreated: 2026-12-18\nidea: challenged\nrisk: normal\nsize: 20\nstatus: new\n---\n\n# c0012\n")
	writeFile(".trackers/z-nile/issues/c0012/idea-review-001.md", "# Idea Review\n\nVerdict: app"+"rove\n")
	writeFile(".trackers/z-nile/issues/c0012/rework.md", "# rework\n\n## W1 (design, 2026-12-18T10:00:00Z)\n- guess: none\n- rejected: "+strings.Repeat("b", 64)+"\n- owner: fix design\n")

	// 3. Backlog issue c0013 with CLOSED design rework.md (design: ready, approved AFTER rework).
	doc13 := "---\nid: c0013\ntype: chore\ntitle: Closed rework\nslug: closed-rework\nraft:\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-12-18\nidea: challenged\nrisk: normal\nsize: 20\nstatus: prepared\n---\n\n# c0013\n\n## Problem\nP13\n\n## Solution\nS13\n\n## Design\nD13\n\n## Acceptance criteria\nAC13\n\n## Test plan\nTP13\n"
	chk13 := "#!/usr/bin/env bash\ncheck \"AC1\" true\n"
	parts13, err := trackerfmt.BuildContract(doc13, chk13, map[string]string{}, "")
	if err != nil {
		t.Fatal(err)
	}
	hash13 := trackerfmt.HashContract(parts13)
	ph13 := trackerfmt.PartHashes(parts13)
	var cells13 []string
	for k, v := range ph13 {
		cells13 = append(cells13, k+"="+v)
	}
	writeFile(".trackers/z-nile/issues/c0013/c0013.md", doc13)
	writeFile(".trackers/z-nile/issues/c0013/check.sh", chk13)
	writeFile(".trackers/z-nile/issues/c0013/rework.md", "# rework\n\n## W1 (design, 2026-12-18T08:00:00Z)\n- guess: none\n- rejected: "+strings.Repeat("c", 64)+"\n- owner: already fixed\n")
	writeFile(".trackers/z-nile/issues/c0013/approval.md", trackerfmt.ApprovalHeader+"2026-12-18T09:00:00Z\thuman:owner\t"+hash13+"\t"+strings.Join(cells13, ";")+"\n")

	// 4. Remotely claimed preparing issue c0014 alongside an unrelated local .worktree/prep-other.
	writeFile(".trackers/z-nile/issues/c0014/c0014.md", "---\nid: c0014\ntype: chore\ntitle: Remote prep\nslug: remote-prep\nraft:\ndepends_on: []\nemergent: false\ndesign: draft\ncreated: 2026-12-18\nidea: challenged\nrisk: normal\nsize: 20\nstatus: new\n---\n\n# c0014\n")
	writeFile(".trackers/z-nile/issues/c0014/idea-review-001.md", "# Idea Review\n\nVerdict: app"+"rove\n")

	// 5. Normal unrafted prepared issue c0015 with NO approval.md (to test ZN_PRE_CODE_APPROVAL=off).
	writeFile(".trackers/z-nile/issues/c0015/c0015.md", "---\nid: c0015\ntype: chore\ntitle: Needs precode unless off\nslug: needs-precode\nraft:\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-12-18\nidea: challenged\nrisk: normal\nsize: 20\nstatus: prepared\n---\n\n# c0015\n\n## Problem\nP15\n\n## Solution\nS15\n\n## Design\nD15\n\n## Acceptance criteria\nAC15\n\n## Test plan\nTP15\n")
	writeFile(".trackers/z-nile/issues/c0015/check.sh", "#!/usr/bin/env bash\ncheck \"AC1\" true\n")

	// 6. Done raft R0001 with done member c0001 (to test named walk on a done raft).
	writeFile(".trackers/z-nile/rafts/done/R0001/R0001.md", "---\nid: R0001\ntype: chore\ntitle: Done raft\nslug: done-raft\nissues: [c0001]\ndesign: ready\ncreated: 2026-12-17\nstatus: done\n---\n\n# R0001\n")
	writeFile(".trackers/z-nile/issues/done/c0001/c0001.md", "---\nid: c0001\ntype: chore\ntitle: Done member\nslug: done-member\nraft: R0001\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-12-17\nidea: challenged\nrisk: easy\nsize: 10\nstatus: done\n---\n\n# c0001\n")

	// 7. Prepared backlog raft R0020 with member c0020 depending on open backlog issue c0012.
	writeFile(".trackers/z-nile/rafts/R0020/R0020.md", "---\nid: R0020\ntype: chore\ntitle: Dep raft\nslug: dep-raft\nissues: [c0020]\ndesign: ready\ncreated: 2026-12-18\nstatus: prepared\n---\n\n# R0020\n\n## Order & dependencies\n1. c0020\n")
	writeFile(".trackers/z-nile/rafts/R0020/check.sh", "#!/usr/bin/env bash\ncheck \"RC0\" true\n")
	writeFile(".trackers/z-nile/issues/c0020/c0020.md", "---\nid: c0020\ntype: chore\ntitle: Dep member\nslug: dep-member\nraft: R0020\ndepends_on: [c0012]\nemergent: false\ndesign: ready\ncreated: 2026-12-18\nidea: challenged\nrisk: easy\nsize: 15\nstatus: prepared\n---\n\n# c0020\n\n## Problem\nP20\n\n## Solution\nS20\n\n## Design\nD20\n\n## Acceptance criteria\nAC20\n\n## Test plan\nTP20\n")
	writeFile(".trackers/z-nile/issues/c0020/check.sh", "#!/usr/bin/env bash\ncheck \"AC1\" true\n")

	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "tracker: ready R0010 c0010")
	gittest.Run(t, repo, env, "push", "-q", "-u", "origin", "main")
	// Add dispatch-side questions.md (absent from origin/main) for an issue and a done raft.
	writeFile(".cache/dispatch/c0014/questions.md", "## Q1\nBlocked issue.\n")
	writeFile(".cache/dispatch/R0001/questions.md", "## Q1\nStale done raft questions.\n")
	// Add a layer branch for R0010/1/c0010 and an unrelated local .worktree/prep-other checkout.
	gittest.Run(t, repo, env, "branch", "R0010/1/c0010")
	otherWT := filepath.Join(repo, ".worktree", "prep-other")
	gittest.Run(t, repo, env, "worktree", "add", "-q", "-b", "prep/other", otherWT, "HEAD")

	// Mark c0014 as preparing on refs/zn/state/status (remotely claimed).
	bus := &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env}
	blob14 := strings.TrimSpace(gittest.Run(t, repo, env, "rev-parse", "HEAD:.trackers/z-nile/issues/c0014/c0014.md"))
	if _, err := bus.MutateStatusCAS(ctx, true, func(cur map[string]statebus.StatusRecord) (map[string]statebus.StatusRecord, string, error) {
		cur["c0014"] = statebus.StatusRecord{
			Version: 1, ID: "c0014", State: "preparing", Stamp: "preparing-amber-otter-lynx",
			BaseDocBlob: blob14, UpdatedAt: 100, Actor: "other-host", Via: "status",
		}
		return cur, "remote claim c0014", nil
	}); err != nil {
		t.Fatalf("MutateStatusCAS: %v", err)
	}

	// Start in-process wire.Server backed by trackerindex.
	idx := trackerindex.New(trackerindex.Config{RepoRoot: repo, Bus: bus, Env: env})
	if _, _, err := idx.Get(ctx); err != nil {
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

	compareHotVsCold := func(label, asked string, extraEnv ...string) (Input, Input) {
		t.Helper()
		runEnv := append(append([]string(nil), env...), extraEnv...)
		ge := guardutil.Env{RepoRoot: repo, Environ: runEnv}

		hotIn, ok := CollectHot(ctx, ge, asked)
		if !ok {
			t.Fatalf("[%s] CollectHot(asked=%q) returned ok=false", label, asked)
		}
		coldIn, err := Collect(ctx, ge, asked)
		if err != nil {
			t.Fatalf("[%s] Collect(asked=%q) failed: %v", label, asked, err)
		}
		// Zero function fields before structural comparison.
		hotCmp, coldCmp := hotIn, coldIn
		hotCmp.ClaimOf, coldCmp.ClaimOf = nil, nil
		hotCmp.KeeperProblem, coldCmp.KeeperProblem = nil, nil
		if !reflect.DeepEqual(hotCmp, coldCmp) {
			if !reflect.DeepEqual(hotCmp.Rafts, coldCmp.Rafts) {
				t.Errorf("[%s] Rafts differ:\n  hot  = %#v\n  cold = %#v", label, hotCmp.Rafts, coldCmp.Rafts)
			}
			if !reflect.DeepEqual(hotCmp.Issues, coldCmp.Issues) {
				for i := range max(len(hotCmp.Issues), len(coldCmp.Issues)) {
					if i < len(hotCmp.Issues) && i < len(coldCmp.Issues) && !reflect.DeepEqual(hotCmp.Issues[i], coldCmp.Issues[i]) {
						t.Errorf("[%s] Issue[%d] differs:\n  hot  = %#v\n  cold = %#v", label, i, hotCmp.Issues[i], coldCmp.Issues[i])
					}
				}
			}
			t.Errorf("[%s] top-level diff:\n  hot  = %#v\n  cold = %#v", label, hotCmp, coldCmp)
		}
		hotDec, coldDec := Decide(hotIn), Decide(coldIn)
		if !reflect.DeepEqual(hotDec, coldDec) {
			t.Errorf("[%s] Decide(asked=%q) differs:\n  hot  = %#v\n  cold = %#v", label, asked, hotDec, coldDec)
		}
		return hotIn, coldIn
	}

	// Case A: default (pre_code_approval ON) — c0015 must have ReadyWhy != "", c0014.Mine == false, c0012.ReworkOpen != nil, c0013.ReworkOpen == nil, R0010 active with c0009 Landed!
	hotA, _ := compareHotVsCold("default", "")
	foundC0009Landed := false
	for _, rf := range hotA.Rafts {
		if rf.ID == "R0010" {
			for _, lf := range rf.Layers {
				if lf.Issue == "c0009" && lf.Landed {
					foundC0009Landed = true
				}
			}
		}
	}
	if !foundC0009Landed {
		t.Errorf("R0010 expected c0009 LayerFact.Landed == true in CollectHot (F4)")
	}
	var got12, got13, got14, got15 IssueFact
	for _, it := range hotA.Issues {
		switch it.ID {
		case "c0012":
			got12 = it
		case "c0013":
			got13 = it
		case "c0014":
			got14 = it
		case "c0015":
			got15 = it
		}
	}
	if got12.ReworkOpen == nil {
		t.Errorf("c0012 expected non-nil ReworkOpen")
	}
	if got13.ReworkOpen != nil {
		t.Errorf("c0013 expected nil ReworkOpen (closed rework), got %+v", got13.ReworkOpen)
	}
	if got14.Status != "preparing" || got14.Mine {
		t.Errorf("c0014 remotely claimed preparing with unrelated .worktree/prep-other: status=%q mine=%v (want preparing, false)", got14.Status, got14.Mine)
	}
	if !got14.Questions {
		t.Errorf("c0014 expected Questions=true from .cache/dispatch/c0014/questions.md")
	}
	if got15.ReadyWhy == "" {
		t.Errorf("c0015 with pre_code_approval ON should be blocked by missing approval, got ReadyWhy=%q", got15.ReadyWhy)
	}

	// Case B: ZN_PRE_CODE_APPROVAL=off — c0015 must now be ready (ReadyWhy == "") in BOTH CollectHot and Collect!
	hotB, _ := compareHotVsCold("ZN_PRE_CODE_APPROVAL=off", "", "ZN_PRE_CODE_APPROVAL=off")
	for _, it := range hotB.Issues {
		if it.ID == "c0015" && it.ReadyWhy != "" {
			t.Errorf("c0015 under ZN_PRE_CODE_APPROVAL=off expected ReadyWhy==\"\", got %q", it.ReadyWhy)
		}
	}

	// Case C: Named walks — member issue of a raft (c0010), raft/issue with open external depends_on (R0020, c0020),
	// a done raft (R0001), and a nonexistent ID (c9999) must match Collect and Decide identically.
	for _, asked := range []string{"c0010", "R0020", "c0020", "R0001", "c9999"} {
		h, c := compareHotVsCold("named-"+asked, asked)
		if asked == "R0001" {
			if r := find(h.Rafts, "R0001"); r == nil || r.Questions {
				t.Errorf("done raft R0001 must ignore stale dispatch questions.md in CollectHot, got %+v", r)
			}
			if r := find(c.Rafts, "R0001"); r == nil || r.Questions {
				t.Errorf("done raft R0001 must ignore stale dispatch questions.md in Collect, got %+v", r)
			}
		}
	}
}

func TestCollectHotNonPreparedRaftDispatchQuestions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	repo := filepath.Join(tmp, "repo")
	liveDir := filepath.Join(tmp, "live")
	if err := os.MkdirAll(liveDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if realLive, err := filepath.EvalSymlinks(liveDir); err == nil {
		liveDir = realLive
	}
	env := gittest.Env(t, "ZN_LIVE=", "ZN_LIVE_DIR="+liveDir)
	gittest.Run(t, tmp, env, "init", "-q", "--bare", "-b", "main", origin)
	gittest.Run(t, tmp, env, "clone", "-q", origin, repo)
	writeFile := func(rel, body string) {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeFile("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(".trackers/z-nile/rafts/R0030/R0030.md", "---\nid: R0030\ntype: chore\ntitle: Dispatch questions raft\nslug: dispatch-questions-raft\nissues: []\ndesign: draft\ncreated: 2026-12-18\nstatus: new\n---\n\n# R0030\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "seed R0030")
	gittest.Run(t, repo, env, "push", "-q", "-u", "origin", "main")
	writeFile(".cache/dispatch/R0030/questions.md", "## Q1\nBlocked backlog raft.\n")

	bus := &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env}
	idx := trackerindex.New(trackerindex.Config{RepoRoot: repo, Bus: bus, Env: env})
	if _, _, err := idx.Get(ctx); err != nil {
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

	ge := guardutil.Env{RepoRoot: repo, Environ: env}
	hotIn, ok := CollectHot(ctx, ge, "")
	if !ok {
		t.Fatal("CollectHot returned ok=false")
	}
	coldIn, err := Collect(ctx, ge, "")
	if err != nil {
		t.Fatalf("Collect failed: %v", err)
	}
	if hr := find(hotIn.Rafts, "R0030"); hr == nil || !hr.Questions {
		t.Fatalf("CollectHot R0030 expected Questions=true from .cache/dispatch, got %+v", hr)
	}
	if cr := find(coldIn.Rafts, "R0030"); cr == nil || !cr.Questions {
		t.Fatalf("Collect R0030 expected Questions=true from .cache/dispatch, got %+v", cr)
	}
}

func TestHotClusterParity(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	repo := filepath.Join(tmp, "repo")
	liveDir := filepath.Join(tmp, "live")
	if err := os.MkdirAll(liveDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if realLive, err := filepath.EvalSymlinks(liveDir); err == nil {
		liveDir = realLive
	}
	env := gittest.Env(t, "ZN_LIVE=", "ZN_LIVE_DIR="+liveDir, "ZN_PRE_CODE_APPROVAL=off")

	gittest.Run(t, tmp, env, "init", "-q", "--bare", "-b", "main", origin)
	gittest.Run(t, tmp, env, "clone", "-q", origin, repo)

	writeFile := func(rel, body string) {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	writeFile("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile("z-nile/settings.toml", "[gate]\npre_code_approval = \"off\"\n")
	writeFile("z-nile/templates/raft/check.sh", "#!/usr/bin/env bash\ncheck \"RC0: ok\" true\n")

	// Normal prepared backlog raft R0010 (single: false) holding f0010 with cohort: alpha.
	writeFile(".trackers/z-nile/rafts/R0010/R0010.md", "---\nid: R0010\ntype: feature\ntitle: Normal raft\nslug: normal-raft\nsingle: false\nissues: [f0010]\ndesign: ready\ncreated: 2026-12-19\nstatus: prepared-amber-otter-lynx\n---\n\n# R0010\n\n## Order & dependencies\n1. f0010\n")
	writeFile(".trackers/z-nile/rafts/R0010/check.sh", "#!/usr/bin/env bash\ncheck \"RC0\" true\n")
	writeFile(".trackers/z-nile/issues/f0010/f0010.md", "---\nid: f0010\ntype: feature\ntitle: Member A\nslug: member-a\nraft: R0010\ndepends_on: []\ncohort: alpha\nemergent: false\ndesign: ready\ncreated: 2026-12-19\nrisk: normal\nstatus: prepared-amber-otter-lynx\n---\n\n# f0010\n\n## Design\n\n### Touched modules\n- `z-nile/go/a`\n\n## Acceptance criteria\n")
	writeFile(".trackers/z-nile/issues/f0010/check.sh", "#!/usr/bin/env bash\ncheck \"AC1\" true\n")

	// Single prepared backlog raft R0011 (single: true) holding f0011 with cohort: beta.
	writeFile(".trackers/z-nile/rafts/R0011/R0011.md", "---\nid: R0011\ntype: feature\ntitle: Single raft\nslug: single-raft\nsingle: true\nissues: [f0011]\ndesign: ready\ncreated: 2026-12-19\nstatus: prepared-amber-otter-lynx\n---\n\n# R0011\n\n## Order & dependencies\n1. f0011\n")
	writeFile(".trackers/z-nile/rafts/R0011/check.sh", "#!/usr/bin/env bash\ncheck \"RC0\" true\n")
	writeFile(".trackers/z-nile/issues/f0011/f0011.md", "---\nid: f0011\ntype: feature\ntitle: Single B\nslug: single-b\nraft: R0011\ndepends_on: []\ncohort: beta\nemergent: false\ndesign: ready\ncreated: 2026-12-19\nrisk: normal\nstatus: prepared-amber-otter-lynx\n---\n\n# f0011\n\n## Design\n\n### Touched modules\n- `z-nile/go/b`\n\n## Acceptance criteria\n")
	writeFile(".trackers/z-nile/issues/f0011/check.sh", "#!/usr/bin/env bash\ncheck \"AC1\" true\n")

	// Supporting chore c0012 (cohort: alpha) coupled to R0010 (not single), and solo issue f0013 (solo: true).
	writeFile(".trackers/z-nile/issues/c0012/c0012.md", "---\nid: c0012\ntype: chore\ntitle: Supporting chore\nslug: supporting-chore\nraft:\ndepends_on: []\ncohort: alpha\nemergent: false\ndesign: ready\ncreated: 2026-12-19\nrisk: easy\nstatus: prepared-amber-otter-lynx\n---\n\n# c0012\n\n## Design\n\n### Touched modules\n- `z-nile/go/a/helper.go`\n\n## Acceptance criteria\n")
	writeFile(".trackers/z-nile/issues/c0012/check.sh", "#!/usr/bin/env bash\ncheck \"AC1\" true\n")
	writeFile(".trackers/z-nile/issues/f0013/f0013.md", "---\nid: f0013\ntype: feature\ntitle: Solo feature\nslug: solo-feature\nraft:\ndepends_on: []\ncohort: beta\nsolo: true\nemergent: false\ndesign: ready\ncreated: 2026-12-19\nrisk: normal\nstatus: prepared-amber-otter-lynx\n---\n\n# f0013\n\n## Design\n\n### Touched modules\n- `z-nile/go/b/solo.go`\n\n## Acceptance criteria\n")
	writeFile(".trackers/z-nile/issues/f0013/check.sh", "#!/usr/bin/env bash\ncheck \"AC1\" true\n")

	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "seed cluster parity")
	gittest.Run(t, repo, env, "push", "-q", "-u", "origin", "main")

	bus := &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env}
	idx := trackerindex.New(trackerindex.Config{RepoRoot: repo, Bus: bus, Env: env})
	if _, _, err := idx.Get(ctx); err != nil {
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

	ge := guardutil.Env{RepoRoot: repo, Environ: env}
	hotIn, ok := CollectHot(ctx, ge, "")
	if !ok {
		t.Fatal("CollectHot returned ok=false")
	}
	coldIn, err := Collect(ctx, ge, "")
	if err != nil {
		t.Fatalf("Collect failed: %v", err)
	}
	if len(hotIn.Rafts) != len(coldIn.Rafts) {
		t.Fatalf("Rafts len hot=%d cold=%d", len(hotIn.Rafts), len(coldIn.Rafts))
	}
	for _, wantSingle := range []struct {
		id     string
		single bool
	}{
		{"R0010", false},
		{"R0011", true},
	} {
		h := find(hotIn.Rafts, wantSingle.id)
		c := find(coldIn.Rafts, wantSingle.id)
		if h == nil || c == nil {
			t.Fatalf("missing raft %s (hot=%v cold=%v)", wantSingle.id, h != nil, c != nil)
		}
		if h.Single != wantSingle.single || c.Single != wantSingle.single {
			t.Errorf("raft %s Single hot=%v cold=%v want=%v", wantSingle.id, h.Single, c.Single, wantSingle.single)
		}
	}
	for _, id := range []string{"f0010", "f0011", "c0012", "f0013"} {
		h := issueOf(hotIn.Issues, id)
		c := issueOf(coldIn.Issues, id)
		if h == nil || c == nil {
			t.Fatalf("missing issue %s (hot=%v cold=%v)", id, h != nil, c != nil)
		}
		if h.Type != c.Type || h.Project != c.Project || h.Cohort != c.Cohort || h.Solo != c.Solo || !reflect.DeepEqual(h.Touched, c.Touched) {
			t.Errorf("issue %s parity mismatch:\n  hot  = {Type:%q Project:%q Cohort:%q Solo:%v Touched:%v}\n  cold = {Type:%q Project:%q Cohort:%q Solo:%v Touched:%v}",
				id, h.Type, h.Project, h.Cohort, h.Solo, h.Touched, c.Type, c.Project, c.Cohort, c.Solo, c.Touched)
		}
	}
	if h, c := Decide(hotIn), Decide(coldIn); !reflect.DeepEqual(h, c) {
		t.Errorf("Decide parity mismatch:\n  hot  = %#v\n  cold = %#v", h, c)
	}
}
