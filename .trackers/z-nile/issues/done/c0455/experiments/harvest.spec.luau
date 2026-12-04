--!strict
-- c0455 AC10's check (harvest-diff.sh; one-time, run by check.sh only, never promoted): the harvest.md files that existed at the base and were edited or deleted since,
-- except c0455's own and its raft's. Fixture repository under .cache/c0455-harvest (tests/lib/fixture): every write is in
-- it, committing as an example.invalid identity; nothing else is written.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local DIR = ".cache/c0455-harvest"
local here = string.match(debug.info(1, "s") :: string, "^(.*)/[^/]+$") or "."

local function put(path: string, text: string)
	local full = `{DIR}/{path}`
	local parent = string.match(full, "^(.*)/[^/]+$") :: string
	fs.writeDir(parent)
	fs.writeFile(full, text)
end
local function commit(message: string)
	fixture.git(DIR, { "add", "-A" })
	fixture.git(
		DIR,
		{ "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "-m", message }
	)
end
local function run(...: string): { string }
	local args = { `{here}/harvest-diff.sh` }
	for _, a in { ... } do
		table.insert(args, a)
	end
	local base = fixture.git(DIR, { "rev-parse", "base" })
	table.insert(args, 2, base)
	local r = fixture.exec(DIR, "bash", args)
	if not r.ok then
		error(`harvest-diff.sh failed: {r.stderr}`)
	end
	local out: { string } = {}
	for line in string.gmatch(r.stdout, "[^\n]+") do
		table.insert(out, line)
	end
	return out
end

return t.spec("c0455 AC10: no existing harvest.md is edited", function(it)
	it("sets up a fixture repository whose base holds three harvest.md files", function()
		if fs.isDir(DIR) then
			fs.removeDir(DIR)
		end
		fs.writeDir(DIR)
		local init = process.exec("git", { "init", "-q", "-b", "main", DIR })
		t.expect(init.ok).toBe(true)
		put("z-nile/.tracker/issues/c0455/harvest.md", "- note a (erred z-design): one-off: x\n")
		put("z-nile/.tracker/rafts/active/R0150/harvest.md", "- note a (erred z-design): one-off: x\n")
		put("z-nile/.tracker/issues/c0200/harvest.md", "- note a (erred z-design): one-off: x\n")
		put("z-nile/.tracker/rafts/R0160/harvest.md", "- note a (erred z-design): one-off: x\n")
		commit("base")
		fixture.git(DIR, { "tag", "base" })
	end)

	it("an edit of c0455's own and its raft's harvest.md passes", function()
		put(
			"z-nile/.tracker/issues/c0455/harvest.md",
			"- note a (erred z-design): one-off: x\n- note b (erred z-design): one-off: y\n"
		)
		put(
			"z-nile/.tracker/rafts/active/R0150/harvest.md",
			"- note a (erred z-design): one-off: x\n- note b (erred z-design): one-off: y\n"
		)
		commit("own edits")
		t.expect(run("c0455", "R0150")).toEqual({})
	end)

	it("an edit of another item's harvest.md is listed, and so is another raft's", function()
		put("z-nile/.tracker/issues/c0200/harvest.md", "edited\n")
		put("z-nile/.tracker/rafts/R0160/harvest.md", "edited\n")
		commit("edits")
		t.expect(run("c0455", "R0150")).toEqual({
			"z-nile/.tracker/issues/c0200/harvest.md",
			"z-nile/.tracker/rafts/R0160/harvest.md",
		})
	end)

	it(
		"without the raft's id its harvest.md is listed too, which is why the caller fails closed on an empty raft:",
		function()
			t.expect(#run("c0455") >= 3).toBe(true)
		end
	)

	it("a deleted harvest.md is listed, and a moved one is listed as the deleted old path", function()
		fixture.git(DIR, { "rm", "-q", "z-nile/.tracker/issues/c0200/harvest.md" })
		fixture.git(
			DIR,
			{ "mv", "z-nile/.tracker/rafts/R0160/harvest.md", "z-nile/.tracker/rafts/R0160/old-harvest.md" }
		)
		commit("delete and rename")
		local out = run("c0455", "R0150")
		t.expect(table.find(out, "z-nile/.tracker/issues/c0200/harvest.md") ~= nil).toBe(true)
		t.expect(table.find(out, "z-nile/.tracker/rafts/R0160/harvest.md") ~= nil).toBe(true)
	end)

	it("a new harvest.md is not listed", function()
		put("z-nile/.tracker/issues/c0300/harvest.md", "new\n")
		commit("new item")
		for _, line in run("c0455", "R0150") do
			t.expect(string.find(line, "c0300", 1, true)).toBe(nil)
		end
	end)
end)
