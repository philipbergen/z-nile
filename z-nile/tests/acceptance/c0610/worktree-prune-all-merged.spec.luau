--!strict
-- c0610 AC3 & AC4: zn worktree-prune [--all-merged] (both Luau and native Go) preserves default
-- behavior without flags, prunes merged/closed prep-/capture-/raft- worktrees and clean >7d scratch
-- worktrees with no open PR under --all-merged, and refuses dirty, unpushed, open-PR, fresh,
-- standing, current, and gh-error worktrees (fail closed).
-- c0524: the Luau engine is gone, so the scenario runs once, on the Go zn, and the Luau side is LUAU below: what the
-- Luau ./zn printed and left at the merge base (6cf6759c3) on the same scenario, its fixture path as <REPO>.
local engine = require("@tests/lib/engine")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = fixture.physical(".") :: string
local BASE = `{HERE}/.cache/c0610-prune`

local function writeExec(path: string, body: string)
	local parent = string.match(path, "^(.*)/[^/]+$")
	if parent then
		fs.writeDir(parent)
	end
	fs.writeFile(path, body)
	t.assert(process.exec("chmod", { "+x", path }).ok, `chmod +x {path}`)
end

-- Backdates a worktree's directory and git admin timestamps to 2020-01-01 (>7 days old).
local function backdateWorktree(wtPath: string)
	local gitDir = trim(fixture.git(wtPath, { "rev-parse", "--git-dir" }))
	local absGitDir = if string.sub(gitDir, 1, 1) == "/" then gitDir else `{wtPath}/{gitDir}`
	for _, p in { wtPath, `{absGitDir}/HEAD`, `{absGitDir}/index` } do
		if fs.isDir(p) or fs.isFile(p) then
			t.assert(process.exec("touch", { "-t", "202001010000", p }).ok, `touch -t {p}`)
		end
	end
end

type PruneFixture = {
	repo: string,
	bare: string,
	fakebin: string,
	prsFile: string,
	ghFailFile: string,
}

local function makeFakeGh(fakebin: string, prsFile: string, ghFailFile: string)
	-- Fake gh reading a JSON file of PR objects [{headRefName, headRefOid, state}] and filtering
	-- by --state (open|all) and optional --head <branch>. Exits 1 when ghFailFile exists,
	-- and rejects an empty --head "" (detached worktrees must never query --head "").
	local script = table.concat({
		"#!/usr/bin/env bash",
		`if [[ -f "{ghFailFile}" ]]; then echo "gh api error" >&2; exit 1; fi`,
		'state="open"; head=""; saw_head=0',
		"while [[ $# -gt 0 ]]; do",
		'  case "$1" in',
		'    --state) state="$2"; shift 2 ;;',
		'    --head) saw_head=1; head="$2"; shift 2 ;;',
		"    *) shift ;;",
		"  esac",
		"done",
		'if [[ $saw_head -eq 1 && -z $head ]]; then echo "empty --head" >&2; exit 1; fi',
		"perl -MJSON::PP -e '",
		"  my ($file, $state, $head) = @ARGV;",
		'  open(my $fh, "<", $file) or die $!; local $/; my $arr = decode_json(<$fh>); close $fh;',
		"  my @out = grep {",
		'    ($state eq "all" || lc($_->{state}) eq lc($state)) && ($head eq "" || $_->{headRefName} eq $head)',
		"  } @$arr;",
		'  print encode_json(\\@out), "\\n";',
		`' "{prsFile}" "$state" "$head"`,
		"",
	}, "\n")
	writeExec(`{fakebin}/gh`, script)
end

-- The Luau ./zn's results on the scenario at the merge base (captured once; see the header).
local LUAU = {
	all = {
		code = 0,
		ok = true,
		stderr = "",
		stdout = "kept <REPO>/.worktree/capture-reset-back (active worktree)\nkept <REPO>/.worktree/fresh-scratch (active worktree)\nremoved <REPO>/.worktree/old-scratch (stale scratch >7d)\nkept <REPO>/.worktree/prep-detached-unpushed (unpushed commits)\nkept <REPO>/.worktree/prep-dirty (dirty working tree)\nkept <REPO>/.worktree/prep-fresh (active worktree)\nkept <REPO>/.worktree/prep-open (open PR)\nkept <REPO>/.worktree/prep-synced (active worktree)\nkept <REPO>/.worktree/prep-unpushed (unpushed commits)\nkept <REPO>/.worktree/watch-net (standing worktree)\nkept <REPO>/.worktree/zn-dispatch (standing worktree)\n",
	},
	bad = {
		{
			args = "worktree-prune --bogus",
			code = 1,
			stderr = "usage: worktree-prune [--all-merged]\n",
			stdout = "",
		},
		{
			args = "worktree-prune extra",
			code = 1,
			stderr = "usage: worktree-prune [--all-merged]\n",
			stdout = "",
		},
		{
			args = "worktree-prune --all-merged extra",
			code = 1,
			stderr = "usage: worktree-prune [--all-merged]\n",
			stdout = "",
		},
	},
	branch = {
		["capture-landed"] = "",
		["old-scratch"] = "",
		["prep-merged"] = "",
		["raft-closed"] = "",
	},
	cur = {
		code = 0,
		ok = true,
		stderr = "",
		stdout = "removed <REPO>/.worktree/capture-landed (merged)\nkept <REPO>/.worktree/capture-reset-back (active worktree)\nkept <REPO>/.worktree/fresh-scratch (active worktree)\nremoved <REPO>/.worktree/old-detached (stale scratch >7d)\nskipped <REPO>/.worktree/old-scratch (it is the current directory)\nkept <REPO>/.worktree/prep-detached-unpushed (unpushed commits)\nkept <REPO>/.worktree/prep-dirty (dirty working tree)\nkept <REPO>/.worktree/prep-fresh (active worktree)\nremoved <REPO>/.worktree/prep-merged (merged)\nkept <REPO>/.worktree/prep-open (open PR)\nkept <REPO>/.worktree/prep-synced (active worktree)\nkept <REPO>/.worktree/prep-unpushed (unpushed commits)\nremoved <REPO>/.worktree/raft-closed (closed PR)\nkept <REPO>/.worktree/watch-net (standing worktree)\nkept <REPO>/.worktree/zn-dispatch (standing worktree)\n",
	},
	default = {
		code = 0,
		stderr = "",
		stdout = "kept <REPO>/.worktree/capture-landed (named worktree: remove it when its PR has merged)\nkept <REPO>/.worktree/capture-reset-back (named worktree: remove it when its PR has merged)\nkept <REPO>/.worktree/fresh-scratch (named worktree: remove it when its PR has merged)\nkept <REPO>/.worktree/old-detached (named worktree: remove it when its PR has merged)\nkept <REPO>/.worktree/old-scratch (named worktree: remove it when its PR has merged)\nkept <REPO>/.worktree/prep-detached-unpushed (named worktree: remove it when its PR has merged)\nkept <REPO>/.worktree/prep-dirty (named worktree: remove it when its PR has merged)\nkept <REPO>/.worktree/prep-fresh (named worktree: remove it when its PR has merged)\nkept <REPO>/.worktree/prep-merged (named worktree: remove it when its PR has merged)\nkept <REPO>/.worktree/prep-open (named worktree: remove it when its PR has merged)\nkept <REPO>/.worktree/prep-synced (named worktree: remove it when its PR has merged)\nkept <REPO>/.worktree/prep-unpushed (named worktree: remove it when its PR has merged)\nkept <REPO>/.worktree/raft-closed (named worktree: remove it when its PR has merged)\nkept <REPO>/.worktree/watch-net (named worktree: remove it when its PR has merged)\nkept <REPO>/.worktree/zn-dispatch (named worktree: remove it when its PR has merged)\n",
	},
	fail = {
		code = 0,
		stderr = "",
		stdout = "kept <REPO>/.worktree/capture-landed (could not verify PR state)\nkept <REPO>/.worktree/capture-reset-back (could not verify PR state)\nkept <REPO>/.worktree/fresh-scratch (could not verify PR state)\nkept <REPO>/.worktree/old-detached (could not verify PR state)\nkept <REPO>/.worktree/old-scratch (could not verify PR state)\nkept <REPO>/.worktree/prep-detached-unpushed (could not verify PR state)\nkept <REPO>/.worktree/prep-dirty (dirty working tree)\nkept <REPO>/.worktree/prep-fresh (could not verify PR state)\nkept <REPO>/.worktree/prep-merged (could not verify PR state)\nkept <REPO>/.worktree/prep-open (could not verify PR state)\nkept <REPO>/.worktree/prep-synced (could not verify PR state)\nkept <REPO>/.worktree/prep-unpushed (could not verify PR state)\nkept <REPO>/.worktree/raft-closed (could not verify PR state)\nkept <REPO>/.worktree/watch-net (standing worktree)\nkept <REPO>/.worktree/zn-dispatch (standing worktree)\n",
	},
	protected = {
		["capture-reset-back"] = true,
		["fresh-scratch"] = true,
		["prep-detached-unpushed"] = true,
		["prep-dirty"] = true,
		["prep-fresh"] = true,
		["prep-open"] = true,
		["prep-synced"] = true,
		["prep-unpushed"] = true,
		["watch-net"] = true,
		["zn-dispatch"] = true,
	},
	removed = {
		["capture-landed"] = false,
		["old-detached"] = false,
		["old-scratch"] = false,
		["prep-merged"] = false,
		["raft-closed"] = false,
	},
}

local function seedPruneFixture(label: string): PruneFixture
	local bare = `{BASE}/{label}.git`
	local repo = `{BASE}/{label}`
	local fakebin = `{BASE}/{label}-bin`
	local prsFile = `{BASE}/{label}-prs.json`
	local ghFailFile = `{BASE}/{label}-gh-fail`

	fs.writeDir(bare)
	fs.writeDir(repo)
	fs.writeDir(fakebin)
	t.assert(process.exec("git", { "init", "-q", "--bare", "-b", "main", bare }).ok, "init bare")
	t.assert(process.exec("git", { "init", "-q", "-b", "main", repo }).ok, "init repo")
	fixture.git(repo, { "config", "user.name", "c0610" })
	fixture.git(repo, { "config", "user.email", "c0610@example.invalid" })
	-- Keep only registry/settings/tracker roots tracked so 15 git worktrees check out ~5 tiny files; the copied ./zn
	-- stays gitignored in the repo root only.
	engine.registry(repo)
	engine.roots(repo)
	-- c0524: with no engine copied, the in-repo tracker's counter file is what tells zn this is z-nile's own repository
	-- and not a host tracking its .trackers
	fs.writeFile(`{repo}/.trackers/next`, "issue 10 alpha-bravo-charlie\nraft 10 delta-echo-foxtrot\n")
	if fs.isFile(`{TOP}/z-nile/settings.toml`) then
		t.assert(
			process.exec("cp", { `{TOP}/z-nile/settings.toml`, `{repo}/z-nile/settings.toml` }).ok,
			"cp settings"
		)
	end
	fs.writeFile(
		`{repo}/.gitignore`,
		table.concat({
			".cache/",
			".worktree/",
			"/zn",
			"",
		}, "\n")
	)
	fixture.git(repo, { "add", "-A" })
	fixture.git(repo, { "commit", "-qm", "seed" }, {
		env = { GIT_COMMITTER_DATE = "2020-01-01T00:00:00Z", GIT_AUTHOR_DATE = "2020-01-01T00:00:00Z" },
	})
	t.assert(process.exec("cp", { `{TOP}/zn`, `{repo}/zn` }).ok, "cp zn")
	fixture.git(repo, { "remote", "add", "origin", "https://github.com/example/pickman.git" })
	fixture.git(repo, { "remote", "set-url", "--push", "origin", bare })
	-- Fetch from bare via local push/fetch setup: use local bare for fetch too while keeping github remote check.
	fixture.git(repo, { "remote", "set-url", "origin", bare })
	fixture.git(repo, { "push", "-q", "-u", "origin", "main" })
	makeFakeGh(fakebin, prsFile, ghFailFile)
	fs.writeFile(prsFile, "[]\n")

	return {
		repo = repo,
		bare = bare,
		fakebin = fakebin,
		prsFile = prsFile,
		ghFailFile = ghFailFile,
	}
end

local function runPrune(
	fx: PruneFixture,
	bin: string,
	cwd: string,
	args: { string },
	asGitHub: boolean
): fixture.Result
	if asGitHub then
		fixture.git(fx.repo, { "remote", "set-url", "origin", "https://github.com/example/pickman.git" })
		fixture.git(fx.repo, { "remote", "set-url", "--push", "origin", fx.bare })
	end
	local r = fixture.exec(cwd, bin, args, {
		env = {
			PATH = `{fx.fakebin}:{process.env.PATH or ""}`,
			ZN_LIVE = "off",
			PICKMAN_PUBLISH = "0",
		},
	})
	if asGitHub then
		fixture.git(fx.repo, { "remote", "set-url", "origin", fx.bare })
		fixture.git(fx.repo, { "config", "--unset", "remote.origin.pushurl" })
	end
	return r
end

local function buildGoZn(): string
	local goBin = `{BASE}/zn-go`
	local goTmp = `{BASE}/tmp`
	fs.writeDir(goTmp)
	local build = process.exec("go", { "build", "-o", goBin, "./cmd/zn" }, {
		cwd = `{TOP}/z-nile/go`,
		env = {
			GOCACHE = `{HERE}/.cache/go-build`,
			GOPATH = `{BASE}/gopath`,
			TMPDIR = goTmp,
			GOTMPDIR = goTmp,
			GOFLAGS = "-modcacherw",
			GOTOOLCHAIN = "local",
			GOTELEMETRY = "off",
			ZN_LIVE = "off",
		},
	})
	t.assert(build.ok, `go build ./cmd/zn failed: {build.stderr}{build.stdout}`)
	return goBin
end

local function populateScenario(fx: PruneFixture)
	local seedSha = trim(fixture.git(fx.repo, { "rev-parse", "HEAD" }))
	local prs: { { headRefName: string, headRefOid: string, state: string } } = {}
	local function addWt(name: string, startPoint: string?): string
		local wt = `{fx.repo}/.worktree/{name}`
		fixture.git(fx.repo, { "worktree", "add", "-q", "-b", name, wt, startPoint or "origin/main" })
		return wt
	end

	-- 1. prep-merged: committed, pushed, PR MERGED with matching headRefOid (eligible!)
	local wtMerged = addWt("prep-merged")
	fs.writeFile(`{wtMerged}/merged.txt`, "merged\n")
	fixture.git(wtMerged, { "add", "merged.txt" })
	fixture.git(wtMerged, { "commit", "-qm", "prep merged" })
	local shaMerged = trim(fixture.git(wtMerged, { "rev-parse", "HEAD" }))
	table.insert(prs, { headRefName = "prep-merged", headRefOid = shaMerged, state = "MERGED" })

	-- 2. raft-closed: committed, PR CLOSED with matching headRefOid (eligible!)
	local wtClosed = addWt("raft-closed")
	fs.writeFile(`{wtClosed}/closed.txt`, "closed\n")
	fixture.git(wtClosed, { "add", "closed.txt" })
	fixture.git(wtClosed, { "commit", "-qm", "raft closed" })
	local shaClosed = trim(fixture.git(wtClosed, { "rev-parse", "HEAD" }))
	table.insert(prs, { headRefName = "raft-closed", headRefOid = shaClosed, state = "CLOSED" })

	-- 3. capture-landed: real ./zn land sequence (commit on capture-*, origin/main advances via stub commit,
	-- merge origin/main creating @{1}: merge ..., mint single-parent commit via commit-tree -p origin/main,
	-- push <sha>:main, and reset --hard <sha> creating @{0}: reset: moving to <40-hex-HEAD>) (eligible!)
	local wtCap = addWt("capture-landed")
	fs.writeFile(`{wtCap}/cap.txt`, "captured\n")
	fixture.git(wtCap, { "add", "cap.txt" })
	fixture.git(wtCap, { "commit", "-qm", "tracker: new capture-landed" })
	-- Simulate ./zn new issue publishing a stub commit onto origin/main before ./zn land runs.
	fs.writeFile(`{fx.repo}/stub.txt`, "stub on main\n")
	fixture.git(fx.repo, { "add", "stub.txt" })
	fixture.git(fx.repo, { "commit", "-qm", "tracker: new c9999 stub" })
	fixture.git(fx.repo, { "push", "-q", "origin", "main" })
	fixture.git(fx.repo, { "fetch", "-q", "origin" })
	fixture.git(wtCap, { "merge", "-q", "--no-edit", "origin/main" })
	local capTree = trim(fixture.git(wtCap, { "rev-parse", "HEAD^{tree}" }))
	local mainTip = trim(fixture.git(wtCap, { "rev-parse", "origin/main" }))
	local landedSha = trim(
		fixture.git(
			wtCap,
			{ "commit-tree", capTree, "-p", mainTip, "-m", "tracker: new c9999 capture-landed" }
		)
	)
	fixture.git(wtCap, { "push", "-q", "origin", `{landedSha}:refs/heads/main` })
	fixture.git(wtCap, { "reset", "--hard", "--quiet", landedSha })
	fixture.git(fx.repo, { "fetch", "-q", "origin" })
	fixture.git(fx.repo, { "merge", "-q", "--ff-only", "origin/main" })

	-- 4. old-scratch: clean, ancestor of origin/main, cut at 2020-01-01 seedSha (headCommitterTime + mtime > 7 days old), no open PR (eligible!)
	local wtOld = addWt("old-scratch", seedSha)
	backdateWorktree(wtOld)

	-- 5. prep-dirty: MERGED PR, but has uncommitted file (MUST KEEP!)
	local wtDirty = addWt("prep-dirty")
	fs.writeFile(`{wtDirty}/d.txt`, "dirty-commit\n")
	fixture.git(wtDirty, { "add", "d.txt" })
	fixture.git(wtDirty, { "commit", "-qm", "prep dirty" })
	local shaDirty = trim(fixture.git(wtDirty, { "rev-parse", "HEAD" }))
	table.insert(prs, { headRefName = "prep-dirty", headRefOid = shaDirty, state = "MERGED" })
	fs.writeFile(`{wtDirty}/untracked.txt`, "unsaved work\n")

	-- 6. prep-unpushed: MERGED PR at sha1, then extra local commit sha2 (MUST KEEP!)
	local wtUnpushed = addWt("prep-unpushed")
	fs.writeFile(`{wtUnpushed}/u1.txt`, "v1\n")
	fixture.git(wtUnpushed, { "add", "u1.txt" })
	fixture.git(wtUnpushed, { "commit", "-qm", "v1" })
	local shaU1 = trim(fixture.git(wtUnpushed, { "rev-parse", "HEAD" }))
	table.insert(prs, { headRefName = "prep-unpushed", headRefOid = shaU1, state = "MERGED" })
	fs.writeFile(`{wtUnpushed}/u2.txt`, "v2 local\n")
	fixture.git(wtUnpushed, { "add", "u2.txt" })
	fixture.git(wtUnpushed, { "commit", "-qm", "v2 unpushed" })

	-- 7. prep-open: clean, >7d old, pushed, but PR is OPEN (MUST KEEP!)
	local wtOpen = addWt("prep-open")
	fs.writeFile(`{wtOpen}/open.txt`, "open\n")
	fixture.git(wtOpen, { "add", "open.txt" })
	fixture.git(wtOpen, { "commit", "-qm", "open pr" }, {
		env = { GIT_COMMITTER_DATE = "2020-01-01T00:00:00Z", GIT_AUTHOR_DATE = "2020-01-01T00:00:00Z" },
	})
	fixture.git(wtOpen, { "push", "-q", "-u", "origin", "prep-open" })
	local shaOpen = trim(fixture.git(wtOpen, { "rev-parse", "HEAD" }))
	table.insert(prs, { headRefName = "prep-open", headRefOid = shaOpen, state = "OPEN" })
	backdateWorktree(wtOpen)

	-- 8. prep-fresh: brand new untouched prep worktree cut from origin/main BEFORE an unrelated --no-ff merge lands (MUST KEEP!)
	addWt("prep-fresh")

	-- 9. prep-synced: untouched prep worktree cut from origin/main, then fast-forwarded via merge --ff-only (2 reflog entries, 0 authored commits) (MUST KEEP!)
	local wtSynced = addWt("prep-synced")

	-- 9b. capture-reset-back: draft commit, merge origin/main, then reset --hard back to raw 40-hex origin/main SHA (discarded draft, HEAD is ancestor of @{1}) (MUST KEEP!)
	local wtResetBack = addWt("capture-reset-back")
	fs.writeFile(`{wtResetBack}/draft.txt`, "discarded draft\n")
	fixture.git(wtResetBack, { "add", "draft.txt" })
	fixture.git(wtResetBack, { "commit", "-qm", "draft capture" })

	-- Land an unrelated --no-ff merge commit onto origin/main AFTER cutting prep-fresh, prep-synced, and capture-reset-back.
	-- This proves R9's merge-commit check (M^2+ and not M^1) and landedOnBranch check never falsely prune untouched or reset-back worktrees.
	fixture.git(fx.repo, { "checkout", "-q", "-b", "unrelated-raft", "origin/main" })
	fs.writeFile(`{fx.repo}/unrelated.txt`, "landed via --no-ff\n")
	fixture.git(fx.repo, { "add", "unrelated.txt" })
	fixture.git(fx.repo, { "commit", "-qm", "unrelated raft commit" })
	fixture.git(fx.repo, { "checkout", "-q", "main" })
	fixture.git(fx.repo, { "merge", "-q", "--no-ff", "unrelated-raft", "-m", "R0099: unrelated merge" })
	fixture.git(fx.repo, { "push", "-q", "origin", "main" })
	fixture.git(fx.repo, { "branch", "-D", "unrelated-raft" })
	fixture.git(fx.repo, { "fetch", "-q", "origin" })
	fixture.git(wtSynced, { "merge", "-q", "--ff-only", "origin/main" })
	fixture.git(wtResetBack, { "merge", "-q", "--no-edit", "origin/main" })
	local origMainSha = trim(fixture.git(wtResetBack, { "rev-parse", "origin/main" }))
	fixture.git(wtResetBack, { "reset", "--hard", "--quiet", origMainSha })

	-- 10. fresh-scratch: clean scratch worktree cut today (< 7 days old) (MUST KEEP!)
	addWt("fresh-scratch")

	-- 11. Detached-HEAD worktrees: old-detached (cut at 2020-01-01 seedSha, >7d, ancestor -> eligible) and prep-detached-unpushed (unpushed commit -> MUST KEEP!)
	local wtOldDet = `{fx.repo}/.worktree/old-detached`
	fixture.git(fx.repo, { "worktree", "add", "-q", "--detach", wtOldDet, seedSha })
	backdateWorktree(wtOldDet)
	local wtUnpDet = `{fx.repo}/.worktree/prep-detached-unpushed`
	fixture.git(fx.repo, { "worktree", "add", "-q", "--detach", wtUnpDet, "origin/main" })
	fs.writeFile(`{wtUnpDet}/det.txt`, "detached local commit\n")
	fixture.git(wtUnpDet, { "add", "det.txt" })
	fixture.git(wtUnpDet, { "commit", "-qm", "detached unpushed" })

	-- 12. Standing worktrees watch-net and zn-dispatch, even backdated >7d (MUST KEEP!)
	local wtNet = addWt("watch-net")
	backdateWorktree(wtNet)
	local wtDisp = addWt("zn-dispatch")
	backdateWorktree(wtDisp)

	fs.writeFile(fx.prsFile, serde.encode("json" :: "json", prs))
end

return t.spec("c0610 worktree-prune --all-merged", function(it)
	it(
		"AC3: default worktree-prune keeps named worktrees while --all-merged prunes eligible worktrees, enforces all safety invariants, rejects bad flags, and matches Luau/Go",
		function()
			if fs.isDir(BASE) then
				fs.removeDir(BASE)
			end
			fs.writeDir(BASE)
			local goBin = buildGoZn()

			local fxG = seedPruneFixture("go-ac3")
			populateScenario(fxG)

			-- 1. Reject unknown flags and extra positional args (including after boolean --all-merged) BEFORE removing anything.
			for i, badArgs in
				{
					{ "worktree-prune", "--bogus" },
					{ "worktree-prune", "extra" },
					{ "worktree-prune", "--all-merged", "extra" },
				}
			do
				local badL = LUAU.bad[i]
				t.expect(badL.args).toBe(table.concat(badArgs, " "))
				local badG = runPrune(fxG, goBin, fxG.repo, badArgs, false)
				t.expect(badL.code).toBe(1)
				t.expect(badG.code).toBe(1)
				t.assert(has(badL.stderr, "usage: worktree-prune [--all-merged]"), badL.stderr)
				t.assert(has(badG.stderr, "usage: worktree-prune [--all-merged]"), badG.stderr)
				t.expect(fs.isDir(`{fxG.repo}/.worktree/prep-merged`)).toBe(true)
			end

			-- 2. Default worktree-prune (no --all-merged) keeps all named worktrees.
			local dL = LUAU.default
			local dG = runPrune(fxG, goBin, fxG.repo, { "worktree-prune" }, true)
			t.expect(dL.code).toBe(0)
			t.expect(dG.code).toBe(0)
			t.assert(has(dL.stdout, "kept <REPO>/.worktree/prep-merged "), dL.stdout)
			t.expect(fs.isDir(`{fxG.repo}/.worktree/prep-merged`)).toBe(true)

			-- 3. Fail closed when gh fails on GitHub origin: nothing (including capture-landed and old-scratch) is deleted.
			fs.writeFile(fxG.ghFailFile, "1")
			local failL = LUAU.fail
			local failG = runPrune(fxG, goBin, fxG.repo, { "worktree-prune", "--all-merged" }, true)
			t.expect(failL.code).toBe(0)
			t.expect(failG.code).toBe(0)
			t.assert(has(failL.stdout, "could not verify PR state"), failL.stdout)
			t.assert(has(failG.stdout, "could not verify PR state"), failG.stdout)
			for _, kept in
				{ "prep-merged", "raft-closed", "capture-landed", "old-scratch", "old-detached", "prep-open" }
			do
				t.assert(has(failL.stdout, `kept <REPO>/.worktree/{kept} `), failL.stdout)
				t.expect(fs.isDir(`{fxG.repo}/.worktree/{kept}`)).toBe(true)
			end
			fs.removeFile(fxG.ghFailFile)

			-- 4. Invoking --all-merged from inside an eligible worktree (old-scratch) skips it while removing
			-- the other 4 eligible worktrees (and deleting their branches) with byte-for-byte Luau/Go parity.
			local curL = LUAU.cur
			local curG = runPrune(
				fxG,
				goBin,
				`{fxG.repo}/.worktree/old-scratch`,
				{ "worktree-prune", "--all-merged" },
				true
			)
			t.assert(curL.ok, `luau cur --all-merged failed: {curL.stderr}{curL.stdout}`)
			t.assert(curG.ok, `go cur --all-merged failed: {curG.stderr}{curG.stdout}`)
			t.expect(fs.isDir(`{fxG.repo}/.worktree/old-scratch`)).toBe(true)
			t.assert(has(curL.stdout, "skipped") and has(curL.stdout, "current directory"), curL.stdout)
			t.assert(has(curG.stdout, "skipped") and has(curG.stdout, "current directory"), curG.stdout)

			local function norm(s: string, r: string): string
				local esc = string.gsub(r, "([%(%)%.%%%+%-%*%?%[%]%^%$])", "%%%1")
				return (string.gsub(s, esc, "<REPO>"))
			end
			t.expect(norm(curG.stdout, fxG.repo)).toBe(curL.stdout)
			t.expect(norm(curG.stderr, fxG.repo)).toBe(curL.stderr)

			-- 5. Running --all-merged from the main checkout now removes old-scratch too (and deletes its branch).
			local pL = LUAU.all
			local pG = runPrune(fxG, goBin, fxG.repo, { "worktree-prune", "--all-merged" }, true)
			t.assert(pL.ok, `luau --all-merged failed: {pL.stderr}{pL.stdout}`)
			t.assert(pG.ok, `go --all-merged failed: {pG.stderr}{pG.stdout}`)
			t.expect(norm(pG.stdout, fxG.repo)).toBe(pL.stdout)
			t.expect(norm(pG.stderr, fxG.repo)).toBe(pL.stderr)

			for _, removed in
				{ "prep-merged", "raft-closed", "capture-landed", "old-scratch", "old-detached" }
			do
				t.expect({ form = "luau", wt = removed, exists = LUAU.removed[removed] })
					.toEqual({ form = "luau", wt = removed, exists = false })
				t.expect({ form = "go", wt = removed, exists = fs.isDir(`{fxG.repo}/.worktree/{removed}`) })
					.toEqual({ form = "go", wt = removed, exists = false })
				if removed ~= "old-detached" then
					t.expect(LUAU.branch[removed]).toBe("")
					t.expect(trim(fixture.git(fxG.repo, { "branch", "--list", removed }))).toBe("")
				end
			end

			-- 6. All 10 unsafe/active/standing/detached-unpushed/reset-back worktrees survive --all-merged in both Luau and Go.
			for _, protected in
				{
					"prep-dirty",
					"prep-unpushed",
					"prep-open",
					"prep-fresh",
					"prep-synced",
					"capture-reset-back",
					"fresh-scratch",
					"prep-detached-unpushed",
					"watch-net",
					"zn-dispatch",
				}
			do
				t.expect({
					form = "luau",
					wt = protected,
					exists = LUAU.protected[protected],
				}).toEqual({ form = "luau", wt = protected, exists = true })
				t.expect({
					form = "go",
					wt = protected,
					exists = fs.isDir(`{fxG.repo}/.worktree/{protected}`),
				}).toEqual({ form = "go", wt = protected, exists = true })
			end

			if fs.isDir(BASE) then
				fs.removeDir(BASE)
			end
			t.expect(fs.isDir(BASE)).toBe(false)
		end
	)
end)
