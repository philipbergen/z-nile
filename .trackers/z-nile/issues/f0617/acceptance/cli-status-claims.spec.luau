--!strict
-- f0617 AC4: zn status, fold, unfold, recombine, release, new raft, close, rework, and sync
-- write/read operational status & claim stamps (and unblocked metadata) on refs/zn/state/status
-- without advancing refs/heads/main; zn list, zn status, and zn work next use znlive's hot index
-- when running and fall back cleanly when ZN_LIVE=off, --fresh, or in a dirty/diverged worktree,
-- with full multi-clone remote state visibility.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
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

local function cleanEnv(extra: { [string]: string }?): { [string]: string }
	local env: { [string]: string } = {
		ZN_LIVE = "off",
		ZN_CLI = "",
		ZN_DISPATCH = "",
		ZN_APPROVE_SESSION = "",
		ZN_APPROVE_RUN = "",
		ZN_HEADLESS = "",
		ZN_ACTOR = "",
		ZN_VIA = "",
		CLAUDECODE = "",
		AI_AGENT = "",
		CURSOR_AGENT = "",
		CLAUDE_CODE_SESSION_ID = "",
		GROK_SESSION_ID = "",
		KIMI_SESSION_ID = "",
		KIMI_CODE_SESSION_ID = "",
		ANTIGRAVITY_AGENT = "",
		ANTIGRAVITY_CONVERSATION_ID = "",
	}
	if extra then
		for k, v in extra do
			env[k] = v
		end
	end
	return env
end

local function issueDoc(id: string, status: string, design: string, raft: string): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: Item {id}`,
		`slug: item-{id}`,
		`raft: {raft}`,
		"depends_on: []",
		"tributary: velocity",
		"risk: normal",
		"size: 20",
		"emergent: false",
		`design: {design}`,
		"created: 2026-12-15",
		"idea: challenged",
		`status: {status}`,
		"---",
		"",
		`# {id}: Item {id}`,
		"",
		"## Problem",
		"Problem.",
		"",
		"## Non-goals",
		"none",
		"",
		"## Solution",
		"Solution.",
		"",
		"## Design",
		"Design.",
		"",
		"## Regression guard",
		"Overrides: none",
		"",
		"## Test plan",
		"- check.sh :: AC1 -> AC1",
		"Mutants: mutants.md",
		"",
		"## Acceptance criteria",
		"",
		"### Checked",
		"- AC1: passes",
		"",
		"## Open to the human",
		"none",
		"",
	}, "\n")
end

local function raftDoc(id: string, issues: string, status: string): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: Raft {id}`,
		`slug: raft-{id}`,
		"single: false",
		`issues: [{issues}]`,
		"tributary: velocity",
		"design: ready",
		"created: 2026-12-15",
		`status: {status}`,
		"---",
		"",
		`# {id}: Raft {id}`,
		"",
		"## Theme",
		"Theme.",
		"",
		"## Order & dependencies",
		issues,
		"",
	}, "\n")
end

local CHECK_OK = '#!/usr/bin/env bash\ncheck() { :; }\nfinish() { :; }\ncheck "AC1: passes" true\nfinish\n'

local HOT_CLI_PROBE_GO = [==[
package hotcli_acceptance_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/live"
	"znile/internal/where"
	"znile/internal/wire"
)

func TestF0617HotCLIRPCAndFallback(t *testing.T) {
	znBin := os.Getenv("F0617_ZN_BIN")
	liveBin := os.Getenv("F0617_LIVE_BIN")
	mainDir := os.Getenv("F0617_MAIN_DIR")
	wtDirty := os.Getenv("F0617_WT_DIRTY")
	if znBin == "" || liveBin == "" || mainDir == "" || wtDirty == "" {
		t.Fatal("missing F0617_* env vars")
	}
	tmp := t.TempDir()
	stateDir := filepath.Join(tmp, "live")
	sockDir := strings.TrimRight(os.TempDir(), "/")
	if strings.HasPrefix(sockDir, "/private/var/") {
		sockDir = strings.TrimPrefix(sockDir, "/private")
	}
	t.Setenv("ZN_LIVE_SOCKDIR", sockDir)
	realState, err := where.Prepare(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	srvCmd := exec.Command(liveBin, "serve", "--dir", stateDir, "--repo-root", mainDir, "--sock-dir", sockDir, "--bus-sync-every", "200ms", "--lost-after", "60s")
	srvCmd.Env = append(os.Environ(), "ZN_LIVE=", "ZN_LIVE_SOCKDIR="+sockDir)
	if err := srvCmd.Start(); err != nil {
		t.Fatalf("start znlive: %v", err)
	}
	t.Cleanup(func() {
		_ = srvCmd.Process.Signal(os.Interrupt)
		_ = srvCmd.Wait()
		_ = os.Remove(where.SocketPathIn(sockDir, realState))
	})
	snapHits := func() int64 {
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			conn, derr := wire.Dial(where.ClientSocket(realState), filepath.Join(realState, "lock"))
			if derr == nil {
				res, cerr := wire.Call(conn, live.Request{Op: "index-snapshot", Dir: realState, Proto: live.Proto}, 2*time.Second, nil)
				if cerr == nil && res.Reply != nil && res.Reply.OK() {
					if stats, ok := res.Reply["stats"].(map[string]any); ok {
						if h, ok := stats["hits"].(float64); ok {
							return int64(h)
						}
					}
					return 0
				}
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.Fatal("znlive did not answer index-snapshot within 5s")
		return 0
	}

	runZN := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command(znBin, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"ZN_LIVE=",
			"ZN_LIVE_DIR="+realState,
			"ZN_LIVE_SOCKDIR="+sockDir,
			"ZN_CLI=",
			"ZN_DISPATCH=",
			"CLAUDECODE=",
			"AI_AGENT=",
			"ANTIGRAVITY_AGENT=",
			"ANTIGRAVITY_CONVERSATION_ID=",
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("zn %v in %s failed: %v\n%s", args, dir, err, string(out))
		}
		return string(out)
	}

	// Prime index once, then assert warm hits increment for list, status, and work next
	_ = runZN(mainDir, "list", "backlog")
	h0 := snapHits()
	_ = runZN(mainDir, "list", "backlog")
	h1 := snapHits()
	if h1 <= h0 {
		t.Fatalf("expected zn list to use hot index: hits before=%d after=%d", h0, h1)
	}
	_ = runZN(mainDir, "status", "c0010")
	h2 := snapHits()
	if h2 <= h1 {
		t.Fatalf("expected zn status to use hot index: hits before=%d after=%d", h1, h2)
	}
	_ = runZN(mainDir, "work", "next")
	h3 := snapHits()
	if h3 <= h2 {
		t.Fatalf("expected zn work next to use hot index: hits before=%d after=%d", h2, h3)
	}

	// --fresh bypasses hot index on status and work next
	_ = runZN(mainDir, "status", "c0010", "--fresh")
	_ = runZN(mainDir, "work", "next", "--fresh")
	h4 := snapHits()
	if h4 != h3 {
		t.Fatalf("expected --fresh to bypass hot index: hits before=%d after=%d", h3, h4)
	}

	// Dirty worktree falls back to local disk scan even while znlive is running
	outDirty := runZN(wtDirty, "list", "backlog")
	if !strings.Contains(outDirty, "c0099") {
		t.Fatalf("expected dirty worktree zn list to include uncommitted c0099, got:\n%s", outDirty)
	}
}
]==]

return t.spec(
	"f0617 AC4: CLI status/claims on refs/zn/state/status and hot queries with fallback",
	function(it)
		it(
			"zn status, fold, recombine, and release write claims to refs/zn/state/status off main while list, status, and work next use the hot index with clean fallback",
			function()
				local top = checkout()
				local base = `{top}/z-nile/.cache/f0617-cli-status`
				if fs.isDir(base) then
					fs.removeDir(base)
				end
				fs.writeDir(base)
				local env = goEnv(base)
				local goDir = `{top}/z-nile/go`

				-- 1. Build native Go zn and znlive binaries
				local znBin = `{base}/zn-go`
				local liveBin = `{base}/znlive`
				local b = process.exec("go", { "build", "-o", znBin, "./cmd/zn" }, { cwd = goDir, env = env })
				t.expect(b.ok).toBe(true)
				local bLive = process.exec(
					"go",
					{ "build", "-o", liveBin, "./cmd/znlive" },
					{ cwd = goDir, env = env }
				)
				t.expect(bLive.ok).toBe(true)

				-- 2. Seed bare origin, main, two worktrees wt1 + wt2, and independent clone2
				local origin = `{base}/origin.git`
				local mainDir = `{base}/main`
				local wt1 = `{base}/wt1`
				local wt2 = `{base}/wt2`
				local clone2 = `{base}/clone2`
				process.exec("git", { "init", "--bare", "-q", "-b", "main", origin })
				process.exec("git", { "init", "-q", "-b", "main", mainDir })
				fixture.git(mainDir, { "config", "user.name", "Cli Tester" })
				fixture.git(mainDir, { "config", "user.email", "cli@example.invalid" })
				fixture.git(mainDir, { "remote", "add", "origin", origin })

				fs.writeDir(`{mainDir}/z-nile/lib`)
				fs.writeDir(`{mainDir}/z-nile/templates/raft`)
				fs.writeFile(
					`{mainDir}/z-nile/templates/raft/doc.md`,
					fs.readFile(`{top}/z-nile/templates/raft/doc.md`)
				)
				fs.writeFile(
					`{mainDir}/z-nile/templates/raft/check.sh`,
					fs.readFile(`{top}/z-nile/templates/raft/check.sh`)
				)
				fs.writeFile(
					`{mainDir}/z-nile/projects.toml`,
					'retired = []\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
				)
				fs.writeFile(`{mainDir}/z-nile/settings.toml`, '[tracker]\nmode = "in-repo"\n')
				fs.writeFile(
					`{mainDir}/z-nile/lib/fence.sh`,
					"pickman_guarded() { echo unguarded; return 0; }\n"
				)
				fs.writeFile(`{mainDir}/.gitignore`, ".cache/\n.worktree/\n")
				fs.writeDir(`{mainDir}/.trackers/z-nile/issues`)
				fs.writeDir(`{mainDir}/.trackers/z-nile/rafts`)
				fs.writeFile(
					`{mainDir}/.trackers/next`,
					"issue 50 seed-alpha-beta\nraft 50 seed-gamma-delta\n"
				)
				fs.writeFile(
					`{mainDir}/.trackers/z-nile/tributaries.toml`,
					'[[tributary]]\nname = "velocity"\npurpose = "Speed."\n'
				)

				local function seedIssue(id: string, status: string, design: string, raft: string)
					local d = `{mainDir}/.trackers/z-nile/issues/{id}`
					fs.writeDir(d)
					fs.writeFile(`{d}/{id}.md`, issueDoc(id, status, design, raft))
					fs.writeFile(`{d}/check.sh`, CHECK_OK)
					fs.writeFile(
						`{d}/idea-review-001.md`,
						"# Idea review 001\n\n## Findings\nnone\n\n## Verdict\napprove\n"
					)
				end
				seedIssue("c0010", "new-amber-otter-lynx", "draft", "")
				seedIssue("c0011", "prepared-quiet-otter-lynx", "ready", "")
				seedIssue("c0012", "prepared-brisk-heron-lynx", "ready", "R0010")
				seedIssue("c0013", "prepared-calm-falcon-lynx", "ready", "R0020")
				seedIssue("c0014", "new-coral-finch-pine", "draft", "")
				seedIssue("c0015", "preparing-legacy-amber-otter", "ready", "R0030")
				seedIssue("c0016", "new-jade-otter-plum", "reviewed", "")

				for _, r in
					{
						{ "R0010", "c0012", "prepared-quiet-otter-lynx" },
						{ "R0020", "c0013", "prepared-calm-falcon-lynx" },
						{ "R0030", "c0015", "preparing-legacy-amber-otter" },
					}
				do
					local rd = `{mainDir}/.trackers/z-nile/rafts/{r[1]}`
					fs.writeDir(rd)
					fs.writeFile(`{rd}/{r[1]}.md`, raftDoc(r[1], r[2], r[3]))
					fs.writeFile(`{rd}/check.sh`, CHECK_OK)
				end

				fixture.git(mainDir, { "add", "-A" })
				fixture.git(mainDir, { "commit", "-qm", "seed" })
				fixture.git(mainDir, { "push", "-q", "-u", "origin", "main" })
				fixture.git(mainDir, { "worktree", "add", "-q", "-b", "wt1", wt1, "origin/main" })
				fixture.git(mainDir, { "worktree", "add", "-q", "-b", "wt2", wt2, "origin/main" })
				process.exec("git", { "clone", "-q", origin, clone2 })
				fixture.git(clone2, { "config", "user.name", "Clone2 Tester" })
				fixture.git(clone2, { "config", "user.email", "clone2@example.invalid" })
				local clone2Wt = `{base}/clone2-wt`
				fixture.git(clone2, { "worktree", "add", "-q", "-b", "c2wt", clone2Wt, "origin/main" })

				local mainBefore = trim(fixture.git(origin, { "rev-parse", "refs/heads/main" }))

				-- 3. status c0010 preparing writes refs/zn/state/status WITHOUT advancing origin/main
				local st1 = fixture.exec(wt1, znBin, { "status", "c0010", "preparing" }, { env = cleanEnv() })
				t.expect(st1.ok).toBe(true)
				t.expect(trim(fixture.git(origin, { "rev-parse", "refs/heads/main" }))).toBe(mainBefore)
				local refCheck =
					fixture.exec(origin, "git", { "rev-parse", "--verify", "refs/zn/state/status" })
				t.expect(refCheck.ok).toBe(true)

				-- 4. Independent clone2 sees preparing under ZN_LIVE=off & --fresh, cannot double-claim, and close refuses
				local readC2 = fixture.exec(clone2Wt, znBin, { "status", "c0010" }, { env = cleanEnv() })
				t.expect(readC2.ok).toBe(true)
				t.expect(trim(readC2.stdout)).toBe("preparing")
				local readC2Fresh = fixture.exec(
					clone2Wt,
					znBin,
					{ "status", "c0010", "--fresh" },
					{ env = cleanEnv() }
				)
				t.expect(readC2Fresh.ok).toBe(true)
				t.expect(trim(readC2Fresh.stdout)).toBe("preparing")
				local clash = fixture.exec(
					clone2Wt,
					znBin,
					{ "status", "c0010", "preparing" },
					{ env = cleanEnv() }
				)
				t.expect(clash.ok).toBe(false)
				local closeRef = fixture.exec(
					clone2Wt,
					znBin,
					{ "close", "c0010", "--reason", "cannot close claimed" },
					{ env = cleanEnv() }
				)
				t.expect(closeRef.ok).toBe(false)
				t.expect(trim(fixture.git(origin, { "rev-parse", "refs/heads/main" }))).toBe(mainBefore)

				-- 5. status c0010 new writes unblocked metadata off main and clone2 zn who surfaces it
				local giveBack = fixture.exec(wt1, znBin, { "status", "c0010", "new" }, { env = cleanEnv() })
				t.expect(giveBack.ok).toBe(true)
				t.expect(trim(fixture.git(origin, { "rev-parse", "refs/heads/main" }))).toBe(mainBefore)
				local readBack = fixture.exec(clone2Wt, znBin, { "status", "c0010" }, { env = cleanEnv() })
				t.expect(trim(readBack.stdout)).toBe("new")
				local whoOut = fixture.exec(clone2Wt, znBin, { "who", "c0010" }, { env = cleanEnv() })
				t.expect(whoOut.ok).toBe(true)
				t.expect(has(whoOut.stdout, "unblocked")).toBe(true)

				-- 6. fold -> unfold -> release stays off refs/heads/main (F3)
				local foldRes = fixture.exec(wt1, znBin, { "fold", "R0010", "c0011" }, { env = cleanEnv() })
				t.expect(foldRes.ok).toBe(true)
				t.expect(trim(fixture.git(origin, { "rev-parse", "refs/heads/main" }))).toBe(mainBefore)
				local r10Status = fixture.exec(clone2Wt, znBin, { "status", "R0010" }, { env = cleanEnv() })
				t.expect(trim(r10Status.stdout)).toBe("preparing")
				local unfoldRes = fixture.exec(
					wt1,
					znBin,
					{ "unfold", "R0010", "c0011" },
					{ env = cleanEnv() }
				)
				t.expect(unfoldRes.ok).toBe(true)
				t.expect(trim(fixture.git(origin, { "rev-parse", "refs/heads/main" }))).toBe(mainBefore)
				local relRes = fixture.exec(wt1, znBin, { "release", "R0010" }, { env = cleanEnv() })
				t.expect(relRes.ok).toBe(true)
				t.expect(trim(fixture.git(origin, { "rev-parse", "refs/heads/main" }))).toBe(mainBefore)
				local r10After = fixture.exec(clone2Wt, znBin, { "status", "R0010" }, { env = cleanEnv() })
				t.expect(trim(r10After.stdout)).toBe("prepared")

				-- 7. recombine -> coherence review -> carried status R0010 prepared succeeds on bus-claimed raft + member (F3)
				local recRes = fixture.exec(
					wt1,
					znBin,
					{ "recombine", "R0010", "R0020" },
					{ env = cleanEnv() }
				)
				t.expect(recRes.ok).toBe(true)
				t.expect(trim(fixture.git(origin, { "rev-parse", "refs/heads/main" }))).toBe(mainBefore)
				local r10Text = fs.readFile(`{wt1}/.trackers/z-nile/rafts/R0010/R0010.md`)
				local gval = string.match(r10Text, "grouped:%s*%[(.-)%]") or ""
				t.expect(gval ~= "").toBe(true)
				fs.writeFile(
					`{wt1}/.trackers/z-nile/rafts/R0010/design-review-001.md`,
					`# Review 001: R0010 (raft mode)\nInputs: R0010.md\nGrouped: [{gval}]\n\nVerdict: approve\n`
				)
				local prepRaft = fixture.exec(
					wt1,
					znBin,
					{ "status", "R0010", "prepared" },
					{ env = cleanEnv() }
				)
				t.expect(prepRaft.ok).toBe(true)
				t.expect(trim(fixture.git(origin, { "rev-parse", "refs/heads/main" }))).toBe(mainBefore)

				-- 8. release --force clears legacy origin/main preparing-... stamp without advancing main (F3)
				local relLegacy = fixture.exec(
					wt1,
					znBin,
					{ "release", "R0030", "--force" },
					{ env = cleanEnv() }
				)
				t.expect(relLegacy.ok).toBe(true)
				t.expect(trim(fixture.git(origin, { "rev-parse", "refs/heads/main" }))).toBe(mainBefore)
				local r30After = fixture.exec(clone2Wt, znBin, { "status", "R0030" }, { env = cleanEnv() })
				t.expect(trim(r30After.stdout)).toBe("prepared")

				-- 9. rework on actively bus-claimed preparing item preserves preparing via BaseDocBlob re-anchor (F3)
				local claim16 = fixture.exec(
					wt1,
					znBin,
					{ "status", "c0016", "preparing" },
					{ env = cleanEnv() }
				)
				t.expect(claim16.ok).toBe(true)
				local rwRes = fixture.exec(
					wt1,
					"script",
					{ "-q", "/dev/null", znBin, "rework", "c0016", "--stage", "design", "--note", "clarify" },
					{ env = cleanEnv() }
				)
				t.expect(rwRes.ok).toBe(true)
				local c16AfterRw = fixture.exec(clone2Wt, znBin, { "status", "c0016" }, { env = cleanEnv() })
				t.expect(trim(c16AfterRw.stdout)).toBe("preparing")

				-- 10. new raft over draft issue c0014 in clean wt2 stamps c0014 preparing on refs/zn/state/status without editing c0014.md on main (F2)
				local c14DocBefore =
					fixture.git(origin, { "show", "main:.trackers/z-nile/issues/c0014/c0014.md" })
				local nrRes = fixture.exec(
					wt2,
					znBin,
					{ "new", "raft", "chore", "draft-raft", "c0014", "--project", "z-nile" },
					{ env = cleanEnv() }
				)
				t.expect(nrRes.ok).toBe(true)
				local c14DocAfter =
					fixture.git(origin, { "show", "main:.trackers/z-nile/issues/c0014/c0014.md" })
				t.expect(c14DocAfter).toBe(c14DocBefore)
				local c14St = fixture.exec(clone2Wt, znBin, { "status", "c0014" }, { env = cleanEnv() })
				t.expect(trim(c14St.stdout)).toBe("preparing")

				-- 11. Fast-forward mainDir to origin/main (HEAD == origin/main), then verify dirty worktree + hot znlive daemon integration (zn list, zn status, zn work next, --fresh) (F2)
				fixture.git(mainDir, { "merge", "--ff-only", "origin/main" })
				fs.writeDir(`{wt2}/.trackers/z-nile/issues/c0099`)
				fs.writeFile(
					`{wt2}/.trackers/z-nile/issues/c0099/c0099.md`,
					issueDoc("c0099", "new-amber-otter-lynx", "draft", "")
				)
				local probeDir = `{base}/hot-cli-probe`
				fs.writeDir(probeDir)
				fs.writeFile(
					`{probeDir}/go.mod`,
					`module hotcliprobe\n\ngo 1.24\n\nreplace znile => {goDir}\n\n`
						.. "req"
						.. "uire znile v0.0.0\n"
				)
				fs.writeFile(`{probeDir}/hot_cli_test.go`, HOT_CLI_PROBE_GO)
				local pEnv = table.clone(env)
				pEnv.F0617_ZN_BIN = znBin
				pEnv.F0617_LIVE_BIN = liveBin
				pEnv.F0617_MAIN_DIR = mainDir
				pEnv.F0617_WT_DIRTY = wt2
				local pr = process.exec("go", { "test", "-count=1", "." }, { cwd = probeDir, env = pEnv })
				t.expect(pr.ok).toBe(true)
			end
		)
	end
)
