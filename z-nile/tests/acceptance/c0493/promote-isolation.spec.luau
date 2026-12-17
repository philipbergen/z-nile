--!strict
-- c0493 AC3: `./zn promote-check` runs spec-isolation.spec.luau on copied acceptance specs for both z-nile and
-- non-z-nile (pickman) issues, fails closed on any non-exempt .cache/<dir> collision, passes for unique or exempt
-- runtime folders, cleans up transient promoted copies, and reports `type check + meta + spec-isolation` in usage
-- and dry-run banners.
-- Requires only @lune/* and @tests/lib/* (c0460). Fixture lives under .cache/c0493-promote.
local engine = require("@tests/lib/engine")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local ACC = "tests/" .. "acceptance/" -- in two parts so compaction does not rewrite fixture test data
local CACHE = "." .. "cache" -- spelled apart so c0049 does not treat fixture strings as shared dirs
local REQ = "req" .. "uire" -- keeps literal require text out of this file (graph scanner)

local ID: { [string]: string } = {
	GIT_AUTHOR_NAME = "c0493-promote",
	GIT_AUTHOR_EMAIL = "c0493-promote@example.invalid",
	GIT_COMMITTER_NAME = "c0493-promote",
	GIT_COMMITTER_EMAIL = "c0493-promote@example.invalid",
}

type Result = { ok: boolean, code: number, stdout: string, stderr: string }

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local BASE = `{fixture.physical(".") :: string}/.cache/c0493-promote`
local WORK = `{BASE}/work`

local function must(r: Result, what: string): string
	if not r.ok then
		error(`{what} failed ({r.code}): {r.stderr}{r.stdout}`, 2)
	end
	return r.stdout
end

local function write(path: string, text: string)
	local parent = string.match(path, "^(.*)/[^/]+$")
	if parent then
		fs.writeDir(`{WORK}/{parent}`)
	end
	fs.writeFile(`{WORK}/{path}`, text)
end

local function issueDoc(id: string, kind: string): string
	return table.concat({
		"---",
		`id: {id}`,
		`type: {kind}`,
		`title: {id}`,
		`slug: {id}`,
		"raft: ",
		"depends_on: []",
		"emergent: false",
		"design: ready",
		"created: 2026-11-30",
		"status: prepared-quiet-copper-falcon",
		"---",
		"",
		`# {id}`,
		"",
	}, "\n")
end

local function specUsing(cacheDir: string): string
	return table.concat({
		"--!strict",
		`local t = {REQ}("@tests/lib/t")`,
		`local dir = "{CACHE}/{cacheDir}"`,
		'return t.spec("fixture", function(it)',
		'\tit("holds", function()',
		'\t\tt.expect(type(dir)).toBe("string")',
		"\tend)",
		"end)",
		"",
	}, "\n")
end

local function promote(id: string): Result
	return fixture.exec(WORK, "bash", { "scripts/tracker.sh", "promote-check", id }, { env = ID })
end

return t.spec("c0493 promote-check runs spec-isolation across projects", function(it)
	it("sets up a clone with an existing spec owning a cache folder and four prepared issues", function()
		if fs.isDir(BASE) then
			fs.removeDir(BASE)
		end
		fs.writeDir(BASE)
		must(process.exec("git", { "clone", "-q", "--no-hardlinks", TOP, WORK }), "clone")
		must(fixture.exec(WORK, "git", { "remote", "remove", "origin" }), "remote remove")
		local args = { "ls-files", "-co", "--exclude-standard" }
		for _, p in engine.PATHSPECS do
			table.insert(args, p)
		end
		for path in string.gmatch(must(process.exec("git", args, { cwd = TOP }), "ls-files"), "[^\n]+") do
			if fs.isFile(`{TOP}/{path}`) then
				write(path, fs.readFile(`{TOP}/{path}`))
			end
		end
		engine.empty(WORK)
		-- Plant one existing spec owning a non-exempt fixture directory
		write("z-nile/tests/tooling/c0493-owner.spec.luau", specUsing("c0493-taken-dir"))
		-- z-nile colliding issue (high synthetic ids that never exist under tests/acceptance/)
		write(".trackers/z-nile/issues/c9910/c9910.md", issueDoc("c9910", "chore"))
		write(".trackers/z-nile/issues/c9910/acceptance/collide.spec.luau", specUsing("c0493-taken-dir"))
		-- z-nile clean issue using an exempt runtime folder (approve)
		write(".trackers/z-nile/issues/c9920/c9920.md", issueDoc("c9920", "chore"))
		write(".trackers/z-nile/issues/c9920/acceptance/clean.spec.luau", specUsing("approve"))
		-- pickman colliding issue (cross-project collision against z-nile/tests/tooling/c0493-owner.spec.luau)
		write(".trackers/pickman/issues/f9930/f9930.md", issueDoc("f9930", "feature"))
		write(".trackers/pickman/issues/f9930/acceptance/collide.spec.luau", specUsing("c0493-taken-dir"))
		-- pickman clean issue
		write(".trackers/pickman/issues/f9940/f9940.md", issueDoc("f9940", "feature"))
		write(".trackers/pickman/issues/f9940/acceptance/clean.spec.luau", specUsing("c0493-unique-pickman"))
		must(fixture.exec(WORK, "git", { "add", "-A" }, { env = ID }), "add")
		must(
			fixture.exec(
				WORK,
				"git",
				{ "commit", "-qm", "c0493 promote fixture", "--allow-empty" },
				{ env = ID }
			),
			"commit"
		)
	end)

	it("AC3: usage text and promote-check banner state type check + meta + spec-isolation", function()
		local help = fixture.exec(WORK, "bash", { "scripts/tracker.sh", "--help" }, { env = ID })
		local helpText = help.stdout .. help.stderr
		t.expect(string.find(helpText, "  promote-check <R-id|issue-id>", 1, true) ~= nil).toBe(true)
		t.expect(string.find(helpText, "type check + meta + spec-isolation?", 1, true) ~= nil).toBe(true)
		-- c0441 override: done banner moved to z-nile/engine/cmd/done.luau
		-- c0524 override: and to the Go done command, z-nile/go/internal/cmd/done/done.go (the Luau engine is deleted)
		local mainText = fs.readFile(`{TOP}/z-nile/go/internal/cmd/done/done.go`)
		t.expect(
			string.find(
				mainText,
				"promoted acceptance specs: type check + meta + spec-isolation + run",
				1,
				true
			) ~= nil
		).toBe(true)
	end)

	it(
		"AC3: fails on a z-nile acceptance spec that collides on a non-exempt cache dir and cleans up",
		function()
			local r = promote("c9910")
			t.expect(r.ok).toBe(false)
			t.expect(string.find(r.stdout, "type check + meta + spec-isolation", 1, true) ~= nil).toBe(true)
			t.expect(string.find(r.stdout, "\ncopied 1 acceptance specs\n", 1, true) ~= nil).toBe(true)
			t.expect(string.find(r.stdout .. r.stderr, "c0493-taken-dir used by", 1, true) ~= nil).toBe(true)
			t.expect(fs.isDir(`{WORK}/z-nile/{ACC}c9910`)).toBe(false)
		end
	)

	it("AC3: passes on a z-nile acceptance spec using an exempt runtime folder and cleans up", function()
		local r = promote("c9920")
		if not r.ok then
			error(`expected promote-check c9920 to pass:\n{r.stdout}{r.stderr}`)
		end
		t.expect(string.find(r.stdout, "type check + meta + spec-isolation", 1, true) ~= nil).toBe(true)
		t.expect(string.find(r.stdout, "\ncopied 1 acceptance specs\n", 1, true) ~= nil).toBe(true)
		t.expect(string.find(r.stdout, "promote-check OK", 1, true) ~= nil).toBe(true)
		t.expect(fs.isDir(`{WORK}/z-nile/{ACC}c9920`)).toBe(false)
	end)

	it("AC3: fails on a pickman acceptance spec that collides across projects and cleans up", function()
		local r = promote("f9930")
		t.expect(r.ok).toBe(false)
		t.expect(string.find(r.stdout, "\ncopied 1 acceptance specs\n", 1, true) ~= nil).toBe(true)
		t.expect(string.find(r.stdout .. r.stderr, "c0493-taken-dir used by", 1, true) ~= nil).toBe(true)
		t.expect(fs.isDir(`{WORK}/pickman/{ACC}f9930`)).toBe(false)
	end)

	it("AC3: passes on a pickman acceptance spec with a unique cache dir and cleans up", function()
		local r = promote("f9940")
		if not r.ok then
			error(`expected promote-check f9940 to pass:\n{r.stdout}{r.stderr}`)
		end
		t.expect(string.find(r.stdout, "\ncopied 1 acceptance specs\n", 1, true) ~= nil).toBe(true)
		t.expect(string.find(r.stdout, "promote-check OK", 1, true) ~= nil).toBe(true)
		t.expect(fs.isDir(`{WORK}/pickman/{ACC}f9940`)).toBe(false)
	end)

	it("cleans up", function()
		fs.removeDir(BASE)
	end)
end)
