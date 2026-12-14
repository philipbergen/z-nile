--!strict
-- watchcmd.capture on a layer that touches several z-nile/engine/cmd/*.luau files (c0441 design F2, final review 001
-- F2): over the bound (more than half of the command modules, as a split or a sweep touches) a tooling spec's watch
-- file gains only the command modules the spec already watches or references, not every touched one; at or below it
-- (an ordinary two-command layer) the watch gains every touched source, zz-test's Capture union.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local REQ = "req" .. "uire"
local HEAD = {
	`local fs = {REQ}("@lune/fs")`,
	`local watchcmd = {REQ}("./z-nile/engine/watchcmd")`,
}
local TAIL = {
	'table.insert(sources, "z-nile/tests/tooling/probe.spec.luau")',
	'watchcmd.capture({ id = "c9999", dest = "z-nile/no-such-item/acceptance" }, sources)',
}
local function probe(body: { string }): string
	local all = table.clone(HEAD)
	table.move(body, 1, #body, #all + 1, all)
	table.move(TAIL, 1, #TAIL, #all + 1, all)
	return table.concat(all, "\n") .. "\n"
end
-- a two-command layer: done and land, of the fixture's many command modules
local PROBE_TWO =
	probe({ 'local sources = { "z-nile/engine/cmd/done.luau", "z-nile/engine/cmd/land.luau" }' })
-- a layer over the bound: every command module the fixture has
local PROBE_ALL = probe({
	"local sources = {}",
	'for _, name in fs.readDir("z-nile/engine/cmd") do',
	'\tif string.match(name, "%.luau$") then table.insert(sources, "z-nile/engine/cmd/" .. name) end',
	"end",
	"table.sort(sources)",
})

local SPEC = '--!strict\nlocal DONE = "z-nile/engine/cmd/done.luau"\nreturn DONE\n'

local function lines(text: string): { string }
	local out: { string } = {}
	for line in string.gmatch(text, "[^\n]+") do
		table.insert(out, line)
	end
	return out
end

return t.spec(
	"watchcmd.capture filters unrelated command modules only in a layer over the bound",
	function(it)
		it(
			"a two-command layer adds both touched modules; a layer over the bound adds only the referenced one",
			function()
				local f = trackerfix.new("c0441-capture-multi", {
					["z-nile/tests/tooling/probe.spec.luau"] = SPEC,
					["z-nile/tests/tooling/probe.watch.txt"] = "z-nile/lib/sh.luau\n",
					["capture-two.luau"] = PROBE_TWO,
					["capture-all.luau"] = PROBE_ALL,
				})
				t.expect(fs.isFile(`{f.main}/z-nile/engine/cmd/done.luau`)).toBe(true)
				t.expect(fs.isFile(`{f.main}/z-nile/engine/cmd/land.luau`)).toBe(true)
				local cmds = 0
				for _, name in fs.readDir(`{f.main}/z-nile/engine/cmd`) do
					if string.match(name, "%.luau$") then
						cmds += 1
					end
				end
				-- two of the fixture's command modules is at or below half of them: no filter
				t.expect(cmds >= 4).toBe(true)

				local two = fixture.exec(f.main, "lune", { "run", "capture-two.luau" })
				t.expect(two.ok).toBe(true)
				t.expect(lines(fs.readFile(`{f.main}/z-nile/tests/tooling/probe.watch.txt`))).toEqual({
					"z-nile/engine/cmd/done.luau",
					"z-nile/engine/cmd/land.luau",
					"z-nile/lib/sh.luau",
				})

				fs.writeFile(`{f.main}/z-nile/tests/tooling/probe.watch.txt`, "z-nile/lib/sh.luau\n")
				local all = fixture.exec(f.main, "lune", { "run", "capture-all.luau" })
				t.expect(all.ok).toBe(true)
				t.expect(lines(fs.readFile(`{f.main}/z-nile/tests/tooling/probe.watch.txt`))).toEqual({
					"z-nile/engine/cmd/done.luau",
					"z-nile/lib/sh.luau",
				})
			end
		)
	end
)
