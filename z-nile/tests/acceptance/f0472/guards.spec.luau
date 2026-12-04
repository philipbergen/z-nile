--!strict
-- f0472 AC4: safety refusals (main checkout, plain-stopped raft, active source, backlog target, self-salvage) and
-- clean per-layer rollback on cherry-pick conflict or failing check.sh while keeping earlier passing layers pushed.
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
	'root = ".trackers/pickman"',
	"",
	"[[project]]",
	'name = "z-nile"',
	'root = ".trackers/z-nile"',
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

local function ticketDoc(id: string, raft: string): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: {id} module`,
		`slug: {id}`,
		`raft: {raft}`,
		"depends_on: []",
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

local function issueCheck(id: string, extraCmd: string?): string
	return 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\n'
		.. `check "AC1: {id} module exists" {extraCmd or `grep -qF 'return "{id}-impl"' "$ZN_ROOT/pickman/src/{id}.luau"`}\n`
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

local function seedPair(name: string, c12Check: string?): (trackerfix.Fixture, { [string]: string }, string)
	local seed: { [string]: string } = {
		[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
		["z-nile/projects.toml"] = FAST_PROJECTS,
		["pickman/architecture.md"] = fs.readFile(`{TOP}/pickman/architecture.md`),
		["pickman/src/shared.luau"] = "--!strict\nreturn { v = 0 }\n",
	}
	local f = trackerfix.new(name, seed)
	for _, id in { "c0010", "c0011", "c0012" } do
		write(f.main, `.trackers/pickman/issues/{id}/{id}.md`, ticketDoc(id, "R0050"))
		write(
			f.main,
			`.trackers/pickman/issues/{id}/check.sh`,
			if id == "c0012" then issueCheck(id, c12Check) else issueCheck(id)
		)
		write(f.main, `.trackers/pickman/issues/{id}/acceptance/.gitkeep`, "")
	end
	write(f.main, ".trackers/pickman/rafts/R0050/R0050.md", raftDoc("R0050", { "c0010", "c0011", "c0012" }))
	write(f.main, ".trackers/pickman/rafts/R0050/check.sh", RAFT_CHECK)
	seal.stamp(f.main, name)
	git(f.main, { "add", "-A" })
	git(f.main, { "commit", "-qm", "seed R0050" })
	git(f.main, { "push", "-q", "origin", "HEAD:main" })
	local env = { PATH = process.env.PATH or "", PICKMAN_DONE_GATE = "1" }
	local _, mainOk = makeRunner(f, f.main, env)
	mainOk({ "ready", "R0050" })
	local wt50 = mainOk({ "worktree", "R0050" })
	local _, ok50 = makeRunner(f, wt50, env)
	for _, id in { "c0010", "c0011", "c0012" } do
		ok50({ "start", "R0050" })
		write(wt50, `pickman/src/{id}.luau`, `--!strict\nreturn "{id}-impl"\n`)
		if id == "c0012" then
			write(wt50, "pickman/src/shared.luau", "--!strict\nreturn { v = 12 }\n")
		end
		git(wt50, { "add", "-A" })
		git(wt50, { "commit", "-qm", `{id} impl` })
		ok50({ "finish", id })
	end
	return f, env, wt50
end

local function raiseStopAndReadyR0051(
	f: trackerfix.Fixture,
	env: { [string]: string },
	wt50: string,
	mainEdit: { path: string, body: string }?
): string
	local _, mainOk = makeRunner(f, f.main, env)
	write(
		wt50,
		".trackers/pickman/rafts/active/R0050/final-review-001.md",
		"# Review 1: R0050 (final mode)\n\nVerdict: changes\nLevel: c0011 risky\n"
	)
	git(wt50, { "add", "-A" })
	git(wt50, { "commit", "-qm", "final review" })
	git(wt50, { "push", "-q" })
	mainOk({ "stop", "R0050" })

	local wtRaft = mainOk({ "worktree", "raft-r0051" })
	write(wtRaft, ".trackers/pickman/rafts/R0051/R0051.md", raftDoc("R0051", { "c0010", "c0012" }))
	write(wtRaft, ".trackers/pickman/rafts/R0051/check.sh", RAFT_CHECK)
	for _, id in { "c0010", "c0012" } do
		local p = `{wtRaft}/.trackers/pickman/issues/{id}/{id}.md`
		fs.writeFile(p, (string.gsub(fs.readFile(p), "\nraft:[^\n]*\n", "\nraft: R0051\n", 1)))
	end
	if mainEdit then
		write(wtRaft, mainEdit.path, mainEdit.body)
	end
	git(wtRaft, { "add", "-A" })
	git(wtRaft, { "commit", "-qm", "tracker: raft R0051" })
	git(wtRaft, { "push", "-q", "origin", "HEAD:main" })
	mainOk({ "sync" })
	mainOk({ "ready", "R0051" })
	return mainOk({ "worktree", "R0051" })
end

return t.spec("f0472 salvage guards and rollback", function(it)
	it(
		"AC4a: refuses main checkout, plain-stopped raft, active source, backlog target, and self-salvage",
		function()
			local f, env, wt50 = seedPair("f0472-guards-refusals")
			local zmain, mainOk = makeRunner(f, f.main, env)

			-- seed a backlog raft R0052
			local wtB = mainOk({ "worktree", "raft-r0052" })
			write(wtB, ".trackers/pickman/issues/c0020/c0020.md", ticketDoc("c0020", "R0052"))
			write(wtB, ".trackers/pickman/issues/c0020/check.sh", issueCheck("c0020"))
			write(wtB, ".trackers/pickman/rafts/R0052/R0052.md", raftDoc("R0052", { "c0020" }))
			write(wtB, ".trackers/pickman/rafts/R0052/check.sh", RAFT_CHECK)
			-- c0502 override: approve c0020 (risk: normal) so ready R0052 succeeds during salvage guard setup
			seal.stamp(wtB, "f0472-guards-refusals")
			git(wtB, { "add", "-A" })
			git(wtB, { "commit", "-qm", "tracker: raft R0052" })
			git(wtB, { "push", "-q", "origin", "HEAD:main" })
			mainOk({ "sync" })

			-- main checkout refused
			local inMain = zmain({ "salvage", "R0050", "--from", "R0052" })
			t.expect(inMain.ok).toBe(false)
			t.expect(has(inMain.stderr, "worktree")).toBe(true)

			local zn50 = makeRunner(f, wt50, env)
			-- self-salvage refused
			local selfRef = zn50({ "salvage", "R0050", "--from", "R0050" })
			t.expect(selfRef.ok).toBe(false)
			t.expect(has(selfRef.stderr, "itself")).toBe(true)

			-- backlog target refused (run in wtB, which has R0052 in backlog)
			local znB = makeRunner(f, wtB, env)
			local backlogTgt = znB({ "salvage", "R0052", "--from", "R0050" })
			t.expect(backlogTgt.ok).toBe(false)
			t.expect(has(backlogTgt.stderr, "active")).toBe(true)

			-- plain stop (no raise) on R0050, ready R0052, then try salvaging from plain-stopped R0050
			mainOk({ "stop", "R0050" })
			mainOk({ "ready", "R0052" })
			local wt52 = mainOk({ "worktree", "R0052" })
			local zn52 = makeRunner(f, wt52, env)
			local plain = zn52({ "salvage", "R0052", "--from", "R0050" })
			t.expect(plain.ok).toBe(false)
			t.expect(has(plain.stderr, "raise")).toBe(true)

			-- active source refused (re-ready R0050)
			mainOk({ "ready", "R0050" })
			local activeSrc = zn52({ "salvage", "R0052", "--from", "R0050" })
			t.expect(activeSrc.ok).toBe(false)
			t.expect(has(activeSrc.stderr, "stopped")).toBe(true)
		end
	)

	it(
		"AC4b: on cherry-pick conflict in layer 2, keeps layer 1 pushed and rolls back layer 2 cleanly",
		function()
			local f, env, wt50 = seedPair("f0472-guards-conflict")
			local wt51 = raiseStopAndReadyR0051(f, env, wt50, {
				path = "pickman/src/shared.luau",
				body = "--!strict\nreturn { v = 999 }\n",
			})
			local zn51, ok51 = makeRunner(f, wt51, env)
			local r = zn51({ "salvage", "R0051", "--from", "R0050" })
			t.expect(r.ok).toBe(false)
			t.expect(has(r.stderr, "R0051/2/c0012")).toBe(true)
			t.expect(has(r.stderr, "pickman/src/shared.luau")).toBe(true)

			-- layer 1 stayed finished and pushed; layer 2 branch does not exist; worktree is clean
			local stacked = ok51({ "stack", "R0051" })
			t.expect(has(stacked, "1 R0051/1/c0010 c0010 finished ")).toBe(true)
			t.expect(has(stacked, "2 R0051/2/c0012 c0012 missing ")).toBe(true)
			t.expect(git(wt51, { "branch", "--list", "R0051/2/c0012" })).toBe("")
			t.expect(git(wt51, { "status", "--porcelain" })).toBe("")
		end
	)

	it("AC4c: on failing check.sh in layer 2, keeps layer 1 pushed and rolls back layer 2 cleanly", function()
		-- c0012's check.sh secretly requires c0011.luau (which is absent in R0051), so layer 2 check fails
		local f, env, wt50 = seedPair(
			"f0472-guards-redcheck",
			'test -f "$ZN_ROOT/pickman/src/c0012.luau" -a -f "$ZN_ROOT/pickman/src/c0011.luau"'
		)
		local wt51 = raiseStopAndReadyR0051(f, env, wt50, nil)
		local zn51, ok51 = makeRunner(f, wt51, env)
		local r = zn51({ "salvage", "R0051", "--from", "R0050" })
		t.expect(r.ok).toBe(false)
		t.expect(has(r.stderr, "c0012")).toBe(true)
		t.expect(has(r.stderr, "check.sh failed")).toBe(true)

		-- layer 1 stayed finished and pushed; layer 2 was rolled back cleanly
		local stacked = ok51({ "stack", "R0051" })
		t.expect(has(stacked, "1 R0051/1/c0010 c0010 finished ")).toBe(true)
		t.expect(has(stacked, "2 R0051/2/c0012 c0012 missing ")).toBe(true)
		t.expect(git(wt51, { "branch", "--list", "R0051/2/c0012" })).toBe("")
		t.expect(git(wt51, { "status", "--porcelain" })).toBe("")
	end)
end)
