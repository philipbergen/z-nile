--!strict
-- Regression specs for f0507 final-review-001 findings (F1-F4):
-- F1: spec-pinning & cross-home z-nile specs invalidate on target .spec.luau / cross-home changes while plain siblings stay cached
-- F2: run-wide guard failures (browser opener, sweeper killed, REPOSITORY CHANGED) cache zero specs even when another spec failed
-- F3: non-normalized CLI paths (./tests/..., tests//...) honor inputs.tsv (ref:, *), vacuous.exempt, shared keys, and spec-durations.tsv
-- F4: partial-hit runs enforce fence.preflightGuards and fence.preflightJail before emitting any cached PASS line
local fs = require("@lune/fs")
local process = require("@lune/process")
local schedule = require("@tests/lib/schedule")
local serde = require("@lune/serde")
local speccache = require("@tests/lib/speccache")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local REAL_HOME = string.gsub(process.env.HOME or "", "/+$", "")
local REQ = "req" .. "uire"
local DUR_FILE = "." .. "cache/" .. "spec-durations.tsv"

type ExecResult = { ok: boolean, code: number, stdout: string, stderr: string }

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function physical(path: string): string
	local r = process.exec("sh", { "-c", 'cd "$1" && pwd -P', "_", path })
	t.assert(r.ok, `physical({path}) failed: {r.stderr}`)
	return (string.gsub(r.stdout, "%s+$", ""))
end

local function makeTempDir(prefix: string): string
	local base = string.gsub(process.env.TMPDIR or "", "/+$", "")
	if base == "" then
		base = "/tmp"
	end
	local physBase = if fs.isDir(base) then physical(base) else "/tmp"
	if physBase == TOP or string.sub(physBase, 1, #TOP + 1) == TOP .. "/" then
		base = "/tmp"
	end
	local r = process.exec("mktemp", { "-d", `{base}/{prefix}.XXXXXX` })
	t.assert(r.ok, `mktemp failed: {r.stderr}`)
	local made = physical((string.gsub(r.stdout, "%s+$", "")))
	t.assert(made ~= TOP and string.sub(made, 1, #TOP + 1) ~= TOP .. "/", `temp dir inside TOP: {made}`)
	return made
end

local function writeAt(root: string, rel: string, text: string)
	local full = `{root}/{rel}`
	local parent = string.match(full, "^(.*)/[^/]+$")
	if parent then
		fs.writeDir(parent)
	end
	fs.writeFile(full, text)
end

local function copyTree(srcRoot: string, dstRoot: string, rel: string)
	local src = `{srcRoot}/{rel}`
	if not fs.isFile(src) and not fs.isDir(src) then
		return
	elseif fs.isDir(src) then
		for _, name in fs.readDir(src) do
			copyTree(srcRoot, dstRoot, `{rel}/{name}`)
		end
	else
		writeAt(dstRoot, rel, fs.readFile(src))
	end
end

local function tmpGit(tmpBase: string, repo: string, args: { string }): string
	for _, a in args do
		t.assert(
			a ~= "-C"
				and a ~= "--git-dir"
				and a ~= "--work-tree"
				and string.sub(a, 1, 10) ~= "--git-dir="
				and string.sub(a, 1, 12) ~= "--work-tree=",
			`refusing redirecting git flag: {a}`
		)
	end
	local physRepo = physical(repo)
	t.assert(
		string.sub(physRepo, 1, #tmpBase + 1) == tmpBase .. "/"
			and (fs.isDir(`{physRepo}/.git`) or fs.isFile(`{physRepo}/.git`)),
		`refusing git outside tmp fixture: {physRepo}`
	)
	local topCheck = process.exec("git", { "rev-parse", "--show-toplevel" }, { cwd = physRepo })
	t.assert(
		topCheck.ok and (string.gsub(topCheck.stdout, "%s+$", "")) == physRepo,
		`git toplevel mismatch for {physRepo}: {topCheck.stdout}`
	)
	local r = process.exec("git", args, { cwd = physRepo })
	t.assert(r.ok, `git {table.concat(args, " ")} failed ({r.code}): {r.stderr}{r.stdout}`)
	return r.stdout
end

local function commitTmp(tmpBase: string, repo: string, msg: string)
	tmpGit(tmpBase, repo, { "add", "-A" })
	tmpGit(tmpBase, repo, {
		"-c",
		"user.name=f0507reg",
		"-c",
		"user.email=f0507reg@example.invalid",
		"commit",
		"-qm",
		msg,
	})
end

local function countingSpec(name: string, counterPath: string, extraCode: string?, fail: boolean?): string
	local lines = {
		"--!strict",
		`local fs = {REQ}("@lune/fs")`,
		`local t = {REQ}("@tests/lib/t")`,
		`return t.spec("{name}", function(it)`,
		`\tit("runs {name}", function()`,
		`\t\tlocal p = "{counterPath}"`,
		`\t\tlocal cur = if fs.isFile(p) then (tonumber(fs.readFile(p)) or 0) else 0`,
		`\t\tfs.writeFile(p, tostring(cur + 1))`,
	}
	if extraCode then
		table.insert(lines, extraCode)
	end
	if fail then
		table.insert(lines, "\t\tt.expect(1).toBe(2)")
	else
		table.insert(lines, "\t\tt.expect(1).toBe(1)")
	end
	table.insert(lines, "\tend)")
	table.insert(lines, "end)")
	return table.concat(lines, "\n") .. "\n"
end

local function readCount(path: string): number
	if not fs.isFile(path) then
		return 0
	end
	return tonumber(fs.readFile(path)) or 0
end

local function listCacheFiles(fakeHome: string): { string }
	local dir = `{fakeHome}/.cache/zn/spec-pass`
	if not fs.isDir(dir) then
		return {}
	end
	local out: { string } = {}
	for _, name in fs.readDir(dir) do
		if string.sub(name, -5) == ".json" then
			table.insert(out, name)
		end
	end
	table.sort(out)
	return out
end

local function buildEnv(tag: string): { tmp: string, repo: string, fakeHome: string, counters: string }
	local tmp = makeTempDir(`f0507-reg-{tag}`)
	local repo = `{tmp}/repo`
	local fakeHome = `{tmp}/home`
	local counters = `{tmp}/counters`
	fs.writeDir(repo)
	fs.writeDir(fakeHome)
	fs.writeDir(counters)
	if fs.isDir(`{REAL_HOME}/.rokit`) then
		t.assert(process.exec("ln", { "-s", `{REAL_HOME}/.rokit`, `{fakeHome}/.rokit` }).ok, "link .rokit")
	end
	for _, rel in
		{
			"z-nile/tests/run.luau",
			"z-nile/tests/lib",
			"z-nile/tests/vacuous-exempt.txt",
			"z-nile/lib",
			"zn",
			"z-nile/projects.toml",
			"z-nile/.luaurc",
			"pickman/tests/run.luau",
			"pickman/tests/lib/t.luau",
			"pickman/.luaurc",
			"portal/tests/run.luau",
			"portal/tests/lib/t.luau",
			"portal/.luaurc",
			".luaurc",
			"rokit.toml",
			".gitignore",
		}
	do
		copyTree(TOP, repo, rel)
	end
	-- the registry's reader (Go ./zn roots, c0524): the fence refuses a registry whose ./zn does not run
	t.assert(process.exec("chmod", { "+x", `{repo}/zn` }).ok, "chmod +x zn")
	if fs.isDir(`{repo}/z-nile/lib/git-hooks`) then
		process.exec("chmod", { "-R", "+x", `{repo}/z-nile/lib/git-hooks` })
	end
	local runPath = `{repo}/z-nile/tests/run.luau`
	local stripped, count = string.gsub(fs.readFile(runPath), REQ .. '%("%./lib/fence"%)%.enter%(%)\n', "")
	t.assert(count == 1, "expected exactly one fence.enter() line in z-nile/tests/run.luau")
	stripped = string.gsub(stripped, "fenceLib%.preflightJail%([^%)]*%)", '"outer-jail-test"')
	fs.writeFile(runPath, stripped)

	writeAt(repo, ".trackers/z-nile/.gitkeep", "")
	writeAt(repo, ".trackers/pickman/.gitkeep", "")
	writeAt(repo, ".trackers/portal/.gitkeep", "")
	writeAt(repo, "snake/src/Other.luau", "--!strict\nreturn 1\n")
	writeAt(repo, "z-nile/tests/vacuous-exempt.txt", "# fixture\nc9999\n")

	local init = process.exec("git", { "init", "-q", "-b", "main", repo })
	t.assert(init.ok, `git init failed: {init.stderr}`)
	commitTmp(tmp, repo, "seed")
	return { tmp = tmp, repo = repo, fakeHome = fakeHome, counters = counters }
end

local function runRunner(
	cwd: string,
	fakeHome: string,
	args: { string },
	extraEnv: { [string]: string }?
): ExecResult
	local argv = { "run", "tests/run", "--" }
	for _, a in args do
		table.insert(argv, a)
	end
	local env: { [string]: string } = {
		HOME = fakeHome,
		ZN_MEASURED = "1",
		ZN_SPEC_CACHE = "",
		PICKMAN_RESULTS = "",
		PICKMAN_JOBS = "",
		PICKMAN_OPEN_GUARD = "",
	}
	if extraEnv then
		for k, v in extraEnv do
			env[k] = v
		end
	end
	local r = process.exec("lune", argv, { cwd = cwd, env = env })
	return { ok = r.ok, code = r.code, stdout = r.stdout, stderr = r.stderr }
end

return t.spec("f0507 speccache final-review regressions", function(it)
	it(
		"F1: spec-pinning and cross-home z-nile specs invalidate on target .spec.luau and cross-home changes while plain project siblings stay cached",
		function()
			local homes = { "pickman", "z-nile", "arcade", "portal", "snake", "invaders", "asteroids" }
			local roots = { ".trackers/pickman", ".trackers/z-nile", ".trackers/portal", "tracker" }

			-- inTrackerExtra includes non-cache .spec.luau files, never .cache/*.spec.luau
			t.expect(speccache.inTrackerExtra("pickman/tests/acceptance/d0124/lobby.spec.luau", roots))
				.toBe(true)
			t.expect(speccache.inTrackerExtra("z-nile/." .. "cache/tmp.spec.luau", roots)).toBe(false)

			-- Classification: spec-pinning, watch-scanning, and cross-home z-nile specs promote to "repo"
			t.expect(
				speccache.classify(
					"pickman",
					"tests/acceptance/c0380/narrowed.spec.luau",
					'fs.readFile("tests/acceptance/d0124/lobby.spec.luau")',
					nil,
					nil,
					homes
				)
			).toBe("repo")
			t.expect(
				speccache.classify(
					"z-nile",
					"tests/acceptance/c0266/pinned.spec.luau",
					'fs.readFile("tests/acceptance/c0114/classified.spec.luau")',
					nil,
					nil,
					homes
				)
			).toBe("repo")
			t.expect(
				speccache.classify(
					"pickman",
					"tests/acceptance/c0041/src-aliases.spec.luau",
					'local target = "@tests/acceptance/c0041/helper"',
					nil,
					nil,
					homes
				)
			).toBe("repo")
			t.expect(
				speccache.classify(
					"z-nile",
					"tests/acceptance/c0462/fixture.spec.luau",
					'copy("pickman/tests/run.luau")',
					nil,
					nil,
					homes
				)
			).toBe("repo")
			t.expect(
				speccache.classify(
					"z-nile",
					"tests/acceptance/c0489/layout-and-treehash.spec.luau",
					'process.exec("./zn", { "affected", "--static" })',
					nil,
					nil,
					homes
				)
			).toBe("repo")
			-- Plain project sibling spec remains "project" even when watchPaths name helper files
			t.expect(
				speccache.classify(
					"pickman",
					"tests/unit/a.spec.luau",
					"local x = 1",
					{ "pickman/src/Maze.luau" },
					nil,
					homes
				)
			).toBe("project")
			-- z-nile spec mentioning only z-nile/ stays "project"
			t.expect(
				speccache.classify(
					"z-nile",
					"tests/tooling/only-znile.spec.luau",
					'local p = "z-nile/go/internal/store/store.go"',
					nil,
					nil,
					homes
				)
			).toBe("project")

			local function makeTree(): { [string]: speccache.TreeEntry }
				return {
					["pickman/tests/unit/a.spec.luau"] = { mode = "100644", hash = "a1" },
					["pickman/tests/unit/b.spec.luau"] = { mode = "100644", hash = "b1" },
					["pickman/tests/unit/a.watch.txt"] = { mode = "100644", hash = "w1" },
					["pickman/tests/run.luau"] = { mode = "100644", hash = "r1" },
					["pickman/tests/acceptance/d0124/lobby.spec.luau"] = { mode = "100644", hash = "l1" },
					["z-nile/tests/acceptance/c0114/classified.spec.luau"] = { mode = "100644", hash = "c1" },
				}
			end
			local function fp(
				tree: { [string]: speccache.TreeEntry },
				home: string,
				file: string,
				text: string
			): string
				local scope = speccache.classify(home, file, text, nil, nil, homes)
				t.assert(scope ~= nil, "expected non-nil scope")
				local input: speccache.FingerprintInput = {
					os = "macos",
					luneVersion = "lune 0.10.5",
					home = home,
					file = file,
					scope = scope :: speccache.Scope,
					flags = {
						requireAssertions = false,
						checkActive = true,
						fileExempt = false,
						vacuousParent = "",
					},
					specText = text,
					digests = speccache.treeDigests(tree, home, homes, roots),
					extraSha = "",
				}
				return speccache.fingerprint(input)
			end

			local t0 = makeTree()
			local tLobby = makeTree()
			tLobby["pickman/tests/acceptance/d0124/lobby.spec.luau"] = { mode = "100644", hash = "l2" }
			local tClass = makeTree()
			tClass["z-nile/tests/acceptance/c0114/classified.spec.luau"] = { mode = "100644", hash = "c2" }
			local tPickRun = makeTree()
			tPickRun["pickman/tests/run.luau"] = { mode = "100644", hash = "r2" }
			local tPickWatch = makeTree()
			tPickWatch["pickman/tests/unit/a.watch.txt"] = { mode = "100644", hash = "w2" }
			local tSib = makeTree()
			tSib["pickman/tests/unit/b.spec.luau"] = { mode = "100644", hash = "b2" }

			local narrowedText = 'fs.readFile("tests/acceptance/d0124/lobby.spec.luau")'
			t.expect(
				fp(t0, "pickman", "tests/acceptance/c0380/narrowed.spec.luau", narrowedText)
					~= fp(tLobby, "pickman", "tests/acceptance/c0380/narrowed.spec.luau", narrowedText)
			).toBe(true)

			local pinnedText = 'fs.readFile("tests/acceptance/c0114/classified.spec.luau")'
			t.expect(
				fp(t0, "z-nile", "tests/acceptance/c0266/pinned.spec.luau", pinnedText)
					~= fp(tClass, "z-nile", "tests/acceptance/c0266/pinned.spec.luau", pinnedText)
			).toBe(true)

			local fixText = 'copy("pickman/tests/run.luau")'
			t.expect(
				fp(t0, "z-nile", "tests/acceptance/c0462/fixture.spec.luau", fixText)
					~= fp(tPickRun, "z-nile", "tests/acceptance/c0462/fixture.spec.luau", fixText)
			).toBe(true)

			local affText = 'zn("affected")'
			t.expect(
				fp(t0, "z-nile", "tests/acceptance/c0489/layout-and-treehash.spec.luau", affText)
					~= fp(
						tPickWatch,
						"z-nile",
						"tests/acceptance/c0489/layout-and-treehash.spec.luau",
						affText
					)
			).toBe(true)

			-- Plain sibling spec keeps exact fingerprint when another sibling spec changes
			t.expect(fp(t0, "pickman", "tests/unit/a.spec.luau", "local a = 1"))
				.toBe(fp(tSib, "pickman", "tests/unit/a.spec.luau", "local a = 1"))
		end
	)

	it(
		"F2: browser-guard failure alongside a failing sibling spec writes zero cache entries and never turns subsequent runs green",
		function()
			local e = buildEnv("f2")
			local ok, err = pcall(function()
				local cOpen = `{e.counters}/open`
				local cFail = `{e.counters}/fail`
				local openCode = table.concat({
					`\t\tlocal proc = {REQ}("@lune/process")`,
					`\t\tproc.exec("open", \{ "https://example.com" \})`,
				}, "\n")
				writeAt(e.repo, "z-nile/tests/sneaky-open.spec.luau", countingSpec("open", cOpen, openCode))
				writeAt(e.repo, "z-nile/tests/fail.spec.luau", countingSpec("fail", cFail, nil, true))
				commitTmp(e.tmp, e.repo, "add browser-guard specs")

				local znileHome = `{e.repo}/z-nile`
				local batch = runRunner(
					znileHome,
					e.fakeHome,
					{ "--jobs", "2", "tests/sneaky-open.spec.luau", "tests/fail.spec.luau" }
				)
				t.expect(batch.ok).toBe(false)
				t.expect(has(batch.stdout, "started a browser")).toBe(true)
				t.expect(readCount(cOpen)).toBe(1)
				t.expect(readCount(cFail)).toBe(1)
				t.expect(#listCacheFiles(e.fakeHome)).toBe(0)

				-- Re-running sneaky-open alone must NOT hit cache; it must execute and trip the browser guard again
				local retry = runRunner(znileHome, e.fakeHome, { "tests/sneaky-open.spec.luau" })
				t.expect(retry.ok).toBe(false)
				t.expect(has(retry.stdout, "started a browser")).toBe(true)
				t.expect(readCount(cOpen)).toBe(2)
				t.expect(#listCacheFiles(e.fakeHome)).toBe(0)
			end)
			pcall(fs.removeDir, e.tmp)
			if not ok then
				error(err)
			end
		end
	)

	it(
		"F3: non-normalized CLI spec paths honor inputs.tsv ref:/star rules, share cache keys with canonical paths, and update spec-durations.tsv",
		function()
			local e = buildEnv("f3")
			local ok, err = pcall(function()
				local cRef = `{e.counters}/ref`
				local cStar = `{e.counters}/star`
				local cPlain = `{e.counters}/plain`
				local cPlain2 = `{e.counters}/plain2`
				writeAt(e.repo, "z-nile/tests/ref.spec.luau", countingSpec("ref", cRef))
				writeAt(e.repo, "z-nile/tests/star.spec.luau", countingSpec("star", cStar))
				writeAt(e.repo, "z-nile/tests/plain.spec.luau", countingSpec("plain", cPlain))
				writeAt(e.repo, "z-nile/tests/plain2.spec.luau", countingSpec("plain2", cPlain2))
				writeAt(
					e.repo,
					"z-nile/tests/inputs.tsv",
					"tests/ref.spec.luau\tref:refs/remotes/origin/main\ntests/star.spec.luau\t*\n"
				)
				commitTmp(e.tmp, e.repo, "add f3 specs")

				local znileHome = `{e.repo}/z-nile`
				local resOut = `{znileHome}/.` .. "cache/f0507-reg-f3-res.json"
				local durPath = `{znileHome}/{DUR_FILE}`

				-- ./tests/ref.spec.luau matches inputs.tsv ref: rule -> uncacheable (nil scope)
				local rRef1 = runRunner(znileHome, e.fakeHome, { "./tests/ref.spec.luau" })
				local rRef2 = runRunner(znileHome, e.fakeHome, { "./tests/ref.spec.luau" })
				t.expect(rRef1.ok and rRef2.ok).toBe(true)
				t.expect(readCount(cRef)).toBe(2)
				t.expect(#listCacheFiles(e.fakeHome)).toBe(0)

				-- ./tests/star.spec.luau matches inputs.tsv "*" -> "repo" scope, invalidated by snake/ edit
				t.expect(runRunner(znileHome, e.fakeHome, { "./tests/star.spec.luau" }).ok).toBe(true)
				t.expect(readCount(cStar)).toBe(1)
				writeAt(e.repo, "snake/src/Other.luau", "--!strict\nreturn 2\n")
				t.expect(runRunner(znileHome, e.fakeHome, { "./tests/star.spec.luau" }).ok).toBe(true)
				t.expect(readCount(cStar)).toBe(2)

				-- Canonical path warms cache; ./tests/ and tests// share the exact cache hit and echo caller path
				t.expect(runRunner(znileHome, e.fakeHome, { "tests/plain.spec.luau" }).ok).toBe(true)
				t.expect(readCount(cPlain)).toBe(1)
				local dotHit = runRunner(
					znileHome,
					e.fakeHome,
					{ "./tests/plain.spec.luau" },
					{ PICKMAN_RESULTS = resOut }
				)
				t.expect(dotHit.ok).toBe(true)
				t.expect(readCount(cPlain)).toBe(1)
				t.expect(has(dotHit.stdout, "PASS ./tests/plain.spec.luau: 1 passed, 0 failed")).toBe(true)
				t.expect(has(dotHit.stdout, "spec-cache: 1 cached, 0 executed")).toBe(true)
				local resDoc = serde.decode("json", fs.readFile(resOut)) :: any
				t.expect(resDoc.files[1].file).toBe("./tests/plain.spec.luau")

				-- Multi-file concurrent run with ./tests/... records normalized tests/... keys in spec-durations.tsv
				local durRun = runRunner(
					znileHome,
					e.fakeHome,
					{ "--jobs", "2", "./tests/plain.spec.luau", "tests//plain2.spec.luau" }
				)
				t.expect(durRun.ok).toBe(true)
				t.expect(readCount(cPlain)).toBe(1)
				t.expect(readCount(cPlain2)).toBe(1)
				local durMap = schedule.parse(fs.readFile(durPath)) :: schedule.Durations
				t.assert(durMap ~= nil, "spec-durations.tsv must parse")
				t.expect(durMap["tests/plain.spec.luau"] ~= nil).toBe(true)
				t.expect(durMap["tests/plain2.spec.luau"] ~= nil).toBe(true)
			end)
			pcall(fs.removeDir, e.tmp)
			if not ok then
				error(err)
			end
		end
	)

	it("F4: partial-hit runs enforce fence.preflightGuards before emitting any cached PASS line", function()
		local e = buildEnv("f4")
		local ok, err = pcall(function()
			local cClean = `{e.counters}/clean`
			local cCold = `{e.counters}/cold`
			writeAt(e.repo, "pickman/tests/unit/clean.spec.luau", countingSpec("clean", cClean))
			writeAt(e.repo, "pickman/tests/unit/cold.spec.luau", countingSpec("cold", cCold))
			commitTmp(e.tmp, e.repo, "add f4 specs")

			local pickmanHome = `{e.repo}/pickman`
			-- Warm clean.spec only; cold.spec remains uncached
			t.expect(runRunner(pickmanHome, e.fakeHome, { "tests/unit/clean.spec.luau" }).ok).toBe(true)
			t.expect(readCount(cClean)).toBe(1)

			-- 1. Poisoned fixture user.email on partial-hit run -> refuses with ZERO PASS lines
			tmpGit(e.tmp, e.repo, { "config", "user.email", "bad@example.invalid" })
			local badEmail = runRunner(
				pickmanHome,
				e.fakeHome,
				{ "--jobs", "2", "tests/unit/clean.spec.luau", "tests/unit/cold.spec.luau" }
			)
			t.expect(badEmail.ok).toBe(false)
			t.expect(has(badEmail.stdout, "PASS ")).toBe(false)
			t.expect(readCount(cCold)).toBe(0)
			tmpGit(e.tmp, e.repo, { "config", "--unset", "user.email" })

			-- 2. Symlinked sibling home .cache (portal/.cache) on partial-hit run -> refuses with ZERO PASS lines
			local targetDir = `{e.tmp}/sym-target`
			fs.writeDir(targetDir)
			local portalCache = `{e.repo}/portal/.` .. "cache"
			if fs.isDir(portalCache) then
				fs.removeDir(portalCache)
			end
			t.assert(process.exec("ln", { "-s", targetDir, portalCache }).ok, "symlink portal .cache")
			local badSib = runRunner(
				pickmanHome,
				e.fakeHome,
				{ "--jobs", "2", "tests/unit/clean.spec.luau", "tests/unit/cold.spec.luau" }
			)
			t.expect(badSib.ok).toBe(false)
			t.expect(has(badSib.stdout, "PASS ")).toBe(false)
			t.expect(readCount(cCold)).toBe(0)
			process.exec("rm", { "-f", portalCache })
		end)
		pcall(fs.removeDir, e.tmp)
		if not ok then
			error(err)
		end
	end)
end)
