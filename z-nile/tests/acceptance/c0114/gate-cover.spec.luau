--!strict
-- c0114 AC8: the gate covers z-nile/ as it covered scripts/: a change there selects every spec (a .tracker/ document
-- selects none, like tracker/), the format stage reads .trackers/z-nile/ (stylua skips hidden folders unless named), the
-- types stage reads z-nile/ but not its sequestered specs, the repository-fence scan reads ./zn, z-nile/ and every
-- root's check.sh (not their unpromoted specs), the reviewed .cache list covers z-nile/, and CI runs the moved
-- bootstrap and skips tracker-only pushes to every root. Fixtures under .cache/c0114-gate.
local cachepaths = require("@tests/lib/cachepaths")
local deploylist = require("@tests/lib/deploylist")
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

-- c0120 override: the spec runs from z-nile/ (its home, whose .cache holds the fixtures); the checkout it reads, copies
-- and runs the gate's tools in is the checkout's top
local root = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local here = (string.gsub(process.exec("pwd", { "-P" }).stdout, "%s+$", ""))
local base = `{here}/.cache/c0114-gate`

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end
local function affected(path: string): string
	-- c0524 override: the selector is the Go zn's `affected` (z-nile/affected.luau is deleted), run at the top (c0120)
	local r = process.exec(`{root}/zn`, { "affected", "--graph-only", path }, { cwd = root })
	if not r.ok then
		error(r.stderr)
	end
	return r.stdout
end
local function copy(dest: string, rels: { string })
	for _, rel in rels do
		local parent = string.match(`{dest}/{rel}`, "^(.*)/[^/]+$") :: string
		fs.writeDir(parent)
		t.expect(process.exec("cp", { "-R", `{root}/{rel}`, `{dest}/{rel}` }).ok).toBe(true)
	end
end
local function write(path: string, text: string)
	fs.writeDir(string.match(path, "^(.*)/[^/]+$") :: string)
	fs.writeFile(path, text)
end
-- the gate's format and lint folders, as z-nile/check.sh takes them (`./zn roots --luau-dirs`), in `cwd`
local function luauDirs(cwd: string?): { string }
	-- c0120 override: the real tree's from its top
	-- c0524 override: the registry's reader is the Go zn's `roots` (z-nile/roots.luau is deleted), run by the ./zn of
	-- the tree it reads (the launcher reads its own checkout's registry): a fixture holds a copy of the launcher, which
	-- runs the Go zn the outer runner hands down (ZN_PREBUILT_ZN)
	local r = process.exec(`{cwd or root}/zn`, { "roots", "--luau-dirs" }, { cwd = cwd or root })
	if not r.ok then
		error(r.stderr)
	end
	return string.split((string.gsub(r.stdout, "%s+$", "")), " ")
end

return t.spec("c0114 the gate covers z-nile/", function(it)
	it("a tracker document selects no spec, and a tooling path is never every spec", function()
		for _, p in
			{
				"z-nile/go/cmd/zn/main.go", -- c0524 override: the engine's entry is the Go zn's (z-nile/engine is deleted)
				"z-nile/lib/fence.sh",
				"z-nile/check.sh",
				"z-nile/projects.toml",
				"zn",
			}
		do
			t.expect((string.find(affected(p), "ALL", 1, true))).toBe(nil)
		end
		t.expect(affected(".trackers/z-nile/issues/c0001/c0001.md")).toBe("")
		t.expect(affected(".trackers/pickman/issues/c0001/c0001.md")).toBe("")
		t.expect(affected("z-nile/skills/zz-test/SKILL.md")).toBe("")
		t.expect((string.find(affected("tracker/issues/c0001/c0001.md"), "ALL", 1, true))).toBe(nil)
	end)

	it(
		"the format stage checks z-nile/ and .trackers/z-nile/, which stylua skips unless it is named",
		function()
			local dirs = luauDirs()
			-- c0120 override: the game's folders are pickman/'s, its root pickman/.tracker; the root has no tests/ (z-nile's
			-- moved into z-nile/)
			for _, d in
				{
					"pickman/src",
					"pickman/tests",
					".trackers/pickman",
					"scripts",
					"z-nile",
					".trackers/z-nile",
				}
			do
				t.expect(table.find(dirs, d) ~= nil).toBe(true)
			end
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			local fx = `{base}/format`
			copy(fx, { "stylua.toml" })
			write(`{fx}/.trackers/z-nile/issues/c0001/acceptance/x.spec.luau`, "local   x=1\nreturn x\n")
			-- c0524 override: a tooling file at a z-nile/ path that still exists (z-nile/engine is deleted): z-nile/scripts
			write(`{fx}/z-nile/scripts/y.luau`, "local   y=1\nreturn y\n")
			local args = { "--check" }
			for _, d in dirs do
				if fs.isDir(`{fx}/{d}`) then
					table.insert(args, d)
				end
			end
			local r = process.exec("stylua", args, { cwd = fx })
			t.expect(r.ok).toBe(false)
			t.expect(has(r.stdout .. r.stderr, ".trackers/z-nile/issues/c0001/acceptance/x.spec.luau"))
				.toBe(true)
			t.expect(has(r.stdout .. r.stderr, "z-nile/scripts/y.luau")).toBe(true)
		end
	)

	it(
		"the types stage reads z-nile/ with Lune definitions, but not the sequestered specs under .tracker/",
		function()
			-- c0120 override: the folders come from the projects' homes (the gate's plan), each .tracker/ ignored; the gate
			-- is read and planned at the top, and it skips the homes' .cache folders (z-nile/.cache lies inside z-nile/)
			local gate = fs.readFile(`{root}/z-nile/check.sh`)
			-- c0489 override: luau-lsp ignores both **/.tracker/** and **/.trackers/**
			t.expect(
				has(
					gate,
					[[--platform=standard --ignore='**/.tracker/**' --ignore='**/.trackers/**' --ignore='**/.cache/**' "${LUNE_DIRS[@]}"]]
				)
			).toBe(true)
			-- the layout plan is the full one: an affected plan narrows to the projects this branch changed
			local plan = process.exec("bash", { "z-nile/check.sh", "--full", "--plan" }, { cwd = root })
			local line = string.match(plan.stdout, "types %(Lune%): ([^\n]*)") or ""
			-- c0120 override: the root has no tests/ (z-nile's moved into z-nile/)
			for _, d in { "scripts", "z-nile", "pickman/tests", "pickman/scripts" } do
				t.expect(table.find(string.split(line, " "), d) ~= nil).toBe(true)
			end
		end
	)

	it(
		"the repository-fence scan reads ./zn, z-nile/ and every root's check.sh, not their unpromoted specs",
		function()
			local scan = `{base}/scan`
			-- c0120 override: the runner, its harness and the scan spec are z-nile's (z-nile/tests, with z-nile/.luaurc),
			-- run from the copy's z-nile home
			copy(scan, {
				"z-nile/tests/run.luau",
				"z-nile/tests/lib",
				"z-nile/tests/tooling/repo-fence.spec.luau",
				"z-nile/.luaurc",
				"z-nile/lib",
				".luaurc",
				"rokit.toml",
				".gitignore",
			})
			t.expect(process.exec("git", { "init", "-q", "-b", "main", scan }).ok).toBe(true)
			local hooks = "hooks" .. "Path" -- spelled in two parts: once promoted, the scan reads this spec too
			-- c0524 override: planted at a z-nile/ path that still exists (z-nile/engine is deleted): z-nile/scripts
			write(`{scan}/z-nile/scripts/planted.luau`, `-- git -c core.{hooks}=/dev/null push\n`)
			write(`{scan}/zn`, `#!/usr/bin/env bash\ngit -c core.{hooks}=/dev/null push\n`)
			write(`{scan}/.trackers/z-nile/issues/c0001/check.sh`, "git push --no-" .. "verify origin HEAD\n")
			write(
				`{scan}/.trackers/z-nile/issues/c0001/acceptance/x.spec.luau`,
				`-- {hooks}, not promoted yet\n`
			)
			-- c0120 override: the spec runs from z-nile/, its home, after the move
			local r = process.exec(
				"lune",
				{ "run", "tests/run", "--", "tests/tooling/repo-fence.spec.luau" },
				{ cwd = `{scan}/z-nile`, env = { PICKMAN_TEST_FENCE = "" } }
			)
			local out = r.stdout .. r.stderr
			t.expect(has(out, ":: no spec, check.sh or script switches a guard off or points git elsewhere"))
				.toBe(true)
			t.expect(has(out, `\n  zn names {hooks}`)).toBe(true)
			t.expect(has(out, `z-nile/scripts/planted.luau names {hooks}`)).toBe(true)
			t.expect(has(out, ".trackers/z-nile/issues/c0001/check.sh names --no-" .. "verify")).toBe(true)
			t.expect(has(out, "acceptance/x.spec.luau")).toBe(false)
			-- a registry reader that is there but fails to load is an error, never a fallback to fewer roots
			write(`{scan}/z-nile/projects.toml`, '[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n')
			-- the registry's reader is a stand-in naming z-nile's home, so the runner's fence reaches repo-fence
			-- c0524 override: the one reader is now ./zn (`./zn roots --projects`: z-nile/roots.luau and the Luau registry
			-- module are deleted, and repo-fence and the runner's fence both run it), so the stand-in ./zn names z-nile's
			-- home, which the fence takes, and then prints a line that is no project, which repo-fence refuses
			write(
				`{scan}/zn`,
				'#!/usr/bin/env bash\nprintf "z-nile\\tz-nile\\t.trackers/z-nile\\nbroken\\n"\n'
			)
			t.expect(process.exec("chmod", { "+x", `{scan}/zn` }).ok).toBe(true)
			local broken = process.exec(
				"lune",
				{ "run", "tests/run", "--", "tests/tooling/repo-fence.spec.luau" },
				{ cwd = `{scan}/z-nile`, env = { PICKMAN_TEST_FENCE = "" } } -- c0120 override: from z-nile/
			)
			t.expect(broken.ok).toBe(false)
			t.expect(
				has(
					broken.stdout .. broken.stderr,
					"repo-fence: ./zn roots --projects printed a line that is not name, home and root: broken"
				)
			).toBe(true)
		end
	)

	it("the reviewed .cache list covers z-nile/, and an unlisted .cache write there is reported", function()
		t.expect(table.find(cachepaths.ROOTS, "z-nile") ~= nil).toBe(true)
		t.expect(cachepaths.SKIP[".trackers/z-nile"]).toBe(true)
		-- c0524 override: a writer at a z-nile/ path the list covers that still exists (z-nile/engine is deleted)
		local found = cachepaths.scan(
			{ ["z-nile/scripts/new.luau"] = 'fs.writeFile(".cache/new", text)\n' },
			cachepaths.ALLOWED
		)
		t.expect(table.find(found, 'z-nile/scripts/new.luau: fs.writeFile(".cache/new", text)') ~= nil)
			.toBe(true)
		for path in cachepaths.ALLOWED do
			t.expect(fs.isFile(`{root}/{path}`)).toBe(true) -- c0120 override: from the top
			t.expect(string.sub(path, 1, 15) == "scripts/tracker" or string.sub(path, 1, 11) == "scripts/lib")
				.toBe(false)
		end
	end)

	it(
		-- c0183 override: the case also needs each root in deploy.yml (below), so the name says so
		"every root of the registry reaches every gate site, so a new root needs its registry entry and its deploy.yml entry",
		function()
			-- the sites that read the registry follow a new root by themselves
			local fx = `{base}/registry`
			-- c0524 override: with the ./zn launcher, which reads the registry of the checkout it is in (see luauDirs)
			copy(fx, { "z-nile/projects.toml", "zn" })
			fs.writeFile(
				`{fx}/z-nile/projects.toml`,
				fs.readFile(`{fx}/z-nile/projects.toml`)
					.. '\n[[project]]\nname = "probe"\nroot = "probe/.tracker"\n'
			)
			t.expect(table.find(luauDirs(fx), "probe/.tracker") ~= nil).toBe(true)
			-- and in the real tree every current root is at every site, the ones that can't read the registry included
			-- c0120 override: the real tree is read from its top
			-- c0524 override: the roots come from the registry's reader for the shell, `./zn roots --projects` (name, home
			-- and root per line), not the deleted Luau registry module
			local reg = process.exec(`{root}/zn`, { "roots", "--projects" }, { cwd = root })
			t.expect(reg.ok).toBe(true)
			local roots: { string } = {}
			for line in string.gmatch(reg.stdout, "[^\n]+") do
				local r = string.match(line, "^[^\t]+\t[^\t]+\t([^\t]+)$")
				t.expect(r ~= nil).toBe(true)
				table.insert(roots, r :: string)
			end
			t.expect(#roots > 0).toBe(true)
			local dirs = luauDirs()
			local wf = serde.decode("yaml", fs.readFile(`{root}/.github/workflows/deploy.yml`)) :: any
			local ignored: { string } = wf["on"].push["paths-ignore"]
			for _, r in roots do
				t.expect(table.find(dirs, r) ~= nil).toBe(true)
				t.expect(affected(`{r}/issues/c0001/c0001.md`)).toBe("")
				t.expect(cachepaths.SKIP[r]).toBe(true)
				t.expect(table.find(ignored, `{r}/**`) ~= nil).toBe(true)
			end
		end
	)

	it("deploy.yml skips tracker-only pushes to every root and the counter", function()
		local wf = serde.decode("yaml", fs.readFile(`{root}/.github/workflows/deploy.yml`)) :: any
		-- c0172 override: the ignore list moved with the gate. The workflow is read from the top.
		t.expect(wf["on"].push["paths-ignore"]).toEqual(deploylist.ignored(root)) -- c0183 override: every registered root, then the counter
		fs.removeDir(base)
	end)
end)
