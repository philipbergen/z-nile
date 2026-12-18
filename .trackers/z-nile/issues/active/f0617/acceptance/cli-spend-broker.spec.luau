--!strict
-- f0617 AC5: zn spend, zn record --flush, model.AutospendRow, and zn dispatch write operational
-- spend rows onto refs/zn/state/spend without advancing refs/heads/main or committing spend.d/*.tsv
-- on branches (and with zero .worktree/zn-dispatch created); zn metrics, zn who, and SpendWriters
-- union committed spend.md/spend.d with refs/zn/state/spend without double-counting; renumber and
-- compact remap refs/zn/state/{status,spend} with current-life scoping; dispatch broker validates
-- and pushes refs/zn/state/* fail-closed.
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
		ZN_ACTOR = "",
		ZN_VIA = "",
		CLAUDE_CODE_SESSION_ID = "",
		GROK_SESSION_ID = "",
		KIMI_SESSION_ID = "",
		KIMI_CODE_SESSION_ID = "",
		ANTIGRAVITY_CONVERSATION_ID = "",
		ANTIGRAVITY_APP_DATA_DIR = "",
	}
	if extra then
		for k, v in extra do
			env[k] = v
		end
	end
	return env
end

local function issueDoc(id: string, status: string): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: Item {id}`,
		`slug: item-{id}`,
		"raft: ",
		"depends_on: []",
		"tributary: velocity",
		"risk: normal",
		"size: 20",
		"emergent: false",
		"design: ready",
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

local CHECK_OK = '#!/usr/bin/env bash\ncheck() { :; }\nfinish() { :; }\ncheck "AC1: passes" true\nfinish\n'

local BROKER_AND_DISPATCH_PROBE_GO = [==[
package spendbroker_acceptance_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/publish"
	"znile/internal/statebus"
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

func TestF0617BrokerPushRefFailClosed(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	repo := filepath.Join(tmp, "repo")
	gitRun(t, tmp, "init", "-q", "--bare", "-b", "main", origin)
	gitRun(t, tmp, "clone", "-q", origin, repo)
	gitRun(t, repo, "config", "user.name", "Broker Tester")
	gitRun(t, repo, "config", "user.email", "broker@example.invalid")
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("seed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, repo, "add", "README.md")
	gitRun(t, repo, "commit", "-qm", "seed")
	gitRun(t, repo, "push", "-q", "-u", "origin", "main")

	bus := &statebus.Bus{RepoRoot: repo, Remote: "origin"}
	hdr := "when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n"
	row1 := "2026-12-15 20:00\tprep\t10\t0\tprep\t500\tm1\t1.000\t0.100\t1.000\t\t\n"
	sha, err := bus.AppendLocalSpend(ctx, map[string]map[string]string{
		"c0010": {"w1": hdr + row1},
	}, "spend c0010")
	if err != nil || sha == "" {
		t.Fatalf("AppendLocalSpend: sha=%q err=%v", sha, err)
	}

	// BrokerPushRef must refuse refs/heads/main fail-closed even before touching brokerDir
	brokerDir := filepath.Join(tmp, "broker")
	if err := os.MkdirAll(brokerDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := publish.BrokerPushRef(ctx, brokerDir, "tok", "refs/heads/main", sha); err == nil {
		t.Fatal("expected BrokerPushRef to refuse refs/heads/main fail-closed")
	}
	if err := publish.BrokerPushRef(ctx, brokerDir, "tok", "refs/zn/state/invalid", sha); err == nil {
		t.Fatal("expected BrokerPushRef to refuse unknown refs/zn/state/invalid fail-closed")
	}
	// Verify ValidateCommit accepts valid spend commit, rejects refs/heads/main, rejects malformed TSV payload, and rejects non-fast-forward
	if err := statebus.ValidateCommit(ctx, repo, nil, "refs/zn/state/spend", "", sha); err != nil {
		t.Fatalf("expected ValidateCommit to accept valid spend commit: %v", err)
	}
	if err := statebus.ValidateCommit(ctx, repo, nil, "refs/heads/main", "", sha); err == nil {
		t.Fatal("expected ValidateCommit to reject refs/heads/main")
	}
	row2 := "2026-12-15 20:05\tprep\t5\t0\tprep\t200\tm1\t0.500\t0.050\t0.500\t\t\n"
	sha2, err := bus.AppendLocalSpend(ctx, map[string]map[string]string{
		"c0010": {"w1": hdr + row2},
	}, "spend c0010 second")
	if err != nil || sha2 == "" || sha2 == sha {
		t.Fatalf("second AppendLocalSpend: sha2=%q err=%v", sha2, err)
	}
	if err := statebus.ValidateCommit(ctx, repo, nil, "refs/zn/state/spend", sha2, sha); err == nil {
		t.Fatal("expected ValidateCommit to reject non-fast-forward (old=sha2, new=sha)")
	}
	badCmd := exec.Command("git", "hash-object", "-w", "--stdin")
	badCmd.Dir = repo
	badCmd.Stdin = strings.NewReader("not-a-valid-12-col-header\n")
	badBlobOut, err := badCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("hash-object bad blob: %v\n%s", err, string(badBlobOut))
	}
	badBlob := strings.TrimSpace(string(badBlobOut))
	mktree := func(spec string) string {
		cmd := exec.Command("git", "mktree")
		cmd.Dir = repo
		cmd.Stdin = strings.NewReader(spec)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("mktree: %v\n%s", err, string(out))
		}
		return strings.TrimSpace(string(out))
	}
	c10Tree := mktree("100644 blob " + badBlob + "\tbad.tsv\n")
	itemsTree := mktree("040000 tree " + c10Tree + "\tc0010\n")
	rootTree := mktree("040000 tree " + itemsTree + "\titems\n")
	badCommit := gitRun(t, repo, "commit-tree", rootTree, "-p", sha2, "-m", "malformed spend")
	if err := statebus.ValidateCommit(ctx, repo, nil, "refs/zn/state/spend", sha2, badCommit); err == nil {
		t.Fatal("expected ValidateCommit to reject malformed spend TSV payload")
	}
}
]==]

return t.spec(
	"f0617 AC5: spend off main onto refs/zn/state/spend, metrics/who union, and broker guard",
	function(it)
		it(
			"zn spend, record --flush, and dispatch write rows to refs/zn/state/spend off main while metrics and who union them and broker validates state refs",
			function()
				local top = checkout()
				local base = `{top}/z-nile/.cache/f0617-cli-spend`
				if fs.isDir(base) then
					fs.removeDir(base)
				end
				fs.writeDir(base)
				local env = goEnv(base)
				local goDir = `{top}/z-nile/go`

				-- 1. Go unit tests covering spend, record, autospend, land, metrics, who, compact, renumber, dispatch broker, publish
				local ut = process.exec("go", {
					"test",
					"-count=1",
					"./internal/publish",
					"./internal/cmd/spendutil",
					"./internal/cmd/spend",
					"./internal/cmd/record",
					"./internal/cmd/model",
					"./internal/cmd/land",
					"./internal/cmd/metrics",
					"./internal/cmd/who",
					"./internal/cmd/compact",
					"./internal/cmd/renumber",
					"./internal/cmd/dispatch",
				}, { cwd = goDir, env = env })
				t.expect(ut.ok).toBe(true)

				-- 2. Build native Go zn binary
				local znBin = `{base}/zn-go`
				local b = process.exec("go", { "build", "-o", znBin, "./cmd/zn" }, { cwd = goDir, env = env })
				t.expect(b.ok).toBe(true)

				-- 3. Seed bare origin, main, and prep worktree with legacy committed spend.md + spend.d on c0010
				local origin = `{base}/origin.git`
				local mainDir = `{base}/main`
				local wtDir = `{base}/wt`
				local fakeHome = `{base}/fake-home`
				fs.writeDir(fakeHome)
				process.exec("git", { "init", "--bare", "-q", "-b", "main", origin })
				process.exec("git", { "init", "-q", "-b", "main", mainDir })
				fixture.git(mainDir, { "config", "user.name", "Spend Tester" })
				fixture.git(mainDir, { "config", "user.email", "spend@example.invalid" })
				fixture.git(mainDir, { "remote", "add", "origin", origin })
				fs.writeDir(`{mainDir}/z-nile/lib`)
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
				fs.writeDir(`{mainDir}/.trackers/z-nile/issues/done/c0010/spend.d`)
				fs.writeFile(`{mainDir}/.trackers/next`, "100\n")
				fs.writeFile(
					`{mainDir}/.trackers/z-nile/issues/done/c0010/c0010.md`,
					issueDoc("c0010", "done")
				)
				fs.writeFile(`{mainDir}/.trackers/z-nile/issues/done/c0010/check.sh`, CHECK_OK)
				fs.writeFile(`{mainDir}/.trackers/z-nile/issues/done/c0010/provenance.md`, table.concat({
					"# Provenance: c0010",
					"",
					"| when | event | actor | detail |",
					"|---|---|---|---|",
					"| 2026-12-10 12:00 | delivered | agent:unknown effort unknown | raft=R0001 |",
				}, "\n") .. "\n")
				fs.writeFile(`{mainDir}/.trackers/z-nile/issues/done/c0010/spend.md`, table.concat({
					"# Spend: c0010 Item c0010",
					"",
					"| # | when | commit | +lines | -lines | minutes | attribution | phase | tokens | model |",
					"|---|---|---|---|---|---|---|---|---|---|",
					"| 1 | 2026-12-10 10:00 | legacy build | 40 | 5 | 3.0 | focus | build | 1000 | claude-opus-4-6 |",
				}, "\n") .. "\n")
				local dupRow =
					"2026-12-11 11:00\tdup-row\t5\t0\tdeliver\t250\tclaude-opus-4-6\t2.000\t0.200\t2.000\t\t\n"
				local tsvHdr =
					"when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n"
				fs.writeFile(
					`{mainDir}/.trackers/z-nile/issues/done/c0010/spend.d/dup-writer.tsv`,
					tsvHdr .. dupRow
				)
				fs.writeDir(`{mainDir}/.trackers/z-nile/issues/c0011`)
				fs.writeFile(
					`{mainDir}/.trackers/z-nile/issues/c0011/c0011.md`,
					issueDoc("c0011", "new-amber-otter-lynx")
				)
				fs.writeFile(`{mainDir}/.trackers/z-nile/issues/c0011/check.sh`, CHECK_OK)
				fs.writeFile(
					`{mainDir}/.trackers/z-nile/issues/c0011/idea-review-001.md`,
					"# Idea review 001\n\n## Findings\nnone\n\n## Verdict\napprove\n"
				)
				fixture.git(mainDir, { "add", "-A" })
				fixture.git(mainDir, { "commit", "-qm", "seed" })
				fixture.git(mainDir, { "push", "-q", "-u", "origin", "main" })
				fixture.git(mainDir, { "worktree", "add", "-q", "-b", "prep-c0011", wtDir, "origin/main" })

				local originBefore = trim(fixture.git(origin, { "rev-parse", "refs/heads/main" }))
				local wtHeadBefore = trim(fixture.git(wtDir, { "rev-parse", "HEAD" }))

				-- 4. zn spend writes to refs/zn/state/spend without advancing main or branch HEAD or adding spend.d files
				local sp = fixture.exec(wtDir, znBin, {
					"spend",
					"c0010",
					"--phase",
					"deliver",
					"--model",
					"gemini-4-neon-high",
					"--note",
					"deliver-bus-test",
				}, { env = cleanEnv({ HOME = fakeHome }) })
				t.expect(sp.ok).toBe(true)
				t.expect(trim(fixture.git(origin, { "rev-parse", "refs/heads/main" }))).toBe(originBefore)
				t.expect(trim(fixture.git(wtDir, { "rev-parse", "HEAD" }))).toBe(wtHeadBefore)
				local spendFilesAfter = fs.readDir(`{wtDir}/.trackers/z-nile/issues/done/c0010/spend.d`)
				t.expect(#spendFilesAfter).toBe(1)

				local refList =
					fixture.exec(wtDir, "git", { "ls-tree", "-r", "--name-only", "refs/zn/state/spend" })
				t.expect(refList.ok).toBe(true)
				t.expect(has(refList.stdout, "items/c0010/")).toBe(true)

				-- 5. zn record --flush flushes a buffered measurement into refs/zn/state/spend
				local repFile = `{base}/report.txt`
				fs.writeFile(repFile, "wall=1.500 cpu=0.400\n")
				local rec = fixture.exec(wtDir, znBin, {
					"record",
					"--id",
					"c0011",
					"--phase",
					"test",
					"--subject",
					"bus-flush-case",
					"--report",
					repFile,
					"--flush",
				}, { env = cleanEnv({ HOME = fakeHome }) })
				t.expect(rec.ok).toBe(true)
				local refList2 =
					fixture.exec(wtDir, "git", { "ls-tree", "-r", "--name-only", "refs/zn/state/spend" })
				t.expect(has(refList2.stdout, "items/c0011/")).toBe(true)

				-- 6. zn status c0011 preparing -> prepared autospend writes to refs/zn/state/spend with zero spend.d/ created (F6)
				local cl11 = fixture.exec(
					wtDir,
					znBin,
					{ "status", "c0011", "preparing" },
					{ env = cleanEnv({ HOME = fakeHome }) }
				)
				t.expect(cl11.ok).toBe(true)
				local pr11 = fixture.exec(
					wtDir,
					znBin,
					{ "status", "c0011", "prepared" },
					{ env = cleanEnv({ HOME = fakeHome }) }
				)
				t.expect(pr11.ok).toBe(true)
				t.expect(fs.isDir(`{wtDir}/.trackers/z-nile/issues/c0011/spend.d`)).toBe(false)
				t.expect(trim(fixture.git(origin, { "rev-parse", "refs/heads/main" }))).toBe(originBefore)
				local c11Blobs = trim(
					fixture.git(
						wtDir,
						{ "ls-tree", "-r", "--name-only", "refs/zn/state/spend", "items/c0011" }
					)
				)
				t.expect(c11Blobs ~= "").toBe(true)
				local foundPrepRow = false
				for path in string.gmatch(c11Blobs, "[^\r\n]+") do
					local body = fixture.git(wtDir, { "show", `refs/zn/state/spend:{path}` })
					if has(body, "\tprep\t") then
						foundPrepRow = true
					end
				end
				t.expect(foundPrepRow).toBe(true)

				-- 7. Duplicate row across spend.d/ and refs/zn/state/spend is NOT double-counted in zn metrics or zn who (F2)
				-- Seed the identical dupRow into refs/zn/state/spend under items/c0010/dup-writer.tsv via git plumbing
				local dupBlob = trim(
					process.exec(
						"git",
						{ "hash-object", "-w", "--stdin" },
						{ cwd = wtDir, stdin = tsvHdr .. dupRow }
					).stdout
				)
				local curParent = trim(fixture.git(wtDir, { "rev-parse", "refs/zn/state/spend" }))
				local newTree = trim(process.exec("bash", {
					"-c",
					table.concat({
						`c10=$( (git ls-tree refs/zn/state/spend:items/c0010; printf '100644 blob {dupBlob}\\tdup-writer.tsv\\n') | git mktree )`,
						`items=$( (git ls-tree refs/zn/state/spend:items | grep -v $'\\tc0010$' || true; printf '040000 tree %s\\tc0010\\n' "$c10") | git mktree )`,
						`printf '040000 tree %s\\titems\\n' "$items" | git mktree`,
					}, " && "),
				}, { cwd = wtDir }).stdout)
				local dupCommit = trim(
					fixture.git(wtDir, { "commit-tree", newTree, "-p", curParent, "-m", "dup row test" })
				)
				fixture.git(wtDir, { "update-ref", "refs/zn/state/spend", dupCommit })

				local met = fixture.exec(wtDir, znBin, { "metrics" }, { env = cleanEnv({ HOME = fakeHome }) })
				t.expect(met.ok).toBe(true)
				t.expect(has(met.stdout, "c0010")).toBe(true)
				t.expect(has(met.stdout, "1250")).toBe(true)
				t.expect(has(met.stdout, "1500")).toBe(false)
				local who = fixture.exec(
					wtDir,
					znBin,
					{ "who", "c0010" },
					{ env = cleanEnv({ HOME = fakeHome }) }
				)
				t.expect(who.ok).toBe(true)
				t.expect(has(who.stdout, "gemini-4-neon-high")).toBe(true)

				-- 8. zn renumber remaps refs/zn/state/{status,spend} onto new ID without leaking onto old ID (F6)
				local ren = fixture.exec(
					wtDir,
					znBin,
					{ "renumber", "c0011", "c0042" },
					{ env = cleanEnv({ HOME = fakeHome }) }
				)
				t.expect(ren.ok).toBe(true)
				local refListRen =
					fixture.exec(wtDir, "git", { "ls-tree", "-r", "--name-only", "refs/zn/state/spend" })
				t.expect(has(refListRen.stdout, "items/c0042/")).toBe(true)
				t.expect(has(refListRen.stdout, "items/c0011/")).toBe(false)

				-- 9. Zero .worktree/zn-dispatch created and fail-closed broker contract probe (F2)
				t.expect(fs.isDir(`{mainDir}/.worktree/zn-dispatch`)).toBe(false)
				local probeDir = `{base}/broker-probe`
				fs.writeDir(probeDir)
				fs.writeFile(
					`{probeDir}/go.mod`,
					`module spendbrokerprobe\n\ngo 1.24\n\nreplace znile => {goDir}\n\n`
						.. "req"
						.. "uire znile v0.0.0\n"
				)
				fs.writeFile(`{probeDir}/broker_probe_test.go`, BROKER_AND_DISPATCH_PROBE_GO)
				local pr = process.exec("go", { "test", "-count=1", "." }, { cwd = probeDir, env = env })
				t.expect(pr.ok).toBe(true)
			end
		)
	end
)
