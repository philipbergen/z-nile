--!strict
-- f0472: fixture specs for `./zn salvage` CLI validation, `--on <R-id>` stacked target rafts, and multi-raise stops.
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

return t.spec("f0472 salvage CLI and --on base cases", function(it)
	it("refuses unknown CLI options and supports multi-raise stops and --on stacked target rafts", function()
		local seed: { [string]: string } = {
			[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
			["z-nile/projects.toml"] = FAST_PROJECTS,
			["pickman/.tracker/architecture.md"] = fs.readFile(`{TOP}/pickman/.tracker/architecture.md`),
		}
		local f = trackerfix.new("f0472-salvage-fixture-github.com", seed)
		-- R0050: c0010, c0011 (raised), c0012 (raised), c0013 (unraised)
		-- R0051: base raft (c0020) for --on test
		local specs = {
			{ id = "c0010", raft = "R0050" },
			{ id = "c0011", raft = "R0050" },
			{ id = "c0012", raft = "R0050" },
			{ id = "c0013", raft = "R0050" },
			{ id = "c0020", raft = "R0051" },
		}
		for _, s in specs do
			write(f.main, `pickman/.tracker/issues/{s.id}/{s.id}.md`, ticketDoc(s.id, s.raft, ""))
			write(f.main, `pickman/.tracker/issues/{s.id}/check.sh`, issueCheck(s.id))
			write(f.main, `pickman/.tracker/issues/{s.id}/acceptance/.gitkeep`, "")
		end
		write(
			f.main,
			"pickman/.tracker/rafts/R0050/R0050.md",
			raftDoc("R0050", { "c0010", "c0011", "c0012", "c0013" })
		)
		write(f.main, "pickman/.tracker/rafts/R0050/check.sh", RAFT_CHECK)
		write(f.main, "pickman/.tracker/rafts/R0051/R0051.md", raftDoc("R0051", { "c0020" }))
		write(f.main, "pickman/.tracker/rafts/R0051/check.sh", RAFT_CHECK)
		seal.stamp(f.main, "f0472-salvage-fixture")
		git(f.main, { "add", "-A" })
		git(f.main, { "commit", "-qm", "seed R0050 and R0051" })
		git(f.main, { "push", "-q", "origin", "HEAD:main" })

		local bin = `{f.base}/bin`
		local prLog = `{f.base}/prs.log`
		fs.writeDir(bin)
		fs.writeFile(prLog, "")
		fs.writeFile(`{bin}/gh`, table.concat({
			"#!/bin/sh",
			`LOG="{prLog}"`,
			'if [ "$1" = "pr" ] && [ "$2" = "create" ]; then',
			'  base=""; head=""',
			"  shift 2",
			"  while [ $# -gt 0 ]; do",
			'    case "$1" in',
			'      --base) base="$2"; shift 2 ;;',
			'      --head) head="$2"; shift 2 ;;',
			"      *) shift ;;",
			"    esac",
			"  done",
			'  n=$(($(wc -l < "$LOG") + 1))',
			'  echo "$head|$base|https://github.com/x/y/pull/$n" >> "$LOG"',
			'  echo "https://github.com/x/y/pull/$n"',
			"  exit 0",
			"fi",
			"exit 0",
		}, "\n") .. "\n")
		process.exec("chmod", { "+x", `{bin}/gh` })
		local env = { PATH = `{bin}:{process.env.PATH or ""}`, PICKMAN_DONE_GATE = "1" }
		local _, mainOk = makeRunner(f, f.main, env)

		-- build R0050 and raise-stop both c0011 and c0012
		mainOk({ "ready", "R0050" })
		local wt50 = mainOk({ "worktree", "R0050" })
		local _, ok50 = makeRunner(f, wt50, env)
		for _, id in { "c0010", "c0011", "c0012", "c0013" } do
			ok50({ "start", "R0050" })
			write(wt50, `pickman/src/{id}.luau`, `--!strict\nreturn "{id}-impl"\n`)
			git(wt50, { "add", "-A" })
			git(wt50, { "commit", "-qm", `{id} impl` })
			ok50({ "finish", id })
		end
		write(
			wt50,
			"pickman/.tracker/rafts/active/R0050/final-review-001.md",
			"# Review 1: R0050 (final mode)\n\nVerdict: changes\nLevel: c0011 normal\nLevel: c0012 risky\n"
		)
		git(wt50, { "add", "-A" })
		git(wt50, { "commit", "-qm", "final review multi raise" })
		git(wt50, { "push", "-q" })
		mainOk({ "stop", "R0050" })

		-- create R0052 holding unraised c0010 and c0013 before building R0051 so R0051 sits on current main
		local wtRaft = mainOk({ "worktree", "raft-r0052" })
		write(wtRaft, "pickman/.tracker/rafts/R0052/R0052.md", raftDoc("R0052", { "c0010", "c0013" }))
		write(wtRaft, "pickman/.tracker/rafts/R0052/check.sh", RAFT_CHECK)
		for _, id in { "c0010", "c0013" } do
			local p = `{wtRaft}/pickman/.tracker/issues/{id}/{id}.md`
			local txt = (string.gsub(fs.readFile(p), "\nraft:[^\n]*\n", "\nraft: R0052\n", 1))
			if id == "c0013" then
				txt = (string.gsub(txt, "\ndepends_on:[^\n]*\n", "\ndepends_on: [c0020]\n", 1))
			end
			fs.writeFile(p, txt)
		end
		git(wtRaft, { "add", "-A" })
		git(wtRaft, { "commit", "-qm", "tracker: raft R0052" })
		git(wtRaft, { "push", "-q", "origin", "HEAD:main" })
		mainOk({ "sync" })

		-- build R0051 (unlanded base raft) on current origin/main, then ready R0052 --on R0051
		mainOk({ "ready", "R0051" })
		local wt51 = mainOk({ "worktree", "R0051" })
		local _, ok51 = makeRunner(f, wt51, env)
		ok51({ "start", "R0051" })
		write(wt51, "pickman/src/c0020.luau", '--!strict\nreturn "c0020-impl"\n')
		git(wt51, { "add", "-A" })
		git(wt51, { "commit", "-qm", "c0020 impl" })
		ok51({ "finish", "c0020" })

		mainOk({ "ready", "R0052", "--on", "R0051" })

		local wt52 = mainOk({ "worktree", "R0052" })
		local zn52, ok52 = makeRunner(f, wt52, env)

		-- unknown CLI flags and missing arguments refused
		t.expect(zn52({ "salvage", "R0052", "--from", "R0050", "--bogus" }).ok).toBe(false)
		t.expect(zn52({ "salvage", "R0052" }).ok).toBe(false)
		t.expect(zn52({ "salvage" }).ok).toBe(false)

		-- salvage both unraised layers onto R0052 (built on R0051)
		local out = ok52({ "salvage", "R0052", "--from", "R0050" })
		t.expect(has(out, "salvaged 2 layer(s) into R0052 from R0050")).toBe(true)

		local stacked = ok52({ "stack", "R0052" })
		t.expect(has(stacked, "built on R0051")).toBe(true)
		t.expect(has(stacked, "1 R0052/1/c0010 c0010 finished ")).toBe(true)
		t.expect(has(stacked, "2 R0052/2/c0013 c0013 finished ")).toBe(true)
		t.expect(fs.isFile(`{wt52}/pickman/src/c0020.luau`)).toBe(true)
		t.expect(fs.isFile(`{wt52}/pickman/src/c0010.luau`)).toBe(true)
		t.expect(fs.isFile(`{wt52}/pickman/src/c0013.luau`)).toBe(true)

		local prs = fs.readFile(prLog)
		t.expect(has(prs, "R0052/1/c0010|R0052/base|")).toBe(true)
		t.expect(has(prs, "R0052/2/c0013|R0052/1/c0010|")).toBe(true)
	end)
end)
