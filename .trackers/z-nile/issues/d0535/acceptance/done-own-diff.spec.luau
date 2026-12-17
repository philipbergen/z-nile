--!strict
-- d0535 AC1: `./zn done`'s gate on the done tree selects specs from the done tree's own changes (the raft's diff, its
-- promoted specs and its moves), never from everything main gained since the raft's fork base. R0239 added one root
-- README.md; main had gained 38 commits since its fork, f0507's runner change among them, and `done` passed
-- `--base <forkBase>`, so the selector saw main's changes as the raft's and ran 491 specs. Here origin/main gains a code
-- commit inside the raft's blast radius before `done` starts, and the stub gate records the arguments it was given.
-- Fixture: .cache/d0535-done-own-diff (its own origin and clones).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local seal = require("@tests/lib/seal")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local PREPARED = "prepared-quiet-copper-falcon"
local CHECK = 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/scripts/lib/ac.sh"\n'
	.. 'check "AC1: ok" true\nfinish\n'
local CAPTURED =
	"## Problem\nThe marker is missing.\n\n## Solution\nStore the marker.\n\n## Acceptance criteria\n- AC1: the marker is stored\n"

-- the stub gate: one line per run with the arguments `done` gave it
local STUB_GATE = '#!/usr/bin/env bash\necho "gate: $*" >> "$GATE_LOG"\nexit 0\n'

local function issue(id: string, raft: string): string
	return `---\nid: {id}\ntype: chore\ntitle: title {id}\nslug: {id}\nraft: {raft}\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-12-06\nstatus: {PREPARED}\n---\n\n# {id}\n\n{CAPTURED}`
end

local function raftDoc(id: string, member: string): string
	return `---\nid: {id}\ntype: chore\ntitle: {member}\nslug: {member}\nsingle: false\nissues: [{member}]\ndesign: ready\ncreated: 2026-12-06\nstatus: {PREPARED}\n---\n\n# {id}\n\n## Order & dependencies\n{member}\n`
end

local f: trackerfix.Fixture
local gateLog = ""

local function must(r: fixture.Result, what: string): string
	if not r.ok then
		error(`{what} failed ({r.code}): {r.stderr}{r.stdout}`, 2)
	end
	return (string.gsub(r.stdout, "%s+$", ""))
end

local function write(dir: string, path: string, text: string)
	local parent = string.match(path, "^(.*)/[^/]+$")
	if parent then
		fs.writeDir(`{dir}/{parent}`)
	end
	fs.writeFile(`{dir}/{path}`, text)
end

local function has(s: string, part: string): boolean
	return string.find(s, part, 1, true) ~= nil
end

-- the raft's one layer, finished and traced, adding `file`
local function built(raft: string, id: string, file: string): string
	local wt = trackerfix.trOk(f, f.main, { "worktree", raft })
	must(trackerfix.tr(f, wt, { "start", raft }), `./zn start {raft}`)
	write(wt, file, `{id}\n`)
	write(
		wt,
		`.trackers/pickman/rafts/active/{raft}/final-review-001.md`,
		"# Final Review 001\n\nVerdict: approve\n"
	)
	fixture.git(wt, { "add", "-A" })
	fixture.git(wt, { "commit", "-qm", `{id} work` })
	must(trackerfix.tr(f, wt, { "finish", id }), `./zn finish {id}`)
	seal.trace(wt, raft)
	return wt
end

local function done(wt: string, raft: string): (fixture.Result, string)
	fs.writeFile(gateLog, "")
	local r = trackerfix.tr(f, wt, { "done", raft }, { PICKMAN_DONE_GATE = "1", GATE_LOG = gateLog })
	return r, fs.readFile(gateLog)
end

return t.spec("d0535 done gates the done tree's own changes", function(it)
	it("sets up two pickman rafts behind a local origin, with a stub gate", function()
		local registry = table.concat({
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
		local seed: { [string]: string } = {
			[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
			["rokit.toml"] = "[tools]\n",
			["z-nile/projects.toml"] = registry,
			["pickman/architecture.md"] = fs.readFile(`{TOP}/pickman/architecture.md`),
			["pickman/src/base.luau"] = "base\n",
			["z-nile/check.sh"] = STUB_GATE,
		}
		for _, s in { { raft = "R0010", id = "c0010" }, { raft = "R0020", id = "c0020" } } do
			seed[`.trackers/pickman/rafts/{s.raft}/{s.raft}.md`] = raftDoc(s.raft, s.id)
			seed[`.trackers/pickman/issues/{s.id}/{s.id}.md`] = issue(s.id, s.raft)
			seed[`.trackers/pickman/rafts/{s.raft}/check.sh`] = CHECK
			seed[`.trackers/pickman/issues/{s.id}/check.sh`] = CHECK
			seed[`.trackers/pickman/issues/{s.id}/acceptance/.gitkeep`] = ""
		end
		f = trackerfix.new("d0535-done-own-diff", seed)
		gateLog = `{f.base}/gate.log`
		process.exec("chmod", { "+x", `{f.main}/z-nile/check.sh` })
		for _, raft in { "R0010", "R0020" } do
			trackerfix.trOk(f, f.main, { "ready", raft })
		end
		fixture.git(f.main, { "fetch", "-q", "origin" })
		local active = fixture.git(
			f.main,
			{ "ls-tree", "--name-only", "origin/main", ".trackers/pickman/rafts/active/" }
		)
		t.expect(has(active, "R0010")).toBe(true)
		t.expect(has(active, "R0020")).toBe(true)
	end)

	it(
		"a raft that adds only a root README gates its own diff after main gained code in its blast radius",
		function()
			local wt = built("R0010", "c0010", "README.md")
			-- R0239's shape: a root file puts every project in the blast radius, and main moves in it before done starts
			trackerfix.elsewhere(
				f,
				{ ["pickman/src/moved-before-done.luau"] = "moved\n" },
				"elsewhere: pickman code"
			)
			local r, gate = done(wt, "R0010")
			t.expect(has(must(r, "done R0010"), "landed R0010")).toBe(true)
			t.expect(gate).toBe("gate: --affected\n")
		end
	)

	it(
		"a raft whose code selects specs also gates only its own diff after main gained code beside it",
		function()
			local wt = built("R0020", "c0020", "pickman/src/two.luau")
			trackerfix.elsewhere(
				f,
				{ ["pickman/src/also-moved.luau"] = "moved\n" },
				"elsewhere: more pickman code"
			)
			local r, gate = done(wt, "R0020")
			t.expect(has(must(r, "done R0020"), "landed R0020")).toBe(true)
			t.expect(gate).toBe("gate: --affected\n")
		end
	)
end)
