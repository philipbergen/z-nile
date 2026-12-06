--!strict
-- R0099 final-review-001 F2: who.batchBlobs wraps child.stdin write/close in pcall inside task.spawn so an early git
-- exit on >64 KB of specs never crashes Lune on Broken pipe; who.fronts falls back to {}, who.sideTrailers respects
-- strict=false vs strict=true, and boardprov.read records git failures in problems while preserving stored rows.
local engine = require("@tests/lib/engine")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local provenance = require("@znile/engine/provenance")
local t = require("@tests/lib/t")
local trail = require("@znile/engine/trail")
local who = require("@znile/engine/who")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local BASE = `{fixture.physical(".")}/.cache/who-batch-failure`

return t.spec("who.batchBlobs and boardprov failure fallbacks", function(it)
	it("catches >128 KB who.batchBlobs failure under pcall with subprocess exit 0", function()
		local nogit = `{BASE}/nogit`
		local runner = `{BASE}/runner`
		if fs.isDir(BASE) then
			fs.removeDir(BASE)
		end
		fs.writeDir(nogit)
		fs.writeDir(runner)
		local init = process.exec("git", { "init", "-q", "-b", "main", runner })
		if not init.ok then
			error(`git init failed: {init.stderr}{init.stdout}`)
		end
		engine.copy(TOP, runner)
		local driver = `{runner}/.cache/batch-probe.luau`
		fs.writeDir(`{runner}/.cache`)
		fs.writeFile(
			driver,
			'local who = require("@znile/engine/who")\n'
				.. "local specs = {}\n"
				.. "for i = 1, 5000 do\n"
				.. '\ttable.insert(specs, string.format("%040x:foo.md", i))\n'
				.. "end\n"
				.. `local ok, err = pcall(who.batchBlobs, specs, {string.format("%q", nogit)})\n`
				.. 'print((if ok then "OK:" else "ERR:") .. tostring(err))\n'
		)
		local r = fixture.exec(runner, "lune", { "run", driver })
		if not r.ok then
			error(`subprocess crashed ({r.code}): {r.stderr}{r.stdout}`)
		end
		t.expect(string.find(r.stdout, "ERR:git cat-file --batch exited with code", 1, true) ~= nil)
			.toBe(true)
		t.expect((string.find(r.stderr, "Broken pipe", 1, true))).toBe(nil)
	end)

	it("who.fronts falls back to empty table on git failure even past 128 KB", function()
		local nogit = `{BASE}/nogit`
		fs.writeDir(nogit)
		local commits: { trail.Commit } = {}
		for i = 1, 3000 do
			table.insert(commits, {
				sha = string.format("%040x", i),
				when = "2026-10-20 12:00",
				time = 0,
				order = i,
				subject = "s",
				author = "Ann",
				email = "ann@example.invalid",
				parents = {},
				trailers = {},
				status = "A",
				path = ".trackers/pickman/issues/c0010/c0010.md",
				doc = true,
			})
		end
		local fronts = who.fronts(commits, nogit)
		t.expect((next(fronts))).toBe(nil)
	end)

	it("who.sideTrailers ignores failure when strict is false and raises when strict is true", function()
		local nogit = `{BASE}/nogit`
		fs.writeDir(nogit)
		local function mergeCommit(): trail.Commit
			return {
				sha = string.rep("a", 40),
				when = "2026-10-20 12:00",
				time = 0,
				order = 1,
				subject = "merge",
				author = "Ann",
				email = "ann@example.invalid",
				parents = { string.rep("b", 40), string.rep("c", 40) },
				trailers = {},
				status = "M",
				path = ".trackers/pickman/issues/c0010/c0010.md",
				doc = true,
			}
		end
		local relaxed = { mergeCommit() }
		who.sideTrailers(relaxed, nogit, false)
		t.expect(relaxed[1].sideTrailers ~= nil and #(relaxed[1].sideTrailers :: { string }) == 0).toBe(true)

		local strict = { mergeCommit() }
		local ok, err = pcall(function()
			who.sideTrailers(strict, nogit, true)
		end)
		t.expect(ok).toBe(false)
		t.expect(string.find(tostring(err), "git log --no-walk exited with code", 1, true) ~= nil).toBe(true)
	end)

	it("boardprov.read records cat-file failure in problems while keeping stored rows", function()
		local dir = `{BASE}/repo`
		local fakebin = `{BASE}/fakebin`
		if fs.isDir(dir) then
			fs.removeDir(dir)
		end
		fs.writeDir(dir)
		fs.writeDir(fakebin)
		local init = process.exec("git", { "init", "-q", "-b", "main", dir })
		if not init.ok then
			error(`git init failed: {init.stderr}{init.stdout}`)
		end
		engine.copy(TOP, dir)
		engine.empty(dir)
		fs.writeFile(`{dir}/.gitignore`, ".cache/\n.worktree/\n")
		local itemDir = `{dir}/.trackers/pickman/issues/c0010`
		fs.writeDir(itemDir)
		fs.writeFile(
			`{itemDir}/c0010.md`,
			"---\nid: c0010\ntype: chore\ntitle: Demo\nslug: demo\nraft: \ndepends_on: []\nemergent: false\ndesign: draft\ncreated: 2026-10-20\nstatus: new-a-b-c\n---\n\n# c0010\n"
		)
		local rec, recErr =
			provenance.record(nil, "c0010", "ranked", "human:Ann", "rank=1", "2026-10-20 12:00")
		if not rec then
			error(`record failed: {recErr}`)
		end
		fs.writeFile(`{itemDir}/provenance.md`, rec)
		fixture.git(dir, { "add", "-A" })
		fixture.git(dir, { "commit", "-q", "-m", "tracker: new c0010 demo" })

		-- wrapper git that fails on `cat-file` so boardprov.read hits who.batchBlobs error
		local realGit = (string.gsub(process.exec("which", { "git" }).stdout, "%s+$", ""))
		fs.writeFile(
			`{fakebin}/git`,
			`#!/usr/bin/env bash\nif [[ "$1" == "cat-file" ]]; then echo "simulated cat-file failure" >&2; exit 128; fi\nexec "{realGit}" "$@"\n`
		)
		local chmod = process.exec("chmod", { "+x", `{fakebin}/git` })
		if not chmod.ok then
			error(`chmod failed: {chmod.stderr}`)
		end

		local driver = `{BASE}/boardprov-probe.luau`
		fs.writeFile(
			driver,
			'local boardprov = require("@znile/engine/boardprov")\n'
				.. "local problems = {}\n"
				.. `local entries = boardprov.read(\{\{ id = "c0010", kind = "issue", dir = {string.format(
					"%q",
					itemDir
				)}, spend = \{\} \}\}, {string.format("%q", dir)}, problems)\n`
				.. 'print("PROBS=" .. table.concat(problems, "|"))\n'
				.. 'local list = entries["c0010"] or {}\n'
				.. 'print("COUNT=" .. tostring(#list))\n'
				.. 'if #list > 0 then print("FIRST=" .. list[1].event .. ":" .. list[1].actor .. ":" .. list[1].detail) end\n'
		)
		local r = fixture.exec(dir, "lune", { "run", driver }, {
			env = { PATH = `{fakebin}:{process.env.PATH or "/usr/bin:/bin"}` },
		})
		if not r.ok then
			error(`boardprov probe failed ({r.code}): {r.stderr}{r.stdout}`)
		end
		t.expect(
			string.find(
				r.stdout,
				"PROBS=board provenance git read failed: git cat-file --batch exited with code 128",
				1,
				true
			) ~= nil
		).toBe(true)
		t.expect(string.find(r.stdout, "COUNT=1", 1, true) ~= nil).toBe(true)
		t.expect(string.find(r.stdout, "FIRST=ranked:human:Ann:rank=1", 1, true) ~= nil).toBe(true)
	end)

	it("cleans up the fixture directory", function()
		if fs.isDir(BASE) then
			fs.removeDir(BASE)
		end
		t.expect(fs.isDir(BASE)).toBe(false)
	end)
end)
