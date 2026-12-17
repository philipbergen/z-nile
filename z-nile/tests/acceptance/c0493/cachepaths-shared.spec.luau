--!strict
-- c0493 AC1: cachepaths derives SHARED_BY_DESIGN from cachepaths.ALLOWED plus file-anchored EXTERNAL_DIRS
-- (sim, tests-run, zn) while rejecting TOP_FILES (tracker-focus), extensioned files, and dynamic prefixes;
-- spec-isolation.spec.luau uses cachepaths.SHARED_BY_DESIGN in live code (not comments).
-- Requires only @lune/* and @tests/lib/* (c0460). Fixture lives under .cache/c0493-iso.
local cachepaths = require("@tests/lib/cachepaths")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local HERE = fixture.physical(".") :: string
local BASE = `{HERE}/.cache/c0493-iso`
local CACHE = "." .. "cache" -- spelled apart so c0049 never reads fixture strings as shared dirs
local ISO_REL = "tests/" .. "acceptance/" .. renamed.id("c0049") .. "/spec-isolation.spec.luau"
local ISO_PATH = `{TOP}/z-nile/{ISO_REL}`

local REGISTRY = 'retired = ["tracker"]\n\n[[project]]\nname = "pickman"\nroot = ".trackers/pickman"\n\n'
	.. '[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'

local function stripComments(src: string): string
	local s = string.gsub(src, "%-%-%[(=*)%[.-%]%1%]", "")
	s = string.gsub(s, "%-%-[^\n]*", "")
	return s
end

local function write(path: string, text: string)
	local parent = string.match(path, "^(.*)/[^/]+$")
	if parent then
		fs.writeDir(parent)
	end
	fs.writeFile(path, text)
end

local function copyRel(dest: string, rels: { string })
	for _, rel in rels do
		local parent = string.match(`{dest}/{rel}`, "^(.*)/[^/]+$")
		if parent then
			fs.writeDir(parent)
		end
		local r = process.exec("cp", { "-R", `{TOP}/{rel}`, `{dest}/{rel}` })
		if not r.ok then
			error(`cp {rel} failed: {r.stderr}`, 2)
		end
	end
end

local function makeFixture(name: string, specs: { [string]: string }): string
	local dir = `{BASE}/{name}`
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	fs.writeDir(dir)
	copyRel(dir, {
		"z-nile/tests/run.luau",
		"z-nile/tests/lib",
		`z-nile/{ISO_REL}`,
		"z-nile/.luaurc",
		"z-nile/lib",
		-- c0524 override: the registry reader is the Go zn behind the copied shim (z-nile/engine/projects.luau and
		-- z-nile/roots.luau are deleted); the shim runs the ZN_PREBUILT_ZN the outer runner hands down
		"zn",
		".luaurc",
		"rokit.toml",
		".gitignore",
	})
	write(`{dir}/z-nile/projects.toml`, REGISTRY)
	t.expect(process.exec("git", { "init", "-q", "-b", "main", dir }).ok).toBe(true)
	for rel, body in specs do
		write(`{dir}/{rel}`, body)
	end
	return dir
end

local function runIso(dir: string): (boolean, string)
	local r = process.exec("lune", { "run", "tests/run", "--", ISO_REL }, {
		cwd = `{dir}/z-nile`,
	})
	return r.ok, r.stdout .. r.stderr
end

return t.spec("c0493 cachepaths-derived SHARED_BY_DESIGN", function(it)
	it(
		"AC1: cachepaths.SHARED_BY_DESIGN, EXTERNAL_DIRS, and TOP_FILES match runtime folders and backing files",
		function()
			local cp: any = cachepaths
			local shared = cp.SHARED_BY_DESIGN :: { [string]: boolean }?
			t.expect(type(shared)).toBe("table")
			local dirs = shared :: { [string]: boolean }
			for _, want in
				{
					"approve",
					"live",
					"work",
					"go-build",
					"dispatch",
					"watch-net",
					"bin",
					"sim",
					"tests-run",
					"zn",
				}
			do
				t.expect({ dir = want, exempt = dirs[want] == true }).toEqual({ dir = want, exempt = true })
			end
			-- Files (extensioned or TOP_FILES), dynamic prefixes, and test-only dirs are never exempt
			for _, deny in
				{
					"board",
					"check",
					"check-",
					"globalTypes",
					"measure",
					"spec-results-",
					"tracker-claim-",
					"tracker-doneday",
					"tracker-focus",
					"tracker-history",
					"test-only-fixture",
				}
			do
				t.expect({ dir = deny, exempt = dirs[deny] == true }).toEqual({ dir = deny, exempt = false })
			end
			-- File-anchored EXTERNAL_DIRS: every entry's backing file exists under TOP and contains its folder token
			local ext = cp.EXTERNAL_DIRS :: { [string]: { file: string, why: string } }?
			t.expect(type(ext)).toBe("table")
			local extMap = ext :: { [string]: { file: string, why: string } }
			for _, need in { "sim", "tests-run", "zn" } do
				t.expect(extMap[need] ~= nil).toBe(true)
			end
			for dir, meta in extMap do
				t.expect(type(meta.file) == "string" and #meta.file > 0).toBe(true)
				t.expect(type(meta.why) == "string" and #meta.why > 0).toBe(true)
				local full = `{TOP}/{meta.file}`
				t.expect({ dir = dir, exists = fs.isFile(full) }).toEqual({ dir = dir, exists = true })
				local body = fs.readFile(full)
				t.expect({ dir = dir, mentions = string.find(body, dir, 1, true) ~= nil })
					.toEqual({ dir = dir, mentions = true })
			end
			-- TOP_FILES: every excluded extensionless file actually exists in cachepaths.ALLOWED (fail closed on stale keys)
			local topFiles = cp.TOP_FILES :: { [string]: boolean }?
			t.expect(type(topFiles)).toBe("table")
			local topMap = topFiles :: { [string]: boolean }
			t.expect(topMap["tracker-focus"]).toBe(true)
			for name in topMap do
				local found = false
				for _, lines in cachepaths.ALLOWED do
					for line in lines do
						if string.find(line, `{CACHE}/{name}`, 1, true) then
							found = true
							break
						end
					end
					if found then
						break
					end
				end
				t.expect({ file = name, inAllowed = found }).toEqual({ file = name, inAllowed = true })
			end
		end
	)

	it(
		"AC1: cachepaths.sharedDirs derives folders purely from allowed and rejects files, % formats, and _/- prefixes",
		function()
			local cp: any = cachepaths
			local fn = cp.sharedDirs :: ((any) -> { [string]: boolean })?
			t.expect(type(fn)).toBe("function")
			local derived = (fn :: (any) -> { [string]: boolean })({
				["z-nile/engine/custom.luau"] = {
					[`return \`\{root\}/{CACHE}/custom-rt\``] = "runtime folder",
					[`local p = "{CACHE}/nested-rt/state.tsv"`] = "nested runtime file",
					[`local f = "{CACHE}/plain-file.json"`] = "top-level file with extension",
					[`local t = \`{CACHE}/prefixed-\{id\}.json\``] = "interpolated prefix",
					[`local d = "{CACHE}/dollar-$name.rbxl"`] = "shell variable prefix",
					[`local fmt1 = string.format("{CACHE}/fmt%d", n)`] = "percent format suffix",
					[`local fmt2 = string.format("{CACHE}/fmt_%s", s)`] = "underscore percent format",
					[`local u = "{CACHE}/under_" .. id`] = "trailing underscore prefix",
					[`local focus = "{CACHE}/tracker-focus"`] = "listed TOP_FILES entry",
				},
			})
			t.expect(derived["custom-rt"]).toBe(true)
			t.expect(derived["nested-rt"]).toBe(true)
			t.expect(derived["sim"]).toBe(true)
			t.expect(derived["tests-run"]).toBe(true)
			t.expect(derived["zn"]).toBe(true)
			for _, denied in
				{
					"plain-file",
					"prefixed-",
					"prefixed",
					"dollar-",
					"dollar",
					"fmt",
					"fmt_",
					"under_",
					"tracker-focus",
				}
			do
				t.expect({ name = denied, got = derived[denied] }).toEqual({ name = denied, got = nil })
			end
			-- Only reviewed source lines are scanned, not the reason text
			local reasonOnly = (fn :: (any) -> { [string]: boolean })({
				["z-nile/engine/other.luau"] = {
					[`mkdir -p {CACHE}`] = `mentions {CACHE}/only-in-reason`,
				},
			})
			t.expect(reasonOnly["only-in-reason"]).toBe(nil)
			-- c0524 override: a Go file's reviewed line names its folder as filepath.Join's own argument; a folder counts,
			-- a file (measure.tsv) and a TOP_FILES entry (tracker-focus) never do
			local goDerived = (fn :: (any) -> { [string]: boolean })({
				["z-nile/go/internal/cmd/custom/custom.go"] = {
					['liveDir := filepath.Join(".cache", "live")'] = "a runtime folder as the call's last argument",
					['p := filepath.Join(root, ".cache", "go-nested", id)'] = "a runtime folder with a path after it",
					['bufPath := filepath.Join(top, ".cache", "measure.tsv")'] = "a top-level file with an extension",
					['focus := filepath.Join(root, ".cache", "tracker-focus")'] = "a listed TOP_FILES entry",
					['pre := filepath.Join(root, ".cache", "spec-results-"+id)'] = "a dynamic prefix",
				},
			})
			t.expect(goDerived["live"]).toBe(true)
			t.expect(goDerived["go-nested"]).toBe(true)
			for _, denied in { "measure", "measure.tsv", "tracker-focus", "spec-results-", "spec-results" } do
				t.expect({ name = denied, got = goDerived[denied] }).toEqual({ name = denied, got = nil })
			end
		end
	)

	it(
		"AC1: spec-isolation uses cachepaths.SHARED_BY_DESIGN in code and exempts runtime folders (incl. zn) but not fixtures",
		function()
			local code = stripComments(fs.readFile(ISO_PATH))
			t.expect(string.find(code, 'require("@tests/lib/cachepaths")', 1, true) ~= nil).toBe(true)
			t.expect(
				string.find(
					code,
					"local SHARED_BY_DESIGN: { [string]: boolean } = cachepaths.SHARED_BY_DESIGN",
					1,
					true
				) ~= nil
			).toBe(true)
			t.expect(string.match(code, "SHARED_BY_DESIGN[^=\n]*=%s*{") == nil).toBe(true)

			-- Runtime and external folders shared across two specs pass
			local okDir = makeFixture("exempt-ok", {
				["pickman/tests/unit/a.spec.luau"] = table.concat({
					"--!strict",
					`local a = "{CACHE}/approve"`,
					`local b = "{CACHE}/live"`,
					`local c = "{CACHE}/work"`,
					`local d = "{CACHE}/go-build"`,
					`local e = "{CACHE}/dispatch"`,
					`local f = "{CACHE}/watch-net"`,
					`local g = "{CACHE}/bin"`,
					`local z = "{CACHE}/zn"`,
					"return { a, b, c, d, e, f, g, z }",
					"",
				}, "\n"),
				["z-nile/tests/tooling/b.spec.luau"] = table.concat({
					"--!strict",
					`local a = "{CACHE}/approve/run"`,
					`local b = "{CACHE}/live/sock"`,
					`local c = "{CACHE}/work/carriers.tsv"`,
					`local d = "{CACHE}/go-build/x"`,
					`local e = "{CACHE}/dispatch/c0001"`,
					`local f = "{CACHE}/watch-net/log"`,
					`local g = "{CACHE}/bin/znlive"`,
					`local z = "{CACHE}/zn/payload"`,
					"return { a, b, c, d, e, f, g, z }",
					"",
				}, "\n"),
			})
			local okPass, outPass = runIso(okDir)
			if not okPass then
				error(`expected exempt runtime folders to pass spec-isolation:\n{outPass}`)
			end

			-- Non-exempt test fixture, extensioned file name, and TOP_FILES entry still fail when shared across two specs
			local badDir = makeFixture("collide-fail", {
				["pickman/tests/unit/a.spec.luau"] = `--!strict\nreturn "{CACHE}/c0493-collide", "{CACHE}/board", "{CACHE}/tracker-focus"\n`,
				["z-nile/tests/tooling/b.spec.luau"] = `--!strict\nreturn "{CACHE}/c0493-collide", "{CACHE}/board", "{CACHE}/tracker-focus"\n`,
			})
			local badPass, outBad = runIso(badDir)
			t.expect(badPass).toBe(false)
			t.expect(string.find(outBad, "c0493-collide used by", 1, true) ~= nil).toBe(true)
			t.expect(string.find(outBad, "board used by", 1, true) ~= nil).toBe(true)
			t.expect(string.find(outBad, "tracker-focus used by", 1, true) ~= nil).toBe(true)

			fs.removeDir(BASE)
		end
	)
end)
