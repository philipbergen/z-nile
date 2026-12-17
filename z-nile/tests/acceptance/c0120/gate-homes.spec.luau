--!strict
-- c0120 AC6: each project has its own gate. `z-nile/check.sh --project <name>` runs one project's stages and specs,
-- no --project runs every project's, `pickman/check.sh` is pickman's, and each home's scripts/check.sh runs that
-- project's gate alone (decided with the user, 2026-10-21: "pickman's gate only"). Each stage's folders come from the
-- projects' homes: format and lint read a game's src/, tests/ and scripts/, the tooling's whole home (z-nile/) with the
-- root's scripts/ (no project's), and every root (each .tracker/ named, stylua skips hidden folders); Roblox types read a
-- home's src/ from that home (a sourcemap is relative to its project file); Lune types never read a .tracker/; the
-- places are a home's project files; and a project's specs run from its home (z-nile's from z-nile/). `--plan` prints
-- all of it and runs and writes nothing. These specs run from z-nile/. Fixture under .cache/c0120-gate (stub tools).
local engine = require("@tests/lib/engine")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local root = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local homeDir = (string.gsub(process.exec("pwd", { "-P" }).stdout, "%s+$", ""))
local base = `{homeDir}/.cache/c0120-gate`
local REGISTRY = 'retired = ["tracker"]\n\n[[project]]\nname = "pickman"\nroot = ".trackers/pickman"\n\n'
	.. '[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end
local function plan(dir: string, args: { string }): (boolean, string)
	local argv = { "z-nile/check.sh", "--plan" }
	for _, a in args do
		table.insert(argv, a)
	end
	local r = process.exec("bash", argv, { cwd = dir })
	return r.ok, r.stdout .. r.stderr
end
local function lineOf(text: string, label: string): string
	for line in string.gmatch(text, "[^\n]+") do
		if string.sub(line, 1, #label + 2) == label .. ": " then
			return string.sub(line, #label + 3)
		end
	end
	return ""
end
local function words(s: string): { [string]: boolean }
	local out: { [string]: boolean } = {}
	for w in string.gmatch(s, "%S+") do
		out[w] = true
	end
	return out
end
local function write(path: string, text: string)
	fs.writeDir(string.match(path, "^(.*)/[^/]+$") :: string)
	fs.writeFile(path, text)
end

-- a copy of the tooling with two homes and stub tools that log their working folder and arguments
local function stubbed(name: string): string
	local dir = `{base}/{name}`
	fs.writeDir(dir)
	engine.copy(root, dir)
	fs.writeFile(`{dir}/z-nile/projects.toml`, REGISTRY)
	for _, rel in
		{
			"pickman/src/shared",
			"pickman/tests/unit",
			"z-nile/tests/tooling",
			".trackers/z-nile",
			".trackers/pickman",
		}
	do
		fs.writeDir(`{dir}/{rel}`)
	end
	write(`{dir}/pickman/default.project.json`, '{ "name": "g", "tree": { "$className": "DataModel" } }\n')
	write(`{dir}/pickman/lobby.project.json`, '{ "name": "l", "tree": { "$className": "DataModel" } }\n')
	fs.writeDir(`{dir}/bin`)
	fs.writeDir(`{dir}/home/.lune/.typedefs/0.10.5`)
	local log = 'printf "%s|%s|%s\\n" "$(pwd -P)" "$(basename "$0")" "$*" >> "$STUB_LOG"\n'
	for _, tool in { "stylua", "selene", "luau-lsp" } do
		write(`{dir}/bin/{tool}`, "#!/bin/sh\n" .. log .. "exit 0\n")
	end
	write(
		`{dir}/bin/rojo`,
		"#!/bin/sh\n" .. log .. 'o=; for a; do [ "$prev" = -o ] && o=$a; prev=$a; done\necho "built" > "$o"\n'
	)
	write(
		`{dir}/bin/curl`,
		'#!/bin/sh\no=; while [ $# -gt 0 ]; do [ "$1" = -o ] && o=$2; shift; done; echo "-- defs" > "$o"\n'
	)
	-- lune: a spec run is logged
	-- c0524 override: z-nile/roots and z-nile/affected are the Go zn's `roots` and `affected` (the Lune scripts are
	-- deleted); the gate's ./zn runs the stub `zn` below through ZN_GO_BIN (see `gate`)
	write(
		`{dir}/bin/lune`,
		'#!/bin/sh\nif [ "$1" = --version ]; then echo "lune 0.10.5"; exit 0; fi\n' .. log .. "exit 0\n"
	)
	-- c0524 override: zn: `roots` (the registry's reader for the shell, which AC1 pins) answers as it would for this
	-- fixture's registry and folders, `affected` selects nothing, `run` runs its command (the gate's outer bound) and
	-- `replace-file` replaces the file; every other command is logged, as the old Lune stub logged them
	write(
		`{dir}/bin/zn`,
		"#!/bin/sh\n"
			.. 'if [ "$1" = roots ] && [ "$2" = --projects ]; then\n'
			.. '  printf "pickman\\tpickman\\tpickman/.tracker\\nz-nile\\tz-nile\\tz-nile/.tracker\\n"; exit 0\nfi\n'
			.. 'if [ "$1" = affected ]; then exit 0; fi\n'
			.. 'if [ "$1" = roots ] && [ "$2" = --luau-dirs ]; then\n'
			.. '  if [ "$3" = pickman ]; then echo "pickman/src pickman/tests pickman/.tracker"; exit 0; fi\n'
			.. '  echo "pickman/src pickman/tests pickman/.tracker z-nile scripts z-nile/.tracker"; exit 0\nfi\n'
			.. 'if [ "$1" = run ]; then\n'
			.. '  while [ $# -gt 0 ] && [ "$1" != -- ]; do shift; done\n'
			.. '  shift; exec "$@"\nfi\n'
			.. 'if [ "$1" = replace-file ]; then\n'
			.. '  shift; [ "$1" = -- ] && shift\n'
			.. '  if [ $# -eq 2 ]; then cat "$2" > "$1.stub-new"; else cat > "$1.stub-new"; fi && mv "$1.stub-new" "$1"; exit $?\nfi\n'
			.. log
			.. "exit 0\n"
	)
	process.exec("chmod", { "+x", `{dir}/bin/zn` })
	-- c0524 override: the Go stages run on the copied z-nile/go in a full gate (the Luau engine they replace had no
	-- stage of its own): go and gofmt are stubbed and logged like the other tools, so the case checks where each stage
	-- runs and not the Go tooling's own tests; `go env GOVERSION` names a usable Go and `go build -o <out>` writes <out>
	write(
		`{dir}/bin/go`,
		"#!/bin/sh\n"
			.. 'if [ "$1" = env ] && [ "$2" = GOVERSION ]; then echo go1.25.0; exit 0; fi\n'
			.. log
			.. 'o=; for a; do [ "$prev" = -o ] && o=$a; prev=$a; done\n'
			.. '[ -n "$o" ] && echo "built" > "$o"\n'
			.. "exit 0\n"
	)
	write(`{dir}/bin/gofmt`, "#!/bin/sh\n" .. log .. "exit 0\n")
	for _, tool in { "stylua", "selene", "luau-lsp", "rojo", "curl", "lune", "go", "gofmt" } do
		process.exec("chmod", { "+x", `{dir}/bin/{tool}` })
	end
	return dir
end
local function gate(dir: string, args: { string }): (boolean, string, string)
	local argv = { "z-nile/check.sh" }
	for _, a in args do
		table.insert(argv, a)
	end
	local r = process.exec("bash", argv, {
		cwd = dir,
		env = {
			PATH = `{dir}/bin:{process.env.PATH or ""}`,
			HOME = `{dir}/home`,
			STUB_LOG = `{dir}/calls.log`,
			-- c0524 override: the fixture's ./zn runs the stub zn
			ZN_GO_BIN = `{dir}/bin/zn`,
		},
	})
	local log = if fs.isFile(`{dir}/calls.log`) then fs.readFile(`{dir}/calls.log`) else ""
	if not r.ok then
		print(`gate {table.concat(args, " ")} failed ({r.code}):\n{r.stdout}{r.stderr}`)
	end
	return r.ok, r.stdout .. r.stderr, log
end

-- A copy of the real tree's layout for the plan cases (review 001 F2): the gate, the registry's reader and both homes'
-- folders and project files, made once. `--plan` runs only there, never in the checkout, so a gate that ran anyway
-- would write the copy (and the case fails on it), never the repository.
local realCopy: string? = nil
local function planTree(): string
	if realCopy then
		return realCopy :: string
	end
	if fs.isDir(base) then
		fs.removeDir(base)
	end
	local dir = `{base}/real`
	fs.writeDir(dir)
	engine.copy(root, dir)
	fs.writeFile(`{dir}/z-nile/projects.toml`, REGISTRY)
	for _, rel in
		{
			"pickman/src/shared",
			"pickman/tests/unit",
			"pickman/scripts/lib",
			".trackers/pickman/issues",
			"z-nile/tests/tooling",
			".trackers/z-nile/issues",
		}
	do
		fs.writeDir(`{dir}/{rel}`)
	end
	write(`{dir}/pickman/default.project.json`, '{ "name": "g", "tree": { "$className": "DataModel" } }\n')
	write(`{dir}/pickman/lobby.project.json`, '{ "name": "l", "tree": { "$className": "DataModel" } }\n')
	write(`{dir}/pickman/check.sh`, fs.readFile(`{root}/pickman/check.sh`))
	write(`{dir}/pickman/scripts/check.sh`, fs.readFile(`{root}/pickman/scripts/check.sh`))
	realCopy = dir
	return dir
end
-- nothing a gate run writes appeared in the copy
local function untouched(dir: string)
	t.expect(fs.isDir(`{dir}/.cache`) or fs.isDir(`{dir}/pickman/.cache`)).toBe(false)
	t.expect(fs.isFile(`{dir}/pickman/sourcemap.json`)).toBe(false)
end

return t.spec("c0120 each project has its own gate", function(it)
	it(
		"the plan of the real tree's layout: every home's folders, pickman's places and both projects' specs",
		function()
			local dir = planTree()
			local ok, out = plan(dir, { "--full" })
			untouched(dir)
			t.expect(ok).toBe(true)
			local format = words(lineOf(out, "format"))
			for _, d in
				{
					"pickman/src",
					"pickman/tests",
					"pickman/scripts",
					".trackers/pickman",
					"scripts",
					"z-nile",
					".trackers/z-nile",
				}
			do
				t.expect(format[d]).toBe(true)
			end
			t.expect(format.src or format.tracker or format.tests or false).toBe(false)
			t.expect(lineOf(out, "lint")).toBe(lineOf(out, "format"))
			t.expect(lineOf(out, "types (Roblox)")).toBe("pickman/src, from pickman")
			local lune = lineOf(out, "types (Lune)")
			for _, d in { "pickman/tests", "pickman/scripts", "scripts", "z-nile" } do
				t.expect(words(lune)[d]).toBe(true)
			end
			t.expect(has(lune, ".tracker")).toBe(false)
			t.expect(has(out, "build: pickman/default.project.json\nbuild: pickman/lobby.project.json\n"))
				.toBe(true)
			t.expect(has(out, "specs: pickman, from pickman\nspecs: z-nile, from z-nile\n")).toBe(true)
		end
	)

	it(
		"--project keeps one project's stages; pickman/check.sh is --project pickman; an unknown name exits 2",
		function()
			local dir = planTree()
			local _, p = plan(dir, { "--project", "pickman" })
			t.expect(has(p, "specs: pickman, from pickman")).toBe(true)
			t.expect(has(p, "specs: z-nile")).toBe(false)
			t.expect(words(lineOf(p, "format"))["z-nile"]).toBe(nil)
			local _, z = plan(dir, { "--project", "z-nile" })
			-- f0424 override: the plan now has a "go build: znlive" line; the rule is that no Rojo place build ("build: <path>") is planned for z-nile
			t.expect(has("\n" .. z, "\nbuild:")).toBe(false)
			t.expect(has(z, "types (Roblox)")).toBe(false)
			t.expect(has(z, "pickman")).toBe(false)
			local r = process.exec("bash", { "pickman/check.sh", "--plan" }, { cwd = dir })
			t.expect(r.stdout).toBe(p)
			local bad = process.exec(
				"bash",
				{ "z-nile/check.sh", "--plan", "--project", "nope" },
				{ cwd = dir }
			)
			untouched(dir)
			t.expect(bad.code).toBe(2)
			t.expect(has(bad.stderr, "no project nope")).toBe(true)
		end
	)

	it("--plan writes nothing", function()
		local dir = stubbed("plan")
		local ok = gate(dir, { "--plan" })
		t.expect(ok).toBe(true)
		t.expect(fs.isDir(`{dir}/.cache`) or fs.isDir(`{dir}/pickman/.cache`)).toBe(false)
		t.expect(fs.isFile(`{dir}/pickman/sourcemap.json`)).toBe(false)
		t.expect(fs.isFile(`{dir}/calls.log`)).toBe(false)
	end)

	it(
		"the full gate runs each project's stages from the right folder, and each project's specs from its home",
		function()
			local dir = stubbed("full")
			local ok, out, log = gate(dir, { "--full" })
			t.expect(ok).toBe(true)
			t.expect(has(out, "GATE PASSED (full)")).toBe(true)
			local here = (string.gsub(process.exec("pwd", { "-P" }, { cwd = dir }).stdout, "%s+$", ""))
			-- the sourcemap and the Roblox types from pickman/, the builds of its two project files from the root
			t.expect(has(log, `{here}/pickman|rojo|sourcemap default.project.json -o sourcemap.json`))
				.toBe(true)
			t.expect(has(log, `{here}/pickman|luau-lsp|analyze`)).toBe(true)
			t.expect(has(log, "--sourcemap=sourcemap.json")).toBe(true)
			t.expect(has(log, `{here}|rojo|build pickman/default.project.json -o`)).toBe(true)
			t.expect(has(log, `{here}|rojo|build pickman/lobby.project.json -o`)).toBe(true)
			-- the gate's places in the fixture home's own .cache (spelled in two parts: not a fixture folder of this run)
			local built = `{dir}/pickman/.` .. "cache/"
			t.expect(fs.readFile(`{built}check.rbxl`)).toBe("built\n")
			t.expect(fs.readFile(`{built}check-lobby.rbxl`)).toBe("built\n")
			-- each project's specs from its home
			t.expect(has(log, `{here}/pickman|lune|run tests/run --`)).toBe(true)
			t.expect(has(log, `{here}/z-nile|lune|run tests/run --`)).toBe(true)
		end
	)

	it("--project pickman runs pickman's specs alone, from pickman/", function()
		local dir = stubbed("one")
		local ok, _, log = gate(dir, { "--full", "--project", "pickman" })
		t.expect(ok).toBe(true)
		local here = (string.gsub(process.exec("pwd", { "-P" }, { cwd = dir }).stdout, "%s+$", ""))
		t.expect(has(log, `{here}/pickman|lune|run tests/run --`)).toBe(true)
		t.expect(has(log, `{here}/z-nile|lune|run tests/run --`)).toBe(false)
	end)

	it("each home's scripts/check.sh plans that project's gate alone", function()
		local dir = planTree()
		local _, p = plan(dir, { "--project", "pickman" })
		local _, z = plan(dir, { "--project", "z-nile" })
		local rp = process.exec("bash", { "pickman/scripts/check.sh", "--plan" }, { cwd = dir })
		local rz = process.exec("bash", { "z-nile/scripts/check.sh", "--plan" }, { cwd = dir })
		untouched(dir)
		t.expect(rp.stdout).toBe(p)
		t.expect(rz.stdout).toBe(z)
		t.expect(has(rz.stdout, "specs: z-nile, from z-nile")).toBe(true)
		t.expect(has(rz.stdout, "specs: pickman")).toBe(false)
	end)

	it("cleans up", function()
		fs.removeDir(base)
	end)
end)
