--!strict
-- c0870: every publish from the tracker CLI first refuses a tree from before a compaction (`refuseStale()`).
-- `cmd.remap` is the only exception: it is the way out of that state. A command added later that calls publish.commit
-- without refusing first fails here instead of publishing from a stale tree. (Overridden by R0025's c0070, which puts
-- every publish site behind `published(...)` for the board refresh, so the one-helper rule became a per-function one.)
local fs = require("@lune/fs")
local t = require("@tests/lib/t")

export type Mention = { fn: string, code: string, refused: boolean }

-- c0524 override: the engine is the Go zn (z-nile/engine is deleted), so the rule is read in its Go form. Each mention
-- of `PublishCommit` or `publish.Commit` outside `//` comments, with its top-level function (a line starting `func `,
-- a method's receiver skipped) and whether a `RefuseStale(` call comes before it in that function: a call, or an alias
-- such as `commit := stateutil.PublishCommit`, which would get past a call-only check. A `func` line that defines a
-- function of that name is the function's start, not a mention.
local function mentions(text: string): { Mention }
	local out: { Mention } = {}
	local current, refused = "(top level)", false
	for line in string.gmatch(text .. "\n", "([^\n]*)\n") do
		local name = string.match(line, "^func%s+([%w_]+)%(")
			or string.match(line, "^func%s+%b()%s*([%w_]+)%(")
		if name then
			current, refused = name, false
			continue
		end
		local code = string.gsub(line, "//.*$", "") -- comments do not count
		if string.find(code, "RefuseStale(", 1, true) then
			refused = true
		end
		if string.find(code, "PublishCommit", 1, true) or string.find(code, "publish.Commit", 1, true) then
			table.insert(out, { fn = current, code = code, refused = refused })
		end
	end
	return out
end

-- c0524 override: the functions that are the publish itself, not callers of it: stateutil's PublishCommit (around
-- publish.Commit) and deliveryutil's wrapper of it
local DEFINERS: { [string]: boolean } = {
	["go/internal/cmd/stateutil/publish.go:PublishCommit"] = true,
	["go/internal/cmd/deliveryutil/origin.go:PublishCommit"] = true,
}

local function called(code: string): boolean
	return string.find(code, "PublishCommit(", 1, true) ~= nil
		or string.find(code, "publish.Commit(", 1, true) ~= nil
end

return t.spec("c0870 every publish checks for a stale tree", function(it)
	it("engine refuses a stale tree right before every publish.commit but remap's", function()
		-- c0441 override: main.luau split into engine/cmd/*.luau and shared modules; scan all of engine/
		-- c0524 override: the engine is z-nile/go: every non-test Go file, remap's package the one exception
		local files: { string } = {}
		local function walk(dir: string)
			for _, name in fs.readDir(dir) do
				local p = `{dir}/{name}`
				if fs.isDir(p) then
					walk(p)
				elseif string.match(name, "%.go$") and not string.match(name, "_test%.go$") then
					table.insert(files, p)
				end
			end
		end
		walk("go")
		table.sort(files)
		local total, others = 0, 0
		for _, file in files do
			for _, m in mentions(fs.readFile(file)) do
				total += 1
				t.expect(called(m.code)).toBe(true) -- a call, never an alias
				if
					string.sub(file, 1, #"go/internal/cmd/remap/") ~= "go/internal/cmd/remap/"
					and not DEFINERS[`{file}:{m.fn}`]
				then
					others += 1
					t.expect(`{file}:{m.fn} refuses first: {m.refused}`)
						.toBe(`{file}:{m.fn} refuses first: true`)
				end
			end
		end
		t.expect(total > 0).toBe(true)
		t.expect(others > 0).toBe(true)
	end)

	it("the finder sees a call or an alias in any other function, and ignores comments", function()
		-- c0524 override: the sample is Go, the engine's language
		local sample = "func fresh(a string) {\n\tstateutil.RefuseStale(ctx, root, env, true)\n\t// why\n\n\t_, _ = stateutil.PublishCommit(ctx, e, a)\n}\n"
			.. "func (c *cmd) ready(p string) {\n\tx := 1\n\t_, err := publish.Commit(ctx, root, p)\n\tRefuseStale(ctx, root, env, true)\n}\n"
			.. "func stop() {\n\t// PublishCommit( is not called here\n}\n"
			.. "func sneaky() {\n\tcommit := stateutil.PublishCommit\n}\n"
		local got = mentions(sample)
		t.expect(#got).toBe(3)
		t.expect({ got[1].fn, got[2].fn, got[3].fn }).toEqual({ "fresh", "ready", "sneaky" })
		t.expect({ got[1].refused, got[2].refused, got[3].refused }).toEqual({ true, false, false })
		t.expect(called(got[3].code)).toBe(false)
	end)
end)
