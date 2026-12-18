--!strict
-- c0648 AC9: the Roblox types stage checks each place against its own sourcemap. For a home with a place besides
-- default.project.json, z-nile/check.sh asks `zn roots --place-dirs <home>` which src/ folders only that place maps,
-- writes that place's sourcemap outside the repository (under TMPDIR, removed after), analyzes those folders against it,
-- and analyzes the rest of src/ against the default sourcemap with those folders ignored; a home with only its default
-- place is analyzed exactly as before. A failure of either pass, or a place list that cannot be read, fails the stage.
-- Fixture under .cache/c0648-gate (this home's, the spec runs from z-nile/): a copy of the tooling with two homes, portal
-- (two places) and snake (one), and stub tools that log their working folder and arguments; `zn` is a stub that answers
-- for this fixture as the Go zn does.
local engine = require("@tests/lib/engine")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local root = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local homeDir = (string.gsub(process.exec("pwd", { "-P" }).stdout, "%s+$", ""))
local base = `{homeDir}/.cache/c0648-gate`
local REGISTRY = 'retired = []\n\n[[project]]\nname = "portal"\nroot = ".trackers/portal"\n\n'
	.. '[[project]]\nname = "snake"\nroot = ".trackers/snake"\n\n'
	.. '[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end
local function write(path: string, text: string)
	fs.writeDir(string.match(path, "^(.*)/[^/]+$") :: string)
	fs.writeFile(path, text)
end
local function linesOf(log: string, prefix: string): { string }
	local out: { string } = {}
	for line in string.gmatch(log, "[^\n]+") do
		if string.sub(line, 1, #prefix) == prefix then
			table.insert(out, line)
		end
	end
	return out
end

local function stubbed(name: string): string
	local dir = `{base}/{name}`
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	fs.writeDir(dir)
	engine.copy(root, dir)
	fs.writeFile(`{dir}/z-nile/projects.toml`, REGISTRY)
	for _, rel in
		{
			"portal/src/server",
			"portal/src/games/server",
			"portal/src/games/client",
			"portal/tests/unit",
			"snake/src/server",
			"snake/tests/unit",
			"z-nile/tests/tooling",
			".trackers/portal",
			".trackers/snake",
			".trackers/z-nile",
		}
	do
		fs.writeDir(`{dir}/{rel}`)
	end
	write(`{dir}/portal/default.project.json`, '{ "name": "p", "tree": { "$className": "DataModel" } }\n')
	write(`{dir}/portal/games.project.json`, '{ "name": "g", "tree": { "$className": "DataModel" } }\n')
	write(`{dir}/snake/default.project.json`, '{ "name": "s", "tree": { "$className": "DataModel" } }\n')
	fs.writeDir(`{dir}/bin`)
	fs.writeDir(`{dir}/home/.lune/.typedefs/0.10.5`)
	local log = 'printf "%s|%s|%s\\n" "$(pwd -P)" "$(basename "$0")" "$*" >> "$STUB_LOG"\n'
	-- luau-lsp fails when STUB_FAIL names a word of its arguments
	write(
		`{dir}/bin/luau-lsp`,
		"#!/bin/sh\n"
			.. log
			.. 'if [ -n "$STUB_FAIL" ]; then case "$*" in *"$STUB_FAIL"*) exit 1;; esac; fi\n'
			.. "exit 0\n"
	)
	for _, tool in { "stylua", "selene", "gofmt" } do
		write(`{dir}/bin/{tool}`, "#!/bin/sh\n" .. log .. "exit 0\n")
	end
	-- rojo writes what -o names, and logs whether that file is inside the fixture
	write(
		`{dir}/bin/rojo`,
		"#!/bin/sh\n"
			.. log
			.. 'o=; for a; do [ "$prev" = -o ] && o=$a; prev=$a; done\n'
			.. '[ -n "$o" ] && echo "built" > "$o"\n'
			.. "exit 0\n"
	)
	write(
		`{dir}/bin/curl`,
		'#!/bin/sh\no=; while [ $# -gt 0 ]; do [ "$1" = -o ] && o=$2; shift; done; echo "-- defs" > "$o"\n'
	)
	write(
		`{dir}/bin/lune`,
		'#!/bin/sh\nif [ "$1" = --version ]; then echo "lune 0.10.5"; exit 0; fi\n' .. log .. "exit 0\n"
	)
	write(
		`{dir}/bin/go`,
		"#!/bin/sh\n"
			.. 'if [ "$1" = env ] && [ "$2" = GOVERSION ]; then echo go1.25.0; exit 0; fi\n'
			.. log
			.. 'o=; for a; do [ "$prev" = -o ] && o=$a; prev=$a; done\n'
			.. '[ -n "$o" ] && echo "built" > "$o"\n'
			.. "exit 0\n"
	)
	-- zn: the registry's rows and folders for this fixture, and `roots --place-dirs` as the Go zn answers it here:
	-- portal's games.project.json alone maps src/games/client and src/games/server, snake has one place (no line);
	-- STUB_PLACES_FAIL makes the place list unreadable (exit 1)
	write(
		`{dir}/bin/zn`,
		"#!/bin/sh\n"
			.. log
			.. 'if [ "$1" = roots ] && [ "$2" = --projects ]; then\n'
			.. '  printf "portal\\tportal\\t.trackers/portal\\nsnake\\tsnake\\t.trackers/snake\\nz-nile\\tz-nile\\t.trackers/z-nile\\n"; exit 0\nfi\n'
			.. 'if [ "$1" = roots ] && [ "$2" = --place-dirs ]; then\n'
			.. '  [ -n "$STUB_PLACES_FAIL" ] && exit 1\n'
			.. '  if [ "$3" = portal ]; then printf "games.project.json\\tsrc/games/client\\ngames.project.json\\tsrc/games/server\\n"; fi\n'
			.. "  exit 0\nfi\n"
			.. 'if [ "$1" = roots ] && [ "$2" = --luau-dirs ]; then echo "portal/src portal/tests snake/src snake/tests"; exit 0; fi\n'
			.. 'if [ "$1" = affected ]; then exit 0; fi\n'
			.. 'if [ "$1" = run ]; then\n'
			.. '  while [ $# -gt 0 ] && [ "$1" != -- ]; do shift; done\n'
			.. '  shift; exec "$@"\nfi\n'
			.. 'if [ "$1" = replace-file ]; then\n'
			.. '  shift; [ "$1" = -- ] && shift\n'
			.. '  if [ $# -eq 2 ]; then cat "$2" > "$1.stub-new"; else cat > "$1.stub-new"; fi && mv "$1.stub-new" "$1"; exit $?\nfi\n'
			.. "exit 0\n"
	)
	for _, tool in { "stylua", "selene", "luau-lsp", "rojo", "curl", "lune", "go", "gofmt", "zn" } do
		process.exec("chmod", { "+x", `{dir}/bin/{tool}` })
	end
	return dir
end

local function gate(dir: string, extra: { [string]: string }?): (boolean, string, string)
	local env: { [string]: string } = {
		PATH = `{dir}/bin:{process.env.PATH or ""}`,
		HOME = `{dir}/home`,
		STUB_LOG = `{dir}/calls.log`,
		TMPDIR = `{dir}/tmp`,
		ZN_GO_BIN = `{dir}/bin/zn`,
		ZN_STATIC_CACHE = "off",
	}
	fs.writeDir(`{dir}/tmp`)
	local more: { [string]: string } = extra or {}
	for k, v in more do
		env[k] = v
	end
	local r = process.exec(
		"bash",
		{ "z-nile/check.sh", "--static", "--project", "portal", "--project", "snake" },
		{ cwd = dir, env = env }
	)
	local log = if fs.isFile(`{dir}/calls.log`) then fs.readFile(`{dir}/calls.log`) else ""
	if not r.ok and extra == nil then
		print(`gate failed ({r.code}):\n{r.stdout}{r.stderr}`)
	end
	return r.ok, r.stdout .. r.stderr, log
end

return t.spec("c0648 the Roblox types stage checks each place against its own sourcemap", function(it)
	it(
		"AC9: a folder only another place maps is analyzed against that place's sourcemap, written outside the repository",
		function()
			local dir = stubbed("two")
			local ok, out, log = gate(dir)
			t.expect(ok).toBe(true)
			t.expect(has(out, "GATE PASSED (static)")).toBe(true)
			local here = (string.gsub(process.exec("pwd", { "-P" }, { cwd = dir }).stdout, "%s+$", ""))
			local tmp = (string.gsub(process.exec("pwd", { "-P" }, { cwd = `{dir}/tmp` }).stdout, "%s+$", ""))
			-- the place's sourcemap, from portal/, into a fresh folder under TMPDIR
			local maps = linesOf(log, `{here}/portal|rojo|sourcemap games.project.json -o `)
			t.expect(#maps).toBe(1)
			local sm = string.match(maps[1], " %-o (.+)$") :: string
			t.expect(string.match(sm, "/sourcemap%-games%.json$") ~= nil).toBe(true)
			local smDir = string.match(sm, "^(.*)/[^/]+$") :: string
			t.expect(
				string.sub(smDir, 1, #tmp + 1) == tmp .. "/"
					or string.sub(smDir, 1, #dir + 5) == dir .. "/tmp/"
			)
				.toBe(true)
			t.expect(fs.isDir(smDir)).toBe(false) -- removed after the stage
			-- the two analyses from portal/: the place's folders against its sourcemap, the rest against the default one
			local runs = linesOf(log, `{here}/portal|luau-lsp|analyze `)
			t.expect(#runs).toBe(2)
			local placeRun, defaultRun = "", ""
			for _, line in runs do
				if has(line, `--sourcemap={sm}`) then
					placeRun = line
				elseif has(line, "--sourcemap=sourcemap.json") then
					defaultRun = line
				end
			end
			t.expect(string.match(placeRun, " src/games/client src/games/server$") ~= nil).toBe(true)
			t.expect(has(defaultRun, "--ignore=src/games/client/** --ignore=src/games/server/** src"))
				.toBe(true)
			t.expect(string.match(defaultRun, " src$") ~= nil).toBe(true)
			-- the default sourcemap is portal's own, as before; nothing of the place's is left in the fixture
			t.expect(has(log, `{here}/portal|rojo|sourcemap default.project.json -o sourcemap.json`))
				.toBe(true)
			t.expect(fs.isFile(`{dir}/portal/sourcemap-games.json`)).toBe(false)
			-- a home with only its default place: one analysis, exactly as before
			local snake = linesOf(log, `{here}/snake|luau-lsp|analyze `)
			t.expect(#snake).toBe(1)
			t.expect(
				string.match(
					snake[1],
					"|analyze %-%-definitions=[^ ]+ %-%-sourcemap=sourcemap%.json %-%-base%-luaurc=%.%./%.luaurc %-%-ignore=%*%*/_Index/%*%* src$"
				) ~= nil
			).toBe(true)
			t.expect(#linesOf(log, `{here}/snake|rojo|sourcemap games`)).toBe(0)
		end
	)

	it("AC9: a failure in the place's own analysis, or in the rest of src, fails the stage", function()
		for _, word in { "src/games/server", "--ignore=src/games/client" } do
			local dir = stubbed("fail")
			local ok, out = gate(dir, { STUB_FAIL = word })
			t.expect(ok).toBe(false)
			t.expect(has(out, "types (luau-lsp analyze, portal/src with Roblox definitions)")).toBe(true)
			t.expect(has(out, "FAILED")).toBe(true)
		end
	end)

	it("AC9: a place list that cannot be read fails the stage instead of skipping the place", function()
		local dir = stubbed("unread")
		local ok, out, log = gate(dir, { STUB_PLACES_FAIL = "1" })
		t.expect(ok).toBe(false)
		t.expect(has(out, "FAILED")).toBe(true)
		local here = (string.gsub(process.exec("pwd", { "-P" }, { cwd = dir }).stdout, "%s+$", ""))
		t.expect(#linesOf(log, `{here}/portal|luau-lsp|analyze `)).toBe(0)
		fs.removeDir(base)
	end)
end)
