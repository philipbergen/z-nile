--!strict
-- c0524 AC1: Zero legacy engine Luau, lib Luau, root scripts Luau, lib Perl, standalone Luau, embedded-Lune
-- packaging, or white-box engine-only helper files remain, and nativeGoCommands registers all live zn commands
-- with TestNativeGoCommands passing.
local fs = require("@lune/fs")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = trim(process.exec("pwd", { "-P" }).stdout)
local BASE = `{HERE}/.cache/c0524-tree`

local function findWithExt(rootRel: string, ext: string, recursive: boolean): { string }
	local out: { string } = {}
	local function walk(rel: string)
		local full = `{TOP}/{rel}`
		if not fs.isDir(full) then
			return
		end
		for _, name in fs.readDir(full) do
			local child = `{rel}/{name}`
			if fs.isDir(`{TOP}/{child}`) then
				if recursive then
					walk(child)
				end
			elseif string.sub(name, -#ext) == ext then
				table.insert(out, child)
			end
		end
	end
	walk(rootRel)
	table.sort(out)
	return out
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("c0524 AC1 cutover tree and Go command registry", function(it)
	it(
		"no legacy engine Luau, lib Luau, root scripts Luau, lib Perl, standalone Luau, Lune packaging, or white-box helper files remain",
		function()
			t.expect(findWithExt("z-nile/engine", ".luau", true)).toEqual({})
			t.expect(findWithExt("z-nile/lib", ".luau", false)).toEqual({})
			t.expect(findWithExt("scripts", ".luau", true)).toEqual({})
			t.expect(findWithExt("z-nile/lib", ".pl", false)).toEqual({})

			t.expect(fs.isFile(`{TOP}/z-nile/engine/board.html`)).toBe(false)
			t.expect(fs.isFile(`{TOP}/z-nile/templates/board.html`)).toBe(true)

			local retiredTop = {
				"z-nile/affected.luau",
				"z-nile/go-parity.luau",
				"z-nile/guard-bash.luau",
				"z-nile/local-limit.luau",
				"z-nile/reach-check.luau",
				"z-nile/record.luau",
				"z-nile/roots.luau",
				"z-nile/specs.luau",
				"z-nile/vacuous-exempt.luau",
				"z-nile/watch-check.luau",
				"z-nile/watch-trace.luau",
			}
			local strayTop: { string } = {}
			for _, rel in retiredTop do
				if fs.isFile(`{TOP}/{rel}`) then
					table.insert(strayTop, rel)
				end
			end
			t.expect(strayTop).toEqual({})

			local retiredGo = {
				"z-nile/go/cmd/znpack",
				"z-nile/go/cmd/zn/lune.sum",
				"z-nile/go/internal/payload",
				"z-nile/go/internal/lunepin",
			}
			local strayGo: { string } = {}
			for _, rel in retiredGo do
				if fs.isFile(`{TOP}/{rel}`) or fs.isDir(`{TOP}/{rel}`) then
					table.insert(strayGo, rel)
				end
			end
			t.expect(strayGo).toEqual({})

			local retiredHelpers = {
				"z-nile/tests/lib/modelspin.luau",
				`z-nile/tests/{"acceptance"}/{renamed.id("c0042")}/ondisk.luau`,
				`z-nile/tests/{"acceptance"}/{renamed.id("c0120")}/checkpaths.luau`,
			}
			local strayHelpers: { string } = {}
			for _, rel in retiredHelpers do
				if fs.isFile(`{TOP}/{rel}`) then
					table.insert(strayHelpers, rel)
				end
			end
			t.expect(strayHelpers).toEqual({})
		end
	)

	it(
		"nativeGoCommands lists all live zn commands sorted and duplicate-free and TestNativeGoCommands passes",
		function()
			local cmdsPath = `{TOP}/z-nile/go/cmd/zn/commands.go`
			t.assert(fs.isFile(cmdsPath), `missing {cmdsPath}`)
			local src = fs.readFile(cmdsPath)
			local required = {
				'"affected"',
				'"app"',
				'"approve"',
				'"audit"',
				'"board"',
				'"check"',
				'"commit"',
				'"dispatch"',
				'"doctor"',
				'"done"',
				'"find"',
				'"finish"',
				'"go-status"',
				'"guard-bash"',
				'"idea"',
				'"init"',
				'"install"',
				'"land"',
				'"lessons"',
				'"list"',
				'"live"',
				'"local-limit"',
				'"metrics"',
				'"new"',
				'"preflight"',
				'"reach-check"',
				'"ready"',
				'"reap"',
				'"release"',
				'"replace-file"',
				'"restack"',
				'"rework"',
				'"roots"',
				'"run"',
				'"salvage"',
				'"skills"',
				'"specs"',
				'"start"',
				'"status"',
				'"stop"',
				'"sync"',
				'"trace"',
				'"upgrade"',
				'"vacuous-exempt"',
				'"version"',
				'"watch-check"',
				'"watch-net"',
				'"watch-trace"',
				'"work"',
				'"worktree"',
				'"wrap"',
			}
			local missing: { string } = {}
			for _, tok in required do
				if not has(src, tok) then
					table.insert(missing, tok)
				end
			end
			t.expect(missing).toEqual({})
			t.expect(has(src, '"gate-queue"')).toBe(false)

			if fs.isDir(BASE) then
				fs.removeDir(BASE)
			end
			fs.writeDir(BASE)
			local godir = `{BASE}/go`
			local cp = process.exec("cp", { "-R", `{TOP}/z-nile/go`, godir })
			t.assert(cp.ok, `cp z-nile/go failed: {cp.stderr}`)
			local home = `{BASE}/home`
			fs.writeDir(home)
			local r = process.exec(
				"go",
				{ "test", "-v", "-count=1", "-run", "^TestNativeGoCommands$", "./cmd/zn" },
				{
					cwd = godir,
					env = {
						HOME = home,
						GOCACHE = `{BASE}/go-build`,
						GOPATH = `{BASE}/gopath`,
						GOTOOLCHAIN = "local",
						GOTELEMETRY = "off",
					},
				}
			)
			t.assert(r.ok, `TestNativeGoCommands failed ({r.code}):\n{r.stdout}\n{r.stderr}`)
			t.expect(has(r.stdout, "--- PASS: TestNativeGoCommands")).toBe(true)
		end
	)
end)
