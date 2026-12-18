--!strict
-- d0651 AC2: z-nile/bin/git, z-nile/bin/gh, and ./zn wrap refuse self-referential,
-- cross-wrapper, symlinked, copied-marker, symlink-loop, and bare-name values with exit 2.
-- Requires only @tests/lib/* and @lune/* (c0460). Fixture under .cache/d0651-wrapper-refusal.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function has(s: string, needle: string): boolean
	return string.find(s, needle, 1, true) ~= nil
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)

local function makeExec(path: string, body: string)
	local dir = string.match(path, "^(.*)/[^/]+$")
	if dir then
		fs.writeDir(dir)
	end
	fs.writeFile(path, body)
	t.expect(process.exec("chmod", { "+x", path }).ok).toBe(true)
end

local function runBounded(
	znBin: string,
	argv: { string },
	cwd: string,
	env: { [string]: string }
): process.ExecResult
	local full = { "run", "--time", "3", "--" }
	for _, a in argv do
		table.insert(full, a)
	end
	return process.exec(znBin, full, {
		cwd = cwd,
		env = env,
	})
end

return t.spec("d0651 AC2: git and gh wrappers refuse wrapper recursion", function(it)
	it(
		"bin/git, bin/gh, and ./zn wrap refuse self-referential, cross-wrapper, symlinked, and bare-name values with exit 2",
		function()
			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/d0651-wrapper-refusal`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)

			local znBin = `{TOP}/zn`
			local gitWrap = `{TOP}/z-nile/bin/git`
			local ghWrap = `{TOP}/z-nile/bin/gh`

			local symGit = `{base}/sym-git`
			local symGh = `{base}/sym-gh`
			t.expect(process.exec("ln", { "-s", gitWrap, symGit }).ok).toBe(true)
			t.expect(process.exec("ln", { "-s", ghWrap, symGh }).ok).toBe(true)

			local otherGit = `{base}/other/z-nile/bin/git`
			local otherGh = `{base}/other/z-nile/bin/gh`
			makeExec(otherGit, "#!/bin/sh\nexit 0\n")
			makeExec(otherGh, "#!/bin/sh\nexit 0\n")

			local copiedWrap = `{base}/copied-git`
			makeExec(copiedWrap, fs.readFile(gitWrap))

			local loopA = `{base}/loop-a`
			local loopB = `{base}/loop-b`
			t.expect(process.exec("ln", { "-s", loopB, loopA }).ok).toBe(true)
			t.expect(process.exec("ln", { "-s", loopA, loopB }).ok).toBe(true)

			local gitBad = {
				{ label = "self", val = gitWrap },
				{ label = "sibling-gh", val = ghWrap },
				{ label = "symlink", val = symGit },
				{ label = "other-checkout", val = otherGit },
				{ label = "copied-marker", val = copiedWrap },
				{ label = "symlink-loop", val = loopA },
				{ label = "bare-name", val = "git" },
			}
			for _, tc in gitBad do
				local r = runBounded(znBin, { "bash", gitWrap, "--version" }, base, {
					ZN_REAL_GIT = tc.val,
					PATH = `{TOP}/z-nile/bin:/usr/bin:/bin`,
				})
				t.expect(`git/{tc.label} code={r.code}`).toBe(`git/{tc.label} code=2`)
				t.expect(`git/{tc.label} var={has(r.stderr, "ZN_REAL_GIT")}`).toBe(`git/{tc.label} var=true`)
				t.expect(`git/{tc.label} recurse={has(r.stderr, "refusing to recurse")}`)
					.toBe(`git/{tc.label} recurse=true`)
			end

			local ghBad = {
				{ label = "self", val = ghWrap },
				{ label = "sibling-git", val = gitWrap },
				{ label = "symlink", val = symGh },
				{ label = "other-checkout", val = otherGh },
				{ label = "copied-marker", val = copiedWrap },
				{ label = "symlink-loop", val = loopA },
				{ label = "bare-name", val = "gh" },
			}
			for _, tc in ghBad do
				local r = runBounded(znBin, { "bash", ghWrap, "pr", "list" }, base, {
					ZN_REAL_GH = tc.val,
					PATH = `{TOP}/z-nile/bin:/usr/bin:/bin`,
				})
				t.expect(`gh/{tc.label} code={r.code}`).toBe(`gh/{tc.label} code=2`)
				t.expect(`gh/{tc.label} var={has(r.stderr, "ZN_REAL_GH")}`).toBe(`gh/{tc.label} var=true`)
				t.expect(`gh/{tc.label} recurse={has(r.stderr, "refusing to recurse")}`)
					.toBe(`gh/{tc.label} recurse=true`)
			end

			-- Direct ./zn wrap calls must also refuse wrapper values with exit 2.
			local rWrapGit = runBounded(znBin, { znBin, "wrap", "--", "git", "--version" }, base, {
				ZN_REAL_GIT = gitWrap,
			})
			t.expect(rWrapGit.code).toBe(2)
			t.expect(has(rWrapGit.stderr, "ZN_REAL_GIT")).toBe(true)
			t.expect(has(rWrapGit.stderr, "refusing to recurse")).toBe(true)

			local rWrapGh = runBounded(znBin, { znBin, "wrap", "--", "gh", "pr", "list" }, base, {
				ZN_REAL_GH = ghWrap,
			})
			t.expect(rWrapGh.code).toBe(2)
			t.expect(has(rWrapGh.stderr, "ZN_REAL_GH")).toBe(true)
			t.expect(has(rWrapGh.stderr, "refusing to recurse")).toBe(true)

			-- Control: real git and a non-wrapper fake gh continue to succeed.
			local realGit = trim(process.exec("sh", { "-c", "command -v git" }).stdout)
			local rOkGit = runBounded(znBin, { "bash", gitWrap, "--version" }, base, {
				ZN_REAL_GIT = realGit,
			})
			t.assert(rOkGit.ok, `real git through wrapper failed ({rOkGit.code}): {rOkGit.stderr}`)
			t.expect(has(rOkGit.stdout, "git version")).toBe(true)

			local fakeGh = `{base}/real-fake-gh`
			makeExec(
				fakeGh,
				'#!/bin/sh\nif [ "$1" = alias ] && [ "$2" = list ]; then exit 0; fi\necho "REAL_GH_OK:$*"\n'
			)
			local rOkGh = runBounded(znBin, { "bash", ghWrap, "pr", "view", "1" }, base, {
				ZN_REAL_GH = fakeGh,
			})
			t.assert(rOkGh.ok, `fake gh through wrapper failed ({rOkGh.code}): {rOkGh.stderr}`)
			t.expect(trim(rOkGh.stdout)).toBe("REAL_GH_OK:pr view 1")
		end
	)
end)
