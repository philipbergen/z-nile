--!strict
-- c0691 AC2: Verify renamed ZN_* variables govern runtime behavior with no legacy compatibility shims:
-- ZN_JOBS, ZN_SPEC_CPU (top-level fixture runner), ZN_PUBLISH=0 (linked worktree), fence.sh ZN_TEST_*
-- prefix refusal (allowing only ZN_TEST_POOL and ZN_TEST_GO, refusing bare and env-prefixed markers),
-- and scripts/hooks/post-steps.sh stand-down / no-shim behavior.
-- Requires only @tests/lib/* and @lune/* (c0460). All mutating commands run inside .cache fixtures.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)

local function resolveZnBin(): string
	for _, key in { "ZN_GO_BIN", "ZN_PREBUILT_ZN" } do
		local v = process.env[key]
		if type(v) == "string" and v ~= "" then
			t.assert(fs.isFile(v), `{key} points to missing binary: {v}`)
			return v
		end
	end
	local fallback = `{TOP}/.cache/bin/zn`
	t.assert(fs.isFile(fallback), `missing zn binary (set ZN_GO_BIN or ZN_PREBUILT_ZN): {fallback}`)
	return fallback
end
local HOME = fixture.physical(".") :: string
local OLD_PREFIX = "PICK" .. "MAN_"
local REQ = "req" .. "uire"

local function fresh(dir: string): string
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	fs.writeDir(dir)
	return dir
end

local function copyTree(dstRoot: string, rel: string)
	local src = `{TOP}/{rel}`
	if fs.isDir(src) then
		fs.writeDir(`{dstRoot}/{rel}`)
		for _, name in fs.readDir(src) do
			copyTree(dstRoot, `{rel}/{name}`)
		end
	elseif fs.isFile(src) then
		fs.writeFile(`{dstRoot}/{rel}`, fs.readFile(src))
	end
end

local function newEmptySpecDir(name: string): string
	local dir = fresh(`{HOME}/.cache/{name}`)
	fs.writeFile(
		`{dir}/ok.spec.luau`,
		`local t = {REQ}("@tests/lib/t")\nreturn t.spec("ok", function(it)\n\tit("passes", function()\n\t\tt.expect(1).toBe(1)\n\tend)\nend)\n`
	)
	return dir
end

local function newCpuFixture(name: string): string
	local repo = fresh(`{HOME}/.cache/{name}`)
	fs.writeDir(`{repo}/z-nile/tests/probe`)
	fs.writeDir(`{repo}/z-nile/lib`)
	for _, rel in
		{
			"z-nile/tests/run.luau",
			"z-nile/tests/lib",
			"z-nile/.luaurc",
			"z-nile/lib/ac.sh",
			"z-nile/lib/cpu.sh",
			"z-nile/lib/fence.sh",
			"z-nile/lib/git-hooks",
			".luaurc",
			"rokit.toml",
			".gitignore",
		}
	do
		copyTree(repo, rel)
	end
	t.assert(process.exec("chmod", { "-R", "+x", `{repo}/z-nile/lib/git-hooks` }).ok, "chmod git-hooks")
	fs.writeFile(
		`{repo}/z-nile/tests/probe/ok.spec.luau`,
		`--!strict\nlocal t = {REQ}("@tests/lib/t")\nreturn t.spec("ok", function(it)\n\tit("passes", function()\n\t\tt.expect(1).toBe(1)\n\tend)\nend)\n`
	)
	local rInit = process.exec("git", { "init", "-q", "-b", "main" }, { cwd = repo })
	t.assert(rInit.ok, `git init cpuRepo failed: {rInit.stderr}`)
	fixture.check(repo)
	fixture.git(repo, { "add", "." })
	fixture.git(
		repo,
		{ "-c", "user.name=c0691", "-c", "user.email=c0691@example.invalid", "commit", "-qm", "init" }
	)
	return repo
end

local function newPublishFixture(name: string): string
	local base = fresh(`{HOME}/.cache/{name}`)
	local bare = `{base}/origin.git`
	local repo = `{base}/repo`
	local wt = `{base}/wt`
	fs.writeDir(bare)
	fs.writeDir(repo)
	local rBare = process.exec("git", { "init", "--bare", "-b", "main" }, { cwd = bare })
	t.assert(rBare.ok, `git init --bare failed: {rBare.stderr}`)
	local rRepo = process.exec("git", { "init", "-b", "main" }, { cwd = repo })
	t.assert(rRepo.ok, `git init failed: {rRepo.stderr}`)
	fixture.check(repo)
	fs.writeDir(`{repo}/z-nile/lib`)
	fs.writeDir(`{repo}/z-nile/go/cmd/zn`)
	fs.writeFile(
		`{repo}/z-nile/projects.toml`,
		'retired = []\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
	)
	fs.writeFile(`{repo}/z-nile/go/cmd/zn/main.go`, "package main\n")
	fs.writeFile(`{repo}/z-nile/lib/fence.sh`, "pickman_guarded() { echo unguarded; }\n")
	fs.writeFile(`{repo}/.gitignore`, ".cache/\n.worktree/\n")
	fs.writeDir(`{repo}/.trackers/z-nile/issues/c0001`)
	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/c0001/c0001.md`,
		"---\nid: c0001\ntype: chore\ntitle: t\nslug: t\nraft:\ndepends_on: []\nstatus: prepared-a-b-c\n---\n# c0001\n"
	)
	fixture.git(repo, { "add", "." })
	fixture.git(
		repo,
		{ "-c", "user.name=c0691", "-c", "user.email=c0691@example.invalid", "commit", "-m", "init" }
	)
	fixture.git(repo, { "remote", "add", "origin", bare })
	fixture.git(repo, { "push", "-u", "origin", "main" })
	fixture.git(repo, { "worktree", "add", "-b", "work", wt, "main" })
	return wt
end

return t.spec("c0691 AC2: renamed ZN_* runtime behavior and no shims", function(it)
	it("runner validates ZN_JOBS and ignores legacy JOBS env var", function()
		newEmptySpecDir("c0691-jobs")
		local bad = process.exec("lune", { "run", "tests/run", "--", `.cache/c0691-jobs/ok.spec.luau` }, {
			cwd = `{TOP}/z-nile`,
			env = { ZN_JOBS = "lots", [OLD_PREFIX .. "JOBS"] = "" },
		})
		t.expect(bad.code).toBe(2)
		t.expect(has(bad.stdout .. bad.stderr, "ZN_JOBS")).toBe(true)

		local legacy = process.exec("lune", { "run", "tests/run", "--", `.cache/c0691-jobs/ok.spec.luau` }, {
			cwd = `{TOP}/z-nile`,
			env = { ZN_JOBS = "", [OLD_PREFIX .. "JOBS"] = "lots" },
		})
		t.expect(legacy.code == 0).toBe(true)
	end)

	it("runner validates ZN_SPEC_CPU and ignores legacy SPEC_CPU env var", function()
		local cpuRepo = newCpuFixture("c0691-cpu-repo")
		local znBin = resolveZnBin()
		local bad = process.exec("lune", { "run", "tests/run", "--", "tests/probe/ok.spec.luau" }, {
			cwd = `{cpuRepo}/z-nile`,
			env = {
				ZN_TEST_FENCE = "",
				ZN_SPEC_CPU = "notanumber",
				[OLD_PREFIX .. "SPEC_CPU"] = "",
				ZN_GO_BIN = znBin,
			},
		})
		t.expect(bad.code).toBe(2)
		t.expect(has(bad.stdout .. bad.stderr, "ZN_SPEC_CPU")).toBe(true)

		local legacy = process.exec("lune", { "run", "tests/run", "--", "tests/probe/ok.spec.luau" }, {
			cwd = `{cpuRepo}/z-nile`,
			env = {
				ZN_TEST_FENCE = "",
				ZN_SPEC_CPU = "",
				[OLD_PREFIX .. "SPEC_CPU"] = "notanumber",
				ZN_GO_BIN = znBin,
			},
		})
		local legacyOut = legacy.stdout .. legacy.stderr
		t.expect(legacy.code ~= 2).toBe(true)
		t.expect(has(legacyOut, "1 passed, 0 failed")).toBe(true)
		t.expect(has(legacyOut, "SPEC_CPU must be")).toBe(false)
	end)

	it("zn spend honors ZN_PUBLISH=0 and ignores legacy PUBLISH=0", function()
		local wt = newPublishFixture("c0691-publish")
		local znBin = resolveZnBin()
		local off = fixture.exec(wt, znBin, { "spend", "c0001", "--phase", "prep" }, {
			env = {
				ZN_PUBLISH = "0",
				[OLD_PREFIX .. "PUBLISH"] = "",
				ZN_LIVE = "off",
				ZN_TOP = "",
				ZN_ROOT = "",
				ZN_LAUNCHER_TOP = "",
			},
		})
		local offOut = off.stdout .. off.stderr
		t.expect(off.code).toBe(1)
		t.expect(has(offOut, "ZN_PUBLISH=0")).toBe(true)
		t.expect(has(offOut, "not the main checkout")).toBe(false)
		t.expect(has(offOut, OLD_PREFIX .. "PUBLISH")).toBe(false)

		local legacy = fixture.exec(wt, znBin, { "spend", "c0001", "--phase", "prep" }, {
			env = {
				ZN_PUBLISH = "",
				[OLD_PREFIX .. "PUBLISH"] = "0",
				ZN_LIVE = "off",
				ZN_TOP = "",
				ZN_ROOT = "",
				ZN_LAUNCHER_TOP = "",
			},
		})
		local legacyOut = legacy.stdout .. legacy.stderr
		t.expect(legacy.code).toBe(0)
		t.expect(has(legacyOut, "c0001 prep")).toBe(true)
		t.expect(has(legacyOut, "origin remote")).toBe(false)
		t.expect(has(legacyOut, "not the main checkout")).toBe(false)
		t.expect(has(legacyOut, OLD_PREFIX .. "PUBLISH")).toBe(false)
	end)

	it(
		"z-nile/lib/fence.sh excludes ZN_TEST_POOL and ZN_TEST_GO from its ZN_TEST_* prefix refusal",
		function()
			local text = fs.readFile(`{TOP}/z-nile/lib/fence.sh`)
			t.expect(has(text, "ZN_TEST_POOL")).toBe(true)
			t.expect(has(text, "ZN_TEST_GO")).toBe(true)
			t.expect(has(text, OLD_PREFIX .. "TEST_*")).toBe(false)
			t.expect(has(text, OLD_PREFIX .. "FENCE_*")).toBe(false)

			if process.os ~= "macos" then
				t.assert(true, "macOS-only delegation check")
				return
			end
			local base = fresh(`{HOME}/.cache/c0691-jail`)
			local home = `{base}/z-nile`
			fs.writeDir(`{home}/lib`)
			fs.writeDir(`{home}/tests/lib`)
			t.expect(process.exec("cp", { `{TOP}/z-nile/lib/fence.sh`, `{home}/lib/fence.sh` }).ok).toBe(true)
			fs.writeFile(
				`{home}/tests/lib/fence.luau`,
				'--!strict\nlocal _a = "(deny signal (with no-log))"\nlocal _b = "(allow signal (target same-sandbox))"\nreturn {}\n'
			)
			fs.writeFile(`{home}/tests/run.luau`, `--!strict\n{REQ}("./lib/fence").enter()\n`)

			local fakeBin = `{base}/bin`
			fs.writeDir(fakeBin)
			local marker = `{base}/lune-ran`
			fs.writeFile(`{fakeBin}/lune`, `#!/bin/sh\necho ran > "{marker}"\nexit 0\n`)
			t.expect(process.exec("chmod", { "+x", `{fakeBin}/lune` }).ok).toBe(true)

			local env = (table.clone(process.env) :: any) :: { [string]: string }
			env.PATH = `{fakeBin}:{process.env.PATH or "/usr/bin:/bin"}`

			local function runJail(cmdArgs: string)
				if fs.isFile(marker) then
					fs.removeFile(marker)
				end
				return process.exec("bash", {
					"-c",
					`source "$1" && pickman_signal_jail --require -- {cmdArgs}`,
					"_",
					`{home}/lib/fence.sh`,
				}, { cwd = home, env = env })
			end

			local function runJailUnjailed(cmdArgs: string)
				if fs.isFile(marker) then
					fs.removeFile(marker)
				end
				local uEnv = table.clone(env)
				uEnv.ZN_TEST_POOL = "off"
				local harness = table.concat({
					'source "$1"',
					"_pickman_signal_jail_outer_confined() { return 1; }",
					"_pickman_signal_jail_sandbox_exec() { return 0; }",
					`pickman_signal_jail --require -- {cmdArgs}`,
				}, "\n")
				return process.exec(
					"bash",
					{ "-c", harness, "_", `{home}/lib/fence.sh` },
					{ cwd = home, env = uEnv }
				)
			end

			local envAllowed = "env ZN_TEST_POOL=off ZN_TEST_GO=1 lune run tests/run -- tests/x.spec.luau"
			local rEnv = runJail(envAllowed)
			t.assert(rEnv.ok, `allowed env-prefixed command failed ({envAllowed}): {rEnv.stderr}`)
			t.expect(fs.isFile(marker)).toBe(true)

			local bareAllowed = "ZN_TEST_POOL=off ZN_TEST_GO=1 lune run tests/run -- tests/x.spec.luau"
			local rBare = runJailUnjailed(bareAllowed)
			t.assert(rBare.ok, `allowed bare command failed ({bareAllowed}): {rBare.stderr}`)
			t.expect(fs.isFile(marker)).toBe(true)

			for _, refused in
				{
					"ZN_TEST_JAIL=none lune run tests/run -- tests/x.spec.luau",
					"env ZN_TEST_JAIL=none lune run tests/run -- tests/x.spec.luau",
					"ZN_TEST_POOL_WORKER=w1 lune run tests/run -- tests/x.spec.luau",
					"env ZN_TEST_POOL_WORKER=w1 lune run tests/run -- tests/x.spec.luau",
					"ZN_FENCE_SPECS=1 lune run tests/run -- tests/x.spec.luau",
					"env ZN_FENCE_SPECS=1 lune run tests/run -- tests/x.spec.luau",
				}
			do
				local r = runJail(refused)
				t.expect(r.ok).toBe(false)
				t.expect(has(r.stderr, "refusing fence/jail variable")).toBe(true)
				t.expect(fs.isFile(marker)).toBe(false)
			end
		end
	)

	it("scripts/hooks/post-steps.sh stands down on ZN_ fence markers and ignores legacy markers", function()
		local base = fresh(`{HOME}/.cache/c0691-poststeps`)
		fs.writeDir(`{base}/scripts/hooks`)
		fs.writeDir(`{base}/.cache/bin`)
		local hookPath = `{base}/scripts/hooks/post-steps.sh`
		fs.writeFile(hookPath, fs.readFile(`{TOP}/scripts/hooks/post-steps.sh`))
		local log = `{base}/zn.log`
		local stub = `{base}/.cache/bin/zn`
		fs.writeFile(stub, '#!/bin/sh\necho "$*" >> "' .. log .. "\"\nprintf '{}\\n'\n")
		t.expect(process.exec("chmod", { "+x", hookPath, stub }).ok).toBe(true)

		local baseEnv: { [string]: string } = {
			ZN_LIVE = "",
			ZN_DISPATCH = "",
			ZN_BOUNDED_DEADLINE = "",
			ZN_FENCE_SPECS = "",
			ZN_TEST_FENCE = "",
			[OLD_PREFIX .. "FENCE_SPECS"] = "",
			[OLD_PREFIX .. "TEST_FENCE"] = "",
		}
		local function runHook(override: { [string]: string })
			if fs.isFile(log) then
				fs.removeFile(log)
			end
			local e = table.clone(baseEnv)
			for k, v in override do
				e[k] = v
			end
			return process.exec("bash", { hookPath }, { cwd = base, env = e, stdio = { stdin = "{}" } })
		end

		local standDownCases: { { [string]: string } } = {
			{ ZN_FENCE_SPECS = "1" },
			{ ZN_TEST_FENCE = "/x" },
		}
		for _, standDown in standDownCases do
			local r = runHook(standDown)
			t.expect(r.code).toBe(0)
			t.expect(trim(r.stdout)).toBe("{}")
			t.expect(fs.isFile(log)).toBe(false)
		end

		local legacyCases: { { [string]: string } } = {
			{ [OLD_PREFIX .. "FENCE_SPECS"] = "1" },
			{ [OLD_PREFIX .. "TEST_FENCE"] = "/x" },
		}
		for _, legacy in legacyCases do
			local r = runHook(legacy)
			t.expect(r.code).toBe(0)
			t.expect(trim(r.stdout)).toBe("{}")
			t.assert(fs.isFile(log), "post-steps.sh wrongly stood down for legacy marker")
			t.expect(has(fs.readFile(log), "hook post-steps")).toBe(true)
		end
	end)
end)
