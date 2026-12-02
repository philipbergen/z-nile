--!strict
-- Pure unit tests for z-nile/engine/treehash and stack.doneNeedsBase (c0488).
-- Acceptance behavior through `./zn done` lives in tests/acceptance/c0488/.
local projects = require("@znile/engine/projects")
local stack = require("@znile/engine/stack")
local t = require("@tests/lib/t")
local treehash = require("@znile/engine/treehash")

local function makeReg(): projects.Registry
	return {
		projects = {
			{ name = "pickman", root = "pickman/.tracker", home = "pickman" },
			{ name = "z-nile", root = "z-nile/.tracker", home = "z-nile" },
			{ name = "arcade", root = "arcade/.tracker", home = "arcade" },
			{ name = "portal", root = "portal/.tracker", home = "portal" },
			{ name = "snake", root = "snake/.tracker", home = "snake" },
		},
		retired = { "tracker" },
	}
end

local function hasStr(list: { string }, want: string): boolean
	for _, s in list do
		if s == want then
			return true
		end
	end
	return false
end

return t.spec("treehash pure surface helpers and doneNeedsBase", function(it)
	it("parseTree parses NUL and newline records and fails closed on empty or malformed input", function()
		local a = "100644 blob " .. string.rep("a", 40) .. "\tpickman/src/A.luau"
		local b = "040000 tree " .. string.rep("b", 40) .. "\tpickman/src"
		local parsedNul = treehash.parseTree(a .. "\0" .. b .. "\0")
		t.expect(parsedNul ~= nil and #(parsedNul :: { treehash.Entry }) == 2).toBe(true)
		local parsedNl = treehash.parseTree(a .. "\n" .. b .. "\n")
		t.expect(parsedNl ~= nil and #(parsedNl :: { treehash.Entry }) == 2).toBe(true)
		-- Fail closed on empty or malformed records
		t.expect(treehash.parseTree("")).toBe(nil)
		t.expect(treehash.parseTree(a .. "\0malformed-truncated-line\0")).toBe(nil)
		t.expect(treehash.parseTree(a .. "\nnot a valid ls-tree record\n")).toBe(nil)
	end)

	it(
		"isTrackerEntry skips only regular tracker metadata and keeps docs, compaction, configs, and symlinks",
		function()
			local roots = projects.roots(makeReg())
			local sha = string.rep("a", 40)
			local function entry(mode: string, kind: string, name: string): treehash.Entry
				return { mode = mode, kind = kind, sha = sha, name = name }
			end
			t.expect(treehash.isTrackerEntry(entry("100644", "blob", "z-nile/next"), roots)).toBe(true)
			t.expect(treehash.isTrackerEntry(entry("100644", "blob", "z-nile/watch-passed"), roots))
				.toBe(true)
			t.expect(treehash.isTrackerEntry(entry("040000", "tree", "pickman/.tracker/issues"), roots))
				.toBe(true)
			t.expect(treehash.isTrackerEntry(entry("040000", "tree", "pickman/.tracker/rafts"), roots))
				.toBe(true)
			t.expect(
				treehash.isTrackerEntry(entry("100644", "blob", "pickman/.tracker/tributaries.toml"), roots)
			)
				.toBe(true)
			t.expect(
				treehash.isTrackerEntry(entry("100644", "blob", "z-nile/.tracker/model-consent.md"), roots)
			)
				.toBe(true)
			-- Fail closed on docs, compaction.txt, configs, symlinks, submodules
			t.expect(
				treehash.isTrackerEntry(entry("100644", "blob", "pickman/.tracker/architecture.md"), roots)
			)
				.toBe(false)
			t.expect(
				treehash.isTrackerEntry(entry("100644", "blob", "pickman/.tracker/game-design.md"), roots)
			)
				.toBe(false)
			t.expect(treehash.isTrackerEntry(entry("100644", "blob", "z-nile/compaction.txt"), roots))
				.toBe(false)
			t.expect(
				treehash.isTrackerEntry(entry("100644", "blob", "pickman/.tracker/.gitattributes"), roots)
			)
				.toBe(false)
			t.expect(treehash.isTrackerEntry(entry("120000", "blob", "z-nile/next"), roots)).toBe(false)
			t.expect(
				treehash.isTrackerEntry(entry("120000", "blob", "pickman/.tracker/tributaries.toml"), roots)
			)
				.toBe(false)
			t.expect(treehash.isTrackerEntry(entry("160000", "commit", "pickman/.tracker/issues"), roots))
				.toBe(false)
		end
	)

	it("touchesUnowned detects root files outside registered non-root project homes", function()
		local reg = makeReg()
		t.expect(treehash.touchesUnowned({ "pickman/src/A.luau", "arcade/src/B.luau" }, reg)).toBe(false)
		t.expect(treehash.touchesUnowned({ "pickman/src/A.luau", "AGENTS.md" }, reg)).toBe(true)
		t.expect(treehash.touchesUnowned({ ".models.toml" }, reg)).toBe(true)
		t.expect(treehash.touchesUnowned({ ".github/workflows/ci.yml" }, reg)).toBe(true)
	end)

	it(
		"blastPaths scopes games, arcade downstreams, z-nile, unknown projects, ALL, and home == '.'",
		function()
			local reg = makeReg()
			local snake = treehash.blastPaths("snake", reg)
			t.expect(hasStr(snake, "snake/")).toBe(true)
			t.expect(hasStr(snake, "arcade/")).toBe(true)
			t.expect(hasStr(snake, "z-nile/")).toBe(true)
			t.expect(hasStr(snake, "pickman/tests/meta/architecture.spec.luau")).toBe(true)
			t.expect(hasStr(snake, "pickman/")).toBe(false)
			t.expect(hasStr(snake, ".")).toBe(false)

			local arcade = treehash.blastPaths("arcade", reg)
			t.expect(hasStr(arcade, "pickman/")).toBe(true)
			t.expect(hasStr(arcade, "portal/")).toBe(true)
			t.expect(hasStr(arcade, "snake/")).toBe(true)

			t.expect(hasStr(treehash.blastPaths("z-nile", reg), ".")).toBe(true)
			t.expect(hasStr(treehash.blastPaths("unknown-proj", reg), ".")).toBe(true)
			t.expect(hasStr(treehash.blastPaths("pickman", reg, "ALL"), ".")).toBe(true)

			local legacyReg: projects.Registry = {
				projects = { { name = "legacy", root = "tracker", home = "." } },
				retired = {},
			}
			t.expect(hasStr(treehash.blastPaths("legacy", legacyReg), ".")).toBe(true)
		end
	)

	it("digest is NUL-delimited injective and blastRadius fails closed on errors", function()
		local reg = makeReg()
		local roots = projects.roots(reg)
		local sha = string.rep("c", 40)
		t.expect(treehash.digest({}, roots)).toBe(nil)
		local d1 = treehash.digest({
			{ mode = "100644", kind = "blob", sha = sha, name = "a\nb" },
		}, roots)
		local d2 = treehash.digest({
			{ mode = "100644", kind = "blob", sha = sha, name = "a" },
			{ mode = "100644", kind = "blob", sha = sha, name = "b" },
		}, roots)
		t.expect(d1 ~= nil and d2 ~= nil and d1 ~= d2).toBe(true)
		t.expect(treehash.blastRadius("", "pickman", reg, nil, function()
			return true, ""
		end)).toBe(nil)
		t.expect(treehash.blastRadius("deadbeef", "pickman", reg, nil, function()
			return false, ""
		end)).toBe(nil)
		t.expect(treehash.blastRadius("deadbeef", "pickman", reg, nil, function()
			return true, "100644 blob " .. sha .. "\ta\0corrupt-line\0"
		end)).toBe(nil)
	end)

	it("stack.doneNeedsBase fails closed on nil surface when main moved", function()
		t.expect(stack.doneNeedsBase("aaa", "aaa", "s1", "s1")).toBe(false)
		t.expect(stack.doneNeedsBase("aaa", "bbb", "s1", "s1")).toBe(false)
		t.expect(stack.doneNeedsBase("aaa", "bbb", "s1", "s2")).toBe(true)
		t.expect(stack.doneNeedsBase("aaa", "bbb", nil, "s1")).toBe(true)
		t.expect(stack.doneNeedsBase("aaa", "bbb", "s1", nil)).toBe(true)
		t.expect(stack.doneNeedsBase("aaa", "bbb", nil, nil)).toBe(true)
	end)
end)
