--!strict
-- c0447 AC3: Both-form parity execution (`./zn` ZN_GO_BIN dispatch, the retired parity runner,
-- and behavioural spec-cache bypass when ZN_GO_BIN is set). All modified commands run inside
-- `.cache/c0447-parity` fixture copies via `fixture.exec` (never on TOP).
-- Requires only @lune/* and @tests/lib/* (c0460). Fixtures live under .cache/c0447-parity.
-- c0524 override: the both-form parity runner (z-nile/go-parity.luau) is retired with the Luau engine, and with it the
-- cases that ran it (its --list, its refusal of a spec that reaches engine Luau, its both-form run); the cutover's own
-- specs and `./zn reach-check` replace them. The ZN_GO_BIN fail-closed and the runner's cache-bypass cases stay.
local engine = require("@tests/lib/engine")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = trim(process.exec("pwd", { "-P" }).stdout)
local REAL_HOME = string.gsub(process.env.HOME or "", "/+$", "")
local BASE = `{HERE}/.cache/c0447-parity`
local REQ = "req" .. "uire"

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function write(path: string, text: string)
	local dir = string.match(path, "^(.*)/[^/]+$")
	if dir then
		fs.writeDir(dir)
	end
	fs.writeFile(path, text)
end

local function copyToolingFixture(name: string): string
	local fx = `{BASE}/{name}`
	if fs.isDir(fx) then
		fs.removeDir(fx)
	end
	fs.writeDir(fx)
	engine.copy(TOP, fx)
	engine.roots(fx)
	-- Copy the test runner and minimal libs so `lune run tests/run` can run inside fx.
	write(
		`{fx}/.luaurc`,
		'{\n  "languageMode": "strict",\n  "aliases": { "tests": "./z-nile/tests", "scripts": "./scripts", "znile": "./z-nile" }\n}\n'
	)
	write(`{fx}/z-nile/.luaurc`, '{\n  "languageMode": "strict",\n  "aliases": { "tests": "./tests" }\n}\n')
	fs.writeDir(`{fx}/z-nile/tests`)
	local cpRun = process.exec("cp", { `{TOP}/z-nile/tests/run.luau`, `{fx}/z-nile/tests/run.luau` })
	t.assert(cpRun.ok, `cp run.luau failed: {cpRun.stderr}`)
	local cpLib = process.exec("cp", { "-R", `{TOP}/z-nile/tests/lib`, `{fx}/z-nile/tests/lib` })
	t.assert(cpLib.ok, `cp tests/lib failed: {cpLib.stderr}`)
	write(`{fx}/z-nile/tests/slow.tsv`, "")
	write(`{fx}/z-nile/tests/vacuous-exempt.txt`, "")
	write(`{fx}/z-nile/tests/inputs.tsv`, "")
	local init = process.exec("git", { "init", "-q", "-b", "main" }, { cwd = fx })
	t.assert(init.ok, `git init failed: {init.stderr}`)
	fixture.git(fx, { "config", "user.name", "c0447" })
	fixture.git(fx, { "config", "user.email", "c0447@example.invalid" })
	fixture.git(fx, { "add", "-A" })
	fixture.git(fx, { "commit", "-q", "-m", "seed" })
	return fx
end

local function physical(path: string): string
	local r = process.exec("pwd", { "-P" }, { cwd = path })
	t.assert(r.ok, `pwd -P ({path}) failed: {r.stderr}`)
	return trim(r.stdout)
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
	local made = physical(trim(r.stdout))
	t.assert(made ~= TOP and string.sub(made, 1, #TOP + 1) ~= TOP .. "/", `temp dir inside TOP: {made}`)
	return made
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
		write(`{dstRoot}/{rel}`, fs.readFile(src))
	end
end

local function listCacheJson(fakeHome: string): { string }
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
	return out
end

local function readCount(path: string): number
	if not fs.isFile(path) then
		return 0
	end
	return tonumber(trim(fs.readFile(path))) or 0
end

return t.spec("c0447 both-form parity", function(it)
	it(
		"zn fails closed when ZN_GO_BIN is missing or a directory and execs it when an executable file",
		function()
			if fs.isDir(BASE) then
				fs.removeDir(BASE)
			end
			fs.writeDir(BASE)
			local fx = copyToolingFixture("zn-dispatch")

			local missing = `{BASE}/no-such-bin`
			local r1 = fixture.exec(fx, "bash", { "./zn", "list" }, {
				env = { ZN_GO_BIN = missing },
			})
			t.expect(r1.code).toBe(2)
			t.expect(has(r1.stderr, "ZN_GO_BIN")).toBe(true)

			local dirBin = `{BASE}/a-dir-not-a-bin`
			fs.writeDir(dirBin)
			local rDir = fixture.exec(fx, "bash", { "./zn", "list" }, {
				env = { ZN_GO_BIN = dirBin },
			})
			t.expect(rDir.code).toBe(2)
			t.expect(has(rDir.stderr, "ZN_GO_BIN")).toBe(true)

			local fakeGo = `{BASE}/fake-zn`
			write(fakeGo, '#!/usr/bin/env bash\necho "FAKE_GO_FORM:$*"\nexit 0\n')
			t.assert(process.exec("chmod", { "+x", fakeGo }).ok, "chmod fake-zn failed")
			local r2 = fixture.exec(fx, "bash", { "./zn", "stamp", "new" }, {
				env = { ZN_GO_BIN = fakeGo },
			})
			t.expect(r2.ok).toBe(true)
			t.expect(trim(r2.stdout)).toBe("FAKE_GO_FORM:stamp new")
		end
	)

	it(
		"tests/run bypasses the spec-pass cache when ZN_GO_BIN is set instead of reusing a Luau pass",
		function()
			local tmp = makeTempDir("c0447-cache")
			local ok, err = pcall(function()
				local repo = `{tmp}/repo`
				local fakeHome = `{tmp}/home`
				local counterPath = `{tmp}/counter.txt`
				fs.writeDir(repo)
				fs.writeDir(fakeHome)
				if fs.isDir(`{REAL_HOME}/.rokit`) then
					t.assert(
						process.exec("ln", { "-s", `{REAL_HOME}/.rokit`, `{fakeHome}/.rokit` }).ok,
						"link .rokit"
					)
				end
				for _, rel in
					{
						"z-nile/tests/run.luau",
						"z-nile/tests/lib",
						"z-nile/tests/vacuous-exempt.txt",
						"z-nile/lib",
						-- c0524 override: z-nile/engine and the retired z-nile/*.luau scripts are deleted; the registry's
						-- reader is the Go zn behind the copied shim (the runner's fence reads the homes through it)
						"zn",
						"z-nile/projects.toml",
						"z-nile/.luaurc",
						".luaurc",
						"rokit.toml",
						".gitignore",
					}
				do
					copyTree(TOP, repo, rel)
				end
				if fs.isDir(`{repo}/z-nile/lib/git-hooks`) then
					process.exec("chmod", { "-R", "+x", `{repo}/z-nile/lib/git-hooks` })
				end
				t.assert(process.exec("chmod", { "+x", `{repo}/zn` }).ok, "chmod zn")
				-- Strip outer fence/jail entry in the copied $TMPDIR runner (same pattern as f0507/runner.spec.luau)
				local runPath = `{repo}/z-nile/tests/run.luau`
				local stripped, count =
					string.gsub(fs.readFile(runPath), REQ .. '%("%./lib/fence"%)%.enter%(%)\n', "")
				t.assert(count == 1, "expected one fence.enter() line in z-nile/tests/run.luau")
				stripped = string.gsub(stripped, "fenceLib%.preflightJail%([^%)]*%)", '"outer-jail-test"')
				fs.writeFile(runPath, stripped)

				local specRel = "tests/tooling/cache-bypass.spec.luau"
				write(
					`{repo}/z-nile/{specRel}`,
					table.concat({
						"--!strict",
						"local fs = " .. REQ .. '("@lune/fs")',
						"local t = " .. REQ .. '("@tests/lib/t")',
						'return t.spec("cache bypass counter", function(it)',
						'\tit("increments counter", function()',
						`\t\tlocal p = {string.format("%q", counterPath)}`,
						"\t\tlocal cur = if fs.isFile(p) then (tonumber(fs.readFile(p)) or 0) else 0",
						"\t\tfs.writeFile(p, tostring(cur + 1))",
						"\t\tt.expect(1).toBe(1)",
						"\tend)",
						"end)",
						"",
					}, "\n")
				)
				write(`{repo}/z-nile/tests/tooling/cache-bypass.watch.txt`, "z-nile/tests/run.luau\n")
				write(`{repo}/.trackers/z-nile/.gitkeep`, "")

				local function tmpGit(args: { string })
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
					local pr = physical(repo)
					t.assert(
						string.sub(pr, 1, #tmp + 1) == tmp .. "/" and fs.isDir(`{pr}/.git`),
						`refusing git outside tmp fixture: {pr}`
					)
					local topCheck = process.exec("git", { "rev-parse", "--show-toplevel" }, { cwd = pr })
					t.assert(
						topCheck.ok and trim(topCheck.stdout) == pr,
						`git toplevel mismatch: {topCheck.stdout}`
					)
					local gr = process.exec("git", args, { cwd = pr })
					t.assert(gr.ok, `git {table.concat(args, " ")} failed: {gr.stderr}`)
				end

				local init = process.exec("git", { "init", "-q", "-b", "main", repo })
				t.assert(init.ok, `git init failed: {init.stderr}`)
				local physRepo = physical(repo)
				tmpGit({ "add", "-A" })
				tmpGit({
					"-c",
					"user.name=c0447",
					"-c",
					"user.email=c0447@example.invalid",
					"commit",
					"-qm",
					"seed",
				})

				local dummyGo = `{tmp}/dummy-go`
				-- c0524 override: the fence reads the homes through ./zn roots, which runs ZN_GO_BIN, so the stand-in
				-- answers `roots` with the real Go zn (the runner's prebuilt one, else this checkout's) and nothing else
				local realZn = process.env.ZN_PREBUILT_ZN or ""
				if realZn == "" then
					realZn = `{TOP}/.cache/bin/zn`
				end
				write(
					dummyGo,
					`#!/usr/bin/env bash\nif [[ $1 == roots ]]; then exec {string.format("%q", realZn)} "$@"; fi\nexit 0\n`
				)
				t.assert(process.exec("chmod", { "+x", dummyGo }).ok, "chmod dummyGo failed")

				local function runWith(goBin: string): process.ExecResult
					return process.exec("lune", { "run", "tests/run", "--", specRel }, {
						cwd = `{physRepo}/z-nile`,
						env = {
							HOME = fakeHome,
							ZN_MEASURED = "1",
							ZN_SPEC_CACHE = "",
							ZN_GO_BIN = goBin,
							PICKMAN_RESULTS = "",
							PICKMAN_JOBS = "1",
						},
					})
				end

				-- Run 1: Luau form executes spec and populates fakeHome/.cache/zn/spec-pass
				local r1 = runWith("")
				t.assert(r1.ok, `Luau cache-warming run failed:\n{r1.stdout}{r1.stderr}`)
				t.expect(readCount(counterPath)).toBe(1)
				t.expect(#listCacheJson(fakeHome) >= 1).toBe(true)

				-- Run 2: Second Luau run hits the cache (counter stays 1)
				local r2 = runWith("")
				t.assert(r2.ok, `Luau cache-hit run failed:\n{r2.stdout}{r2.stderr}`)
				t.expect(readCount(counterPath)).toBe(1)

				-- Run 3: With ZN_GO_BIN set, tests/run MUST bypass the cache and execute the spec (counter -> 2)
				local r3 = runWith(dummyGo)
				t.assert(r3.ok, `Go cache-bypass run failed:\n{r3.stdout}{r3.stderr}`)
				t.expect(readCount(counterPath)).toBe(2)
			end)
			if fs.isDir(tmp) then
				fs.removeDir(tmp)
			end
			if not ok then
				error(err, 0)
			end
		end
	)

	it("cleans up", function()
		if fs.isDir(BASE) then
			fs.removeDir(BASE)
		end
		t.expect(fs.isDir(BASE)).toBe(false)
	end)
end)
