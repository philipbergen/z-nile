--!strict
-- c0441 (final review 001 F1), on Go zn since c0524: an affected run whose change touches z-nile/go (the tooling's
-- code since the Luau engine went, c0524 G7) adds the four whole-repo guard specs to z-nile's selection, once each, and
-- the gate runs no engine-locals stage any more (the engine it counted is gone, G7). The real z-nile/check.sh runs in a
-- fixture copy (with its two sourced helpers) under .cache/c0441-gate-guards, with stand-ins that log their arguments:
-- the stand-in ./zn answers the registry and the selector from the case's variables, and the stand-in lune is the
-- runner, so no spec and no real tool runs.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local root = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local homeDir = (string.gsub(process.exec("pwd", { "-P" }).stdout, "%s+$", ""))
local base = `{homeDir}/.cache/c0441-gate-guards`

-- the gate's own downloaded definitions, inside the fixture checkout (not a fixture folder of this spec): present, so
-- the gate does not download them
local DEFS = "." .. "cache/globalTypes.d.luau"

local GUARDS = {
	"tests/tooling/repo-fence.spec.luau",
	"tests/acceptance/c0077/cache-paths.spec.luau",
	"tests/meta/architecture.spec.luau",
	"tests/meta/scanning-loops.spec.luau",
}

local function write(path: string, text: string)
	fs.writeDir(string.match(path, "^(.*)/[^/]+$") :: string)
	fs.writeFile(path, text)
end

-- the stand-in ./zn: every call is logged as `<cwd>|zn <args>`; the registry has z-nile (home z-nile/) and other
-- (home other/); the selector answers STUB_SELECTION (one path per line) and, for `--touches z-nile/go`,
-- STUB_TOUCHES; local-limit exits STUB_LIMIT_EXIT (a red count, were the gate to ask); every other call (watch-check,
-- reach-check, reap) exits 0
local ZN = table.concat({
	"#!/bin/sh",
	'printf "%s|zn %s\\n" "$(pwd -P)" "$*" >> "$STUB_LOG"',
	'if [ "$1" = roots ] && [ "$2" = --projects ]; then',
	'  printf "z-nile\\tz-nile\\t.trackers/z-nile\\nother\\tother\\t.trackers/other\\n"; exit 0',
	"fi",
	'if [ "$1" = roots ] && [ "$2" = --luau-dirs ]; then echo "z-nile"; exit 0; fi',
	'if [ "$1" = affected ] && [ "$2" = --touches ] && [ "$3" = z-nile/go ]; then echo "$STUB_TOUCHES"; exit 0; fi',
	'if [ "$1" = affected ] && [ "$2" = --touches ]; then echo no; exit 0; fi',
	'if [ "$1" = affected ] && [ "$2" = --project ] && [ "$3" = z-nile ]; then',
	'  [ -n "$STUB_SELECTION" ] && printf "%s\\n" "$STUB_SELECTION"; exit 0',
	"fi",
	'if [ "$1" = local-limit ]; then exit "${STUB_LIMIT_EXIT:-0}"; fi',
	"exit 0",
}, "\n") .. "\n"

-- the stand-in lune, the runner: every call is logged as `<cwd>|<args>` and exits 0
local LUNE = table.concat({
	"#!/bin/sh",
	'printf "%s|%s\\n" "$(pwd -P)" "$*" >> "$STUB_LOG"',
	'if [ "$1" = --version ]; then echo "lune 0.10.5"; exit 0; fi',
	"exit 0",
}, "\n") .. "\n"

-- a fixture checkout: the gate and its two helpers from this checkout, the guard specs' files, stand-in tools
local function tree(name: string): string
	local dir = `{base}/{name}`
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	fs.writeDir(dir)
	write(`{dir}/z-nile/check.sh`, fs.readFile(`{root}/z-nile/check.sh`))
	write(`{dir}/z-nile/lib/par.sh`, fs.readFile(`{root}/z-nile/lib/par.sh`))
	write(`{dir}/z-nile/lib/fence.sh`, fs.readFile(`{root}/z-nile/lib/fence.sh`))
	-- the gate reads a registry through ./zn when there is one: the stand-in ./zn answers for it
	write(`{dir}/z-nile/projects.toml`, "# stand-in: the stand-in ./zn answers for it\n")
	fs.writeDir(`{dir}/other/tests`)
	for _, g in GUARDS do
		write(`{dir}/z-nile/{g}`, "-- stand-in guard spec\n")
	end
	write(`{dir}/{DEFS}`, "-- defs\n")
	fs.writeDir(`{dir}/home/.lune/.typedefs/0.10.5`)
	write(`{dir}/zn`, ZN)
	write(`{dir}/bin/lune`, LUNE)
	for _, tool in { "stylua", "selene", "luau-lsp" } do
		write(`{dir}/bin/{tool}`, "#!/bin/sh\nexit 0\n")
	end
	for _, f in { "zn", "bin/lune", "bin/stylua", "bin/selene", "bin/luau-lsp" } do
		process.exec("chmod", { "+x", `{dir}/{f}` })
	end
	return dir
end

type Run = { ok: boolean, out: string, calls: { string } }

local function gate(dir: string, args: { string }, vars: { [string]: string }): Run
	local argv = { "z-nile/check.sh" }
	for _, a in args do
		table.insert(argv, a)
	end
	local env: { [string]: string } = {
		PATH = `{dir}/bin:{process.env.PATH or ""}`,
		HOME = `{dir}/home`,
		STUB_LOG = `{dir}/calls.log`,
		ZN_MEASURED = "1", -- the inner gate: no measurement, no machine-wide queue, no kernel-zone read
		STUB_SELECTION = "",
		STUB_TOUCHES = "no",
		STUB_LIMIT_EXIT = "0",
	}
	for k, v in vars do
		env[k] = v
	end
	local r = process.exec("bash", argv, { cwd = dir, env = env })
	local calls: { string } = {}
	if fs.isFile(`{dir}/calls.log`) then
		for line in string.gmatch(fs.readFile(`{dir}/calls.log`), "[^\n]+") do
			table.insert(calls, line)
		end
		fs.removeFile(`{dir}/calls.log`)
	end
	return { ok = r.ok, out = r.stdout .. r.stderr, calls = calls }
end

-- the calls whose arguments start with `prefix`, as their arguments
local function called(run: Run, prefix: string): { string }
	local out: { string } = {}
	for _, c in run.calls do
		local args = string.match(c, "^[^|]*|(.*)$") or ""
		if string.sub(args, 1, #prefix) == prefix then
			table.insert(out, args)
		end
	end
	return out
end

-- the specs the one runner call received (the arguments after `--exclude-slow`), sorted; nil when it was not called
local function ran(run: Run): { string }?
	local runs = called(run, "run tests/run -- ")
	if #runs == 0 then
		return nil
	end
	t.expect(#runs).toBe(1)
	local specs: { string } = {}
	for w in string.gmatch(runs[1], "%S+") do
		if string.find(w, "%.spec%.luau$") then
			table.insert(specs, w)
		end
	end
	table.sort(specs)
	return specs
end

-- the text of z-nile's affected-tests stage, up to the next stage heading or the end
local function zstage(out: string): string
	local from = string.find(out, "== tests (affected): z-nile\n", 1, true)
	t.expect(from ~= nil).toBe(true)
	local rest = string.sub(out, (from :: number) + 1)
	local to = string.find(rest, "\n== ", 1, true)
	return if to then string.sub(rest, 1, to) else rest
end

local function sorted(list: { string }): { string }
	local out = table.clone(list)
	table.sort(out)
	return out
end

return t.spec("c0441 the gate runs no engine-locals stage and adds the whole-repo guards", function(it)
	it(
		"runs no engine-locals stage (c0524 G7), whether z-nile is in the run or only another project is",
		function()
			local dir = tree("limit")
			local r = gate(dir, { "--static", "--project", "z-nile" }, {})
			if not r.ok then
				print(r.out)
			end
			t.expect(r.ok).toBe(true)
			-- the gate ran: it read the registry through the stand-in ./zn
			t.expect(#called(r, "zn roots --projects") > 0).toBe(true)
			t.expect(#called(r, "zn local-limit")).toBe(0)
			t.expect((string.find(r.out, "engine locals", 1, true))).toBe(nil)

			local other = gate(dir, { "--static", "--project", "other" }, {})
			t.expect(other.ok).toBe(true)
			t.expect(#called(other, "zn local-limit")).toBe(0)
			t.expect((string.find(other.out, "engine locals", 1, true))).toBe(nil)
		end
	)

	it("a red local-limit count cannot fail the gate: the gate never asks for one", function()
		local dir = tree("red")
		local r = gate(dir, { "--static", "--project", "z-nile" }, { STUB_LIMIT_EXIT = "1" })
		t.expect(r.ok).toBe(true)
		t.expect(#called(r, "zn local-limit")).toBe(0)
		t.expect(string.find(r.out, "GATE PASSED", 1, true) ~= nil).toBe(true)
	end)

	it("an affected run that touches z-nile/engine adds the four guard specs, each once", function()
		local dir = tree("touched")
		local r = gate(dir, { "--affected", "--project", "z-nile" }, {
			STUB_TOUCHES = "yes",
			STUB_SELECTION = "tests/tooling/a.spec.luau\ntests/meta/architecture.spec.luau",
		})
		t.expect(r.ok).toBe(true)
		-- c0524: the tooling's code is z-nile/go, which the selector is asked about (the case keeps its c0441 name)
		t.expect(#called(r, "zn affected --touches z-nile/go")).toBe(1)
		t.expect(#called(r, "zn affected --touches z-nile/engine")).toBe(0)
		local want = table.clone(GUARDS)
		table.insert(want, "tests/tooling/a.spec.luau")
		t.expect(ran(r)).toEqual(sorted(want))
	end)

	it(
		"an affected run that touches z-nile/engine with nothing selected runs the four guard specs",
		function()
			local dir = tree("guards-only")
			local r = gate(dir, { "--affected", "--project", "z-nile" }, { STUB_TOUCHES = "yes" })
			t.expect(r.ok).toBe(true)
			t.expect(ran(r)).toEqual(sorted(GUARDS))
			t.expect((string.find(zstage(r.out), "no specs affected", 1, true))).toBe(nil)
		end
	)

	it("an affected run that leaves z-nile/engine alone keeps the selection as it is", function()
		local dir = tree("untouched")
		local r = gate(
			dir,
			{ "--affected", "--project", "z-nile" },
			{ STUB_TOUCHES = "no", STUB_SELECTION = "tests/tooling/a.spec.luau" }
		)
		t.expect(r.ok).toBe(true)
		t.expect(ran(r)).toEqual({ "tests/tooling/a.spec.luau" })

		local none = gate(dir, { "--affected", "--project", "z-nile" }, { STUB_TOUCHES = "no" })
		t.expect(none.ok).toBe(true)
		t.expect(ran(none)).toBe(nil)
		t.expect(string.find(zstage(none.out), "no specs affected", 1, true) ~= nil).toBe(true)
	end)

	it("cleans up", function()
		if fs.isDir(base) then
			fs.removeDir(base)
		end
		t.expect(fs.isDir(base)).toBe(false)
	end)
end)
