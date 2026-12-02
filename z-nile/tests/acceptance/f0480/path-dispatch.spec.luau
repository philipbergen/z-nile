--!strict
-- f0480 AC4: bare `zn` from PATH sets ZN_TOP from `git rev-parse --show-toplevel` and ZN_CWD
-- from the caller's folder, always runs the installed copy's engine (never `./zn` or the
-- checkout's engine), while `./zn` in a z-nile feature worktree still runs that worktree's engine.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local zn = require("./znlib")

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function cachedLuneBinDir(home: string): string
	local cacheRoot = `{home}/.cache/zn`
	if not fs.isDir(cacheRoot) then
		error(`expected cache dir at {cacheRoot}`, 2)
	end
	for _, entry in fs.readDir(cacheRoot) do
		local binDir = `{cacheRoot}/{entry}/bin`
		if fs.isFile(`{binDir}/lune`) then
			return binDir
		end
	end
	error(`no extracted lune binary under {cacheRoot}`, 2)
end

return t.spec("f0480 AC4 bare zn PATH dispatch vs ./zn in worktree", function(it)
	it("bare zn runs its own bundled engine rather than checkout ./zn or checkout engine", function()
		zn.needGo()
		local base = zn.fresh("f0480-path")
		local home = `{base}/home`
		fs.writeDir(home)

		local built = zn.build("path", zn.hostLuneArgs(), nil, home)
		if not built.ok then
			error(`znbuild.sh failed ({built.code}): {built.stderr}`, 2)
		end
		local inst = zn.run(built.bin, base, home, { "install" })
		t.expect(inst.code).toBe(0)
		local installedDir = `{home}/.local/bin`
		local installedZn = `{installedDir}/zn`
		t.expect(fs.isFile(installedZn)).toBe(true)

		-- Fixture 1: git repo with a decoy ./zn wrapper and decoy z-nile/engine/main.luau.
		-- Bare `zn` from sub/dir must ignore both decoys and run its installed engine.
		local decoyRepo = `{base}/decoy-repo`
		fs.writeDir(decoyRepo)
		local initDecoy = process.exec("git", { "init", "-q", decoyRepo })
		if not initDecoy.ok then
			error(`git init decoyRepo failed: {initDecoy.stderr}`, 2)
		end
		fs.writeFile(`{decoyRepo}/zn`, "#!/usr/bin/env bash\necho ERR_WORKTREE_WRAPPER\nexit 99\n")
		fixture.exec(decoyRepo, "chmod", { "+x", `{decoyRepo}/zn` })
		fs.writeDir(`{decoyRepo}/z-nile/engine`)
		fs.writeFile(
			`{decoyRepo}/z-nile/engine/main.luau`,
			'print("ERR_WORKTREE_ENGINE")\nerror("should not run checkout engine")\n'
		)
		fs.writeDir(`{decoyRepo}/sub/dir`)
		zn.commit(decoyRepo, "decoy setup")

		local res = zn.run("zn", `{decoyRepo}/sub/dir`, home, {}, {
			PATH = `{installedDir}:{zn.path()}`,
		})
		t.expect(res.code).toBe(0)
		t.expect(has(res.stdout .. res.stderr, "ERR_WORKTREE_WRAPPER")).toBe(false)
		t.expect(has(res.stdout .. res.stderr, "ERR_WORKTREE_ENGINE")).toBe(false)

		-- Fixture 2: feature worktree copy where `./zn` must still run that worktree's own unmerged engine.
		local wtRepo = `{base}/feature-wt`
		fs.writeDir(wtRepo)
		local initWt = process.exec("git", { "init", "-q", wtRepo })
		if not initWt.ok then
			error(`git init wtRepo failed: {initWt.stderr}`, 2)
		end
		zn.copyTooling(wtRepo, false)
		fs.writeFile(
			`{wtRepo}/z-nile/engine/main.luau`,
			'local process = require("@lune/process")\n'
				.. 'print("WT_ENGINE TOP=" .. (process.env.ZN_TOP or "") .. " CWD=" .. (process.env.ZN_CWD or ""))\n'
		)
		fs.writeDir(`{wtRepo}/nested/pkg`)
		zn.commit(wtRepo, "feature worktree")

		local luneDir = cachedLuneBinDir(home)
		local wtRes = zn.run(`{wtRepo}/zn`, `{wtRepo}/nested/pkg`, home, { "status" }, {
			PATH = `{luneDir}:{installedDir}:{zn.path()}`,
		})
		t.expect(wtRes.code).toBe(0)
		t.expect(has(wtRes.stdout, `WT_ENGINE TOP={fixture.physical(wtRepo)}`)).toBe(true)
		t.expect(has(wtRes.stdout, "CWD=nested/pkg")).toBe(true)
	end)

	it("Go unit tests pin ZN_TOP, ZN_CWD, chdir and bundled engine invocation for bare zn", function()
		zn.needGo()
		local base = zn.fresh("f0480-path-go")
		zn.runGoTest(
			base,
			"./cmd/zn",
			"^(TestBareZnSetsTopCwdChdirsAndRunsBundledEngine|TestWithNoTrackerTheEngineStartsAsBefore)$",
			{ "TestBareZnSetsTopCwdChdirsAndRunsBundledEngine", "TestWithNoTrackerTheEngineStartsAsBefore" }
		)
	end)
end)
