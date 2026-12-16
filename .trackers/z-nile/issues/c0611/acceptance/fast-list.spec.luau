--!strict
-- c0611 AC2: z-nile/go/internal/cmd/query/ makes zero audit.RunAudit calls, compiled Go `zn list`
-- spawns zero git subprocesses locally while preserving filters, CheckItemCodes, and shared-number
-- warnings, and finishes in under 15 ms warm median on a deterministic 250-item fixture.
local datetime = require("@lune/datetime")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = fixture.physical(".") :: string
local BASE = `{HERE}/.cache/c0611-list`

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function buildZn(dir: string): string
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	fs.writeDir(dir)
	local godir = `{dir}/go`
	local cp = process.exec("cp", { "-R", `{TOP}/z-nile/go`, godir })
	t.assert(cp.ok, `cp z-nile/go failed: {cp.stderr}`)
	local home = `{dir}/home`
	fs.writeDir(home)
	local bin = `{dir}/zn`
	local r = process.exec("go", { "build", "-buildvcs=false", "-o", bin, "./cmd/zn" }, {
		cwd = godir,
		env = {
			HOME = home,
			GOCACHE = `{dir}/go-build`,
			GOPATH = `{dir}/gopath`,
			GOTOOLCHAIN = "local",
			GOTELEMETRY = "off",
			CGO_ENABLED = "0",
		},
	})
	t.assert(r.ok, `go build ./cmd/zn failed ({r.code}):\n{r.stdout}\n{r.stderr}`)
	return bin
end

local function initInRepoFixture(repo: string, count: number)
	fs.writeDir(repo)
	t.assert(process.exec("git", { "init", "-q", "-b", "main", repo }).ok, "git init list fixture")
	fixture.git(repo, { "config", "user.name", "c0611" })
	fixture.git(repo, { "config", "user.email", "c0611@example.invalid" })
	fs.writeDir(`{repo}/z-nile`)
	fs.writeDir(`{repo}/.trackers/z-nile/issues/active`)
	fs.writeDir(`{repo}/.trackers/z-nile/issues/done`)
	fs.writeDir(`{repo}/.trackers/z-nile/rafts/retired`)
	fs.writeDir(`{repo}/.trackers/pickman/issues/done`)
	fs.writeFile(
		`{repo}/z-nile/projects.toml`,
		'retired = []\n\n[[project]]\nname = "pickman"\nroot = ".trackers/pickman"\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
	)
	fs.writeFile(`{repo}/z-nile/settings.toml`, '[tracker]\nmode = "in-repo"\n')
	fs.writeFile(`{repo}/.trackers/next`, "issue 9000 alpha-bravo-charlie\nraft 900 delta-echo-foxtrot\n")
	fs.writeFile(
		`{repo}/.trackers/z-nile/tributaries.toml`,
		'[[tributary]]\nname = "velocity"\npurpose = "Speed"\n'
	)
	fs.writeDir(`{repo}/.trackers/z-nile/rafts/R0010`)
	fs.writeFile(
		`{repo}/.trackers/z-nile/rafts/R0010/R0010.md`,
		"---\nid: R0010\ntype: chore\ntitle: Main raft\nslug: main-raft\nissues: [c0001]\ntributary: velocity\ndesign: ready\n---\n"
	)
	fs.writeDir(`{repo}/.trackers/z-nile/rafts/retired/R0005`)
	fs.writeFile(
		`{repo}/.trackers/z-nile/rafts/retired/R0005/R0005.md`,
		"---\nid: R0005\ntype: chore\ntitle: Retired raft\nslug: retired-raft\nissues: []\nretired: R0010\n---\n"
	)

	-- Seed backlog, active, closed, and done items up to `count`
	for i = 1, count do
		local id = string.format("c%04d", i)
		local folder: string
		local extra = ""
		if i == 1 then
			folder = `{repo}/.trackers/z-nile/issues/{id}`
			extra = "raft: R0010\ntributary: velocity\n"
		elseif i == 2 then
			folder = `{repo}/.trackers/z-nile/issues/active/{id}`
		elseif i == 3 then
			folder = `{repo}/.trackers/z-nile/issues/{id}`
			extra = "status: closed-amber-otter-lynx\nwont_do: superseded\n"
		else
			folder = `{repo}/.trackers/z-nile/issues/done/{id}`
		end
		fs.writeDir(folder)
		fs.writeFile(
			`{folder}/{id}.md`,
			`---\nid: {id}\ntype: chore\ntitle: Item {i}\nslug: item-{i}\n{extra}---\n# {id}\n`
				.. string.rep("body line for realistic document size\n", 40)
		)
	end
	-- Shared-number pair: f0001 shares 0001 with c0001
	fs.writeDir(`{repo}/.trackers/pickman/issues/done/f0001`)
	fs.writeFile(
		`{repo}/.trackers/pickman/issues/done/f0001/f0001.md`,
		"---\nid: f0001\ntype: feature\ntitle: Shared num\nslug: shared-num\nraft:\n---\n"
	)
end

return t.spec("c0611 AC2 fast audit-free zn list", function(it)
	it(
		"query package has zero audit.RunAudit calls and Go zn list runs with zero git spawns while preserving filters, CheckItemCodes, and shared-number warnings",
		function()
			local queryDir = `{TOP}/z-nile/go/internal/cmd/query`
			t.assert(fs.isDir(queryDir), "missing query package")
			for _, name in fs.readDir(queryDir) do
				if string.sub(name, -3) == ".go" and string.sub(name, -8) ~= "_test.go" then
					local src = fs.readFile(`{queryDir}/{name}`)
					t.expect(has(src, "audit.RunAudit")).toBe(false)
					t.expect(has(src, "znile/internal/cmd/audit")).toBe(false)
				end
			end

			local zn = buildZn(`{BASE}/build1`)
			local repo = `{BASE}/repo1`
			initInRepoFixture(repo, 20)

			local stubDir = `{BASE}/gitstub1`
			local gitLog = `{BASE}/git1.log`
			fs.writeDir(stubDir)
			fs.writeFile(
				`{stubDir}/git`,
				'#!/bin/sh\nprintf "GIT:%s\\n" "$*" >> "' .. gitLog .. '"\nexit 99\n'
			)
			t.assert(process.exec("chmod", { "+x", `{stubDir}/git` }).ok, "chmod git stub")
			local env = { PATH = `{stubDir}:{process.env.PATH or "/usr/bin:/bin"}`, ZN_LIVE = "off" }

			local rAll = process.exec(zn, { "list" }, { cwd = repo, env = env })
			t.assert(rAll.ok, `zn list failed ({rAll.code}): {rAll.stderr}`)
			t.expect(has(rAll.stdout, "R0010")).toBe(true)
			t.expect(has(rAll.stdout, "R0005  retired")).toBe(true)
			t.expect(has(rAll.stdout, "c0001  backlog")).toBe(true)
			t.expect(has(rAll.stdout, "c0002  active")).toBe(true)
			t.expect(has(rAll.stdout, "c0003")).toBe(false)
			t.expect(has(rAll.stderr, "warning: number 0001 is used by c0001, f0001")).toBe(true)

			local rClosed = process.exec(zn, { "list", "closed" }, { cwd = repo, env = env })
			t.assert(rClosed.ok, `zn list closed failed: {rClosed.stderr}`)
			t.expect(has(rClosed.stdout, "c0003  closed")).toBe(true)
			t.expect(has(rClosed.stdout, "won't do: superseded")).toBe(true)

			local rTrib = process.exec(zn, { "list", "backlog", "velocity" }, { cwd = repo, env = env })
			t.assert(rTrib.ok, `zn list backlog velocity failed: {rTrib.stderr}`)
			t.expect(has(rTrib.stdout, "R0010")).toBe(true)
			t.expect(has(rTrib.stdout, "c0001")).toBe(false)

			-- Zero git subprocess spawns across every zn list invocation
			t.expect(fs.isFile(gitLog)).toBe(false)

			-- CheckItemCodes: no-document, legacy-name, no-slug, duplicate + ZN_ABSOLUTE_PATHS=1
			fs.writeDir(`{repo}/.trackers/z-nile/issues/c0501`)
			fs.writeFile(`{repo}/.trackers/z-nile/issues/c0501/readme.txt`, "x\n")
			fs.writeDir(`{repo}/.trackers/z-nile/issues/c0502`)
			fs.writeFile(`{repo}/.trackers/z-nile/issues/c0502/c0502-old.md`, "x\n")
			fs.writeDir(`{repo}/.trackers/z-nile/issues/c0503`)
			fs.writeFile(`{repo}/.trackers/z-nile/issues/c0503/c0503.md`, "no front\n")
			fs.writeDir(`{repo}/.trackers/z-nile/issues/active/c0001`)
			fs.writeFile(
				`{repo}/.trackers/z-nile/issues/active/c0001/c0001.md`,
				"---\nid: c0001\nslug: dup\n---\n"
			)

			local absEnv = table.clone(env)
			absEnv.ZN_ABSOLUTE_PATHS = "1"
			local rBroken = process.exec(zn, { "list" }, { cwd = repo, env = absEnv })
			t.expect(rBroken.code).toBe(1)
			t.expect(has(rBroken.stderr, "error no-document")).toBe(true)
			t.expect(has(rBroken.stderr, "error legacy-name")).toBe(true)
			t.expect(has(rBroken.stderr, `error no-slug {repo}/.trackers/z-nile/issues/c0503`)).toBe(true)
			t.expect(has(rBroken.stderr, "error duplicate")).toBe(true)
			t.expect(fs.isFile(gitLog)).toBe(false)
		end
	)

	it(
		"compiled Go zn list finishes in under 15 ms warm median on a 250-item fixture with zero git spawns",
		function()
			local zn = buildZn(`{BASE}/build2`)
			local repo = `{BASE}/repo250`
			initInRepoFixture(repo, 250)

			local stubDir = `{BASE}/gitstub2`
			local gitLog = `{BASE}/git2.log`
			fs.writeDir(stubDir)
			fs.writeFile(
				`{stubDir}/git`,
				'#!/bin/sh\nprintf "GIT:%s\\n" "$*" >> "' .. gitLog .. '"\nexit 99\n'
			)
			t.assert(process.exec("chmod", { "+x", `{stubDir}/git` }).ok, "chmod git stub")
			local env = { PATH = `{stubDir}:{process.env.PATH or "/usr/bin:/bin"}`, ZN_LIVE = "off" }

			-- Warmup (macOS binary launch + page cache)
			local warm = process.exec(zn, { "list" }, { cwd = repo, env = env })
			t.assert(warm.ok, `warmup zn list failed ({warm.code}): {warm.stderr}`)
			t.expect(fs.isFile(gitLog)).toBe(false)

			local times: { number } = {}
			for _ = 1, 5 do
				local t0 = datetime.now().unixTimestampMillis
				local r = process.exec(zn, { "list" }, { cwd = repo, env = env })
				local dt = datetime.now().unixTimestampMillis - t0
				t.assert(r.ok, `timed zn list failed ({r.code}): {r.stderr}`)
				table.insert(times, dt)
			end
			table.sort(times)
			local medianMs = times[3]
			t.assert(
				medianMs < 15,
				`expected warm median zn list < 15 ms on 250-item fixture, got {medianMs} ms (samples: {times[1]}, {times[2]}, {times[3]}, {times[4]}, {times[5]})`
			)
			t.expect(fs.isFile(gitLog)).toBe(false)
		end
	)
end)
