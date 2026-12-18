--!strict
-- d0651 AC2: z-nile/bin/git, z-nile/bin/gh, and ./zn wrap refuse self-referential,
-- cross-wrapper, relative, mixed-case, symlinked, copied-marker, symlink-loop, and
-- bare-name values with exit 2.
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

-- Run under zn run --time 3 with poisoned ZN_REAL_* and PATH applied ONLY inside the
-- bounded child process group via /usr/bin/env, keeping the outer zn run supervisor clean.
local function runBoundedChild(
	repo: string,
	znBin: string,
	childEnv: { string },
	argv: { string }
): process.ExecResult
	local full = { "run", "--time", "3", "--", "/usr/bin/env" }
	for _, kv in childEnv do
		table.insert(full, kv)
	end
	for _, a in argv do
		table.insert(full, a)
	end
	return fixture.exec(repo, znBin, full, {
		env = { ZN_MEASURED = "1" },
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

			local repo = `{base}/repo`
			t.expect(process.exec("git", { "init", "-q", "-b", "main", repo }).ok).toBe(true)

			local znBin = `{TOP}/zn`
			local gitWrap = `{TOP}/z-nile/bin/git`
			local ghWrap = `{TOP}/z-nile/bin/gh`

			local symGit = `{repo}/sym-git`
			local symGh = `{repo}/sym-gh`
			t.expect(process.exec("ln", { "-s", gitWrap, symGit }).ok).toBe(true)
			t.expect(process.exec("ln", { "-s", ghWrap, symGh }).ok).toBe(true)

			local otherGit = `{repo}/other/z-nile/bin/git`
			local otherGh = `{repo}/other/z-nile/bin/gh`
			makeExec(otherGit, "#!/bin/sh\nexit 0\n")
			makeExec(otherGh, "#!/bin/sh\nexit 0\n")

			local copiedWrap = `{repo}/copied-git`
			makeExec(copiedWrap, fs.readFile(gitWrap))

			local loopA = `{repo}/loop-a`
			local loopB = `{repo}/loop-b`
			t.expect(process.exec("ln", { "-s", loopB, loopA }).ok).toBe(true)
			t.expect(process.exec("ln", { "-s", loopA, loopB }).ok).toBe(true)

			local poisonedPath = `PATH={TOP}/z-nile/bin:/usr/bin:/bin`

			local gitBad = {
				{ label = "self", val = gitWrap },
				{ label = "sibling-gh", val = ghWrap },
				{ label = "symlink", val = symGit },
				{ label = "other-checkout", val = otherGit },
				{ label = "relative-other", val = "./other/z-nile/bin/git" },
				{ label = "mixed-case", val = `{repo}/missing/Z-Nile/Bin/GIT` },
				{ label = "copied-marker", val = copiedWrap },
				{ label = "symlink-loop", val = loopA },
				{ label = "bare-name", val = "git" },
			}
			for _, tc in gitBad do
				local r = runBoundedChild(repo, znBin, { `ZN_REAL_GIT={tc.val}`, poisonedPath }, {
					"bash",
					gitWrap,
					"--version",
				})
				t.expect(`git/{tc.label} code={r.code}`).toBe(`git/{tc.label} code=2`)
				t.expect(`git/{tc.label} var={has(r.stderr, "ZN_REAL_GIT")}`).toBe(`git/{tc.label} var=true`)
				t.expect(`git/{tc.label} recurse={has(r.stderr, "refusing to recurse")}`)
					.toBe(`git/{tc.label} recurse=true`)

				local rw = runBoundedChild(repo, znBin, { `ZN_REAL_GIT={tc.val}`, poisonedPath }, {
					znBin,
					"wrap",
					"--",
					"git",
					"--version",
				})
				t.expect(`wrap-git/{tc.label} code={rw.code}`).toBe(`wrap-git/{tc.label} code=2`)
				t.expect(`wrap-git/{tc.label} var={has(rw.stderr, "ZN_REAL_GIT")}`)
					.toBe(`wrap-git/{tc.label} var=true`)
				t.expect(`wrap-git/{tc.label} recurse={has(rw.stderr, "refusing to recurse")}`)
					.toBe(`wrap-git/{tc.label} recurse=true`)
			end

			local ghBad = {
				{ label = "self", val = ghWrap },
				{ label = "sibling-git", val = gitWrap },
				{ label = "symlink", val = symGh },
				{ label = "other-checkout", val = otherGh },
				{ label = "relative-other", val = "./other/z-nile/bin/gh" },
				{ label = "mixed-case", val = `{repo}/missing/Z-Nile/Bin/GH` },
				{ label = "copied-marker", val = copiedWrap },
				{ label = "symlink-loop", val = loopA },
				{ label = "bare-name", val = "gh" },
			}
			for _, tc in ghBad do
				local r = runBoundedChild(repo, znBin, { `ZN_REAL_GH={tc.val}`, poisonedPath }, {
					"bash",
					ghWrap,
					"pr",
					"list",
				})
				t.expect(`gh/{tc.label} code={r.code}`).toBe(`gh/{tc.label} code=2`)
				t.expect(`gh/{tc.label} var={has(r.stderr, "ZN_REAL_GH")}`).toBe(`gh/{tc.label} var=true`)
				t.expect(`gh/{tc.label} recurse={has(r.stderr, "refusing to recurse")}`)
					.toBe(`gh/{tc.label} recurse=true`)

				local rw = runBoundedChild(repo, znBin, { `ZN_REAL_GH={tc.val}`, poisonedPath }, {
					znBin,
					"wrap",
					"--",
					"gh",
					"pr",
					"list",
				})
				t.expect(`wrap-gh/{tc.label} code={rw.code}`).toBe(`wrap-gh/{tc.label} code=2`)
				t.expect(`wrap-gh/{tc.label} var={has(rw.stderr, "ZN_REAL_GH")}`)
					.toBe(`wrap-gh/{tc.label} var=true`)
				t.expect(`wrap-gh/{tc.label} recurse={has(rw.stderr, "refusing to recurse")}`)
					.toBe(`wrap-gh/{tc.label} recurse=true`)
			end

			-- Control: real git and a non-wrapper fake gh continue to succeed.
			local realGit = trim(process.exec("sh", { "-c", "command -v git" }).stdout)
			local rOkGit = runBoundedChild(repo, znBin, { `ZN_REAL_GIT={realGit}` }, {
				"bash",
				gitWrap,
				"--version",
			})
			t.assert(rOkGit.ok, `real git through wrapper failed ({rOkGit.code}): {rOkGit.stderr}`)
			t.expect(has(rOkGit.stdout, "git version")).toBe(true)

			local fakeGh = `{repo}/real-fake-gh`
			makeExec(
				fakeGh,
				'#!/bin/sh\nif [ "$1" = alias ] && [ "$2" = list ]; then exit 0; fi\necho "REAL_GH_OK:$*"\n'
			)
			local rOkGh = runBoundedChild(repo, znBin, { `ZN_REAL_GH={fakeGh}` }, {
				"bash",
				ghWrap,
				"pr",
				"view",
				"1",
			})
			t.assert(rOkGh.ok, `fake gh through wrapper failed ({rOkGh.code}): {rOkGh.stderr}`)
			t.expect(trim(rOkGh.stdout)).toBe("REAL_GH_OK:pr view 1")
		end
	)
end)
