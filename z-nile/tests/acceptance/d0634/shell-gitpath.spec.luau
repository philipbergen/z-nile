--!strict
-- d0634 AC4: shell entry points (`zn`, `z-nile/check.sh`, `z-nile/lib/fence.sh` via `z-nile/lib/gitpath.sh`)
-- prefer the real Mach-O developer-dir `git` ahead of `/usr/bin/git` on Darwin whenever `/usr/bin/git` is
-- Apple's `xcrun` shim and a real developer-dir `git` exists, while preserving earlier PATH entries, leaving
-- PATH untouched when `/usr/bin` is absent, avoiding duplicates, degrading gracefully in partial-copy
-- fixtures without `gitpath.sh`, protecting `z-nile/lib/gitpath.sh` in light-path rules, and doing nothing
-- on non-Darwin or non-shim hosts.
-- Requires only @tests/lib/* and @lune/* (c0460). Fixture under .cache/d0634-shell-gitpath.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local CLT_DIR = "/Library/Developer/CommandLineTools/usr/bin"
local XCODE_DIR = "/Applications/Xcode.app/Contents/Developer/usr/bin"

local function expectedDevGit(): (string?, string?)
	if process.os ~= "macos" then
		return nil, nil
	end
	if fs.isFile(`{CLT_DIR}/git`) then
		return CLT_DIR, `{CLT_DIR}/git`
	end
	if fs.isFile(`{XCODE_DIR}/git`) then
		return XCODE_DIR, `{XCODE_DIR}/git`
	end
	return nil, nil
end

local function makeExec(path: string, body: string)
	local dir = string.match(path, "^(.*)/[^/]+$")
	if dir then
		fs.writeDir(dir)
	end
	fs.writeFile(path, body)
	process.exec("chmod", { "+x", path })
end

-- Build a minimal PATH that keeps the runner's open-guard stub dir (if present) and omits developer-dir git.
local function minimalPath(extraBefore: string?): string
	local parts: { string } = {}
	if extraBefore and extraBefore ~= "" then
		table.insert(parts, extraBefore)
	end
	for seg in string.gmatch(process.env.PATH or "", "[^:]+") do
		if string.find(seg, "open-guard", 1, true) ~= nil then
			table.insert(parts, seg)
		end
	end
	table.insert(parts, "/usr/bin")
	table.insert(parts, "/bin")
	return table.concat(parts, ":")
end

return t.spec(
	"d0634 AC4: shell entry points prefer real Mach-O git ahead of /usr/bin/git on Darwin",
	function(it)
		it(
			"AC4: z-nile/lib/gitpath.sh inserts real developer-dir git before /usr/bin and preserves earlier entries, missing /usr/bin, non-shim, and non-Darwin",
			function()
				local helper = `{TOP}/z-nile/lib/gitpath.sh`
				t.expect(fs.isFile(helper)).toBe(true)

				local home = fixture.physical(".") :: string
				local base = `{home}/.cache/d0634-shell-gitpath/unit`
				if fs.isDir(base) then
					fs.removeDir(base)
				end
				fs.writeDir(base)

				-- Synthetic shim vs real git binaries so non-Darwin/non-shim/size-cap/marker logic is pinned deterministically.
				local fakeShim = `{base}/fake-usr-git`
				local fakeSecondMarkerShim = `{base}/fake-usr-git-marker2`
				local fakeOversizeShim = `{base}/fake-oversize-git`
				local fakeNonShim = `{base}/fake-real-usr-git`
				local cand1Dir = `{base}/clt/usr/bin`
				local cand2Dir = `{base}/xcode/usr/bin`
				local cand1 = `{cand1Dir}/git`
				local cand2 = `{cand2Dir}/git`
				makeExec(fakeShim, "#!/bin/sh\n# libxcselect.dylib stub\nexit 0\n")
				makeExec(fakeSecondMarkerShim, "#!/bin/sh\n# com.apple.dt.xcode_select.tool-shim\nexit 0\n")
				local oversizeHead = "#!/bin/sh\n# libxcselect.dylib\n"
				makeExec(fakeOversizeShim, oversizeHead .. string.rep("x", 1048577 - #oversizeHead))
				makeExec(fakeNonShim, "#!/bin/sh\n# plain git binary\nexit 0\n")
				makeExec(cand1, "#!/bin/sh\necho clt-git\n")
				makeExec(cand2, "#!/bin/sh\necho xcode-git\n")

				local function rewrite(
					pathIn: string,
					osName: string,
					usrGit: string,
					c1: string,
					c2: string
				): string
					local r = process.exec("bash", {
						"-c",
						'source "$1" && zn_rewrite_git_path "$2" "$3" "$4" "$5" "$6"',
						"_",
						helper,
						pathIn,
						osName,
						usrGit,
						c1,
						c2,
					})
					t.expect(r.ok).toBe(true)
					return trim(r.stdout)
				end

				-- 1. Plain /usr/bin:/bin -> cand1Dir inserted immediately before /usr/bin.
				t.expect(rewrite("/usr/bin:/bin", "darwin25", fakeShim, cand1, cand2))
					.toBe(`{cand1Dir}:/usr/bin:/bin`)

				-- 2. Second xcrun marker (com.apple.dt.xcode_select.tool-shim) is also recognized when <= 1 MiB.
				t.expect(rewrite("/usr/bin:/bin", "darwin25", fakeSecondMarkerShim, cand1, cand2))
					.toBe(`{cand1Dir}:/usr/bin:/bin`)

				-- 3. Oversized (> 1 MiB = 1048577 bytes) file containing libxcselect.dylib is NOT treated as an xcrun shim.
				t.expect(rewrite("/usr/bin:/bin", "darwin25", fakeOversizeShim, cand1, cand2))
					.toBe("/usr/bin:/bin")

				-- 4. Earlier custom/Homebrew entry stays ahead of cand1Dir, which stays ahead of /usr/bin.
				t.expect(rewrite("/opt/homebrew/bin:/usr/bin:/bin", "darwin25", fakeShim, cand1, cand2))
					.toBe(`/opt/homebrew/bin:{cand1Dir}:/usr/bin:/bin`)

				-- 5. Missing /usr/bin -> PATH left untouched (never injects git when /usr/bin was hidden).
				t.expect(rewrite("/tmp/only:/bin", "darwin25", fakeShim, cand1, cand2)).toBe("/tmp/only:/bin")

				-- 6. Already ahead of /usr/bin -> unchanged (no duplicate).
				t.expect(rewrite(`{cand1Dir}:/usr/bin:/bin`, "darwin25", fakeShim, cand1, cand2))
					.toBe(`{cand1Dir}:/usr/bin:/bin`)
				t.expect(rewrite(`{cand2Dir}:/usr/bin:/bin`, "darwin25", fakeShim, cand1, cand2))
					.toBe(`{cand2Dir}:/usr/bin:/bin`)

				-- 7. Fallback to cand2 when cand1 does not exist.
				t.expect(rewrite("/usr/bin:/bin", "darwin25", fakeShim, `{base}/missing/git`, cand2))
					.toBe(`{cand2Dir}:/usr/bin:/bin`)

				-- 8. Non-shim /usr/bin/git -> PATH left untouched.
				t.expect(rewrite("/usr/bin:/bin", "darwin25", fakeNonShim, cand1, cand2))
					.toBe("/usr/bin:/bin")

				-- 9. Non-Darwin -> PATH left untouched.
				t.expect(rewrite("/usr/bin:/bin", "linux-gnu", fakeShim, cand1, cand2)).toBe("/usr/bin:/bin")

				-- 10. Missing both developer-dir candidates -> PATH left untouched.
				t.expect(rewrite("/usr/bin:/bin", "darwin25", fakeShim, `{base}/no1/git`, `{base}/no2/git`))
					.toBe("/usr/bin:/bin")

				-- 11. Developer-dir listed AFTER /usr/bin -> moved ahead of /usr/bin without duplication.
				t.expect(rewrite(`/usr/bin:{cand1Dir}:/bin`, "darwin25", fakeShim, cand1, cand2))
					.toBe(`{cand1Dir}:/usr/bin:/bin`)

				-- 12. Light-path protection lists z-nile/lib/gitpath.sh in both Luau and Go (F4). c0524: the Luau light-path
				-- list is gone with the engine; Go's readycheck.go holds the same rule.
				t.expect(
					has(
						fs.readFile(`{TOP}/z-nile/go/internal/cmd/deliveryutil/readycheck.go`),
						'"z-nile/lib/gitpath.sh"'
					)
				).toBe(true)
				t.expect(
					has(
						fs.readFile(`{TOP}/z-nile/go/internal/cmd/deliveryutil/readycheck.go`),
						'"z-nile/lib/gitpath.sh"'
					)
				).toBe(true)
			end
		)

		it(
			"AC4: ./zn, z-nile/lib/fence.sh, and z-nile/check.sh resolve real Mach-O git ahead of /usr/bin/git on Darwin while preserving earlier git",
			function()
				local devDir, devGit = expectedDevGit()
				if not devDir or not devGit then
					t.assert(true, "skip: host has no Darwin developer-dir git")
					return
				end

				local home = fixture.physical(".") :: string
				local base = `{home}/.cache/d0634-shell-gitpath/e2e`
				if fs.isDir(base) then
					fs.removeDir(base)
				end
				fs.writeDir(base)
				-- Own fixture HOME so check.sh's `$HOME/.rokit/bin:$PATH` never shadows `{probeBin}/lune`
				-- and shell invocations stay isolated from the developer's `~/.gitconfig`.
				local fxHome = `{base}/home`
				fs.writeDir(fxHome)

				-- 1. ./zn run with minimal PATH=/usr/bin:/bin resolves real Mach-O git (not /usr/bin/git).
				local rZn = process.exec(
					`{TOP}/zn`,
					{ "run", "--time", "15", "--", "sh", "-c", "command -v git" },
					{
						cwd = TOP,
						env = { HOME = fxHome, PATH = minimalPath(nil) },
					}
				)
				t.expect(rZn.ok).toBe(true)
				t.expect(trim(rZn.stdout)).toBe(devGit)

				-- 2. `bash zn ...` (no slash in BASH_SOURCE[0]) also resolves real Mach-O git (F5).
				local rBareZn = process.exec(
					"bash",
					{ "zn", "run", "--time", "15", "--", "sh", "-c", "command -v git" },
					{
						cwd = TOP,
						env = { HOME = fxHome, PATH = minimalPath(nil) },
					}
				)
				t.expect(rBareZn.ok).toBe(true)
				t.expect(trim(rBareZn.stdout)).toBe(devGit)

				-- 3. ./zn run preserves an earlier git binary ahead of /usr/bin on PATH.
				local customBin = `{base}/custom-bin`
				local customGit = `{customBin}/git`
				makeExec(customGit, "#!/bin/sh\necho custom-git\n")
				local rCustom = process.exec(
					`{TOP}/zn`,
					{ "run", "--time", "15", "--", "sh", "-c", "command -v git" },
					{
						cwd = TOP,
						env = { HOME = fxHome, PATH = minimalPath(customBin) },
					}
				)
				t.expect(rCustom.ok).toBe(true)
				t.expect(trim(rCustom.stdout)).toBe(customGit)

				-- 4. z-nile/lib/fence.sh pickman_fence and pickman_guarded prefer real Mach-O git ahead of /usr/bin/git.
				local fxRepo = `{base}/fx-repo`
				fs.writeDir(fxRepo)
				local init = process.exec(devGit, { "init", "-q", "-b", "main", fxRepo })
				t.expect(init.ok).toBe(true)
				local rFence = process.exec("bash", {
					"-c",
					'source "$1" && pickman_fence "$2" checks && command -v git',
					"_",
					`{TOP}/z-nile/lib/fence.sh`,
					fxRepo,
				}, {
					cwd = fxRepo,
					env = { HOME = fxHome, PATH = minimalPath(nil) },
				})
				t.expect(rFence.ok).toBe(true)
				t.expect(trim(rFence.stdout)).toBe(devGit)

				local rGuarded = process.exec("bash", {
					"-c",
					'source "$1" && pickman_guarded "$2" >/dev/null && command -v git',
					"_",
					`{TOP}/z-nile/lib/fence.sh`,
					fxRepo,
				}, {
					cwd = fxRepo,
					env = { HOME = fxHome, PATH = minimalPath(nil) },
				})
				t.expect(rGuarded.ok).toBe(true)
				t.expect(trim(rGuarded.stdout)).toBe(devGit)

				-- 5. z-nile/check.sh --plan (with a recording probe for ./zn) exports real Mach-O git ahead of /usr/bin.
				-- c0524: check.sh calls the Go ./zn where it ran lune, so the probe stands in for zn (ZN_GO_BIN): it records
				-- the git check.sh's PATH resolves and hands the command to the real Go zn.
				local probeBin = `{base}/probe-bin`
				local probeLog = `{base}/check-git.log`
				fs.writeDir(probeBin)
				-- c0524: check.sh refuses without go when the branch changes z-nile/go (the cutover's own branch does),
				-- so the probe folder carries the real go alone, beside no git
				local realGo = trim(process.exec("sh", { "-c", "command -v go" }).stdout)
				if realGo ~= "" then
					t.assert(process.exec("ln", { "-s", realGo, `{probeBin}/go` }).ok, "link go")
				end
				local realZn = process.env.ZN_PREBUILT_ZN or `{TOP}/.cache/bin/zn`
				local probeZn = `{base}/probe-zn`
				makeExec(probeZn, table.concat({
					"#!/bin/sh",
					`command -v git > '{probeLog}'`,
					`exec '{realZn}' "$@"`,
				}, "\n") .. "\n")
				local rCheck = process.exec("bash", { `{TOP}/z-nile/check.sh`, "--plan" }, {
					cwd = TOP,
					env = {
						HOME = fxHome,
						PATH = minimalPath(probeBin),
						ZN_MEASURED = "1",
						ZN_GO_BIN = probeZn,
					},
				})
				t.expect(rCheck.ok).toBe(true)
				t.expect(fs.isFile(probeLog)).toBe(true)
				t.expect(trim(fs.readFile(probeLog))).toBe(devGit)

				-- 6. Partial-copy fixtures omitting z-nile/lib/gitpath.sh degrade gracefully without command-not-found (F4).
				local partial = `{base}/partial`
				fs.writeDir(`{partial}/z-nile/lib`)
				fs.writeFile(`{partial}/z-nile/lib/fence.sh`, fs.readFile(`{TOP}/z-nile/lib/fence.sh`))
				fs.writeFile(`{partial}/z-nile/lib/par.sh`, fs.readFile(`{TOP}/z-nile/lib/par.sh`))
				fs.writeFile(`{partial}/z-nile/lib/cpu.sh`, fs.readFile(`{TOP}/z-nile/lib/cpu.sh`))
				fs.writeFile(`{partial}/z-nile/check.sh`, fs.readFile(`{TOP}/z-nile/check.sh`))
				fs.writeFile(`{partial}/zn`, fs.readFile(`{TOP}/zn`))
				-- c0524: check.sh's plan asks the Go ./zn affected, which refuses to guess the roots without a registry
				fs.writeFile(
					`{partial}/z-nile/projects.toml`,
					'retired = []\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
				)
				process.exec("chmod", { "+x", `{partial}/zn`, `{partial}/z-nile/check.sh` })
				local cpHooks = process.exec(
					"cp",
					{ "-R", `{TOP}/z-nile/lib/git-hooks`, `{partial}/z-nile/lib/git-hooks` }
				)
				t.expect(cpHooks.ok).toBe(true)
				local pInit = process.exec(devGit, { "init", "-q", "-b", "main", partial })
				t.expect(pInit.ok).toBe(true)

				local rPartialFence = process.exec("bash", {
					"-c",
					'source "$1" && pickman_fence "$2" checks && pickman_guarded "$2"',
					"_",
					`{partial}/z-nile/lib/fence.sh`,
					partial,
				}, {
					cwd = partial,
					env = { HOME = fxHome, PATH = minimalPath(nil) },
				})
				t.expect(rPartialFence.ok).toBe(true)
				t.expect(has(rPartialFence.stderr, "command not found")).toBe(false)

				-- Exercise both the outer wrapper (ZN_MEASURED unset) and inner ZN_MEASURED=1 run without gitpath.sh.
				local rPartialCheck = process.exec("bash", { `{partial}/z-nile/check.sh`, "--plan" }, {
					cwd = partial,
					env = { HOME = fxHome, PATH = minimalPath(probeBin), ZN_MEASURED = "" },
				})
				t.expect(rPartialCheck.ok).toBe(true)
				t.expect(has(rPartialCheck.stderr, "command not found")).toBe(false)

				local rPartialZn = process.exec(`{partial}/zn`, { "run", "--time", "15", "--", "true" }, {
					cwd = partial,
					env = { HOME = fxHome, PATH = minimalPath(nil) },
				})
				t.expect(rPartialZn.ok).toBe(true)
				t.expect(has(rPartialZn.stderr, "command not found")).toBe(false)

				local rPartialBareZn = process.exec("bash", { "zn", "run", "--time", "15", "--", "true" }, {
					cwd = partial,
					env = { HOME = fxHome, PATH = minimalPath(nil) },
				})
				t.expect(rPartialBareZn.ok).toBe(true)
				t.expect(has(rPartialBareZn.stderr, "command not found")).toBe(false)
			end
		)
	end
)
