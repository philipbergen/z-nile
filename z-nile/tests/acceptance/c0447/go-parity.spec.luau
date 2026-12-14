--!strict
-- c0447 AC3: Both-form parity execution (`./zn` ZN_GO_BIN dispatch, `lune run z-nile/go-parity`,
-- and behavioural spec-cache bypass when ZN_GO_BIN is set). All modified commands run inside
-- `.cache/c0447-parity` fixture copies via `fixture.exec` (never on TOP).
-- Requires only @lune/* and @tests/lib/* (c0460). Fixtures live under .cache/c0447-parity.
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
local AT = "@"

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
	-- Copy the test runner and minimal libs so `lune run tests/run` and `lune run z-nile/go-parity` can run inside fx.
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

local function makeStampSpec(specPath: string, fx: string)
	write(
		specPath,
		table.concat({
			"--!strict",
			"local fixture = " .. REQ .. '("@tests/lib/fixture")',
			"local t = " .. REQ .. '("@tests/lib/t")',
			'return t.spec("stamp parity", function(it)',
			'\tit("stamps new", function()',
			"\t\tlocal r = fixture.exec(" .. string.format("%q", fx) .. ', "./zn", { "stamp", "new" })',
			"\t\tt.expect(r.ok).toBe(true)",
			'\t\tt.expect(string.match(r.stdout, "^new%-%w+%-%w+%-%w+") ~= nil).toBe(true)',
			"\tend)",
			"end)",
			"",
		}, "\n")
	)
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
		"go-parity --list lists engine-free command specs and excludes engine-Luau and wrapper-only specs",
		function()
			local r = process.exec("lune", { "run", "z-nile/go-parity", "--", "--list" }, { cwd = TOP })
			t.assert(r.ok, `go-parity --list failed (code {r.code}):\n{r.stderr}{r.stdout}`)
			local out = r.stdout
			t.expect(has(out, "z-nile/tests/acceptance/c0115/trusted-base.spec.luau")).toBe(true)
			t.expect(has(out, "z-nile/tests/acceptance/c0116/promote.spec.luau")).toBe(true)
			t.expect(has(out, "z-nile/tests/meta/bound-every-probe.spec.luau")).toBe(false)
			t.expect(has(out, "z-nile/tests/meta/scanning-loops.spec.luau")).toBe(false)
			t.expect(has(out, "z-nile/tests/acceptance/c0191/docs.spec.luau")).toBe(false)
			t.expect(has(out, "z-nile/tests/acceptance/f0480/path-dispatch.spec.luau")).toBe(false)
			t.expect(has(out, "z-nile/tests/acceptance/c0191/engine-cpu.spec.luau")).toBe(false)
			t.expect(has(out, "z-nile/tests/tooling/audit-spec-left.spec.luau")).toBe(false)
			t.expect(has(out, "z-nile/tests/tooling/live-cli.spec.luau")).toBe(false)
			t.expect(has(out, "z-nile/tests/acceptance/f0483/setup-web.spec.luau")).toBe(false)
			t.expect(has(out, "z-nile/tests/acceptance/f0481/live-notify.spec.luau")).toBe(false)
		end
	)

	it("go-parity refuses a spec that reaches engine Luau naming the module inside a fixture copy", function()
		local fx = copyToolingFixture("refuse-fx")
		write(
			`{fx}/z-nile/tests/tooling/reaches-engine.spec.luau`,
			"--!strict\nlocal _ = " .. REQ .. '("' .. AT .. 'znile/engine/paths")\nreturn {}\n'
		)
		local r = fixture.exec(
			fx,
			"lune",
			{ "run", "z-nile/go-parity", "--", "z-nile/tests/tooling/reaches-engine.spec.luau" }
		)
		t.expect(r.ok).toBe(false)
		local out = r.stdout .. r.stderr
		t.expect(has(out, "reaches-engine.spec.luau")).toBe(true)
		t.expect(has(out, "z-nile/engine/paths.luau")).toBe(true)
	end)

	it(
		"go-parity runs a clean spec against both forms, fails when Go diverges, and leaves checkout git status unchanged",
		function()
			local fx = copyToolingFixture("parity-fx")
			local specRel = "z-nile/.cache/c0447-parity/stamp-parity.spec.luau"
			local specPath = `{BASE}/stamp-parity.spec.luau`
			makeStampSpec(specPath, fx)

			local goodGo = `{BASE}/good-go-zn`
			write(goodGo, '#!/usr/bin/env bash\necho "new-alpha-beta-gamma"\nexit 0\n')
			t.assert(process.exec("chmod", { "+x", goodGo }).ok, "chmod goodGo failed")

			local badGo = `{BASE}/bad-go-zn`
			write(badGo, '#!/usr/bin/env bash\necho "wrong-output"\nexit 1\n')
			t.assert(process.exec("chmod", { "+x", badGo }).ok, "chmod badGo failed")

			local beforeStatus = process.exec("git", { "status", "--porcelain" }, { cwd = TOP }).stdout
			local pass = process.exec(
				"lune",
				{ "run", "z-nile/go-parity", "--", "--go-bin", goodGo, specRel },
				{ cwd = TOP }
			)
			t.assert(pass.ok, `expected parity pass, got (code {pass.code}):\n{pass.stdout}{pass.stderr}`)
			t.expect(has(pass.stdout, "luau pass")).toBe(true)
			t.expect(has(pass.stdout, "go pass")).toBe(true)
			t.expect(process.exec("git", { "status", "--porcelain" }, { cwd = TOP }).stdout)
				.toBe(beforeStatus)

			local fail = process.exec(
				"lune",
				{ "run", "z-nile/go-parity", "--", "--go-bin", badGo, specRel },
				{ cwd = TOP }
			)
			t.expect(fail.ok).toBe(false)
			t.expect(has(fail.stdout .. fail.stderr, "go fail")).toBe(true)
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
						"z-nile/engine/projects.luau",
						"z-nile/engine/trace.luau",
						"z-nile/projects.toml",
						"z-nile/roots.luau",
						"z-nile/specs.luau",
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
				write(dummyGo, "#!/usr/bin/env bash\nexit 0\n")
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
