--!strict
-- c0614 AC3: Luau zn done pushes main before reconciling layer pull requests via one batched GraphQL
-- read query and concurrent gh pr edit calls (skipping already-main bases, never calling gh pr view),
-- makes zero gh calls on rejected push retries, and warns without rolling back a landed push on gh errors.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local seal = require("@tests/lib/seal")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local PREPARED = "prepared-quiet-copper-falcon"
local CHECK = 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\n'
	.. 'check "AC1: ok" true\nfinish\n'
local CAPTURED =
	"## Problem\nThe marker is missing.\n\n## Solution\nStore the marker.\n\n## Acceptance criteria\n- AC1: the marker is stored\n"

local function issue(id: string, title: string, raft: string): string
	return `---\nid: {id}\ntype: chore\ntitle: {title}\nslug: {id}\nraft: {raft}\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-12-15\nstatus: {PREPARED}\n---\n\n# {id}\n\n{CAPTURED}`
end

local function raftDoc(id: string, slug: string, issues: string, order: string): string
	return `---\nid: {id}\ntype: chore\ntitle: {slug}\nslug: {slug}\nsingle: false\nissues: [{issues}]\ndesign: ready\ncreated: 2026-12-15\nstatus: {PREPARED}\n---\n\n# {id}\n\n## Order & dependencies\n{order}\n`
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function countOf(text: string, pat: string): number
	local _, n = string.gsub(text, pat, "")
	return n
end

local function write(dir: string, path: string, text: string)
	local parent = string.match(path, "^(.*)/[^/]+$")
	if parent then
		fs.writeDir(`{dir}/{parent}`)
	end
	fs.writeFile(`{dir}/{path}`, text)
end

return t.spec("c0614 AC3: Luau zn done post-push batched GraphQL and concurrent PR sync", function(it)
	local f: trackerfix.Fixture
	local bareRepo = ""
	local ghLog = ""
	local meetDir = ""
	local binDir = ""
	local env: { [string]: string } = {}

	local function zn(dir: string, args: { string }, extra: { [string]: string }?): fixture.Result
		local e = table.clone(env)
		if extra then
			for k, v in extra do
				e[k] = v
			end
		end
		return trackerfix.tr(f, dir, args, e)
	end

	local function znOk(dir: string, args: { string }, extra: { [string]: string }?): string
		local r = zn(dir, args, extra)
		t.assert(r.ok, `./zn {table.concat(args, " ")} failed ({r.code}): {r.stderr}{r.stdout}`)
		return r.stdout
	end

	it("sets up a 3-layer raft and a 1-layer raft against a github.com/<owner>/<repo> bare origin", function()
		local seed: { [string]: string } = {
			[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
			["pickman/architecture.md"] = fs.readFile(`{TOP}/pickman/architecture.md`),
			[".trackers/pickman/rafts/R0010/R0010.md"] = raftDoc(
				"R0010",
				"three",
				"c0010, c0020, c0030",
				"c0010\nc0020\nc0030"
			),
			[".trackers/pickman/rafts/R0020/R0020.md"] = raftDoc("R0020", "one", "c0040", "c0040"),
			[".trackers/pickman/rafts/R0010/check.sh"] = CHECK,
			[".trackers/pickman/rafts/R0020/check.sh"] = CHECK,
		}
		for _, pair in
			{
				{ id = "c0010", raft = "R0010" },
				{ id = "c0020", raft = "R0010" },
				{ id = "c0030", raft = "R0010" },
				{ id = "c0040", raft = "R0020" },
			}
		do
			seed[`.trackers/pickman/issues/{pair.id}/{pair.id}.md`] =
				issue(pair.id, `title {pair.id}`, pair.raft)
			seed[`.trackers/pickman/issues/{pair.id}/check.sh`] = CHECK
			seed[`.trackers/pickman/issues/{pair.id}/acceptance/.gitkeep`] = ""
		end
		f = trackerfix.new("c0614-done-pr-luau", seed)

		-- Clone f.origin into a path matching github.com/<owner>/<repo>.git so parseRepo activates GraphQL
		bareRepo = `{f.base}/github.com/acme/demo.git`
		fs.writeDir(`{f.base}/github.com/acme`)
		t.assert(process.exec("git", { "clone", "-q", "--bare", f.origin, bareRepo }).ok, "clone bare")
		fixture.git(f.main, { "remote", "set-url", "origin", bareRepo })
		fixture.git(f.other, { "remote", "set-url", "origin", bareRepo })
		fixture.git(f.main, { "fetch", "-q", "origin" })

		binDir = `{f.base}/bin`
		ghLog = `{f.base}/gh.log`
		meetDir = `{f.base}/meet`
		fs.writeDir(binDir)
		fs.writeDir(meetDir)

		-- Fake gh: logs origin/main subject at call time, answers batched GraphQL query, proves concurrent pr edit
		fs.writeFile(
			`{binDir}/gh`,
			table.concat({
				"#!/bin/sh",
				'subj=$(git --git-dir="$GH_BARE" log -1 --format=%s refs/heads/main 2>/dev/null || echo none)',
				'printf "%s||%s\\n" "$subj" "$*" >> "$GH_LOG"',
				'if [ -n "${GH_FAIL_ALL:-}" ]; then echo "gh: network down" >&2; exit 1; fi',
				'case "$1 $2" in',
				'  "pr create") echo "https://github.com/acme/demo/pull/101"; exit 0 ;;',
				'  "api graphql")',
				'    printf \'%s\\n\' \'{"data":{"repository":{"l1":{"nodes":[{"number":101,"baseRefName":"main"}]},"l2":{"nodes":[{"number":102,"baseRefName":"R0010/1/c0010"}]},"l3":{"nodes":[{"number":103,"baseRefName":"R0010/2/c0020"}]}}}}\'',
				"    exit 0 ;;",
				'  "pr edit")',
				'    n="$3"',
				'    if [ -n "${GH_RENDEZVOUS:-}" ] && { [ "$n" = "102" ] || [ "$n" = "103" ]; }; then',
				'      : > "$GH_MEET/seen-$n"',
				'      other=103; [ "$n" = "103" ] && other=102',
				"      i=0; ok=0",
				"      while [ $i -lt 60 ]; do",
				'        if [ -f "$GH_MEET/seen-$other" ]; then ok=1; break; fi',
				"        sleep 0.05; i=$((i + 1))",
				"      done",
				'      if [ "$ok" != "1" ]; then echo "pr edit was not concurrent" >&2; exit 1; fi',
				'      echo "concurrent-$n" >> "$GH_MEET/ok"',
				"    fi",
				"    exit 0 ;;",
				"esac",
				"exit 0",
				"",
			}, "\n")
		)
		process.exec("chmod", { "+x", `{binDir}/gh` })
		env = {
			PATH = `{binDir}:{process.env.PATH or ""}`,
			GH_LOG = ghLog,
			GH_BARE = bareRepo,
			GH_MEET = meetDir,
		}
		znOk(f.main, { "ready", "R0010" })
		znOk(f.main, { "ready", "R0020" })
		t.assert(fs.isDir(bareRepo), "github.com/acme/demo.git ready")
	end)

	it(
		"zn done pushes main before reconciling PRs via one batched GraphQL query and concurrent pr edit, never calling pr view",
		function()
			local wt = trim(znOk(f.main, { "worktree", "R0010" }))
			for idx, id in { "c0010", "c0020", "c0030" } do
				znOk(wt, { "start", "R0010" })
				write(wt, `pickman/src/layer{idx}.luau`, `--!strict\nreturn {idx}\n`)
				if idx == 3 then
					write(
						wt,
						".trackers/pickman/rafts/active/R0010/final-review-001.md",
						"# Final Review 001\n\nVerdict: approve\n"
					)
				end
				fixture.git(wt, { "add", "-A" })
				fixture.git(wt, { "commit", "-qm", `{id} work` })
				znOk(wt, { "finish", id })
			end
			seal.trace(wt, "R0010")
			fs.writeFile(ghLog, "")

			local out = znOk(wt, { "done", "R0010" }, { GH_RENDEZVOUS = "1" })
			t.expect(has(out, "landed R0010")).toBe(true)

			local calls = fs.readFile(ghLog)
			-- Every gh call happened AFTER origin/main already held the binding commit
			for line in string.gmatch(calls, "[^\n]+") do
				t.expect(string.sub(line, 1, 32)).toBe("R0010: bind c0010, c0020, c0030|")
			end
			t.expect(countOf(calls, "api graphql")).toBe(1)
			t.expect(has(calls, "owner=acme")).toBe(true)
			t.expect(has(calls, "name=demo")).toBe(true)
			t.expect(has(calls, "R0010/1/c0010")).toBe(true)
			t.expect(has(calls, "R0010/2/c0020")).toBe(true)
			t.expect(has(calls, "R0010/3/c0030")).toBe(true)
			t.expect(has(string.lower(calls), "mutation")).toBe(false)
			-- Zero pr view and zero pr list calls when GraphQL succeeded
			t.expect(has(calls, "||pr view")).toBe(false)
			t.expect(has(calls, "||pr list")).toBe(false)
			-- Layer 1 already targeted main -> skipped; Layers 2 & 3 retargeted concurrently
			t.expect(has(calls, "pr edit 101 --base main")).toBe(false)
			t.expect(has(calls, "pr edit 102 --base main")).toBe(true)
			t.expect(has(calls, "pr edit 103 --base main")).toBe(true)
			local meetOut = if fs.isFile(`{meetDir}/ok`) then fs.readFile(`{meetDir}/ok`) else ""
			t.expect(has(meetOut, "concurrent-102")).toBe(true)
			t.expect(has(meetOut, "concurrent-103")).toBe(true)
		end
	)

	it(
		"zn done makes zero gh calls on rejected push retries and never rolls back a valid main push when post-push PR sync fails",
		function()
			local wt = trim(znOk(f.main, { "worktree", "R0020" }))
			znOk(wt, { "start", "R0020" })
			write(wt, "pickman/src/r20.luau", "--!strict\nreturn 20\n")
			write(
				wt,
				".trackers/pickman/rafts/active/R0020/final-review-001.md",
				"# Final Review 001\n\nVerdict: approve\n"
			)
			fixture.git(wt, { "add", "-A" })
			fixture.git(wt, { "commit", "-qm", "c0040 work" })
			znOk(wt, { "finish", "c0040" })
			seal.trace(wt, "R0020")

			-- 1. Reject push to main -> zero gh calls happen before/during rollback
			local hook = `{bareRepo}/hooks/pre-receive`
			fs.writeFile(
				hook,
				"#!/bin/sh\nwhile read old new ref; do\n"
					.. '  case "$ref" in refs/heads/main) echo "deny main" >&2; exit 1 ;; esac\n'
					.. "done\nexit 0\n"
			)
			process.exec("chmod", { "+x", hook })
			fs.writeFile(ghLog, "")
			local rejected = zn(wt, { "done", "R0020" })
			t.expect(rejected.ok).toBe(false)
			t.expect(has(rejected.stderr, "could not push")).toBe(true)
			t.expect(trim(fs.readFile(ghLog))).toBe("")
			fs.removeFile(hook)

			-- 2. Allow push to main, fail all post-push gh calls -> done still succeeds and warns on stderr
			fs.writeFile(ghLog, "")
			local landed = zn(wt, { "done", "R0020" }, { GH_FAIL_ALL = "1" })
			t.assert(
				landed.ok,
				`done should not roll back when post-push gh fails: {landed.stderr}{landed.stdout}`
			)
			t.expect(has(landed.stdout, "landed R0020")).toBe(true)
			t.expect(has(landed.stderr, "warning:")).toBe(true)
			fixture.git(f.main, { "fetch", "-q", "origin" })
			local mainSubj = trim(fixture.git(f.main, { "log", "-1", "--format=%s", "origin/main" }))
			t.expect(mainSubj).toBe("R0020: bind c0040")
		end
	)
end)
