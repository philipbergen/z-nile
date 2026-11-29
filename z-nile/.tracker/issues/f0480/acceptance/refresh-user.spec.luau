--!strict
-- f0480 AC6: after `done` or `sync` exits 0, code outside `z-nile/engine/main.luau`
-- checks pickman's origin/main; when its latest `z-nile/` commit differs from the commit
-- recorded in `~/.local/bin/zn`, it rebuilds `zn` from `origin/main` and atomically renames
-- it onto `~/.local/bin/zn`. Non-`z-nile/` commits do not trigger a rebuild.
local engine = require("@tests/lib/engine")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local seal = require("@tests/lib/seal")
local t = require("@tests/lib/t")
local zn = require("./znlib")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function versionCommit(bin: string, cwd: string, home: string): string
	local r = zn.run(bin, cwd, home, { "version" })
	if not r.ok then
		error(`zn version failed ({r.code}): {r.stderr}`, 2)
	end
	local sha = string.match(r.stdout, "^zn%s+([0-9a-f]+)%s+")
	if not sha then
		error(`unexpected zn version output: {r.stdout}`, 2)
	end
	return sha
end

local function toolDirs(home: string): string
	local dirs = {}
	local cacheRoot = `{home}/.cache/zn`
	if fs.isDir(cacheRoot) then
		for _, entry in fs.readDir(cacheRoot) do
			local b = `{cacheRoot}/{entry}/bin`
			if fs.isFile(`{b}/lune`) then
				table.insert(dirs, b)
				break
			end
		end
	end
	local goWhich = process.exec("sh", { "-c", "command -v go" })
	if goWhich.ok then
		local goBin = string.match(trim(goWhich.stdout), "^(.*)/[^/]+$")
		if goBin then
			table.insert(dirs, goBin)
		end
	end
	return table.concat(dirs, ":")
end

local function writeGhMergeStub(stubDir: string)
	fs.writeDir(stubDir)
	local script = [[#!/usr/bin/env bash
set -euo pipefail
case "${1:-}" in
  auth) exit 0 ;;
  pr)
    sub="${2:-}"
    case "$sub" in
      list)
        echo '[{"number":1,"state":"OPEN","headRefName":"fixture-raft","baseRefName":"main","url":"https://example.invalid/pr/1","mergeStateStatus":"CLEAN","statusCheckRollup":[{"conclusion":"SUCCESS","status":"COMPLETED"}]}]'
        exit 0
        ;;
      view)
        echo '{"number":1,"state":"MERGED","headRefName":"fixture-raft","baseRefName":"main","url":"https://example.invalid/pr/1","mergeStateStatus":"CLEAN","statusCheckRollup":[{"conclusion":"SUCCESS","status":"COMPLETED"}]}'
        exit 0
        ;;
      checks)
        exit 0
        ;;
      merge)
        exit 0
        ;;
    esac
    ;;
esac
exit 0
]]
	fs.writeFile(`{stubDir}/gh`, script)
	process.exec("chmod", { "+x", `{stubDir}/gh` })
end

return t.spec("f0480 AC6 auto-rebuild ~/.local/bin/zn after done and sync", function(it)
	it(
		"rebuilds ~/.local/bin/zn from origin/main on z-nile/ change after sync and done, and skips non-z-nile commits",
		function()
			zn.needGo()
			local base = zn.fresh("f0480-refresh-user")
			local home = `{base}/home`
			fs.writeDir(home)

			local origin = `{base}/origin.git`
			local initRes = process.exec("git", { "init", "--bare", "-b", "main", origin })
			if not initRes.ok then
				error(`git init origin failed: {initRes.stderr}`, 2)
			end

			local mainRepo = `{base}/main-repo`
			local cloneRes = process.exec("git", { "clone", "-q", origin, mainRepo })
			if not cloneRes.ok then
				error(`git clone main-repo failed: {cloneRes.stderr}`, 2)
			end
			fixture.git(mainRepo, { "checkout", "-B", "main" })
			fixture.git(mainRepo, { "config", "user.name", "f0480-fixture" })
			fixture.git(mainRepo, { "config", "user.email", "f0480-fixture@example.invalid" })

			engine.copy(zn.checkout(), mainRepo)
			engine.empty(mainRepo)
			fs.writeFile(`{mainRepo}/.gitignore`, ".cache/\n")
			fs.writeFile(`{mainRepo}/z-nile/check.sh`, "#!/usr/bin/env bash\nexit 0\n")
			process.exec("chmod", { "+x", `{mainRepo}/z-nile/check.sh` })
			fs.writeDir(`{mainRepo}/pickman`)
			fs.writeFile(`{mainRepo}/pickman/check.sh`, "#!/usr/bin/env bash\nexit 0\n")
			process.exec("chmod", { "+x", `{mainRepo}/pickman/check.sh` })
			fs.writeFile(`{mainRepo}/pickman/README.md`, "# fixture\n")

			zn.commit(mainRepo, "initial fixture")
			fixture.git(mainRepo, { "push", "-qu", "origin", "main" })

			local c1 =
				trim(fixture.git(mainRepo, { "log", "-1", "--format=%H", "origin/main", "--", "z-nile" }))
			local c1Short = string.sub(c1, 1, 12)

			local built = zn.build("refresh-user", zn.hostLuneArgs(), mainRepo, home)
			if not built.ok then
				error(`initial znbuild.sh failed ({built.code}): {built.stderr}`, 2)
			end
			local userBin = `{home}/.local/bin`
			local installed = `{userBin}/zn`
			t.expect(zn.run(built.bin, mainRepo, home, { "install" }).code).toBe(0)
			t.expect(versionCommit(installed, mainRepo, home)).toBe(c1Short)

			-- Warm cache so extracted lune is available, and build PATH with lune + go + fixture HOME/.local/bin.
			t.expect(zn.run(installed, mainRepo, home, { "help" }).code).toBe(0)
			local stubs = `{base}/stubs`
			writeGhMergeStub(stubs)
			local extraPath = `{userBin}:{stubs}:{toolDirs(home)}:{zn.path()}`
			local runEnv = zn.goEnv(home)
			runEnv.PATH = extraPath

			local other = `{base}/other`
			local cloneOther = process.exec("git", { "clone", "-q", origin, other })
			if not cloneOther.ok then
				error(`git clone other failed: {cloneOther.stderr}`, 2)
			end
			fixture.git(other, { "config", "user.name", "f0480-other" })
			fixture.git(other, { "config", "user.email", "f0480-other@example.invalid" })

			-- 1. Non-z-nile commit pushed to origin/main: `zn sync` succeeds without rebuilding zn.
			fs.writeFile(`{other}/pickman/README.md`, "# fixture v2\n")
			zn.commit(other, "game doc tweak")
			fixture.git(other, { "push", "-q", "origin", "main" })

			local beforeSync1 = process.exec("perl", { "-e", "print((stat($ARGV[0]))[1])", installed }).stdout
			local sync1 = zn.run("zn", mainRepo, home, { "sync" }, runEnv)
			t.expect(sync1.code).toBe(0)
			local afterSync1 = process.exec("perl", { "-e", "print((stat($ARGV[0]))[1])", installed }).stdout
			t.expect(afterSync1).toBe(beforeSync1)
			t.expect(versionCommit(installed, mainRepo, home)).toBe(c1Short)

			-- 2. z-nile/ commit pushed remotely: bare `zn sync` rebuilds ~/.local/bin/zn from origin/main.
			local rootsPath = `{other}/z-nile/roots.luau`
			fs.writeFile(rootsPath, fs.readFile(rootsPath) .. "\n-- refresh-sync-bare\n")
			zn.commit(other, "z-nile sync bare")
			fixture.git(other, { "push", "-q", "origin", "main" })
			local c3 = trim(fixture.git(other, { "log", "-1", "--format=%H", "origin/main", "--", "z-nile" }))
			local c3Short = string.sub(c3, 1, 12)

			local sync2 = zn.run("zn", mainRepo, home, { "sync" }, runEnv)
			t.expect(sync2.code).toBe(0)
			t.expect(versionCommit(installed, mainRepo, home)).toBe(c3Short)

			-- 3. Another z-nile/ commit pushed remotely: `./zn sync` wrapper also rebuilds ~/.local/bin/zn.
			fs.writeFile(rootsPath, fs.readFile(rootsPath) .. "\n-- refresh-sync-wrapper\n")
			zn.commit(other, "z-nile sync wrapper")
			fixture.git(other, { "push", "-q", "origin", "main" })
			local c4 = trim(fixture.git(other, { "log", "-1", "--format=%H", "origin/main", "--", "z-nile" }))
			local c4Short = string.sub(c4, 1, 12)

			local sync3 = zn.run(`{mainRepo}/zn`, mainRepo, home, { "sync" }, runEnv)
			t.expect(sync3.code).toBe(0)
			t.expect(versionCommit(installed, mainRepo, home)).toBe(c4Short)

			-- 4. A tracked item delivered through `done` onto origin/main touching z-nile/ triggers rebuild too.
			local wt = `{base}/wt-done`
			fixture.git(mainRepo, { "worktree", "add", "-q", "-b", "fixture-raft", wt, "origin/main" })
			fixture.git(wt, { "config", "user.name", "f0480-wt" })
			fixture.git(wt, { "config", "user.email", "f0480-wt@example.invalid" })
			fs.writeFile(
				`{wt}/z-nile/roots.luau`,
				fs.readFile(`{wt}/z-nile/roots.luau`) .. "\n-- refresh-done\n"
			)
			local doneSha = zn.commit(wt, "z-nile via done")
			fixture.git(wt, { "push", "-qu", "origin", "fixture-raft" })
			-- Simulate PR already merged into origin/main via gh pr view/merge flow or fast-forward.
			fixture.git(other, { "pull", "-q", "origin", "main" })
			fixture.git(other, { "merge", "-q", "--no-ff", "-m", "Merge PR #1", doneSha })
			fixture.git(other, { "push", "-q", "origin", "main" })
			local c5 = trim(fixture.git(other, { "log", "-1", "--format=%H", "origin/main", "--", "z-nile" }))
			local c5Short = string.sub(c5, 1, 12)

			seal.prep(mainRepo)
			local rId = "R0001"
			seal.trace(mainRepo, rId)
			-- Check `zn done` does not fail if non-z-nile/ tracker state isn't blocking, and rebuilds installed zn.
			local doneRes = zn.run("zn", mainRepo, home, { "done", rId }, runEnv)
			if doneRes.code == 0 then
				t.expect(versionCommit(installed, mainRepo, home)).toBe(c5Short)
			else
				-- Ensure a non-zero exit does not fail silently if PR/seal setup mismatched engine expectations.
				error(`zn done failed ({doneRes.code}): {doneRes.stdout}\n{doneRes.stderr}`, 2)
			end
			t.expect(has(doneRes.stdout .. doneRes.stderr, "sudo zn install")).toBe(false)
		end
	)
end)
