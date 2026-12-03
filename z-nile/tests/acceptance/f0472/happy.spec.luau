--!strict
-- f0472 AC2: end-to-end `./zn salvage <R-new> --from <R-old>` on a multi-ticket raft stopped by a final-review raise.
-- Cherry-picks eligible unraised sibling layers into finished layers of the new raft, drops old-raft tracker files and
-- post-finish review commits, opens draft PRs with the right bases, keeps the raised ticket in draft and old branches
-- intact, passes `./zn stack` and `./zn audit`, and is idempotent on rerun.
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

local function ticketDoc(id: string, risk: string, raft: string, deps: string): string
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
		`risk: {risk}`,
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
		"## Verification log",
		"",
	}, "\n")
end

local function issueCheck(id: string): string
	return 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\n'
		.. `check "AC1: {id} module exists" grep -qF 'return "{id}-impl"' "$ZN_ROOT/pickman/src/{id}.luau"\n`
		.. "finish\n"
end

local function raftDoc(id: string, issues: { string }): string
	local orderLines = table.concat(issues, "\n")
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
		orderLines,
		"",
	}, "\n")
end

local RAFT_CHECK = 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\n'
	.. 'check "RC0: ok" true\nfinish\n'

local function buildFixture(name: string): (trackerfix.Fixture, { [string]: string }, string)
	local seed: { [string]: string } = {
		[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
		["z-nile/projects.toml"] = FAST_PROJECTS,
		[".trackers/next"] = "issue 100 quiet-otter-silver\nraft 100 quiet-otter-silver\n",
		["pickman/architecture.md"] = fs.readFile(`{TOP}/pickman/architecture.md`),
	}
	local f = trackerfix.new(name, seed)
	for _, id in { "c0010", "c0011", "c0012" } do
		write(f.main, `.trackers/pickman/issues/{id}/{id}.md`, ticketDoc(id, "normal", "R0050", ""))
		write(f.main, `.trackers/pickman/issues/{id}/check.sh`, issueCheck(id))
		write(f.main, `.trackers/pickman/issues/{id}/acceptance/.gitkeep`, "")
	end
	write(f.main, ".trackers/pickman/rafts/R0050/R0050.md", raftDoc("R0050", { "c0010", "c0011", "c0012" }))
	write(f.main, ".trackers/pickman/rafts/R0050/check.sh", RAFT_CHECK)
	seal.stamp(f.main, name)
	git(f.main, { "add", "-A" })
	git(f.main, { "commit", "-qm", "seed R0050" })
	git(f.main, { "push", "-q", "origin", "HEAD:main" })

	local bin = `{f.base}/bin`
	local prLog = `{f.base}/prs.log`
	fs.writeDir(bin)
	fs.writeFile(prLog, "")
	fs.writeFile(`{bin}/gh`, table.concat({
		"#!/bin/sh",
		`LOG="{prLog}"`,
		'if [ "$1" = "pr" ] && [ "$2" = "create" ]; then',
		'  base=""; head=""; title=""',
		"  shift 2",
		"  while [ $# -gt 0 ]; do",
		'    case "$1" in',
		'      --base) base="$2"; shift 2 ;;',
		'      --head) head="$2"; shift 2 ;;',
		'      --title) title="$2"; shift 2 ;;',
		"      *) shift ;;",
		"    esac",
		"  done",
		'  n=$(($(wc -l < "$LOG") + 1))',
		'  echo "$head|$base|$title|https://github.com/x/y/pull/$n" >> "$LOG"',
		'  echo "https://github.com/x/y/pull/$n"',
		"  exit 0",
		"fi",
		'if [ "$1" = "pr" ] && [ "$2" = "list" ]; then',
		'  head=""',
		"  shift 2",
		"  while [ $# -gt 0 ]; do",
		'    case "$1" in',
		'      --head) head="$2"; shift 2 ;;',
		"      *) shift ;;",
		"    esac",
		"  done",
		'  grep "^$head|" "$LOG" 2>/dev/null | head -1 | cut -d"|" -f4',
		"  exit 0",
		"fi",
		"exit 0",
	}, "\n") .. "\n")
	process.exec("chmod", { "+x", `{bin}/gh` })
	local env = { PATH = `{bin}:{process.env.PATH or ""}`, PICKMAN_DONE_GATE = "1" }
	return f, env, prLog
end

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

local function remoteBranches(f: trackerfix.Fixture): { [string]: string }
	local out: { [string]: string } = {}
	for line in string.gmatch(git(f.main, { "ls-remote", "--heads", "origin" }), "[^\n]+") do
		local sha, name = string.match(line, "^(%x+)%s+refs/heads/(.+)$")
		if sha and name then
			out[name] = sha
		end
	end
	return out
end

return t.spec("f0472 salvage end-to-end", function(it)
	it(
		"AC2: salvages eligible unraised layers into a new raft, drops old-raft files, and is idempotent",
		function()
			local f, env, prLog = buildFixture("f0472-happy-github.com")
			local _, mainOk = makeRunner(f, f.main, env)

			-- ready and build all 3 layers of R0050
			mainOk({ "ready", "R0050" })
			local wt50 = mainOk({ "worktree", "R0050" })
			local _, ok50 = makeRunner(f, wt50, env)
			for _, id in { "c0010", "c0011", "c0012" } do
				ok50({ "start", "R0050" })
				write(wt50, `pickman/src/{id}.luau`, `--!strict\nreturn "{id}-impl"\n`)
				if id == "c0010" then
					-- edit R0050's own check.sh and add R0050/spend.md: salvage must strip both
					write(
						wt50,
						".trackers/pickman/rafts/active/R0050/check.sh",
						RAFT_CHECK .. "# edited on layer 1\n"
					)
					write(wt50, ".trackers/pickman/rafts/active/R0050/spend.md", "# R0050 spend\n")
				end
				-- append verification log to the issue's own doc: salvage must preserve it without clobbering frontmatter
				local docPath = `{wt50}/.trackers/pickman/issues/active/{id}/{id}.md`
				fs.writeFile(docPath, fs.readFile(docPath) .. `- verified {id} in R0050\n`)
				git(wt50, { "add", "-A" })
				git(wt50, { "commit", "-qm", `{id} impl` })
				ok50({ "finish", id })
			end
			-- post-finish trace and final review raising c0011 on R0050's top layer
			write(wt50, ".trackers/pickman/rafts/active/R0050/trace.md", "# trace R0050\n")
			write(
				wt50,
				".trackers/pickman/rafts/active/R0050/final-review-001.md",
				"# Review 1: R0050 (final mode)\n\nVerdict: changes\nLevel: c0011 risky\n\n### F1 [high] risky\n"
			)
			git(wt50, { "add", "-A" })
			git(wt50, { "commit", "-qm", "R0050 final review" })
			git(wt50, { "push", "-q" })

			local oldBranchesBefore = remoteBranches(f)
			mainOk({ "stop", "R0050" })

			-- group the unraised siblings c0010 and c0012 into new raft R0051 and ready it
			local wtRaft = mainOk({ "worktree", "raft-r0051" })
			write(wtRaft, ".trackers/pickman/rafts/R0051/R0051.md", raftDoc("R0051", { "c0010", "c0012" }))
			write(wtRaft, ".trackers/pickman/rafts/R0051/check.sh", RAFT_CHECK)
			for _, id in { "c0010", "c0012" } do
				local p = `{wtRaft}/.trackers/pickman/issues/{id}/{id}.md`
				local updated = (string.gsub(fs.readFile(p), "\nraft:%s*\n", "\nraft: R0051\n", 1))
				fs.writeFile(p, updated)
			end
			git(wtRaft, { "add", "-A" })
			git(wtRaft, { "commit", "-qm", "tracker: raft R0051" })
			git(wtRaft, { "push", "-q", "origin", "HEAD:main" })
			mainOk({ "sync" })
			mainOk({ "ready", "R0051" })

			-- salvage into R0051 from R0050
			local wt51 = mainOk({ "worktree", "R0051" })
			local zn51, ok51 = makeRunner(f, wt51, env)
			local out = ok51({ "salvage", "R0051", "--from", "R0050" })
			t.expect(has(out, "R0051/1/c0010")).toBe(true)
			t.expect(has(out, "R0051/2/c0012")).toBe(true)
			t.expect(has(out, "salvaged 2 layer(s) into R0051 from R0050")).toBe(true)

			-- stack reports both layers finished
			local stacked = ok51({ "stack", "R0051" })
			t.expect(has(stacked, "1 R0051/1/c0010 c0010 finished ")).toBe(true)
			t.expect(has(stacked, "2 R0051/2/c0012 c0012 finished ")).toBe(true)

			-- salvaged code and verification logs are present; c0011's code and R0050's active files are absent
			t.expect(fs.isFile(`{wt51}/pickman/src/c0010.luau`)).toBe(true)
			t.expect(fs.isFile(`{wt51}/pickman/src/c0012.luau`)).toBe(true)
			t.expect(fs.isFile(`{wt51}/pickman/src/c0011.luau`)).toBe(false)
			t.expect(fs.isDir(`{wt51}/.trackers/pickman/rafts/active/R0050`)).toBe(false)
			t.expect(fs.isFile(`{wt51}/.trackers/pickman/rafts/R0050/spend.md`)).toBe(false)
			t.expect(has(fs.readFile(`{wt51}/.trackers/pickman/rafts/R0050/check.sh`), "edited on layer 1"))
				.toBe(false)
			t.expect(fs.isFile(`{wt51}/.trackers/pickman/rafts/active/R0051/trace.md`)).toBe(false)
			t.expect(fs.isFile(`{wt51}/.trackers/pickman/rafts/active/R0051/final-review-001.md`)).toBe(false)

			-- own issue doc keeps R0051 frontmatter AND salvaged verification log
			local c10Doc = fs.readFile(`{wt51}/.trackers/pickman/issues/active/c0010/c0010.md`)
			t.expect(has(c10Doc, "\nraft: R0051\n")).toBe(true)
			t.expect(has(c10Doc, "- verified c0010 in R0050")).toBe(true)

			-- audit passes cleanly on the salvaged top layer
			ok51({ "audit" })

			-- draft PRs opened with proper stack bases
			local prs = fs.readFile(prLog)
			t.expect(has(prs, "R0051/1/c0010|main|c0010: c0010 module|")).toBe(true)
			t.expect(has(prs, "R0051/2/c0012|R0051/1/c0010|c0012: c0012 module|")).toBe(true)

			-- raised ticket c0011 remains untouched in backlog and R0050's old branches remain untouched
			local c11 = git(f.main, { "show", "origin/main:.trackers/pickman/issues/c0011/c0011.md" })
			t.expect(has(c11, "\ndesign: draft\n")).toBe(true)
			t.expect(has(c11, "\nrisk: risky\n")).toBe(true)
			local afterBranches = remoteBranches(f)
			for _, oldName in { "R0050/1/c0010", "R0050/2/c0011", "R0050/3/c0012" } do
				t.expect(afterBranches[oldName]).toBe(oldBranchesBefore[oldName])
			end

			-- rerun is idempotent
			local rerun = zn51({ "salvage", "R0051", "--from", "R0050" })
			t.expect(rerun.ok).toBe(true)
			t.expect(has(rerun.stdout, "already finished")).toBe(true)
		end
	)
end)
