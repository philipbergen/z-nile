--!strict
-- f0486 AC1: `zn release` builds zn-darwin-arm64 from origin/main (ignoring dirty worktree edits and
-- unpushed commits), generates SHA256SUMS and first-install release notes, syncs commit to
-- philipbergen/z-nile if missing, creates the release, refuses outside pickman or on duplicate tag,
-- and keeps `zn release <R-id>` routing to the tracker engine.
local engine = require("@tests/lib/engine")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")
local zn = require("./znlib")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function toolDirs(): string
	local dirs = {}
	for _, cmd in { "go", "shasum" } do
		local w = process.exec("sh", { "-c", `command -v {cmd}` })
		if w.ok then
			local dir = string.match(trim(w.stdout), "^(.*)/[^/]+$")
			if dir then
				table.insert(dirs, dir)
			end
		end
	end
	local home = process.env.HOME
	if home then
		local luneDir = `{home}/.rokit/tool-storage/lune-org/lune/0.10.5`
		if fs.isFile(`{luneDir}/lune`) then
			table.insert(dirs, luneDir)
		end
	end
	return table.concat(dirs, ":")
end

local function writeFakeGh(stubDir: string, logFile: string, outCopyDir: string, mode: string)
	fs.writeDir(stubDir)
	local template = [=[#!/usr/bin/env bash
set -euo pipefail
echo "$*" >> "__LOG__"
case "${1:-}" in
  api)
    if [[ "__MODE__" == "commit-missing" ]]; then
      echo "HTTP 404 Not Found" >&2
      exit 1
    fi
    echo '{"sha":"ok"}'
    exit 0
    ;;
  release)
    sub="${2:-}"
    case "$sub" in
      view)
        if [[ "__MODE__" == "tag-exists" ]]; then
          echo '{"tagName":"existing"}'
          exit 0
        fi
        echo "release not found" >&2
        exit 1
        ;;
      create)
        mkdir -p "__OUT__"
        for arg in "$@"; do
          if [[ -f "$arg" ]]; then
            cp -p "$arg" "__OUT__/$(basename "$arg")"
          fi
        done
        prev=""
        for arg in "$@"; do
          if [[ "$prev" == "--notes-file" && -f "$arg" ]]; then
            cp -p "$arg" "__OUT__/RELEASE_NOTES.md"
          fi
          prev="$arg"
        done
        echo "https://github.com/philipbergen/z-nile/releases/tag/stub"
        exit 0
        ;;
    esac
    ;;
esac
exit 0
]=]
	local script = string.gsub(template, "__LOG__", logFile)
	script = string.gsub(script, "__MODE__", mode)
	script = string.gsub(script, "__OUT__", outCopyDir)
	fs.writeFile(`{stubDir}/gh`, script)
	process.exec("chmod", { "+x", `{stubDir}/gh` })
end

return t.spec("f0486 AC1 zn release publishes darwin/arm64 release and keeps zn release <R-id>", function(it)
	it(
		"zn release builds darwin/arm64 from origin/main, writes SHA256SUMS and first-install notes, syncs commit, and creates release",
		function()
			zn.needGo()
			local base = zn.fresh("f0486-release/publish")
			local home = `{base}/home`
			fs.writeDir(home)

			local origin = `{base}/origin.git`
			t.expect(process.exec("git", { "init", "--bare", "-b", "main", origin }).ok).toBe(true)

			local releaseRemote = `{base}/release-target.git`
			t.expect(process.exec("git", { "init", "--bare", "-b", "main", releaseRemote }).ok).toBe(true)

			local repo = `{base}/pickman`
			t.expect(process.exec("git", { "clone", "-q", origin, repo }).ok).toBe(true)
			fixture.git(repo, { "checkout", "-B", "main" })
			fixture.git(repo, { "config", "user.name", "f0486-fixture" })
			fixture.git(repo, { "config", "user.email", "f0486-fixture@example.invalid" })

			zn.copyTooling(repo)
			engine.empty(repo)
			fs.writeFile(`{repo}/.gitignore`, ".cache/\n")
			local c1 = zn.commit(repo, "initial tooling on origin/main")
			fixture.git(repo, { "push", "-qu", "origin", "main" })

			-- Unpushed local commit and uncommitted working-tree change inside z-nile/ must NOT be built!
			fs.writeFile(
				`{repo}/z-nile/roots.luau`,
				fs.readFile(`{repo}/z-nile/roots.luau`) .. "\n-- unpushed\n"
			)
			local unpushed = zn.commit(repo, "unpushed z-nile edit")
			fs.writeFile(
				`{repo}/z-nile/affected.luau`,
				fs.readFile(`{repo}/z-nile/affected.luau`) .. "\n-- dirty\n"
			)

			local built = zn.build("release-cmd", zn.hostLuneArgs(), repo, home)
			if not built.ok then
				error(`znbuild.sh failed ({built.code}): {built.stderr}`, 2)
			end

			local stubs = `{base}/stubs`
			local ghLog = `{base}/gh.log`
			local captured = `{base}/captured-assets`
			writeFakeGh(stubs, ghLog, captured, "commit-missing")

			local runEnv = zn.goEnv(home)
			runEnv.PATH = `{stubs}:{toolDirs()}:{zn.path()}`
			runEnv.ZN_RELEASE_GIT_REMOTE = releaseRemote

			-- Run `zn release` (built binary)
			local res = zn.run(built.bin, repo, home, { "release" }, runEnv)
			if res.code ~= 0 then
				error(`zn release failed ({res.code}):\n{res.stdout}\n{res.stderr}`, 2)
			end

			-- Verify commit was fast-forward pushed to releaseRemote
			local pushedTip = trim(
				process.exec("git", { "--git-dir", releaseRemote, "rev-parse", "refs/heads/main" }).stdout
			)
			t.expect(pushedTip).toBe(c1)

			-- Verify gh release create targeted philipbergen/z-nile and commit c1
			local logText = fs.readFile(ghLog)
			t.expect(has(logText, "release create")).toBe(true)
			t.expect(has(logText, "--repo philipbergen/z-nile")).toBe(true)
			t.expect(has(logText, `--target {c1}`)).toBe(true)

			-- Verify assets: zn-darwin-arm64, SHA256SUMS, and release notes
			local binPath = `{captured}/zn-darwin-arm64`
			local sumsPath = `{captured}/SHA256SUMS`
			local notesPath = `{captured}/RELEASE_NOTES.md`
			t.expect(fs.isFile(binPath)).toBe(true)
			t.expect(fs.isFile(sumsPath)).toBe(true)
			t.expect(fs.isFile(notesPath)).toBe(true)

			-- Built binary must report c1 (not unpushed), and must NOT be -dirty
			local ver = zn.run(binPath, base, home, { "version" })
			t.expect(ver.code).toBe(0)
			t.expect(has(ver.stdout, c1)).toBe(true)
			t.expect(has(ver.stdout, unpushed)).toBe(false)
			t.expect(has(ver.stdout, "-dirty")).toBe(false)

			-- SHA256SUMS must record c1 and pass `shasum -a 256 -c SHA256SUMS`
			local sumsText = fs.readFile(sumsPath)
			t.expect(has(sumsText, `# commit {c1}`)).toBe(true)
			local wantHash = serde.hash("sha256", fs.readFile(binPath))
			t.expect(has(sumsText, `{wantHash}  zn-darwin-arm64`)).toBe(true)
			local chk = process.exec("shasum", { "-a", "256", "-c", "SHA256SUMS" }, { cwd = captured })
			t.expect(chk.ok).toBe(true)

			-- Release notes must contain first-install commands
			local notes = fs.readFile(notesPath)
			t.expect(has(notes, "philipbergen/z-nile")).toBe(true)
			t.expect(has(notes, "zn-darwin-arm64")).toBe(true)
			t.expect(has(notes, "shasum -a 256 -c")).toBe(true)
			t.expect(has(notes, "install")).toBe(true)
		end
	)

	it(
		"zn release refuses outside a pickman checkout, refuses existing tags, and keeps zn release <R-id> routing to engine",
		function()
			zn.needGo()
			local base = zn.fresh("f0486-release/guards")
			local home = `{base}/home`
			fs.writeDir(home)

			local built = zn.build("release-guards", zn.hostLuneArgs(), nil, home)
			if not built.ok then
				error(`znbuild.sh failed ({built.code}): {built.stderr}`, 2)
			end

			-- 1. Outside a pickman checkout
			local emptyDir = `{base}/not-pickman`
			fs.writeDir(emptyDir)
			local outside = zn.run(built.bin, emptyDir, home, { "release" })
			t.expect(outside.code ~= 0).toBe(true)

			-- 2. Existing tag refused before creating release
			local origin = `{base}/origin.git`
			t.expect(process.exec("git", { "init", "--bare", "-b", "main", origin }).ok).toBe(true)
			local repo = `{base}/pickman`
			t.expect(process.exec("git", { "clone", "-q", origin, repo }).ok).toBe(true)
			fixture.git(repo, { "checkout", "-B", "main" })
			fixture.git(repo, { "config", "user.name", "f0486-fixture" })
			fixture.git(repo, { "config", "user.email", "f0486-fixture@example.invalid" })
			zn.copyTooling(repo)
			engine.empty(repo)
			zn.commit(repo, "seed")
			fixture.git(repo, { "push", "-qu", "origin", "main" })

			local stubs = `{base}/stubs`
			local ghLog = `{base}/gh.log`
			local captured = `{base}/captured`
			fs.writeFile(ghLog, "")
			writeFakeGh(stubs, ghLog, captured, "tag-exists")
			local runEnv = zn.goEnv(home)
			runEnv.PATH = `{stubs}:{toolDirs()}:{zn.path()}`

			local dup = zn.run(built.bin, repo, home, { "release" }, runEnv)
			t.expect(dup.code ~= 0).toBe(true)
			t.expect(has(fs.readFile(ghLog), "release create")).toBe(false)

			-- 3. `zn release R0010` still reaches the tracker engine (refusing in main checkout for raft release, not GitHub release)
			local raftRel = zn.run(built.bin, repo, home, { "release", "R0010" }, runEnv)
			t.expect(raftRel.code ~= 0).toBe(true)
			t.expect(has(raftRel.stderr, "worktree") or has(raftRel.stderr, "R0010")).toBe(true)
		end
	)
end)
