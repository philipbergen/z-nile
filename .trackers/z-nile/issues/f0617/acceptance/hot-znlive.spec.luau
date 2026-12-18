--!strict
-- f0617 AC3: znlive hosts the hot trackerindex, answers index-list / index-status / index-work
-- RPCs and web endpoints (/api/units, /api/themes, /api/approvals, /api/state) in under 5 ms (p95
-- over >= 200 items) with zero warm misses, and syncs refs/zn/state/* asynchronously off main.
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

local HOT_ZNLIVE_TEST_GO = [==[
package hotznlive_acceptance_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"znile/internal/live"
	"znile/internal/where"
	"znile/internal/wire"
)

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func TestF0617HotZnliveLatencyAndAsyncSync(t *testing.T) {
	bin := os.Getenv("F0617_ZNLIVE_BIN")
	if bin == "" {
		t.Fatal("missing F0617_ZNLIVE_BIN")
	}
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	repo := filepath.Join(tmp, "repo")
	stateDir := filepath.Join(tmp, "live")
	sockDir := strings.TrimRight(os.TempDir(), "/")
	if strings.HasPrefix(sockDir, "/private/var/") {
		sockDir = strings.TrimPrefix(sockDir, "/private")
	}
	t.Setenv("ZN_LIVE_SOCKDIR", sockDir)
	gitRun(t, tmp, "init", "-q", "--bare", "-b", "main", origin)
	gitRun(t, tmp, "clone", "-q", origin, repo)
	gitRun(t, repo, "config", "user.name", "Hot Tester")
	gitRun(t, repo, "config", "user.email", "hot@example.invalid")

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
	writeFile("z-nile/app/index.html", "<!doctype html><title>app</title>")
	writeFile("z-nile/app/live.js", "// live")
	writeFile(".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"velocity\"\npurpose = \"Speed.\"\n")
	for i := 1; i <= 220; i++ {
		id := fmt.Sprintf("c%04d", i)
		writeFile(".trackers/z-nile/issues/"+id+"/"+id+".md", fmt.Sprintf(
			"---\nid: %s\ntype: chore\ntitle: Item %d\nslug: item-%d\nraft: \ndepends_on: []\ntributary: velocity\nrisk: normal\nemergent: false\ndesign: ready\ncreated: 2026-12-15\nstatus: prepared-a-b-c\n---\n\n# %s\n",
			id, i, i, id,
		))
	}
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-qm", "seed 220 items")
	gitRun(t, repo, "push", "-q", "-u", "origin", "main")
	mainBefore := gitRun(t, origin, "rev-parse", "refs/heads/main")

	// Seed an unmerged waiting-approval design in .worktree/prep-waiting-item (F4)
	wtPrep := filepath.Join(repo, ".worktree", "prep-waiting-item")
	gitRun(t, repo, "worktree", "add", "-q", "-b", "prep-waiting-item", wtPrep, "origin/main")
	wtIssueDir := filepath.Join(wtPrep, ".trackers", "z-nile", "issues", "c0221")
	if err := os.MkdirAll(wtIssueDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wtIssueDir, "c0221.md"), []byte(
		"---\nid: c0221\ntype: chore\ntitle: Waiting Design\nslug: waiting-item\nraft: \ndepends_on: []\ntributary: velocity\nrisk: normal\nsize: 30\nemergent: false\ndesign: ready\ncreated: 2026-12-15\nstatus: prepared-a-b-c\n---\n\n# c0221: Waiting Design\n\n## Problem\nWaiting problem.\n\n## Non-goals\nnone\n\n## Solution\nWaiting solution.\n\n## Design\nWaiting design details.\n\n## Regression guard\nOverrides: none\n\n## Test plan\n- check.sh :: AC1 -> AC1\nMutants: mutants.md\n\n## Acceptance criteria\n\n### Checked\n- AC1: passes\n\n## Open to the human\nnone\n",
	), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wtIssueDir, "check.sh"), []byte(
		"#!/usr/bin/env bash\ncheck() { :; }\nfinish() { :; }\ncheck \"AC1: passes\" true\nfinish\n",
	), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wtIssueDir, "guesses.md"), []byte(
		"# guesses\n- G1 (design, 2026-12-15): which port Chose: ephemeral Why: no clashes\n",
	), 0o644); err != nil {
		t.Fatal(err)
	}

	realState, err := where.Prepare(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	srvCmd := exec.Command(bin, "serve", "--dir", stateDir, "--repo-root", repo, "--sock-dir", sockDir, "--http", "--port", "0", "--bus-sync-every", "200ms", "--lost-after", "60s")
	srvCmd.Env = append(os.Environ(), "ZN_LIVE=", "ZN_LIVE_SOCKDIR="+sockDir)
	if err := srvCmd.Start(); err != nil {
		t.Fatalf("start znlive serve: %v", err)
	}
	t.Cleanup(func() {
		_ = srvCmd.Process.Signal(os.Interrupt)
		_ = srvCmd.Wait()
		_ = os.Remove(where.SocketPathIn(sockDir, realState))
	})
	var httpAddr string
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(filepath.Join(realState, "http")); err == nil && strings.TrimSpace(string(b)) != "" {
			httpAddr = strings.TrimSpace(string(b))
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if httpAddr == "" {
		t.Fatal("znlive serve did not start HTTP listener within 5s")
	}

	rpc := func(r live.Request) (live.Reply, time.Duration) {
		r.Dir = realState
		r.Proto = live.Proto
		t0 := time.Now()
		conn, err := wire.Dial(where.ClientSocket(realState), filepath.Join(realState, "lock"))
		if err != nil {
			t.Fatalf("dial %s: %v", r.Op, err)
		}
		res, err := wire.Call(conn, r, 2*time.Second, nil)
		if err != nil {
			t.Fatalf("call %s: %v", r.Op, err)
		}
		if res.Reply == nil || !res.Reply.OK() {
			t.Fatalf("op %s refused: %+v", r.Op, res.Reply)
		}
		return res.Reply, time.Since(t0)
	}

	// Prime index once
	rpc(live.Request{Op: "index-list"})

	// Measure 40 warm calls for index-list, index-status, index-work
	for _, op := range []string{"index-list", "index-status", "index-work"} {
		durs := make([]time.Duration, 0, 40)
		for i := 0; i < 40; i++ {
			rep, d := rpc(live.Request{Op: op})
			if hit, _ := rep["hit"].(bool); !hit {
				t.Fatalf("op %s trial %d was not a warm hit: %+v", op, i, rep)
			}
			durs = append(durs, d)
		}
		sort.Slice(durs, func(i, j int) bool { return durs[i] < durs[j] })
		p95 := durs[len(durs)*95/100]
		if p95 >= 5*time.Millisecond {
			t.Fatalf("op %s p95 latency %v exceeded 5ms budget", op, p95)
		}
	}

	// Measure 40 warm HTTP GETs for /api/units, /api/themes, /api/approvals, /api/state
	// and validate exact wire schemas expected by live.js and web/*_test.go (F4).
	client := &http.Client{Timeout: 2 * time.Second}
	lastBodies := map[string][]byte{}
	for _, path := range []string{"/api/units", "/api/themes", "/api/approvals", "/api/state"} {
		durs := make([]time.Duration, 0, 40)
		for i := 0; i < 40; i++ {
			t0 := time.Now()
			req, _ := http.NewRequest(http.MethodGet, "http://"+httpAddr+path, nil)
			resp, err := client.Do(req)
			if err != nil {
				t.Fatalf("GET %s: %v", path, err)
			}
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			d := time.Since(t0)
			if resp.StatusCode != 200 || !json.Valid(body) {
				t.Fatalf("GET %s status=%d invalid body", path, resp.StatusCode)
			}
			lastBodies[path] = body
			durs = append(durs, d)
		}
		sort.Slice(durs, func(i, j int) bool { return durs[i] < durs[j] })
		p95 := durs[len(durs)*95/100]
		if p95 >= 5*time.Millisecond {
			t.Fatalf("GET %s p95 latency %v exceeded 5ms budget", path, p95)
		}
	}

	var unitsEnv struct {
		State string `json:"state"`
		Facts struct {
			Version int `json:"version"`
			Units   []struct {
				ID    string `json:"id"`
				Title string `json:"title"`
				State string `json:"state"`
			} `json:"units"`
		} `json:"facts"`
	}
	if err := json.Unmarshal(lastBodies["/api/units"], &unitsEnv); err != nil || unitsEnv.State != "ok" || unitsEnv.Facts.Version != 1 || len(unitsEnv.Facts.Units) < 220 {
		t.Fatalf("/api/units wire schema mismatch: err=%v state=%q version=%d count=%d", err, unitsEnv.State, unitsEnv.Facts.Version, len(unitsEnv.Facts.Units))
	}
	var themesEnv struct {
		State string `json:"state"`
		Facts struct {
			Version int `json:"version"`
			Themes  []struct {
				ID      string `json:"id"`
				Project string `json:"project"`
			} `json:"themes"`
		} `json:"facts"`
	}
	if err := json.Unmarshal(lastBodies["/api/themes"], &themesEnv); err != nil || themesEnv.State != "ok" || themesEnv.Facts.Version != 1 || len(themesEnv.Facts.Themes) == 0 {
		t.Fatalf("/api/themes wire schema mismatch: err=%v state=%q version=%d count=%d", err, themesEnv.State, themesEnv.Facts.Version, len(themesEnv.Facts.Themes))
	}
	var apEnv struct {
		State string `json:"state"`
		Facts struct {
			Version int `json:"version"`
			Themes  []struct {
				ID    string `json:"id"`
				Rafts []struct {
					ID      string `json:"id"`
					Tickets []struct {
						ID    string `json:"id"`
						Title string `json:"title"`
						Hash  string `json:"hash"`
						Why   string `json:"why"`
						Place string `json:"place"`
						Idea  struct {
							Problem  string `json:"problem"`
							Solution string `json:"solution"`
						} `json:"idea"`
						Design  []map[string]any `json:"design"`
						Guesses []map[string]any `json:"guesses"`
					} `json:"tickets"`
				} `json:"rafts"`
			} `json:"themes"`
		} `json:"facts"`
	}
	if err := json.Unmarshal(lastBodies["/api/approvals"], &apEnv); err != nil || apEnv.State != "ok" || apEnv.Facts.Version != 2 {
		t.Fatalf("/api/approvals wire schema mismatch: err=%v state=%q version=%d body=%s", err, apEnv.State, apEnv.Facts.Version, string(lastBodies["/api/approvals"]))
	}
	foundWaiting := false
	for _, th := range apEnv.Facts.Themes {
		for _, rf := range th.Rafts {
			for _, tk := range rf.Tickets {
				if tk.ID == "c0221" && tk.Hash != "" && tk.Why != "" && tk.Idea.Problem != "" && tk.Idea.Solution != "" && len(tk.Guesses) >= 1 {
					foundWaiting = true
				}
			}
		}
	}
	if !foundWaiting {
		t.Fatalf("/api/approvals missing .worktree/prep-waiting-item c0221 with full ticket fields: %s", string(lastBodies["/api/approvals"]))
	}

	// Register worker, beat, claim, and sync bus -> origin gains refs/zn/state/{claims,heartbeats}, main unchanged
	rpc(live.Request{Op: "register", Worker: "w1", CLI: "claude", PID: os.Getpid()})
	rpc(live.Request{Op: "claim", Worker: "w1", Unit: "c0001", Activity: "design"})
	rpc(live.Request{Op: "bus-sync"})

	if sha := gitRun(t, origin, "rev-parse", "--verify", "refs/zn/state/claims"); len(sha) < 40 {
		t.Fatalf("origin missing refs/zn/state/claims: %q", sha)
	}
	if sha := gitRun(t, origin, "rev-parse", "--verify", "refs/zn/state/heartbeats"); len(sha) < 40 {
		t.Fatalf("origin missing refs/zn/state/heartbeats: %q", sha)
	}
	if gotMain := gitRun(t, origin, "rev-parse", "refs/heads/main"); gotMain != mainBefore {
		t.Fatalf("refs/heads/main moved during live claims/heartbeats sync: before=%s after=%s", mainBefore, gotMain)
	}

	// F5 repo-safety check: named --dir daemon with ZN_LIVE_ROOT set (and NO --repo-root) must NOT attach or write refs to that outer repo.
	outerRepo := filepath.Join(tmp, "outer-repo")
	gitRun(t, tmp, "init", "-q", "-b", "main", outerRepo)
	gitRun(t, outerRepo, "config", "user.name", "Outer")
	gitRun(t, outerRepo, "config", "user.email", "outer@example.invalid")
	if err := os.WriteFile(filepath.Join(outerRepo, "README.md"), []byte("outer\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, outerRepo, "add", "README.md")
	gitRun(t, outerRepo, "commit", "-qm", "outer seed")
	isoState := filepath.Join(tmp, "iso-live")
	realIso, err := where.Prepare(isoState)
	if err != nil {
		t.Fatal(err)
	}
	isoCmd := exec.Command(bin, "serve", "--dir", isoState, "--sock-dir", sockDir, "--bus-sync-every", "200ms", "--lost-after", "60s")
	isoCmd.Env = append(os.Environ(), "ZN_LIVE=", "ZN_LIVE_ROOT="+outerRepo, "ZN_LIVE_SOCKDIR="+sockDir)
	if err := isoCmd.Start(); err != nil {
		t.Fatalf("start isolated znlive serve: %v", err)
	}
	t.Cleanup(func() {
		_ = isoCmd.Process.Signal(os.Interrupt)
		_ = isoCmd.Wait()
		_ = os.Remove(where.SocketPathIn(sockDir, realIso))
	})
	isoDeadline := time.Now().Add(5 * time.Second)
	var isoConnErr error
	for time.Now().Before(isoDeadline) {
		conn, derr := wire.Dial(where.ClientSocket(realIso), filepath.Join(realIso, "lock"))
		if derr == nil {
			_, _ = wire.Call(conn, live.Request{Op: "register", Dir: realIso, Proto: live.Proto, Worker: "w-iso", CLI: "claude", PID: os.Getpid()}, 2*time.Second, nil)
			isoConnErr = nil
			break
		}
		isoConnErr = derr
		time.Sleep(20 * time.Millisecond)
	}
	if isoConnErr != nil {
		t.Fatalf("dial isolated daemon: %v", isoConnErr)
	}
	time.Sleep(350 * time.Millisecond)
	outerRefs := gitRun(t, outerRepo, "for-each-ref", "--format=%(refname)", "refs/zn/state")
	if outerRefs != "" {
		t.Fatalf("named --dir daemon leaked state refs into outer ZN_LIVE_ROOT repo without --repo-root: %s", outerRefs)
	}
}
]==]

return t.spec("f0617 AC3: znlive hot index RPCs, web latency, and async bus sync", function(it)
	it(
		"znlive hot index RPCs and web endpoints answer in under 5 ms with zero warm misses and sync refs/zn/state/* asynchronously off main",
		function()
			local top = checkout()
			local base = `{top}/z-nile/.cache/f0617-hot-znlive`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local env = goEnv(base)
			local goDir = `{top}/z-nile/go`

			-- 1. Existing and new Go unit tests for live daemon packages
			local ut = process.exec("go", {
				"test",
				"-count=1",
				"./internal/live",
				"./internal/wire",
				"./internal/web",
				"./internal/notify",
				"./internal/livecmd",
			}, { cwd = goDir, env = env })
			t.expect(ut.ok).toBe(true)

			-- 2. Build znlive binary and run end-to-end 220-item <5 ms + async sync probe
			local liveBin = `{base}/znlive`
			local b = process.exec(
				"go",
				{ "build", "-o", liveBin, "./cmd/znlive" },
				{ cwd = goDir, env = env }
			)
			t.expect(b.ok).toBe(true)

			local probeDir = `{base}/probe`
			fs.writeDir(probeDir)
			fs.writeFile(
				`{probeDir}/go.mod`,
				`module hotznliveprobe\n\ngo 1.24\n\nreplace znile => {goDir}\n\n`
					.. "req"
					.. "uire znile v0.0.0\n"
			)
			fs.writeFile(`{probeDir}/hot_znlive_test.go`, HOT_ZNLIVE_TEST_GO)
			local pEnv = table.clone(env)
			pEnv.F0617_ZNLIVE_BIN = liveBin
			local pr = process.exec("go", { "test", "-count=1", "." }, { cwd = probeDir, env = pEnv })
			t.expect(pr.ok).toBe(true)
		end
	)
end)
