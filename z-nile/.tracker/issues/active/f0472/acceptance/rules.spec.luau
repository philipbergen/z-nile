--!strict
-- f0472 AC3: excludes direct and transitive dependents of a raised ticket, supports partial salvage with new tickets
-- (and resumes after a blocking non-salvageable layer is finished), accepts an already-started empty layer, and refuses
-- an unfinished layer with real worker commits.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local seal = require("@tests/lib/seal")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local PREPARED = "prepared-quiet-copper-falcon"
local FAST_PROJECTS = table.concat({
	'retired = ["tracker"]',
	"",
	"[[project]]",
	'name = "pickman"',
	'root = "pickman/.tracker"',
	"",
	"[[project]]",
	'name = "z-nile"',
	'root = "z-nile/.tracker"',
	"",
}, "\n")

local function has(text: string?, needle: string): boolean
	return text ~= nil and string.find(text, needle, 1, true) ~= nil
end

local function write(dir: string, path: string, text: string)
	local parent = string.match(path, "^(.*)/[^/]+$")
	if parent then
		fs.writeDir(`{dir}/{parent}`)
	end
	fs.writeFile(`{dir}/{path}`, text)
end

local function git(dir: string, args: { string }): string
	return fixture.git(dir, args)
end

local function ticketDoc(id: string, raft: string, deps: string): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: {id} module`,
		`slug: {id}`,
		`raft: {raft}`,
		`depends_on: [{deps}]`,
		"emergent: false",
		"design: ready",
		"risk: normal",
		"size: 100",
		"created: 2026-11-28",
		`status: {PREPARED}`,
		"---",
		"",
		`# {id}: module`,
		"",
		"## Problem",
		`{id} module is missing.`,
		"",
		"## Solution",
		`Add pickman/src/{id}.luau.`,
		"",
		"## Design",
		`Export "{id}" from pickman/src/{id}.luau.`,
		"",
		"## Regression guard",
		"Overrides: none",
		"",
		"## Acceptance criteria",
		`- AC1: {id} module exists`,
		"",
	}, "\n")
end

local function issueCheck(id: string): string
	return 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\n'
		.. `check "AC1: {id} module exists" grep -qF 'return "{id}-impl"' "$ZN_ROOT/pickman/src/{id}.luau"\n`
		.. "finish\n"
end

local function raftDoc(id: string, issues: { string }): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: raft {id}`,
		`slug: raft-{id}`,
		"single: false",
		`issues: [{table.concat(issues, ", ")}]`,
		"design: ready",
		"created: 2026-11-28",
		`status: {PREPARED}`,
		"---",
		"",
		`# {id}: raft {id}`,
		"",
		"## Order & dependencies",
		table.concat(issues, "\n"),
		"",
	}, "\n")
end

local RAFT_CHECK = 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\n'
	.. 'check "RC0: ok" true\nfinish\n'

local function makeRunner(
	f: trackerfix.Fixture,
	dir: string,
	env: { [string]: string }
): (({ string }) -> fixture.Result, ({ string }) -> string)
	local fast = { PATH = env.PATH }
	local function zn(args: { string }): fixture.Result
		local gated = args[1] == "finish" or args[1] == "salvage"
		return trackerfix.tr(f, dir, args, if gated then env else fast)
	end
	local function ok(args: { string }): string
		local r = zn(args)
		if not r.ok then
			error(`./zn {table.concat(args, " ")} failed ({r.code}): {r.stderr}{r.stdout}`, 2)
		end
		return (string.gsub(r.stdout, "%s+$", ""))
	end
	return zn, ok
end

-- One shared fixture with stopped 5-ticket raft R0050:
--   c0010, c0016 (independent, unraised)
--   c0011 (raised to risky)
--   c0012 (depends_on: [c0011], direct dependent)
--   c0013 (depends_on: [c0012], transitive dependent)
-- Plus standalone backlog tickets c0014, c0015 (not in R0050).
local function setupStopped(name: string): (trackerfix.Fixture, { [string]: string })
	local seed: { [string]: string } = {
		[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
		["z-nile/projects.toml"] = FAST_PROJECTS,
		["pickman/.tracker/architecture.md"] = fs.readFile(`{TOP}/pickman/.tracker/architecture.md`),
	}
	local f = trackerfix.new(name, seed)
	local specs = {
		{ id = "c0010", raft = "R0050", deps = "" },
		{ id = "c0016", raft = "R0050", deps = "" },
		{ id = "c0011", raft = "R0050", deps = "" },
		{ id = "c0012", raft = "R0050", deps = "c0011" },
		{ id = "c0013", raft = "R0050", deps = "c0012" },
		{ id = "c0014", raft = "", deps = "" },
		{ id = "c0015", raft = "", deps = "" },
	}
	for _, s in specs do
		write(f.main, `pickman/.tracker/issues/{s.id}/{s.id}.md`, ticketDoc(s.id, s.raft, s.deps))
		write(f.main, `pickman/.tracker/issues/{s.id}/check.sh`, issueCheck(s.id))
		write(f.main, `pickman/.tracker/issues/{s.id}/acceptance/.gitkeep`, "")
	end
	write(
		f.main,
		"pickman/.tracker/rafts/R0050/R0050.md",
		raftDoc("R0050", { "c0010", "c0016", "c0011", "c0012", "c0013" })
	)
	write(f.main, "pickman/.tracker/rafts/R0050/check.sh", RAFT_CHECK)
	seal.stamp(f.main, name)
	git(f.main, { "add", "-A" })
	git(f.main, { "commit", "-qm", "seed R0050" })
	git(f.main, { "push", "-q", "origin", "HEAD:main" })

	local env = { PATH = process.env.PATH or "", PICKMAN_DONE_GATE = "1" }
	local _, mainOk = makeRunner(f, f.main, env)
	mainOk({ "ready", "R0050" })
	local wt50 = mainOk({ "worktree", "R0050" })
	local _, ok50 = makeRunner(f, wt50, env)
	for _, id in { "c0010", "c0016", "c0011", "c0012", "c0013" } do
		ok50({ "start", "R0050" })
		write(wt50, `pickman/src/{id}.luau`, `--!strict\nreturn "{id}-impl"\n`)
		git(wt50, { "add", "-A" })
		git(wt50, { "commit", "-qm", `{id} impl` })
		ok50({ "finish", id })
	end
	write(
		wt50,
		"pickman/.tracker/rafts/active/R0050/final-review-001.md",
		"# Review 1: R0050 (final mode)\n\nVerdict: changes\nLevel: c0011 risky\n"
	)
	git(wt50, { "add", "-A" })
	git(wt50, { "commit", "-qm", "final review" })
	git(wt50, { "push", "-q" })
	mainOk({ "stop", "R0050" })
	return f, env
end

local function makeAndReadyRaft(
	f: trackerfix.Fixture,
	env: { [string]: string },
	raftId: string,
	issues: { string },
	markDone: { string }?
): string
	local _, mainOk = makeRunner(f, f.main, env)
	local wt = mainOk({ "worktree", `raft-{string.lower(raftId)}` })
	if markDone then
		for _, id in markDone do
			git(wt, {
				"mv",
				`pickman/.tracker/issues/{id}`,
				`pickman/.tracker/issues/done/{id}`,
			})
		end
	end
	write(wt, `pickman/.tracker/rafts/{raftId}/{raftId}.md`, raftDoc(raftId, issues))
	write(wt, `pickman/.tracker/rafts/{raftId}/check.sh`, RAFT_CHECK)
	for _, id in issues do
		local p = `{wt}/pickman/.tracker/issues/{id}/{id}.md`
		fs.writeFile(p, (string.gsub(fs.readFile(p), "\nraft:[^\n]*\n", `\nraft: {raftId}\n`, 1)))
	end
	git(wt, { "add", "-A" })
	git(wt, { "commit", "-qm", `tracker: raft {raftId}` })
	git(wt, { "push", "-q", "origin", "HEAD:main" })
	mainOk({ "sync" })
	mainOk({ "ready", raftId })
	return mainOk({ "worktree", raftId })
end

return t.spec("f0472 salvage eligibility and partial rules", function(it)
	local sharedF: trackerfix.Fixture? = nil
	local sharedEnv: { [string]: string } = {}

	it("sets up the stopped R0050 fixture", function()
		sharedF, sharedEnv = setupStopped("f0472-rules-shared")
	end)

	it(
		"AC3a: refuses direct and transitive dependents of a raised ticket even after raised ticket lands",
		function()
			local f = sharedF :: trackerfix.Fixture
			local wt51 = makeAndReadyRaft(f, sharedEnv, "R0051", { "c0012", "c0013" }, { "c0011" })
			local zn51 = makeRunner(f, wt51, sharedEnv)
			local r = zn51({ "salvage", "R0051", "--from", "R0050" })
			t.expect(r.ok).toBe(false)
			t.expect(has(r.stderr, "c0012")).toBe(true)
			t.expect(has(r.stderr, "c0013")).toBe(true)
			t.expect(has(r.stderr, "c0011")).toBe(true)
			t.expect(git(wt51, { "branch", "--list", "R0051/*" })).toBe("")
		end
	)

	it(
		"AC3b: partial salvage salvages eligible prefix and skips new trailing ticket; blocking prefix resumes once finished",
		function()
			local f = sharedF :: trackerfix.Fixture
			local wt52 = makeAndReadyRaft(f, sharedEnv, "R0052", { "c0014", "c0010" })
			local zn52, ok52 = makeRunner(f, wt52, sharedEnv)
			local blocked = zn52({ "salvage", "R0052", "--from", "R0050" })
			t.expect(blocked.ok).toBe(false)
			t.expect(has(blocked.stderr, "c0014")).toBe(true)
			t.expect(has(blocked.stderr, "c0010")).toBe(true)

			ok52({ "start", "R0052" })
			write(wt52, "pickman/src/c0014.luau", '--!strict\nreturn "c0014-impl"\n')
			git(wt52, { "add", "-A" })
			git(wt52, { "commit", "-qm", "c0014 impl" })
			ok52({ "finish", "c0014" })

			local resumed = ok52({ "salvage", "R0052", "--from", "R0050" })
			t.expect(has(resumed, "R0052/2/c0010")).toBe(true)
			t.expect(has(resumed, "salvaged 1 layer(s) into R0052 from R0050")).toBe(true)
			t.expect(fs.isFile(`{wt52}/pickman/src/c0010.luau`)).toBe(true)
			t.expect(fs.isFile(`{wt52}/pickman/src/c0014.luau`)).toBe(true)
		end
	)

	it(
		"AC3c: accepts an already-started empty layer and refuses an unfinished layer with worker commits",
		function()
			local f = sharedF :: trackerfix.Fixture
			local wt53 = makeAndReadyRaft(f, sharedEnv, "R0053", { "c0016", "c0015" })
			local zn53, ok53 = makeRunner(f, wt53, sharedEnv)

			ok53({ "start", "R0053" })
			write(wt53, "pickman/src/wip.luau", "--!strict\nreturn 1\n")
			git(wt53, { "add", "-A" })
			git(wt53, { "commit", "-qm", "wip commit" })
			local refused = zn53({ "salvage", "R0053", "--from", "R0050" })
			t.expect(refused.ok).toBe(false)
			t.expect(has(refused.stderr, "R0053/1/c0016")).toBe(true)
			t.expect(fs.isFile(`{wt53}/pickman/src/wip.luau`)).toBe(true)

			git(wt53, { "reset", "--hard", "HEAD^" })
			local out = ok53({ "salvage", "R0053", "--from", "R0050" })
			t.expect(has(out, "R0053/1/c0016")).toBe(true)
			t.expect(has(out, "skipped c0015")).toBe(true)
			t.expect(has(out, "salvaged 1 layer(s) into R0053 from R0050")).toBe(true)
			t.expect(fs.isFile(`{wt53}/pickman/src/c0016.luau`)).toBe(true)
		end
	)
end)
