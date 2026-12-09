--!strict
-- c0523 AC2: Go ready, stop (raft, orphan issue, and c0435/c0458 raise-stop), and start
-- pass unit tests and match legacy Luau byte-for-byte via a payload-less native Go zn binary.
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

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	local tmp = `{base}/tmp`
	fs.writeDir(home)
	fs.writeDir(tmp)
	return {
		HOME = home,
		TMPDIR = tmp,
		GOTMPDIR = tmp,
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

local function writeExec(path: string, content: string)
	fs.writeFile(path, content)
	process.exec("chmod", { "+x", path })
end

local function copyTooling(top: string, dst: string)
	process.exec("cp", { `{top}/zn`, `{dst}/zn` })
	fs.writeDir(`{dst}/z-nile`)
	for _, sub in { "engine", "lib", "templates", "roots.luau" } do
		local src = `{top}/z-nile/{sub}`
		if fs.isDir(src) or fs.isFile(src) then
			process.exec("cp", { "-R", src, `{dst}/z-nile/{sub}` })
		end
	end
	if fs.isFile(`{top}/.luaurc`) then
		process.exec("cp", { `{top}/.luaurc`, `{dst}/.luaurc` })
	end
	fs.writeDir(`{dst}/z-nile/skills/zz-execute`)
	fs.writeFile(`{dst}/z-nile/skills/zz-execute/SKILL.md`, "---\nname: zz-execute\ndescription: x\n---\n")
end

local function easyIssue(id: string, title: string, slug: string, raft: string, status: string): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: {title}`,
		`slug: {slug}`,
		`raft: {raft}`,
		"depends_on: []",
		"risk: easy",
		"emergent: false",
		"design: ready",
		"created: 2026-12-06",
		`status: {status}`,
		"---",
		"",
		`# {id}: {title}`,
		"",
		"## Design",
		"### Short note",
		"Problem: x.",
		"Change: y.",
		`Files: \`z-nile/{slug}.txt\``,
		"Test: `tests/meta/architecture.spec.luau`",
		"Risk: low.",
		"",
		"### Touched modules",
		`- \`z-nile/{slug}.txt\``,
		"",
		"## Regression guard",
		"Overrides: none",
		"",
		"## Open to the human",
		"none",
		"",
	}, "\n")
end

local function passCheck(id: string): string
	return table.concat({
		"#!/usr/bin/env bash",
		'HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"',
		'source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"',
		`check "AC1: {id} ok" true`,
		"finish",
		"",
	}, "\n")
end

local function seedFixture(top: string, base: string, label: string): string
	local bare = `{base}/{label}.git`
	local repo = `{base}/{label}`
	fs.writeDir(bare)
	fs.writeDir(repo)
	t.assert(process.exec("git", { "init", "-q", "--bare", "-b", "main", bare }).ok, "git init failed")
	t.assert(process.exec("git", { "init", "-q", "-b", "main", repo }).ok, "git init failed")
	fixture.git(repo, { "config", "user.name", "c0523-rss" })
	fixture.git(repo, { "config", "user.email", "c0523-rss@example.invalid" })
	copyTooling(top, repo)

	fs.writeFile(
		`{repo}/z-nile/projects.toml`,
		'retired = []\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
	)
	fs.writeDir(`{repo}/.trackers`)
	fs.writeFile(`{repo}/.trackers/next`, "issue 20 alpha-bravo-charlie\nraft 10 delta-echo-foxtrot\n")
	for _, d in
		{
			".trackers/z-nile/issues/c0001",
			".trackers/z-nile/issues/c0004",
			".trackers/z-nile/issues/active/c0007",
			".trackers/z-nile/issues/active/c0005",
			".trackers/z-nile/issues/active/c0006",
			".trackers/z-nile/rafts/R0001",
			".trackers/z-nile/rafts/active/R0002",
		}
	do
		fs.writeDir(`{repo}/{d}`)
	end

	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/c0001/c0001.md`,
		easyIssue("c0001", "First chore", "first-chore", "R0001", "prepared-alpha-beta-gamma")
	)
	writeExec(`{repo}/.trackers/z-nile/issues/c0001/check.sh`, passCheck("c0001"))

	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/c0004/c0004.md`,
		easyIssue("c0004", "Easy solo", "easy-solo", "", "prepared-alpha-beta-foxtrot")
	)
	writeExec(`{repo}/.trackers/z-nile/issues/c0004/check.sh`, passCheck("c0004"))

	-- Orphan active issue c0007 (empty raft:) for `stop c0007`.
	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/active/c0007/c0007.md`,
		easyIssue("c0007", "Orphan active", "orphan-active", "", "active-orphan-claim-stamp")
	)
	writeExec(`{repo}/.trackers/z-nile/issues/active/c0007/check.sh`, passCheck("c0007"))

	-- Prepared single raft R0001
	fs.writeFile(
		`{repo}/.trackers/z-nile/rafts/R0001/R0001.md`,
		"---\nid: R0001\ntype: chore\ntitle: First raft\nslug: first-raft\nissues: [c0001]\ndesign: ready\ncreated: 2026-12-06\nstatus: prepared-alpha-beta-delta\nsingle: true\n---\n\n# R0001\n\n## Theme\nTest.\n\n## Order & dependencies\nc0001\n\n## Whole-raft design\nNone.\n\n## Open to the human\nnone\n"
	)
	writeExec(
		`{repo}/.trackers/z-nile/rafts/R0001/check.sh`,
		'#!/usr/bin/env bash\nHERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"\nsource "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\ncheck "RC0: member" bash "$ZN_ROOT/.trackers/z-nile/issues/c0001/check.sh"\nfinish\n'
	)

	-- Active 2-member raft R0002 (c0005, c0006) sharing claim stamp for raise-stop testing.
	local claim2 = "active-raise-stop-test"
	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/active/c0005/c0005.md`,
		easyIssue("c0005", "Unraised sibling", "unraised-sibling", "R0002", claim2)
	)
	writeExec(`{repo}/.trackers/z-nile/issues/active/c0005/check.sh`, passCheck("c0005"))
	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/active/c0006/c0006.md`,
		easyIssue("c0006", "Raised sibling", "raised-sibling", "R0002", claim2)
	)
	writeExec(`{repo}/.trackers/z-nile/issues/active/c0006/check.sh`, passCheck("c0006"))
	fs.writeFile(
		`{repo}/.trackers/z-nile/rafts/active/R0002/R0002.md`,
		`---\nid: R0002\ntype: chore\ntitle: Two member raft\nslug: two-member-raft\nissues: [c0005, c0006]\ndesign: ready\ncreated: 2026-12-06\nstatus: {claim2}\n---\n\n# R0002\n\n## Theme\nTwo members.\n\n## Order & dependencies\n1. c0005\n2. c0006\n\n## Whole-raft design\nNone.\n\n## Open to the human\nnone\n`
	)
	writeExec(`{repo}/.trackers/z-nile/rafts/active/R0002/check.sh`, passCheck("R0002"))

	fs.writeFile(`{repo}/.gitignore`, ".cache/\n.worktree/\n.trackers/**/prompt.md\n")
	fixture.git(repo, { "add", "-A" })
	fixture.git(repo, { "commit", "-qm", "seed" })
	fixture.git(repo, { "remote", "add", "origin", bare })
	fixture.git(repo, { "push", "-q", "-u", "origin", "main" })

	-- Push layer R0002/1/c0005 carrying a final-review-001.md that raises c0006 to risky.
	fixture.git(repo, { "branch", "R0002/1/c0005", "main" })
	local wt2 = `{base}/{label}-wt2`
	fixture.git(repo, { "worktree", "add", "--quiet", wt2, "R0002/1/c0005" })
	fs.writeFile(
		`{wt2}/.trackers/z-nile/rafts/active/R0002/final-review-001.md`,
		"# Final review 001\n\nLevel: c0006 risky\n\n## Verdict\n\nVerdict: changes\n"
	)
	fixture.git(wt2, { "add", "-A" })
	fixture.git(wt2, { "commit", "-qm", "c0005: Unraised sibling" })
	fixture.git(wt2, { "push", "-q", "-u", "origin", "R0002/1/c0005" })
	fixture.git(repo, { "worktree", "remove", "--force", wt2 })
	return repo
end

local function normPaths(s: string, root: string): string
	local escaped = string.gsub(root, "([%(%)%.%%%+%-%*%?%[%]%^%$])", "%%%1")
	return (string.gsub(s, escaped, "<REPO>"))
end

local function freshDir(rel: string): string
	if fs.isDir(rel) then
		fs.removeDir(rel)
	end
	fs.writeDir(rel)
	return fixture.physical(rel) or error(`missing dir {rel}`)
end

return t.spec("c0523 ready-stop-start", function(it)
	it(
		"Go ready, stop, and start pass unit tests and match legacy Luau byte-for-byte via payload-less native Go zn",
		function()
			local top = checkout()
			local goDir = `{top}/z-nile/go`
			local base = freshDir(".cache/c0523-rss")
			local env = goEnv(base)

			local unitRes = process.exec(
				"go",
				{ "test", "-count=1", "./internal/cmd/ready", "./internal/cmd/stop", "./internal/cmd/start" },
				{ cwd = goDir, env = env }
			)
			t.assert(unitRes.ok, `go test Wave C group 2 failed:\n{unitRes.stdout}\n{unitRes.stderr}`)

			local goBin = `{base}/zn-go`
			local buildRes = process.exec(
				"go",
				{ "build", "-o", goBin, "./cmd/zn" },
				{ cwd = goDir, env = env }
			)
			t.assert(buildRes.ok, `go build ./cmd/zn failed:\n{buildRes.stdout}\n{buildRes.stderr}`)

			local repoL = seedFixture(top, base, "luau")
			local repoG = seedFixture(top, base, "go")

			local steps: { { args: { string } } } = {
				{ args = { "ready" } },
				{ args = { "ready", "R0001", "--bogus", "1" } },
				{ args = { "ready", "R0001" } },
				{ args = { "ready", "R0001" } },
				{ args = { "ready", "c0004" } },
				{ args = { "stop" } },
				{ args = { "stop", "c0007" } },
				{ args = { "stop", "R0002" } },
				{ args = { "stop", "R0001" } },
				{ args = { "ready", "R0001" } },
			}
			for _, s in steps do
				local rL = fixture.exec(repoL, "./zn", s.args, { env = { ZN_LIVE = "off" } })
				local rG = fixture.exec(repoG, goBin, s.args, { env = { ZN_LIVE = "off" } })
				t.expect(rG.code).toBe(rL.code)
				t.expect(normPaths(rG.stdout, repoG)).toBe(normPaths(rL.stdout, repoL))
				t.expect(normPaths(rG.stderr, repoG)).toBe(normPaths(rL.stderr, repoL))
			end

			-- Verify raise-stop outcomes on R0002, c0005, c0006 and orphan stop on c0007.
			t.assert(fs.isDir(`{repoG}/.trackers/z-nile/issues/c0007`), "orphan c0007 not moved to backlog")
			local c6Doc = fs.readFile(`{repoG}/.trackers/z-nile/issues/c0006/c0006.md`)
			t.assert(string.find(c6Doc, "risk: risky", 1, true) ~= nil, c6Doc)
			t.assert(string.find(c6Doc, "design: draft", 1, true) ~= nil, c6Doc)
			local r2Doc = fs.readFile(`{repoG}/.trackers/z-nile/rafts/R0002/R0002.md`)
			t.assert(string.find(r2Doc, "issues: []", 1, true) ~= nil, r2Doc)

			-- Verify rewritten check.sh and prompt.md match byte-for-byte.
			t.expect(fs.readFile(`{repoG}/.trackers/z-nile/rafts/active/R0001/check.sh`))
				.toBe(fs.readFile(`{repoL}/.trackers/z-nile/rafts/active/R0001/check.sh`))
			t.expect(fs.readFile(`{repoG}/.trackers/z-nile/rafts/active/R0001/prompt.md`))
				.toBe(fs.readFile(`{repoL}/.trackers/z-nile/rafts/active/R0001/prompt.md`))

			-- Verify start in raft worktree matches byte-for-byte via fixture.exec.
			local wtL = trim(
				fixture.exec(repoL, "./zn", { "worktree", "R0001" }, { env = { ZN_LIVE = "off" } }).stdout
			)
			local wtG = trim(
				fixture.exec(repoG, goBin, { "worktree", "R0001" }, { env = { ZN_LIVE = "off" } }).stdout
			)
			for _, args in { { "start" }, { "start", "c0001" }, { "start", "R0001" } } do
				local rL = fixture.exec(wtL, "./zn", args, { env = { ZN_LIVE = "off" } })
				local rG = fixture.exec(wtG, goBin, args, { env = { ZN_LIVE = "off" } })
				t.expect(rG.code).toBe(rL.code)
				t.expect(normPaths(rG.stdout, repoG)).toBe(normPaths(rL.stdout, repoL))
				t.expect(normPaths(rG.stderr, repoG)).toBe(normPaths(rL.stderr, repoL))
			end
		end
	)
end)
