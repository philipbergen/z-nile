package work

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/live"
	"znile/internal/statebus"
	"znile/internal/trackerindex"
	"znile/internal/wire"
)

func TestEvalClusterCandidateSkipsTakenRaftSlugs(t *testing.T) {
	t.Parallel()
	issues := []IssueFact{
		{ID: "c0011", Root: ".trackers/z-nile", Project: "z-nile", Type: "chore", Status: "prepared", DesignReady: true, Cohort: "grp"},
		{ID: "c0012", Root: ".trackers/z-nile", Project: "z-nile", Type: "chore", Status: "prepared", DesignReady: true, Cohort: "grp"},
	}
	rafts := []RaftFact{
		{ID: "R0001", Slug: "coupled-c0011-2", Where: "backlog", Status: "new"},
	}
	in := &Input{
		TakenRaftSlugs: map[string]bool{
			"coupled-c0011": true,
		},
	}
	d, handled, skipWhy := evalClusterCandidate(issues[0], issues, rafts, 0, in, nil)
	if !handled || skipWhy != "" {
		t.Fatalf("expected handled cluster decision, got handled=%v skipWhy=%q d=%+v", handled, skipWhy, d)
	}
	want := "zn new raft chore coupled-c0011-3 c0011 c0012 --project z-nile"
	if !strings.Contains(d.Why, want) {
		t.Fatalf("expected suggestion %q, got %q", want, d.Why)
	}
}

func TestCollectAndCollectHotIncludeDoneRetiredNewPreparingRaftSlugs(t *testing.T) {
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
	git := func(dir string, args ...string) {
		t.Helper()
		gittest.Run(t, dir, env, args...)
	}
	writeF := func(rel, body string) {
		t.Helper()
		full := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	git(tmp, "init", "--bare", "-b", "main", origin)
	git(tmp, "init", "-b", "main", repo)
	git(repo, "remote", "add", "origin", origin)

	writeF("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeF("z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n")
	writeF(".trackers/next", "issue 30 a-b-c\nraft 30 d-e-f\n")
	writeF(".trackers/z-nile/rafts/R0001/R0001.md", "---\nid: R0001\ntype: chore\ntitle: New\nslug: coupled-c0011\ndesign: draft\ncreated: 2026-12-26\nstatus: new-a-b-c\nissues: []\n---\n# R0001\n")
	writeF(".trackers/z-nile/rafts/R0002/R0002.md", "---\nid: R0002\ntype: chore\ntitle: Prep\nslug: coupled-c0011-2\ndesign: draft\ncreated: 2026-12-26\nstatus: preparing-a-b-c\nissues: []\n---\n# R0002\n")
	writeF(".trackers/z-nile/rafts/done/R0003/R0003.md", "---\nid: R0003\ntype: chore\ntitle: Done\nslug: coupled-c0011-3\ndesign: ready\ncreated: 2026-12-26\nstatus: done\nissues: []\n---\n# R0003\n")
	writeF(".trackers/z-nile/rafts/retired/R0004/R0004.md", "---\nid: R0004\ntype: chore\ntitle: Retired\nslug: coupled-c0011-4\ndesign: ready\ncreated: 2026-12-26\nstatus: retired\nissues: []\n---\n# R0004\n")
	writeF(".trackers/z-nile/issues/c0011/c0011.md", "---\nid: c0011\ntype: chore\ntitle: One\nslug: coupled-c0011-5\nraft:\ndepends_on: []\ncohort: grp\nrisk: easy\ndesign: ready\ncreated: 2026-12-26\nstatus: prepared-a-b-c\n---\n# c0011\n")
	writeF(".trackers/z-nile/issues/c0011/check.sh", "#!/usr/bin/env bash\ncheck \"AC1\" true\n")
	writeF(".trackers/z-nile/issues/c0012/c0012.md", "---\nid: c0012\ntype: chore\ntitle: Two\nslug: issue-two\nraft:\ndepends_on: []\ncohort: grp\nrisk: easy\ndesign: ready\ncreated: 2026-12-26\nstatus: prepared-a-b-c\n---\n# c0012\n")
	writeF(".trackers/z-nile/issues/c0012/check.sh", "#!/usr/bin/env bash\ncheck \"AC1\" true\n")

	git(repo, "add", "-A")
	git(repo, "commit", "-qm", "seed")
	git(repo, "push", "-q", "-u", "origin", "main")
	git(repo, "fetch", "-q", "origin", "main")

	// Cold path: Collect.
	inCold, err := Collect(ctx, guardutil.Env{RepoRoot: repo, Environ: env}, "")
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	for _, wantSlug := range []string{"coupled-c0011", "coupled-c0011-2", "coupled-c0011-3", "coupled-c0011-4"} {
		if !inCold.TakenRaftSlugs[wantSlug] {
			t.Fatalf("Collect missing taken raft slug %q: %v", wantSlug, inCold.TakenRaftSlugs)
		}
	}
	if inCold.TakenRaftSlugs["coupled-c0011-5"] {
		t.Fatalf("Collect must ignore issue slug coupled-c0011-5: %v", inCold.TakenRaftSlugs)
	}
	dCold := Decide(inCold)
	if !strings.Contains(dCold.Why, "zn new raft chore coupled-c0011-5 c0011 c0012 --project z-nile") {
		t.Fatalf("Collect Decide suggestion = %q, want coupled-c0011-5", dCold.Why)
	}

	// Hot path: CollectHot via in-process wire.Server + trackerindex.
	bus := &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env}
	idx := trackerindex.New(trackerindex.Config{RepoRoot: repo, Bus: bus, Env: env})
	if _, _, err := idx.Get(ctx); err != nil {
		t.Fatalf("idx.Get: %v", err)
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

	inHot, ok := CollectHot(ctx, guardutil.Env{RepoRoot: repo, Environ: env}, "")
	if !ok {
		t.Fatal("CollectHot returned ok=false")
	}
	for _, wantSlug := range []string{"coupled-c0011", "coupled-c0011-2", "coupled-c0011-3", "coupled-c0011-4"} {
		if !inHot.TakenRaftSlugs[wantSlug] {
			t.Fatalf("CollectHot missing taken raft slug %q: %v", wantSlug, inHot.TakenRaftSlugs)
		}
	}
	if inHot.TakenRaftSlugs["coupled-c0011-5"] {
		t.Fatalf("CollectHot must ignore issue slug coupled-c0011-5: %v", inHot.TakenRaftSlugs)
	}
	for _, rf := range inHot.Rafts {
		if rf.ID == "R0001" && rf.Slug != "coupled-c0011" {
			t.Fatalf("CollectHot R0001.Slug = %q, want coupled-c0011", rf.Slug)
		}
		if rf.ID == "R0002" && rf.Slug != "coupled-c0011-2" {
			t.Fatalf("CollectHot R0002.Slug = %q, want coupled-c0011-2", rf.Slug)
		}
	}
	dHot := Decide(inHot)
	if !strings.Contains(dHot.Why, "zn new raft chore coupled-c0011-5 c0011 c0012 --project z-nile") {
		t.Fatalf("CollectHot Decide suggestion = %q, want coupled-c0011-5", dHot.Why)
	}
}
