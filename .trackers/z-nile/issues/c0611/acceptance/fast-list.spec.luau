--!strict
-- c0611 AC2: z-nile/go/internal/cmd/query/ makes no audit.RunAudit call; `zn list` spawns no git in an in-repo checkout,
-- keeps its filters, item-code errors and shared-number warnings, reads frontmatter only through cli.FrontBlock /
-- cli.LenientFront, and serves unchanged documents from the stat-validated cache in .cache/zn/list-front.v1 while it
-- reads changed ones and ignores a broken or linked cache. Deterministic only: the under-15-ms proof on the real
-- checkout is AC5's check.sh-only script (R0322 final-review-001 F3, F8). Every fixture is removed before it is seeded.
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
local HEADER = "zn-list-front v1 slug,title,type,raft,tributary,status,wont_do,issues"

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function fresh(dir: string): string
	if fs.isDir(dir) then
		fs.removeDir(dir)
	elseif fs.isFile(dir) then
		fs.removeFile(dir)
	end
	fs.writeDir(dir)
	return dir
end

local function prebuiltZn(): string
	local p = process.env.ZN_PREBUILT_ZN or ""
	if p == "" then
		p = `{TOP}/.cache/bin/zn`
	end
	t.assert(
		fs.isFile(p),
		`no built zn ({p}): run this spec through tests/run, which builds <checkout>/.cache/bin/zn from the tree under test`
	)
	return p
end

local function basePath(): string
	return process.env.PATH or "/usr/bin:/bin"
end

local function failingGit(dir: string, log: string)
	fresh(dir)
	if fs.isFile(log) then
		fs.removeFile(log)
	end
	fs.writeFile(`{dir}/git`, `#!/bin/sh\nprintf 'GIT:%s\\n' "$*" >> '{log}'\nexit 99\n`)
	t.assert(process.exec("chmod", { "+x", `{dir}/git` }).ok, "chmod git stub")
end

local function gitCalls(log: string): string
	return if fs.isFile(log) then fs.readFile(log) else ""
end

-- an in-repo checkout: registry, settings, next, two projects, a tributary, rafts (one retired), `count` issues in
-- backlog, active, closed and done, and f0001 sharing c0001's number; committed, so git's index exists
local function seed(repo: string, count: number, withCache: boolean)
	fresh(repo)
	t.assert(process.exec("git", { "init", "-q", "-b", "main", repo }).ok, "git init list fixture")
	fixture.git(repo, { "config", "user.name", "c0611" })
	fixture.git(repo, { "config", "user.email", "c0611@example.invalid" })
	for _, d in
		{
			"z-nile",
			".trackers/z-nile/issues/active",
			".trackers/z-nile/issues/done",
			".trackers/z-nile/rafts/retired/R0005",
			".trackers/z-nile/rafts/R0010",
			".trackers/pickman/issues/done/f0001",
		}
	do
		fs.writeDir(`{repo}/{d}`)
	end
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
	fs.writeFile(
		`{repo}/.trackers/z-nile/rafts/R0010/R0010.md`,
		"---\nid: R0010\ntype: chore\ntitle: Main raft\nslug: main-raft\nissues: [c0001]\ntributary: velocity\ndesign: ready\n---\n"
	)
	fs.writeFile(
		`{repo}/.trackers/z-nile/rafts/retired/R0005/R0005.md`,
		"---\nid: R0005\ntype: chore\ntitle: Retired raft\nslug: retired-raft\nissues: []\nretired: R0010\n---\n"
	)
	for i = 1, count do
		local id = string.format("c%04d", i)
		local folder = `{repo}/.trackers/z-nile/issues/done/{id}`
		local extra = ""
		if i == 1 then
			folder = `{repo}/.trackers/z-nile/issues/{id}`
			extra = "raft: R0010\ntributary: velocity\n"
		elseif i == 2 then
			folder = `{repo}/.trackers/z-nile/issues/active/{id}`
		elseif i == 3 then
			folder = `{repo}/.trackers/z-nile/issues/{id}`
			extra = "status: closed-amber-otter-lynx\nwont_do: superseded\n"
		elseif i == 4 then
			folder = `{repo}/.trackers/z-nile/issues/{id}`
		end
		fs.writeDir(folder)
		fs.writeFile(
			`{folder}/{id}.md`,
			`---\nid: {id}\ntype: chore\ntitle: Item {i}\nslug: item-{i}\n{extra}---\n# {id}\n`
				.. string.rep("body line for a realistic document size\n", 40)
		)
	end
	fs.writeFile(
		`{repo}/.trackers/pickman/issues/done/f0001/f0001.md`,
		"---\nid: f0001\ntype: feature\ntitle: Shared num\nslug: shared-num\nraft:\n---\n"
	)
	fixture.git(repo, { "add", "-A" })
	fixture.git(repo, { "commit", "-q", "-m", "seed" })
	if withCache then
		fs.writeDir(`{repo}/.cache`)
	end
end

type Result = { ok: boolean, code: number, stdout: string, stderr: string }

local function list(zn: string, repo: string, env: { [string]: string }, args: { string }?): Result
	local a = { "list" }
	if args then
		for _, x in args do
			table.insert(a, x)
		end
	end
	return process.exec(zn, a, { cwd = repo, env = env })
end

-- "<seconds>.<nanoseconds>" to a decimal nanosecond string, without floating point
local function nanos(stamp: string): string
	local s, n = string.match(trim(stamp), "^(%d+)%.(%d+)$")
	t.assert(s ~= nil and n ~= nil, `unreadable time stamp {stamp}`)
	local frac = string.sub((n :: string) .. "000000000", 1, 9)
	local out = string.gsub((s :: string) .. frac, "^0+", "")
	return if out == "" then "0" else out
end

-- inode, size, mtime and ctime in nanoseconds, as the cache keys a document (GNU stat, else BSD stat)
local function fileKey(path: string): string
	local gnu = process.exec("stat", { "-c", "%i %s %.9Y %.9Z", path })
	local fields: { string } = {}
	if gnu.ok then
		fields = string.split(trim(gnu.stdout), " ")
	else
		local bsd = process.exec("stat", { "-f", "%i %z %Fm %Fc", path })
		t.assert(bsd.ok, `stat {path} failed: {bsd.stderr}`)
		fields = string.split(trim(bsd.stdout), " ")
	end
	t.assert(#fields == 4, `unexpected stat output for {path}`)
	return `{fields[1]}\t{fields[2]}\t{nanos(fields[3])}\t{nanos(fields[4])}`
end

local C1 = ".trackers/z-nile/issues/c0001/c0001.md"
local C1_FIELDS = "item-1\tCached title\tchore\tR0010\tvelocity\t\t\t"

local function writeCache(repo: string, header: string, line: string)
	fs.writeFile(`{repo}/.cache/zn/list-front.v1`, `{header}\n{line}\n`)
end

return t.spec("c0611 AC2 audit-free, git-free, cached zn list", function(it)
	it(
		"query has no audit call and the prebuilt zn list spawns no git while keeping filters, item-code errors and shared-number warnings",
		function()
			local queryDir = `{TOP}/z-nile/go/internal/cmd/query`
			local scanned = 0
			for _, name in fs.readDir(queryDir) do
				if string.sub(name, -3) == ".go" and string.sub(name, -8) ~= "_test.go" then
					scanned += 1
					local src = fs.readFile(`{queryDir}/{name}`)
					t.expect(has(src, "audit.RunAudit")).toBe(false)
					t.expect(has(src, "znile/internal/cmd/audit")).toBe(false)
				end
			end
			t.assert(scanned > 0, "no Go file found in internal/cmd/query")

			local zn = prebuiltZn()
			local repo = `{BASE}/repo1`
			seed(repo, 20, false)
			local log = `{BASE}/git1.log`
			failingGit(`{BASE}/gitstub1`, log)
			-- both entry paths: as the shim runs it (ZN_LAUNCHER_TOP) and directly, through the front door
			for _, launcher in { repo, "" } do
				local env =
					{ PATH = `{BASE}/gitstub1:{basePath()}`, ZN_LIVE = "off", ZN_LAUNCHER_TOP = launcher }
				local all = list(zn, repo, env)
				t.assert(all.ok, `zn list failed ({all.code}): {all.stderr}`)
				t.expect(has(all.stdout, "R0010")).toBe(true)
				t.expect(has(all.stdout, "R0005  retired")).toBe(true)
				t.expect(has(all.stdout, "c0001  backlog")).toBe(true)
				t.expect(has(all.stdout, "c0002  active")).toBe(true)
				t.expect(has(all.stdout, "c0003")).toBe(false)
				t.expect(has(all.stderr, "warning: number 0001 is used by c0001, f0001")).toBe(true)
				local closed = list(zn, repo, env, { "closed" })
				t.assert(closed.ok, `zn list closed failed: {closed.stderr}`)
				t.expect(has(closed.stdout, "c0003  closed")).toBe(true)
				t.expect(has(closed.stdout, "won't do: superseded")).toBe(true)
				local trib = list(zn, repo, env, { "backlog", "velocity" })
				t.assert(trib.ok, `zn list backlog velocity failed: {trib.stderr}`)
				t.expect(has(trib.stdout, "R0010")).toBe(true)
				t.expect(has(trib.stdout, "c0004")).toBe(false)
				local proj = list(zn, repo, env, { "--project", "pickman" })
				t.assert(proj.ok, `zn list --project pickman failed: {proj.stderr}`)
				t.expect(has(proj.stdout, "c0001")).toBe(false)
				t.expect(gitCalls(log)).toBe("")
			end

			-- item codes: no-document, legacy-name, no-slug, duplicate, with absolute paths
			local env = { PATH = `{BASE}/gitstub1:{basePath()}`, ZN_LIVE = "off", ZN_LAUNCHER_TOP = repo }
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
			local broken = list(zn, repo, absEnv)
			t.expect(broken.code).toBe(1)
			t.expect(has(broken.stderr, "error no-document")).toBe(true)
			t.expect(has(broken.stderr, "error legacy-name")).toBe(true)
			t.expect(has(broken.stderr, `error no-slug {repo}/.trackers/z-nile/issues/c0503`)).toBe(true)
			t.expect(has(broken.stderr, "error duplicate")).toBe(true)
			t.expect(gitCalls(log)).toBe("")
		end
	)

	it(
		"the list cache: a second run reads from it, an edited, renamed or replaced document is read again, a corrupt or foreign cache and a linked .cache/zn are ignored without changing the output",
		function()
			local zn = prebuiltZn()
			local env = { ZN_LIVE = "off", ZN_LAUNCHER_TOP = "" }

			-- no .cache: zn list creates none
			local bare = `{BASE}/repo-nocache`
			seed(bare, 6, false)
			local b = list(zn, bare, env)
			t.assert(b.ok, `zn list failed: {b.stderr}`)
			t.expect(fs.isDir(`{bare}/.cache`)).toBe(false)

			-- a .cache folder: the first run writes the cache with its exact header
			local repo = `{BASE}/repo-cache`
			seed(repo, 6, true)
			local first = list(zn, repo, env)
			t.assert(first.ok, `zn list failed: {first.stderr}`)
			local cacheFile = `{repo}/.cache/zn/list-front.v1`
			t.assert(fs.isFile(cacheFile), "zn list wrote no .cache/zn/list-front.v1")
			t.expect(string.split(fs.readFile(cacheFile), "\n")[1]).toBe(HEADER)

			-- an entry whose key matches the document is served: the cached title shows
			writeCache(repo, HEADER, `{C1}\t{fileKey(`{repo}/{C1}`)}\t{C1_FIELDS}`)
			local served = list(zn, repo, env)
			t.assert(served.ok, `zn list failed: {served.stderr}`)
			t.assert(has(served.stdout, "Cached title"), `cached entry not served:\n{served.stdout}`)

			-- edited: the document is read again
			fs.writeFile(`{repo}/{C1}`, fs.readFile(`{repo}/{C1}`) .. "one more line\n")
			local edited = list(zn, repo, env)
			t.expect(has(edited.stdout, "Cached title")).toBe(false)
			t.expect(has(edited.stdout, "Item 1")).toBe(true)

			-- replaced by a copy with the same content (a new inode): read again
			writeCache(repo, HEADER, `{C1}\t{fileKey(`{repo}/{C1}`)}\t{C1_FIELDS}`)
			local content = fs.readFile(`{repo}/{C1}`)
			fs.writeFile(`{repo}/{C1}.new`, content)
			t.assert(process.exec("mv", { `{repo}/{C1}.new`, `{repo}/{C1}` }).ok, "mv replace")
			local replaced = list(zn, repo, env)
			t.expect(has(replaced.stdout, "Cached title")).toBe(false)
			t.expect(has(replaced.stdout, "Item 1")).toBe(true)

			-- renamed (the item moved to active): the old path's entry is not used for the new path
			writeCache(repo, HEADER, `{C1}\t{fileKey(`{repo}/{C1}`)}\t{C1_FIELDS}`)
			fs.writeDir(`{repo}/.trackers/z-nile/issues/active/c0001`)
			t.assert(
				process.exec("mv", { `{repo}/{C1}`, `{repo}/.trackers/z-nile/issues/active/c0001/c0001.md` }).ok,
				"mv rename"
			)
			fs.removeDir(`{repo}/.trackers/z-nile/issues/c0001`)
			local renamed = list(zn, repo, env)
			t.assert(renamed.ok, `zn list failed: {renamed.stderr}`)
			t.expect(has(renamed.stdout, "Cached title")).toBe(false)
			t.expect(has(renamed.stdout, "c0001  active")).toBe(true)

			-- the listing of a fresh checkout with no cache, then corrupt, foreign and linked caches give the same
			local repo2 = `{BASE}/repo-cache2`
			seed(repo2, 6, true)
			local want = list(zn, repo2, env)
			t.assert(want.ok, `zn list failed: {want.stderr}`)
			fresh(`{repo2}/.cache/zn`)
			local key = fileKey(`{repo2}/{C1}`)
			for _, bad in
				{
					{ HEADER, "garbage without tabs" },
					{ HEADER, `{C1}\t{key}\titem-1\tCached title` },
					{ "zn-list-front v1 slug,title", `{C1}\t{key}\t{C1_FIELDS}` },
					{
						"zn-list-front v2 slug,title,type,raft,tributary,status,wont_do,issues",
						`{C1}\t{key}\t{C1_FIELDS}`,
					},
				}
			do
				writeCache(repo2, bad[1], bad[2])
				local got = list(zn, repo2, env)
				t.expect(got.code).toBe(want.code)
				t.expect(got.stdout).toBe(want.stdout)
			end

			-- a link at .cache/zn, and a link at the cache file: neither is followed, read or written
			local elsewhere = fresh(`{BASE}/elsewhere`)
			fs.writeFile(`{elsewhere}/list-front.v1`, `{HEADER}\n{C1}\t{key}\t{C1_FIELDS}\n`)
			fs.removeDir(`{repo2}/.cache/zn`)
			t.assert(process.exec("ln", { "-s", elsewhere, `{repo2}/.cache/zn` }).ok, "ln -s .cache/zn")
			local viaDirLink = list(zn, repo2, env)
			t.expect(viaDirLink.stdout).toBe(want.stdout)
			t.expect(fs.readDir(elsewhere)).toEqual({ "list-front.v1" })
			t.expect(fs.readFile(`{elsewhere}/list-front.v1`)).toBe(`{HEADER}\n{C1}\t{key}\t{C1_FIELDS}\n`)
			fs.removeFile(`{repo2}/.cache/zn`)
			fs.writeDir(`{repo2}/.cache/zn`)
			t.assert(
				process.exec("ln", { "-s", `{elsewhere}/list-front.v1`, `{repo2}/.cache/zn/list-front.v1` }).ok,
				"ln -s cache file"
			)
			local viaFileLink = list(zn, repo2, env)
			t.expect(viaFileLink.stdout).toBe(want.stdout)
			t.expect(fs.readFile(`{elsewhere}/list-front.v1`)).toBe(`{HEADER}\n{C1}\t{key}\t{C1_FIELDS}\n`)
		end
	)

	it(
		"list's frontmatter comes from cli.FrontBlock with no second parser, and the query and cli Go cases pass and are all listed",
		function()
			local statusPath = `{TOP}/z-nile/go/internal/cmd/cli/status.go`
			t.assert(fs.isFile(statusPath), "missing file: z-nile/go/internal/cmd/cli/status.go")
			local status = fs.readFile(statusPath)
			t.expect(has(status, "func FrontBlock(")).toBe(true)
			local lenient = string.match(status, "func LenientFront%(.-\n}") or ""
			t.assert(lenient ~= "", "missing LenientFront")
			t.expect(has(lenient, "FrontBlock(")).toBe(true)
			local queryDir = `{TOP}/z-nile/go/internal/cmd/query`
			local usesShared = false
			for _, name in fs.readDir(queryDir) do
				if string.sub(name, -3) == ".go" and string.sub(name, -8) ~= "_test.go" then
					local src = fs.readFile(`{queryDir}/{name}`)
					-- the delimiter search lives only in cli: no query file looks for "\n---" itself
					t.assert(not has(src, '"\\n---"'), `{name} searches for the frontmatter delimiter itself`)
					t.expect(has(src, "parseListFront")).toBe(false)
					if has(src, "cli.FrontBlock(") or has(src, "cli.LenientFront(") then
						usesShared = true
					end
				end
			end
			t.expect(usesShared).toBe(true)

			local dir = `{BASE}/go`
			if fs.isDir(dir) then
				fs.removeDir(dir)
			end
			fs.writeDir(BASE)
			t.assert(process.exec("cp", { "-R", `{TOP}/z-nile/go`, dir }).ok, "cp z-nile/go")
			local env = {
				GOCACHE = `{HERE}/.cache/go-build`,
				GOPATH = `{BASE}/gopath`,
				GOTOOLCHAIN = "local",
				GOTELEMETRY = "off",
				GOFLAGS = "-buildvcs=false",
				CGO_ENABLED = "0",
			}
			for _, pkg in
				{
					{ path = "./internal/cmd/cli", names = { "TestFrontBlockMatchesLenientFront" } },
					{
						path = "./internal/cmd/query",
						names = {
							"TestListFrontMatchesLenientFront",
							"TestListCacheHit",
							"TestListCacheMissOnChangedKey",
							"TestListCacheSkipsRacyEntries",
							"TestListCacheIgnoresCorruptOrForeign",
							"TestListCacheFollowsNoLink",
							"TestListCacheNeverCreatesCacheDir",
							"TestListCacheWriteErrorKeepsOutput",
						},
					},
				}
			do
				local listed = process.exec(
					"go",
					{ "test", "-list", ".", pkg.path },
					{ cwd = dir, env = env }
				)
				t.assert(listed.ok, `go test -list {pkg.path} failed:\n{listed.stdout}\n{listed.stderr}`)
				local seen: { [string]: boolean } = {}
				for line in string.gmatch(listed.stdout, "[^\n]+") do
					seen[trim(line)] = true
				end
				for _, name in pkg.names do
					t.assert(seen[name] == true, `{pkg.path} has no test {name}`)
				end
				local run = process.exec(
					"go",
					{ "test", "-count=1", "-run", "^(" .. table.concat(pkg.names, "|") .. ")$", pkg.path },
					{ cwd = dir, env = env }
				)
				t.assert(run.ok, `go test {pkg.path} failed ({run.code}):\n{run.stdout}\n{run.stderr}`)
			end
		end
	)
end)
