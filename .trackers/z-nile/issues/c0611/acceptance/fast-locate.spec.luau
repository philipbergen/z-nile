--!strict
-- c0611 AC3: host.LocalGitPlaces resolves plain repositories, subfolders and linked worktrees with no git child and
-- answers PlaceUnknown for every anomaly the Design's 3.1 lists; host.Locate, gitRepoTop and gitCommonDir spawn no git
-- on PlaceFound and PlaceNone; isInRepoTracker decides from the git index in Go and runs the git check when the index
-- cannot answer or holds .trackers at 120000, so every f0428 refusal holds (R0322 final-review-001 F4, F6, F10).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = fixture.physical(".") :: string
local BASE = `{HERE}/.cache/c0611-locate`

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function read(rel: string): string
	local p = `{TOP}/{rel}`
	t.assert(fs.isFile(p), `missing file: {rel}`)
	return fs.readFile(p)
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

local function realGit(): string
	local z = process.env.ZN_REAL_GIT or ""
	if z ~= "" and fs.isFile(z) then
		return z
	end
	for _, dir in string.split(process.env.PATH or "", ":") do
		if dir ~= "" and not has(dir, "z-nile/bin") and fs.isFile(`{dir}/git`) then
			return `{dir}/git`
		end
	end
	error("no real git on PATH")
end

-- a git first on PATH that records each call, then fails (failing) or runs the real git
local function gitStub(dir: string, log: string, failing: boolean)
	fresh(dir)
	if fs.isFile(log) then
		fs.removeFile(log)
	end
	local body = if failing
		then `#!/bin/sh\nprintf 'GIT:%s\\n' "$*" >> '{log}'\nexit 99\n`
		else `#!/bin/sh\nprintf 'GIT:%s\\n' "$*" >> '{log}'\nexec '{realGit()}' "$@"\n`
	fs.writeFile(`{dir}/git`, body)
	t.assert(process.exec("chmod", { "+x", `{dir}/git` }).ok, "chmod git stub")
end

local function gitCalls(log: string): string
	return if fs.isFile(log) then fs.readFile(log) else ""
end

-- an in-repo z-nile checkout, committed (git's index exists)
local function inRepo(repo: string)
	fresh(repo)
	t.assert(process.exec("git", { "init", "-q", "-b", "main", repo }).ok, "git init")
	fixture.git(repo, { "config", "user.name", "c0611" })
	fixture.git(repo, { "config", "user.email", "c0611@example.invalid" })
	fs.writeDir(`{repo}/z-nile`)
	fs.writeDir(`{repo}/.trackers/z-nile/issues/c0001`)
	fs.writeFile(
		`{repo}/z-nile/projects.toml`,
		'retired = []\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
	)
	fs.writeFile(`{repo}/z-nile/settings.toml`, '[tracker]\nmode = "in-repo"\n')
	fs.writeFile(`{repo}/.trackers/next`, "issue 9000 alpha-bravo-charlie\nraft 900 delta-echo-foxtrot\n")
	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/c0001/c0001.md`,
		"---\nid: c0001\ntype: chore\ntitle: One\nslug: one\n---\n"
	)
	fixture.git(repo, { "add", "-A" })
	fixture.git(repo, { "commit", "-q", "-m", "seed" })
end

local function goCasesPass(dir: string, pkg: string, names: { string })
	local env = {
		GOCACHE = `{HERE}/.cache/go-build`,
		GOPATH = `{BASE}/gopath`,
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		GOFLAGS = "-buildvcs=false",
		CGO_ENABLED = "0",
	}
	local listed = process.exec("go", { "test", "-list", ".", pkg }, { cwd = dir, env = env })
	t.assert(listed.ok, `go test -list {pkg} failed:\n{listed.stdout}\n{listed.stderr}`)
	local seen: { [string]: boolean } = {}
	for line in string.gmatch(listed.stdout, "[^\n]+") do
		seen[trim(line)] = true
	end
	for _, name in names do
		t.assert(seen[name] == true, `{pkg} has no test {name}`)
	end
	local run = process.exec(
		"go",
		{ "test", "-count=1", "-run", "^(" .. table.concat(names, "|") .. ")$", pkg },
		{ cwd = dir, env = env }
	)
	t.assert(run.ok, `go test {pkg} failed ({run.code}):\n{run.stdout}\n{run.stderr}`)
end

return t.spec("c0611 AC3 the front door without git", function(it)
	it(
		"host Go cases for the walker, the index reader, the 120000 refusal, the v4 and split fallbacks and no git spawn in-repo, and the f0428 tests, pass and are all listed",
		function()
			local gp = read("z-nile/go/internal/host/gitplaces.go")
			t.expect(
				has(gp, "func LocalGitPlaces(dir string, env []string) (top, common string, place GitPlace)")
			)
				.toBe(true)
			for _, name in { "PlaceNone", "PlaceFound", "PlaceUnknown" } do
				t.expect(has(gp, name)).toBe(true)
			end
			t.expect(has(read("z-nile/go/internal/host/gitindex.go"), "func indexEntryMode(")).toBe(true)
			local front = read("z-nile/go/internal/host/front.go")
			t.expect(has(front, "func isInRepoTrackerViaGit(")).toBe(true)
			-- locate ignores the caller's GIT_* variables, as readRepo's scrubbed environment does (F3)
			t.expect(has(front, "LocalGitPlaces(real, nil)")).toBe(true)
			t.expect(has(front, "LocalGitPlaces(real, os.Environ())")).toBe(false)
			-- the old fast path that skipped the index check is not rebuilt
			t.expect(has(front, "isInRepoFilesystem(main, trDir)")).toBe(false)

			local dir = `{BASE}/go`
			if fs.isDir(dir) then
				fs.removeDir(dir)
			end
			fs.writeDir(BASE)
			t.assert(process.exec("cp", { "-R", `{TOP}/z-nile/go`, dir }).ok, "cp z-nile/go")
			goCasesPass(dir, "./internal/host", {
				"TestLocalGitPlacesMatchesGit",
				"TestLocalGitPlacesUnknownCases",
				"TestLocalGitPlacesNoneBelowCeiling",
				"TestIndexEntryModeReadsGitIndexes",
				"TestIndexEntryModeRefuses",
				"TestInRepoTrackerRefusesIndexedSymlink",
				"TestInRepoTrackerFallsBackOnV4AndSplitIndex",
				"TestLocateNoGitSpawn",
				"TestLocateIgnoresGitEnvAndCeilingInWorktree",
				"TestIndexEntryModeUnmergedStages",
				"TestLocalGitPlacesWorktreeConfigAndExtensions",
				"TestLocateFindsNoTrackerWhereThereIsNone",
				"TestLocateResolvesTheOneTrackerFromEveryFolder",
				"TestLocateRefusesWhenGitCannotSay",
				"TestLocatesGitIsNeverInsideTheRepository",
				"TestEveryErrorOfTheFrontDoorIsARefusal",
			})
			goCasesPass(dir, "./cmd/zn", {
				"TestGitRepoTopNoGitSpawn",
				"TestGitCommonDirNoGitSpawn",
				"TestGitCommonDirAsksGitOnUnknown",
			})
		end
	)

	it(
		"the prebuilt zn's front door refuses the indexed-symlink fixture and answers an in-repo fixture with no git",
		function()
			local zn = prebuiltZn()

			-- in-repo, from the top and from a subfolder, through the front door: no git child
			local repo = `{BASE}/inrepo`
			inRepo(repo)
			local log = `{BASE}/inrepo-git.log`
			gitStub(`{BASE}/inrepo-stub`, log, true)
			local env = {
				PATH = `{BASE}/inrepo-stub:{process.env.PATH or ""}`,
				ZN_LIVE = "off",
				ZN_LAUNCHER_TOP = "",
			}
			for _, cwd in { repo, `{repo}/.trackers/z-nile` } do
				local r = process.exec(zn, { "list" }, { cwd = cwd, env = env })
				t.assert(r.ok, `zn list in {cwd} failed ({r.code}): {r.stderr}`)
				t.expect(has(r.stdout, "c0001")).toBe(true)
			end
			t.expect(gitCalls(log)).toBe("")

			-- HEAD and the index hold .trackers as a link; the working tree has a real .trackers/ with next: refused
			local host = `{BASE}/indexed-link`
			fresh(host)
			t.assert(process.exec("git", { "init", "-q", "-b", "main", host }).ok, "git init")
			fixture.git(host, { "config", "user.name", "c0611" })
			fixture.git(host, { "config", "user.email", "c0611@example.invalid" })
			fs.writeDir(`{host}/z-nile`)
			fs.writeFile(
				`{host}/z-nile/projects.toml`,
				'retired = []\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
			)
			fs.writeDir(`{host}/elsewhere`)
			fs.writeFile(`{host}/elsewhere/keep`, "x\n")
			t.assert(
				process.exec("ln", { "-s", "elsewhere", `{host}/.trackers` }, { cwd = host }).ok,
				"ln -s .trackers"
			)
			fixture.git(host, { "add", "-A" })
			fixture.git(host, { "commit", "-q", "-m", "seed" })
			local staged = process.exec("git", { "-C", host, "ls-files", "--stage", "--", ".trackers" })
			t.assert(has(staged.stdout, "120000 "), "the fixture's index does not hold .trackers as a link")
			fs.removeFile(`{host}/.trackers`)
			fs.writeDir(`{host}/.trackers/z-nile/issues`)
			fs.writeFile(
				`{host}/.trackers/next`,
				"issue 9000 alpha-bravo-charlie\nraft 900 delta-echo-foxtrot\n"
			)
			local hlog = `{BASE}/indexed-git.log`
			gitStub(`{BASE}/indexed-stub`, hlog, false)
			local r = process.exec(zn, { "list" }, {
				cwd = host,
				env = {
					PATH = `{BASE}/indexed-stub:{process.env.PATH or ""}`,
					ZN_LIVE = "off",
					ZN_LAUNCHER_TOP = "",
				},
			})
			t.expect(r.code).toBe(4)
			t.assert(
				has(r.stderr, 'already tracks ".trackers"'),
				`expected the "already tracks" refusal, got: {r.stderr}`
			)
			t.assert(has(gitCalls(hlog), "ls-files"), `the git check did not run: {gitCalls(hlog)}`)
		end
	)
end)
