--!strict
-- R0099 final-review-001 F1: mergerecords.settleRebaseStop settles by item id across REBASE_HEAD^/REBASE_HEAD/HEAD,
-- writes the united record beside `<id>/<id>.md` in the current index (even when main moved the folder), rejects
-- cross-item rename pairing on renumber, and rejects a compaction crossing a changed record leaving the index intact.
local engine = require("@tests/lib/engine")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local provenance = require("@znile/engine/provenance")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local BASE = `{fixture.physical(".")}/.cache/provenance-rebase`
local ISSUES = ".trackers/pickman/issues"

local function doc(id: string, title: string): string
	return `---\nid: {id}\ntype: chore\ntitle: {title}\nslug: {id}\nraft: \ndepends_on: []\nemergent: false\ndesign: draft\ncreated: 2026-10-20\nstatus: new-a-b-c\n---\n\n# {id}: {title}\n`
end

local function append(text: string?, id: string, who: string, detail: string, when: string): string
	local out, why = provenance.record(text, id, "ranked", `human:{who}`, detail, when)
	if not out then
		error(`record failed: {why}`)
	end
	return out
end

local function makeRepo(name: string): string
	local dir = `{BASE}/{name}`
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	fs.writeDir(dir)
	local init = process.exec("git", { "init", "-q", "-b", "main", dir })
	if not init.ok then
		error(`git init failed: {init.stderr}{init.stdout}`)
	end
	engine.copy(TOP, dir)
	engine.empty(dir)
	fs.writeFile(`{dir}/.gitignore`, ".cache/\n.worktree/\n")
	fs.writeFile(`{dir}/.trackers/next`, "issue 5000 quiet-copper-falcon\nraft 5000 quiet-copper-falcon\n")
	return dir
end

local function commitAll(dir: string, message: string)
	fixture.git(dir, { "add", "-A" })
	fixture.git(dir, { "commit", "-q", "-m", message })
end

local function runSettle(dir: string): (boolean, string)
	local driver = `{dir}/.cache/settle-driver.luau`
	fs.writeDir(`{dir}/.cache`)
	fs.writeFile(
		driver,
		'local mr = require("@znile/engine/mergerecords")\n'
			.. "local ok, why = mr.settleRebaseStop()\n"
			.. 'print((if ok then "OK:" else "FAIL:") .. (why or ""))\n'
	)
	local r = fixture.exec(dir, "lune", { "run", driver })
	if not r.ok then
		error(`settle driver failed ({r.code}): {r.stderr}{r.stdout}`, 2)
	end
	local line = (string.gsub(r.stdout, "%s+$", ""))
	if string.sub(line, 1, 3) == "OK:" then
		return true, string.sub(line, 4)
	end
	return false, string.sub(line, 6)
end

local function runAudit(dir: string): fixture.Result
	return fixture.exec(dir, "bash", { "zn", "audit" })
end

return t.spec("mergerecords.settleRebaseStop by item id", function(it)
	it("writes the united record into main's moved folder and passes audit", function()
		local dir = makeRepo("main-move")
		local baseRec = append(nil, "c0020", "Base", "rank=1", "2026-10-20 01:00")
		fs.writeDir(`{dir}/{ISSUES}/c0020`)
		fs.writeFile(`{dir}/{ISSUES}/c0020/c0020.md`, doc("c0020", "Twenty"))
		fs.writeFile(`{dir}/{ISSUES}/c0020/provenance.md`, baseRec)
		commitAll(dir, "seed")
		local baseSha = fixture.git(dir, { "rev-parse", "HEAD" })

		-- layer appends 1 row in the old backlog folder
		fixture.git(dir, { "checkout", "-q", "-b", "layer" })
		local layerRec = append(baseRec, "c0020", "Layer", "rank=9", "2026-10-20 09:00")
		fs.writeFile(`{dir}/{ISSUES}/c0020/provenance.md`, layerRec)
		commitAll(dir, "layer append")

		-- main moves c0020 to done/ and appends 6 rows (below git's 50% rename similarity)
		fixture.git(dir, { "checkout", "-q", "main" })
		fs.writeDir(`{dir}/{ISSUES}/done`)
		fixture.git(dir, { "mv", `{ISSUES}/c0020`, `{ISSUES}/done/c0020` })
		fs.writeFile(
			`{dir}/{ISSUES}/done/c0020/c0020.md`,
			(string.gsub(doc("c0020", "Twenty"), "status: new%-a%-b%-c", "status: done"))
		)
		local mainRec = baseRec
		for i = 2, 7 do
			mainRec = append(mainRec, "c0020", `Main{i}`, `rank={i}`, `2026-10-20 0{i}:00`)
		end
		fs.writeFile(`{dir}/{ISSUES}/done/c0020/provenance.md`, mainRec)
		commitAll(dir, "main move and append")

		fixture.git(dir, { "checkout", "-q", "layer" })
		local rb =
			fixture.exec(dir, "git", { "-c", "rerere.enabled=false", "rebase", "--onto", "main", baseSha })
		t.expect(rb.ok).toBe(false)

		local ok, why = runSettle(dir)
		t.expect(ok).toBe(true)
		t.expect(why).toBe("")
		local cont = fixture.exec(dir, "git", { "rebase", "--continue" }, { env = { GIT_EDITOR = "true" } })
		if not cont.ok then
			error(`rebase --continue failed: {cont.stderr}{cont.stdout}`)
		end

		t.expect(fs.isFile(`{dir}/{ISSUES}/c0020/provenance.md`)).toBe(false)
		t.expect(fs.isFile(`{dir}/{ISSUES}/done/c0020/provenance.md`)).toBe(true)
		local united = fs.readFile(`{dir}/{ISSUES}/done/c0020/provenance.md`)
		local rows, parseWhy = provenance.parse(united)
		t.expect(parseWhy).toBe(nil)
		t.expect(rows ~= nil and #rows == 8).toBe(true)
		t.expect((rows :: { provenance.Row })[1].actor).toBe("human:Base")
		t.expect((rows :: { provenance.Row })[7].actor).toBe("human:Main7")
		t.expect((rows :: { provenance.Row })[8].actor).toBe("human:Layer")

		local aud = runAudit(dir)
		if not aud.ok then
			error(`audit failed: {aud.stderr}{aud.stdout}`)
		end
	end)

	it("refuses cross-item rename pairing on renumber and leaves index untouched", function()
		local dir = makeRepo("renumber-pair")
		local baseRec = append(nil, "c0020", "Base1", "rank=1", "2026-10-20 01:00")
		baseRec = append(baseRec, "c0020", "Base2", "rank=2", "2026-10-20 02:00")
		fs.writeDir(`{dir}/{ISSUES}/c0020`)
		fs.writeFile(`{dir}/{ISSUES}/c0020/c0020.md`, doc("c0020", "Twenty"))
		fs.writeFile(`{dir}/{ISSUES}/c0020/provenance.md`, baseRec)
		commitAll(dir, "seed")
		local baseSha = fixture.git(dir, { "rev-parse", "HEAD" })

		fixture.git(dir, { "checkout", "-q", "-b", "layer" })
		fs.writeFile(
			`{dir}/{ISSUES}/c0020/provenance.md`,
			append(baseRec, "c0020", "Layer", "rank=3", "2026-10-20 03:00")
		)
		commitAll(dir, "layer append")

		-- main renumbers c0020 -> c0030 and appends a row
		fixture.git(dir, { "checkout", "-q", "main" })
		fixture.git(dir, { "rm", "-rf", "-q", `{ISSUES}/c0020` })
		fs.writeDir(`{dir}/{ISSUES}/c0030`)
		fs.writeFile(`{dir}/{ISSUES}/c0030/c0030.md`, doc("c0030", "Thirty"))
		local renamed = (string.gsub(baseRec, "# Provenance: c0020", "# Provenance: c0030", 1))
		renamed = append(renamed, "c0030", "Main", "rank=4", "2026-10-20 04:00")
		fs.writeFile(`{dir}/{ISSUES}/c0030/provenance.md`, renamed)
		commitAll(dir, "main renumber c0020 -> c0030")

		fixture.git(dir, { "checkout", "-q", "layer" })
		local rb =
			fixture.exec(dir, "git", { "-c", "rerere.enabled=false", "rebase", "--onto", "main", baseSha })
		t.expect(rb.ok).toBe(false)
		local beforeUnmerged = fixture.git(dir, { "ls-files", "-u" })

		local ok, why = runSettle(dir)
		t.expect(ok).toBe(false)
		t.expect(string.find(why, "c0020", 1, true) ~= nil).toBe(true)
		t.expect(fixture.git(dir, { "ls-files", "-u" })).toBe(beforeUnmerged)
	end)

	it("refuses rebase across a compaction on main and leaves index untouched", function()
		local dir = makeRepo("compaction")
		local rec20 = append(nil, "c0020", "Base20", "rank=1", "2026-10-20 01:00")
		local rec30 = append(nil, "c0030", "Base30", "rank=2", "2026-10-20 02:00")
		fs.writeDir(`{dir}/{ISSUES}/c0020`)
		fs.writeFile(`{dir}/{ISSUES}/c0020/c0020.md`, doc("c0020", "Twenty"))
		fs.writeFile(`{dir}/{ISSUES}/c0020/provenance.md`, rec20)
		fs.writeDir(`{dir}/{ISSUES}/c0030`)
		fs.writeFile(`{dir}/{ISSUES}/c0030/c0030.md`, doc("c0030", "Thirty"))
		fs.writeFile(`{dir}/{ISSUES}/c0030/provenance.md`, rec30)
		commitAll(dir, "seed")
		local baseSha = fixture.git(dir, { "rev-parse", "HEAD" })

		-- layer appends a row to pre-compaction c0020
		fixture.git(dir, { "checkout", "-q", "-b", "layer" })
		fs.writeFile(
			`{dir}/{ISSUES}/c0020/provenance.md`,
			append(rec20, "c0020", "OldTwentyRow", "rank=9", "2026-10-20 09:00")
		)
		commitAll(dir, "layer append pre-compaction c0020")

		-- main compacts c0020 -> c0001 and c0030 -> c0020
		fixture.git(dir, { "checkout", "-q", "main" })
		fixture.git(dir, { "rm", "-rf", "-q", `{ISSUES}/c0020`, `{ISSUES}/c0030` })
		fs.writeDir(`{dir}/{ISSUES}/c0001`)
		fs.writeFile(`{dir}/{ISSUES}/c0001/c0001.md`, doc("c0001", "Twenty"))
		fs.writeFile(
			`{dir}/{ISSUES}/c0001/provenance.md`,
			(string.gsub(rec20, "# Provenance: c0020", "# Provenance: c0001", 1))
		)
		fs.writeDir(`{dir}/{ISSUES}/c0020`)
		fs.writeFile(`{dir}/{ISSUES}/c0020/c0020.md`, doc("c0020", "Thirty"))
		local new20 = (string.gsub(rec30, "# Provenance: c0030", "# Provenance: c0020", 1))
		fs.writeFile(`{dir}/{ISSUES}/c0020/provenance.md`, new20)
		fs.writeFile(`{dir}/.trackers/compaction.txt`, "# base deadbeef\nc0020 c0001\nc0030 c0020\n")
		commitAll(dir, "main compaction")

		fixture.git(dir, { "checkout", "-q", "layer" })
		local rb =
			fixture.exec(dir, "git", { "-c", "rerere.enabled=false", "rebase", "--onto", "main", baseSha })
		t.expect(rb.ok).toBe(false)
		local beforeUnmerged = fixture.git(dir, { "ls-files", "-u" })

		local ok, why = runSettle(dir)
		t.expect(ok).toBe(false)
		t.expect(string.find(why, "compaction", 1, true) ~= nil).toBe(true)
		t.expect(fixture.git(dir, { "ls-files", "-u" })).toBe(beforeUnmerged)
	end)

	it("cleans up the fixture directory", function()
		if fs.isDir(BASE) then
			fs.removeDir(BASE)
		end
		t.expect(fs.isDir(BASE)).toBe(false)
	end)
end)
