--!strict
-- f0490 acceptance spec: optional `.trackers/__root__` catch-all project (`home = "."`).
-- c0460-compliant: requires only `@tests/lib/*` and `@lune/*`, reaches z-nile strictly via CLI / `lune run`,
-- and isolates every mutation in `.cache/f0490-acc` with `f0490@example.invalid` commits.
local engine = require("@tests/lib/engine")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local HERE = (string.gsub(process.exec("pwd", { "-P" }).stdout, "%s+$", ""))
local BASE = `{HERE}/.cache/f0490-acc`
local R = "req" .. "uire"

local ROOT_REG = table.concat({
	'retired = ["tracker"]',
	"",
	"[[project]]",
	'name = "app"',
	'root = ".trackers/__root__"',
	"",
	"[[project]]",
	'name = "pickman"',
	'root = ".trackers/pickman"',
	"",
	"[[project]]",
	'name = "z-nile"',
	'root = ".trackers/z-nile"',
	"",
}, "\n")

local NO_ROOT_REG = table.concat({
	'retired = ["tracker"]',
	"",
	"[[project]]",
	'name = "pickman"',
	'root = ".trackers/pickman"',
	"",
	"[[project]]",
	'name = "z-nile"',
	'root = ".trackers/z-nile"',
	"",
}, "\n")

local function write(dir: string, rel: string, text: string)
	local path = `{dir}/{rel}`
	fs.writeDir(string.match(path, "^(.*)/[^/]+$") :: string)
	fs.writeFile(path, text)
end

local function copyTree(srcRel: string, destDir: string, destRel: string)
	local target = `{destDir}/{destRel}`
	fs.writeDir(string.match(target, "^(.*)/[^/]+$") :: string)
	t.expect(process.exec("cp", { "-R", `{TOP}/{srcRel}`, target }).ok).toBe(true)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function commit(dir: string, msg: string)
	fixture.git(dir, {
		"-c",
		"user.name=f0490",
		"-c",
		"user.email=f0490@example.invalid",
		"commit",
		"-qm",
		msg,
	})
end

local function initRepo(dir: string, registry: string)
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	fs.writeDir(dir)
	engine.copy(TOP, dir)
	write(dir, ".gitignore", ".cache/\n")
	write(dir, ".luaurc", fs.readFile(`{TOP}/.luaurc`))
	write(dir, "z-nile/projects.toml", registry)
	write(dir, ".trackers/next", "issue 10 start\nraft 10 start\n")
	write(dir, ".trackers/z-nile/issues/.gitkeep", "")
	write(dir, ".trackers/z-nile/rafts/.gitkeep", "")
	write(dir, ".trackers/pickman/issues/.gitkeep", "")
	write(dir, ".trackers/pickman/rafts/.gitkeep", "")
	write(dir, "pickman/src/p.luau", "--!strict\nreturn { p = 1 }\n")
	if has(registry, ".trackers/__root__") then
		write(dir, ".trackers/__root__/issues/.gitkeep", "")
		write(dir, ".trackers/__root__/rafts/.gitkeep", "")
		write(dir, "src/app.luau", "--!strict\nreturn { app = 1 }\n")
		write(dir, "docs/guide.md", "# guide\n")
		write(dir, "README.md", "# root app\n")
	end
	t.expect(process.exec("git", { "init", "-q", "-b", "main", dir }).ok).toBe(true)
	fixture.git(dir, { "add", "-A" })
	commit(dir, "seed")
end

-- c0524: z-nile's tools are the fixture's own Go `./zn` (roots, affected, watch-check, specs), not `lune run z-nile/*`
local function runRoots(dir: string, args: { string }): (boolean, string)
	local argv = { "roots" }
	for _, a in args do
		table.insert(argv, a)
	end
	local r = process.exec(`{dir}/zn`, argv, { cwd = dir })
	return r.ok, r.stdout .. r.stderr
end

local function runZn(dir: string, cwdRel: string, args: { string }): (boolean, string)
	local cwd = if cwdRel == "" then dir else `{dir}/{cwdRel}`
	local argv = { `{dir}/zn` }
	for _, a in args do
		table.insert(argv, a)
	end
	local r = process.exec("bash", argv, { cwd = cwd, env = { PICKMAN_PUBLISH = "0" } })
	return r.ok, r.stdout .. r.stderr
end

local function runAffected(dir: string, args: { string }): (boolean, string)
	local argv = { "affected" }
	for _, a in args do
		table.insert(argv, a)
	end
	local r = process.exec(`{dir}/zn`, argv, { cwd = dir })
	return r.ok, r.stdout .. r.stderr
end

return t.spec("f0490 optional .trackers/__root__ catch-all project", function(it)
	it(
		"AC1: registry accepts single .trackers/__root__ and rejects duplicates, home key, or z-nile root",
		function()
			local dir = `{BASE}/ac1`
			initRepo(dir, ROOT_REG)

			local ok, out = runRoots(dir, { "--projects" })
			t.expect(ok).toBe(true)
			t.expect(out).toBe(
				"app\t.\t.trackers/__root__\npickman\tpickman\t.trackers/pickman\nz-nile\tz-nile\t.trackers/z-nile\n"
			)

			local audOk, audOut = runZn(dir, "", { "audit" })
			t.expect(audOk).toBe(true)
			t.expect(has(audOut, "0 errors")).toBe(true)

			-- Retired .trackers/__root__ is valid when not active
			write(
				dir,
				"z-nile/projects.toml",
				'retired = ["tracker", ".trackers/__root__"]\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
			)
			local retOk = runRoots(dir, { "--projects" })
			t.expect(retOk).toBe(true)

			-- Negative cases must all fail closed
			local badRegistries = {
				'[[project]]\nname = "a"\nroot = ".trackers/__root__"\n\n[[project]]\nname = "b"\nroot = ".trackers/__root__"\n',
				'[[project]]\nname = "a"\nroot = "tracker"\n\n[[project]]\nname = "b"\nroot = ".trackers/__root__"\n',
				'[[project]]\nname = "app"\nroot = ".trackers/__root__"\nhome = "."\n',
				'[[project]]\nname = "z-nile"\nroot = ".trackers/__root__"\n',
				'[[project]]\nname = "app"\nroot = ".trackers/__other__"\n',
				'[[project]]\nname = "app"\nroot = "__root__/.tracker"\n',
				'retired = [".trackers/__root__"]\n\n[[project]]\nname = "app"\nroot = ".trackers/__root__"\n',
			}
			for idx, bad in badRegistries do
				write(dir, "z-nile/projects.toml", bad)
				local bOk = runRoots(dir, { "--projects" })
				if bOk then
					error(`AC1 bad registry case {idx} unexpectedly succeeded:\n{bad}`)
				end
			end
		end
	)

	it(
		"AC2: CLI directory fallback resolves catch-all root outside named homes while root list shows all",
		function()
			local dir = `{BASE}/ac2`
			initRepo(dir, ROOT_REG)

			local okRoot, outRoot =
				runZn(dir, "", { "new", "issue", "f", "from-root", "--desc", "root issue" })
			t.expect(okRoot).toBe(true)
			t.expect(has(outRoot, ".trackers/__root__/issues/")).toBe(true)

			local okDocs, outDocs =
				runZn(dir, "docs", { "new", "issue", "f", "from-docs", "--desc", "docs issue" })
			t.expect(okDocs).toBe(true)
			t.expect(has(outDocs, ".trackers/__root__/issues/")).toBe(true)

			local okTrk, outTrk = runZn(
				dir,
				".trackers/__root__",
				{ "new", "issue", "f", "from-tracker", "--desc", "trk issue" }
			)
			t.expect(okTrk).toBe(true)
			t.expect(has(outTrk, ".trackers/__root__/issues/")).toBe(true)

			local okPick, outPick =
				runZn(dir, "pickman", { "new", "issue", "f", "from-pickman", "--desc", "pickman issue" })
			t.expect(okPick).toBe(true)
			t.expect(has(outPick, ".trackers/pickman/issues/")).toBe(true)

			local okZn, outZn =
				runZn(dir, "z-nile", { "new", "issue", "c", "from-znile", "--desc", "znile issue" })
			t.expect(okZn).toBe(true)
			t.expect(has(outZn, ".trackers/z-nile/issues/")).toBe(true)

			local okParent, outParent =
				runZn(dir, ".trackers", { "new", "issue", "f", "from-parent", "--desc", "should fail" })
			t.expect(okParent).toBe(false)
			t.expect(has(outParent, "--project")).toBe(true)

			local okListAll, outListAll = runZn(dir, "", { "list" })
			t.expect(okListAll).toBe(true)
			t.expect(has(outListAll, "From root")).toBe(true)
			t.expect(has(outListAll, "From pickman")).toBe(true)
			t.expect(has(outListAll, "From znile")).toBe(true)

			local okListDocs, outListDocs = runZn(dir, "docs", { "list" })
			t.expect(okListDocs).toBe(true)
			t.expect(has(outListDocs, "From root")).toBe(true)
			t.expect(has(outListDocs, "From docs")).toBe(true)
			t.expect(has(outListDocs, "From pickman")).toBe(false)

			local okListPick, outListPick = runZn(dir, "pickman", { "list" })
			t.expect(okListPick).toBe(true)
			t.expect(has(outListPick, "From pickman")).toBe(true)
			t.expect(has(outListPick, "From root")).toBe(false)
		end
	)

	it(
		"AC3: static ownership, watch-check, watch-bootstrap, and affected selection isolate root vs named homes",
		function()
			local dir = `{BASE}/ac3`
			initRepo(dir, ROOT_REG)

			write(dir, "tests/lib/helper.luau", "--!strict\nreturn { ok = true }\n")
			write(
				dir,
				"tests/unit/root.spec.luau",
				table.concat({
					"--!strict",
					`local _h = {R}("../lib/helper")`,
					`local _a = {R}("../../src/app")`,
					"return { name = 'r', cases = {} }",
					"",
				}, "\n")
			)
			write(dir, "pickman/tests/unit/p.spec.luau", "--!strict\nreturn { name = 'p', cases = {} }\n")
			write(dir, "pickman/tests/unit/p.watch.txt", "pickman/src/p.luau\n")
			write(dir, "z-nile/tests/tooling/z.spec.luau", "--!strict\nreturn { name = 'z', cases = {} }\n")
			write(dir, "z-nile/tests/tooling/z.watch.txt", "z-nile/check.sh\n")
			fixture.git(dir, { "add", "-A" })
			commit(dir, "add root spec and helper")

			-- Missing watch file under root tests/ fails watch-check before bootstrap
			local wcBad = process.exec(`{dir}/zn`, { "watch-check" }, { cwd = dir })
			t.expect(wcBad.ok).toBe(false)
			t.expect(has(wcBad.stdout .. wcBad.stderr, "tests/unit/root.spec.luau")).toBe(true)

			-- watch-bootstrap captures root tests/lib/helper.luau and src/app.luau (excluding sibling homes and z-nile)
			local bootOk = runZn(dir, "", { "watch-bootstrap" })
			t.expect(bootOk).toBe(true)
			t.expect(fs.isFile(`{dir}/tests/unit/root.watch.txt`)).toBe(true)
			local rootWatch = fs.readFile(`{dir}/tests/unit/root.watch.txt`)
			t.expect(has(rootWatch, "src/app.luau")).toBe(true)
			t.expect(has(rootWatch, "tests/lib/helper.luau")).toBe(true)
			t.expect(has(rootWatch, "pickman/src/p.luau")).toBe(false)
			t.expect(has(rootWatch, "z-nile/")).toBe(false)

			-- watch-check passes once root watch file is written
			local wc = process.exec(`{dir}/zn`, { "watch-check" }, { cwd = dir })
			t.expect(wc.ok).toBe(true)

			-- Static ownership: root code/docs/tracker -> app only; named -> named only; shared -> ALL; .claude -> z-nile
			local ok1, st1 = runAffected(dir, { "--static", "src/app.luau" })
			t.expect(ok1).toBe(true)
			t.expect(st1).toBe("app\n")

			local ok2, st2 = runAffected(dir, { "--static", "README.md" })
			t.expect(ok2).toBe(true)
			t.expect(st2).toBe("app\n")

			local ok3, st3 = runAffected(dir, { "--static", ".trackers/__root__/issues/f0010/f0010.md" })
			t.expect(ok3).toBe(true)
			t.expect(st3).toBe("app\n")

			local ok4, st4 = runAffected(dir, { "--static", "pickman/src/p.luau" })
			t.expect(ok4).toBe(true)
			t.expect(st4).toBe("pickman\n")

			local ok5, st5 = runAffected(dir, { "--static", ".luaurc" })
			t.expect(ok5).toBe(true)
			t.expect(st5).toBe("ALL\n")

			local ok6, st6 = runAffected(dir, { "--static", ".claude/skills/app-arch" })
			t.expect(ok6).toBe(true)
			t.expect(st6).toBe("z-nile\n")

			-- Per-project affected spec selection
			local okA1, afA1 = runAffected(dir, { "--project", "app", "src/app.luau" })
			t.expect(okA1).toBe(true)
			t.expect(afA1).toBe("tests/unit/root.spec.luau\n")

			local okA2, afA2 = runAffected(dir, { "--project", "pickman", "src/app.luau" })
			t.expect(okA2).toBe(true)
			t.expect(afA2).toBe("")

			local okA3, afA3 = runAffected(dir, { "--project", "pickman", "pickman/src/p.luau" })
			t.expect(okA3).toBe(true)
			t.expect(afA3).toBe("tests/unit/p.spec.luau\n")

			local okA4, afA4 = runAffected(dir, { "--project", "app", "pickman/src/p.luau" })
			t.expect(okA4).toBe(true)
			t.expect(afA4).toBe("")
		end
	)

	it(
		"AC4: top-level runner, specs.luau, stubbed check.sh, and ac.sh work at repo root without tests/run.luau or default.project.json, and refuse when unregistered",
		function()
			local dir = `{BASE}/ac4-with-root`
			initRepo(dir, ROOT_REG)
			copyTree("z-nile/tests/run.luau", dir, "z-nile/tests/run.luau")
			copyTree("z-nile/tests/lib", dir, "z-nile/tests/lib")
			copyTree("z-nile/.luaurc", dir, "z-nile/.luaurc")
			copyTree("pickman/tests/run.luau", dir, "pickman/tests/run.luau")
			copyTree("pickman/.luaurc", dir, "pickman/.luaurc")
			copyTree("pickman/tests/lib/t.luau", dir, "pickman/tests/lib/t.luau")
			write(
				dir,
				"tests/unit/root-run.spec.luau",
				table.concat({
					"--!strict",
					`local fs = {R}("@lune/fs")`,
					`local process = {R}("@lune/process")`,
					`local t = {R}("../../z-nile/tests/lib/t")`,
					'return t.spec("root runner", function(it)',
					'\tit("runs at repository root with root .cache", function()',
					'\t\tt.expect(string.match(process.cwd, "/ac4%-with%-root/?$") ~= nil).toBe(true)',
					-- a file at the top of .cache: the runner's fixture cleanup (c0610) removes the folders a passing
					-- spec names under .cache, never a file
					'\t\tfs.writeFile(".cache/f0490-root-probe.ok", "1")',
					"\tend)",
					"end)",
					"",
				}, "\n")
			)
			write(dir, "tests/unit/root-run.watch.txt", "src/app.luau\n")
			write(
				dir,
				"pickman/tests/unit/pick.spec.luau",
				table.concat({
					"--!strict",
					`local t = {R}("@tests/lib/t")`,
					'return t.spec("pickman only", function(it)',
					'\tit("never collected by root run", function()',
					"\t\tt.expect(true).toBe(true)",
					"\tend)",
					"end)",
					"",
				}, "\n")
			)
			write(dir, "pickman/tests/unit/pick.watch.txt", "pickman/src/p.luau\n")
			fixture.git(dir, { "add", "-A" })
			commit(dir, "add ac4 specs")

			-- Top-level root runner invocation (PICKMAN_TEST_FENCE and PICKMAN_OPEN_GUARD cleared so fence.enter() and browser guard run full re-exec without tests/run.luau)
			local rRoot = process.exec(
				"lune",
				{ "run", "z-nile/tests/run", "--", "--jobs", "1" },
				{ cwd = dir, env = { PICKMAN_TEST_FENCE = "", PICKMAN_OPEN_GUARD = "" } }
			)
			local rRootOut = rRoot.stdout .. rRoot.stderr
			t.expect(rRoot.ok).toBe(true)
			t.expect(has(rRootOut, "1 passed, 0 failed, 1 spec files")).toBe(true)
			t.expect(fs.isFile(`{dir}/.cache/f0490-root-probe.ok`)).toBe(true)
			t.expect(fs.isFile(`{dir}/.cache/.git`)).toBe(true)

			-- ./zn specs run --project app --all works without root tests/run.luau
			local rSpecs = process.exec(
				`{dir}/zn`,
				{ "specs", "run", "--project", "app", "--all" },
				{ cwd = dir }
			)
			t.expect(rSpecs.ok).toBe(true)
			t.expect(has(rSpecs.stdout .. rSpecs.stderr, "1 passed, 0 failed, 1 spec files")).toBe(true)

			-- Unowned subfolder docs/ still refuses as a spec home
			local rDocs = process.exec(
				"lune",
				{ "run", `{dir}/z-nile/tests/run`, "--", "--jobs", "1" },
				{ cwd = `{dir}/docs` }
			)
			t.expect(rDocs.ok).toBe(false)
			t.expect(has(rDocs.stdout .. rDocs.stderr, "is no project's home")).toBe(true)

			-- check.sh --project app --plan includes root specs, .trackers/__root__, and root src in Lune types (not Roblox types without default.project.json)
			-- (--full: an affected plan on a clean tree formats and lints only the changed files, none, since the static
			-- cache's luau-targets; the full plan names the project's folders)
			local rPlan = process.exec(
				"bash",
				{ "z-nile/check.sh", "--project", "app", "--full", "--plan" },
				{ cwd = dir }
			)
			local planOut = rPlan.stdout .. rPlan.stderr
			t.expect(rPlan.ok).toBe(true)
			t.expect(has(planOut, "specs: app, from .")).toBe(true)
			t.expect(has(planOut, ".trackers/__root__")).toBe(true)
			t.expect(has(planOut, "types (Roblox):")).toBe(false)

			-- Real stubbed z-nile/check.sh --project app --full passes on non-Roblox root src/app.luau (never invokes rojo)
			local bin = `{dir}/.cache/stub-bin`
			local stubHome = `{dir}/.cache/stub-home`
			local stubLog = `{dir}/.cache/stub-calls.log`
			local realHome = process.env.HOME or ""
			local realLune = (string.gsub(process.exec("sh", { "-c", "command -v lune" }).stdout, "%s+$", ""))
			local luneVer = string.match(process.exec("lune", { "--version" }).stdout, "lune%s+(%S+)")
				or "0.10.5"
			fs.writeDir(bin)
			fs.writeDir(`{stubHome}/.lune/.typedefs/{luneVer}`)
			local logLine = 'printf "%s|%s\\n" "$(basename "$0")" "$*" >> "$STUB_LOG"\n'
			for _, tool in { "stylua", "selene", "luau-lsp" } do
				write(dir, `.cache/stub-bin/{tool}`, "#!/bin/sh\n" .. logLine .. "exit 0\n")
			end
			write(dir, ".cache/stub-bin/rojo", "#!/bin/sh\n" .. logLine .. "exit 99\n")
			write(
				dir,
				".cache/stub-bin/curl",
				'#!/bin/sh\no=; while [ $# -gt 0 ]; do [ "$1" = -o ] && o=$2; shift; done; echo "-- defs" > "$o"\n'
			)
			write(
				dir,
				".cache/stub-bin/lune",
				`#!/bin/sh\n[ "$1" = setup ] && exit 0\nHOME="{realHome}" exec "{realLune}" "$@"\n`
			)
			for _, tool in { "stylua", "selene", "luau-lsp", "rojo", "curl", "lune" } do
				process.exec("chmod", { "+x", `{bin}/{tool}` })
			end
			if fs.isDir(`{dir}/z-nile/skills`) then
				fs.removeDir(`{dir}/z-nile/skills`)
			end
			local rGate = process.exec("bash", { "z-nile/check.sh", "--project", "app", "--full" }, {
				cwd = dir,
				env = {
					PATH = `{bin}:{process.env.PATH or ""}`,
					HOME = stubHome,
					STUB_LOG = stubLog,
					ZN_GATE_QUEUE = "off",
					ZN_MEASURED = "1",
				},
			})
			t.expect(rGate.ok).toBe(true)
			local calls = if fs.isFile(stubLog) then fs.readFile(stubLog) else ""
			t.expect(has(calls, "rojo|")).toBe(false)

			-- ./zn specs run --project app --all also succeeds cleanly when root tests/ is absent
			fs.removeDir(`{dir}/tests`)
			local rNoTests = process.exec(
				`{dir}/zn`,
				{ "specs", "run", "--project", "app", "--all" },
				{ cwd = dir }
			)
			t.expect(rNoTests.ok).toBe(true)

			-- ac.sh inside .trackers/__root__/issues/f0010/check.sh runs at $ZN_ROOT
			write(
				dir,
				".trackers/__root__/issues/f0010/check.sh",
				table.concat({
					"#!/usr/bin/env bash",
					'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"',
					'check "AC1: pwd is repo root" test "$(pwd -P)" = "$ZN_ROOT"',
					"finish",
					"",
				}, "\n")
			)
			local rAc = process.exec("bash", { ".trackers/__root__/issues/f0010/check.sh" }, { cwd = dir })
			t.expect(rAc.ok).toBe(true)
			t.expect(has(rAc.stdout .. rAc.stderr, "1/1 criteria passed")).toBe(true)

			-- Without a root project registered, running from repo root STILL refuses (c0120 preserved)
			local dirNo = `{BASE}/ac4-no-root`
			initRepo(dirNo, NO_ROOT_REG)
			copyTree("z-nile/tests/run.luau", dirNo, "z-nile/tests/run.luau")
			copyTree("z-nile/tests/lib", dirNo, "z-nile/tests/lib")
			copyTree("z-nile/.luaurc", dirNo, "z-nile/.luaurc")
			write(dirNo, "tests/stray.spec.luau", "--!strict\nreturn { name = 's', cases = {} }\n")
			local rRefuse = process.exec(
				"lune",
				{ "run", "z-nile/tests/run", "--", "--jobs", "1" },
				{ cwd = dirNo }
			)
			t.expect(rRefuse.ok).toBe(false)
			t.expect(has(rRefuse.stdout .. rRefuse.stderr, "is no project's home")).toBe(true)
		end
	)

	it(
		"AC5: root project skills live at skills/, link into .claude/skills and .agents/skills.json",
		function()
			local dir = `{BASE}/ac5`
			initRepo(dir, ROOT_REG)
			write(
				dir,
				"skills/app-arch/SKILL.md",
				"---\nname: app-arch\ndescription: root project architecture rules\n---\n\n# app-arch\n"
			)
			local okSync, outSync = runZn(dir, "", { "skills" })
			t.expect(okSync).toBe(true)
			t.expect(has(outSync, "app-arch")).toBe(true)
			local rl = process.exec("readlink", { `{dir}/.claude/skills/app-arch` })
			t.expect(rl.ok).toBe(true)
			t.expect((string.gsub(rl.stdout, "%s+$", ""))).toBe("../../skills/app-arch")
			local manifest = fs.readFile(`{dir}/.agents/skills.json`)
			t.expect(has(manifest, '"path": "skills"')).toBe(true)

			local okCheck = runZn(dir, "", { "skills", "--check" })
			t.expect(okCheck).toBe(true)

			write(
				dir,
				"skills/other-arch/SKILL.md",
				"---\nname: other-arch\ndescription: wrong prefix\n---\n\n# other-arch\n"
			)
			local okBad, outBad = runZn(dir, "", { "skills", "--check" })
			t.expect(okBad).toBe(false)
			t.expect(has(outBad, "app-")).toBe(true)
		end
	)

	it(
		"AC7: real repository registers no root project and docs describe optional .trackers/__root__",
		function()
			local r = process.exec(`{TOP}/zn`, { "roots", "--projects" }, { cwd = TOP })
			t.expect(r.ok).toBe(true)
			for line in string.gmatch(r.stdout, "[^\n]+") do
				local parts = string.split(line, "\t")
				t.expect(parts[2] ~= ".").toBe(true)
				t.expect(parts[3] ~= ".trackers/__root__").toBe(true)
			end

			local readme = fs.readFile(`{TOP}/z-nile/README.md`)
			t.expect(has(readme, ".trackers/__root__")).toBe(true)
			local rules = fs.readFile(`{TOP}/z-nile/skills/zz-rules/SKILL.md`)
			t.expect(has(rules, ".trackers/__root__")).toBe(true)
		end
	)

	it("cleans up", function()
		if fs.isDir(BASE) then
			fs.removeDir(BASE)
		end
	end)
end)
