--!strict
-- f0617 AC2: internal/trackerindex maintains a hot, tree-SHA-invalidated in-memory index of all
-- project items, dependencies, approvals, claims, and heartbeats with pure-Go loose/packed ref
-- checking, zero-subprocess warm hits, non-tracker commit tree skips, and incremental diff rebuilds.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	fs.writeDir(home)
	return {
		HOME = home,
		GOCACHE = `{base}/go-build`,
		GOPATH = `{base}/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		GIT_OPTIONAL_LOCKS = "0",
		ZN_MEASURED = "1",
		ZN_LIVE = "off",
	}
end

local PROBE_TEST_GO = [==[
package trackerindex_acceptance_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"znile/internal/statebus"
	"znile/internal/trackerindex"
)

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, string(out))
	}
	return string(out)
}

func TestF0617TrackerIndexContract(t *testing.T) {
	ctx := context.Background()
	repo := t.TempDir()
	gitRun(t, repo, "init", "-q", "-b", "main")
	gitRun(t, repo, "config", "user.name", "Idx")
	gitRun(t, repo, "config", "user.email", "idx@example.invalid")

	writeFile := func(rel, body string) {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeFile("z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"velocity\"\npurpose = \"Speed.\"\n")
	writeFile(".trackers/z-nile/issues/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: First\nslug: first\nraft: \ndepends_on: []\ntributary: velocity\nrisk: normal\nemergent: false\ndesign: ready\ncreated: 2026-12-15\nstatus: prepared-a-b-c\n---\n\n# c0010\n")
	writeFile(".trackers/z-nile/issues/f0020/f0020.md", "---\nid: f0020\ntype: feature\ntitle: Second\nslug: second\nraft: \ndepends_on: [c0010]\ntributary: velocity\nrisk: risky\nemergent: false\ndesign: draft\ncreated: 2026-12-15\nstatus: new-a-b-c\n---\n\n# f0020\n")
	writeFile("README.md", "hello\n")
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-qm", "seed")

	// 1. Pure-Go loose & packed ref check
	gitDir := filepath.Join(repo, ".git")
	if sha, ok := trackerindex.ReadRefFast(gitDir, "refs/heads/main"); !ok || len(sha) < 40 {
		t.Fatalf("ReadRefFast loose ref failed: sha=%q ok=%v", sha, ok)
	}
	gitRun(t, repo, "pack-refs", "--all")
	if sha, ok := trackerindex.ReadRefFast(gitDir, "refs/heads/main"); !ok || len(sha) < 40 {
		t.Fatalf("ReadRefFast packed-refs failed: sha=%q ok=%v", sha, ok)
	}

	now := time.Unix(1_797_400_000, 0)
	bus := &statebus.Bus{RepoRoot: repo}
	idx := trackerindex.New(trackerindex.Config{
		RepoRoot:        repo,
		GitCommonDir:    gitDir,
		Bus:             bus,
		LostAfter:       900 * time.Second,
		LostRemoveAfter: 1800 * time.Second,
		Clock:           func() time.Time { return now },
	})

	// 2. Cold build loads items and dependency graph
	snap1, hit1, err := idx.Get(ctx)
	if err != nil || hit1 || len(snap1.Items) != 2 {
		t.Fatalf("cold build: hit=%v len=%d err=%v", hit1, len(snap1.Items), err)
	}
	if deps := snap1.Deps["f0020"]; len(deps) != 1 || deps[0] != "c0010" {
		t.Fatalf("expected f0020 depends_on [c0010], got %v", deps)
	}

	// 3. Warm hit performs zero rebuilds and increments Hits
	snap2, hit2, err := idx.Get(ctx)
	if err != nil || !hit2 || snap2 != snap1 {
		t.Fatalf("expected warm hit returning same snapshot: hit=%v err=%v", hit2, err)
	}
	st := idx.Stats()
	if st.Hits < 1 || st.FullRebuilds != 1 {
		t.Fatalf("unexpected stats after warm hit: %+v", st)
	}

	// 4. Non-tracker commit advances HEAD without re-parsing tracker items (TreeSkips increments)
	writeFile("README.md", "hello v2\n")
	gitRun(t, repo, "add", "README.md")
	gitRun(t, repo, "commit", "-qm", "docs only")
	snap3, _, err := idx.Get(ctx)
	if err != nil || len(snap3.Items) != 2 {
		t.Fatalf("non-tracker commit Get failed: err=%v", err)
	}
	if st3 := idx.Stats(); st3.TreeSkips < 1 || st3.FullRebuilds != 1 {
		t.Fatalf("expected TreeSkips >= 1 and FullRebuilds == 1, got %+v", st3)
	}

	// 5. Tracker commit triggers incremental rebuild and picks up new item
	writeFile(".trackers/z-nile/issues/d0030/d0030.md", "---\nid: d0030\ntype: defect\ntitle: Third\nslug: third\nraft: \ndepends_on: []\ntributary: velocity\nrisk: easy\nemergent: false\ndesign: draft\ncreated: 2026-12-15\nstatus: new-d-e-f\n---\n\n# d0030\n")
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-qm", "add d0030")
	snap4, _, err := idx.Get(ctx)
	if err != nil || len(snap4.Items) != 3 {
		t.Fatalf("incremental rebuild failed: len=%d err=%v", len(snap4.Items), err)
	}
	if st4 := idx.Stats(); st4.IncrementalRebuilds < 1 || st4.FullRebuilds != 1 {
		t.Fatalf("expected IncrementalRebuilds >= 1 and FullRebuilds == 1, got %+v", st4)
	}

	// 6. Remote host heartbeats/claims age to "lost" past LostAfter and evict past LostAfter + LostRemoveAfter
	heardAt := float64(now.Unix())
	if _, err := bus.WriteLocalHeartbeats(ctx, "remote-mac", statebus.HostHeartbeats{
		Version: 1, Host: "remote-mac", Seq: 1, UpdatedAt: heardAt,
		Workers: []statebus.WorkerEntry{{ID: "claude-1@remote-mac", CLI: "claude", State: "working", Started: heardAt, Heard: heardAt}},
	}); err != nil {
		t.Fatalf("WriteLocalHeartbeats: %v", err)
	}
	if _, err := bus.WriteLocalClaims(ctx, "remote-mac", statebus.HostClaims{
		Version: 1, Host: "remote-mac", Seq: 1, UpdatedAt: heardAt,
		Claims: []statebus.ClaimEntry{{Unit: "c0010", Activity: "design", Worker: "claude-1@remote-mac", Since: heardAt}},
	}); err != nil {
		t.Fatalf("WriteLocalClaims: %v", err)
	}
	snapLive, _, err := idx.Get(ctx)
	if err != nil || len(snapLive.Workers) != 1 || snapLive.Workers[0].State != "working" || len(snapLive.Claims) != 1 {
		t.Fatalf("expected active remote worker & claim: workers=%+v claims=%+v err=%v", snapLive.Workers, snapLive.Claims, err)
	}
	now = now.Add(1000 * time.Second)
	snapLost, _, err := idx.Get(ctx)
	if err != nil || len(snapLost.Workers) != 1 || snapLost.Workers[0].State != "lost" {
		t.Fatalf("expected stale remote worker to transition to lost: workers=%+v err=%v", snapLost.Workers, err)
	}
	now = now.Add(2000 * time.Second)
	snapEvicted, _, err := idx.Get(ctx)
	if err != nil || len(snapEvicted.Workers) != 0 || len(snapEvicted.Claims) != 0 {
		t.Fatalf("expected dead remote worker & claim evicted past LostAfter+LostRemoveAfter: workers=%+v claims=%+v err=%v", snapEvicted.Workers, snapEvicted.Claims, err)
	}
}
]==]

return t.spec("f0617 AC2: internal/trackerindex hot tree-SHA index", function(it)
	it(
		"internal/trackerindex passes Go unit tests and pins zero-subprocess warm hits, non-tracker tree skips, and incremental invalidation",
		function()
			local top = checkout()
			local base = `{top}/z-nile/.cache/f0617-trackerindex`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local env = goEnv(base)
			local goDir = `{top}/z-nile/go`

			-- 1. Package unit tests in internal/trackerindex
			local ut = process.exec(
				"go",
				{ "test", "-count=1", "./internal/trackerindex" },
				{ cwd = goDir, env = env }
			)
			t.expect(ut.ok).toBe(true)

			-- 2. Contract probe over internal/trackerindex exported API (inside a .cache copy of z-nile/go)
			local goCopy = `{base}/go-copy`
			t.expect(process.exec("cp", { "-R", goDir, goCopy }).ok).toBe(true)
			local probeDir = `{goCopy}/internal/f0617probe`
			fs.writeDir(probeDir)
			fs.writeFile(`{probeDir}/trackerindex_contract_test.go`, PROBE_TEST_GO)
			local pr = process.exec(
				"go",
				{ "test", "-count=1", "./internal/f0617probe" },
				{ cwd = goCopy, env = env }
			)
			t.expect(pr.ok).toBe(true)
		end
	)
end)
