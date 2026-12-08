--!strict
-- Unit tests for pure z-nile/engine/spectrace.luau (c0441).
local spectrace = require("@znile/engine/spectrace")
local t = require("@tests/lib/t")

return t.spec("spectrace pure parsers and validators", function(it)
	it("parses colon-separated entries preserving empty segments for fail-closed rejection", function()
		t.expect(spectrace.parse("")).toEqual({})
		t.expect(spectrace.parse("/a/.cache/spec-trace/one")).toEqual({ "/a/.cache/spec-trace/one" })
		t.expect(spectrace.parse("/a/.cache/spec-trace/one:/b/.cache/spec-trace/two")).toEqual({
			"/a/.cache/spec-trace/one",
			"/b/.cache/spec-trace/two",
		})
		t.expect(spectrace.parse(":/a/.cache/spec-trace/one")).toEqual({ "", "/a/.cache/spec-trace/one" })
		t.expect(spectrace.parse("/a/.cache/spec-trace/one:")).toEqual({ "/a/.cache/spec-trace/one", "" })
		t.expect(spectrace.parse("/a::/b")).toEqual({ "/a", "", "/b" })
	end)

	it("validates physical .cache/spec-trace/<leaf> directories and rejects all unsafe paths", function()
		local good = "/tmp/repo/z-nile/.cache/spec-trace/1-abc_2.d"
		local ok, err = spectrace.validPath(good, good)
		t.expect(ok).toBe(true)
		t.expect(err).toBe(nil)

		local badCases: { { label: string, entry: string, phys: string? } } = {
			{ label = "empty", entry = "", phys = "" },
			{ label = "missing physical", entry = good, phys = nil },
			{ label = "symlink mismatch", entry = good, phys = "/tmp/other/.cache/spec-trace/1-abc_2.d" },
			{ label = "relative path", entry = ".cache/spec-trace/one", phys = ".cache/spec-trace/one" },
			{ label = "trailing slash", entry = good .. "/", phys = good .. "/" },
			{
				label = "wrong parent",
				entry = "/tmp/repo/.cache/spectrace-unit-wrong-parent/one",
				phys = "/tmp/repo/.cache/spectrace-unit-wrong-parent/one",
			},
			{
				label = "nested leaf",
				entry = "/tmp/repo/.cache/spec-trace/a/b",
				phys = "/tmp/repo/.cache/spec-trace/a/b",
			},
			{
				label = "dot leaf",
				entry = "/tmp/repo/.cache/spec-trace/.",
				phys = "/tmp/repo/.cache/spec-trace/.",
			},
			{
				label = "dotdot leaf",
				entry = "/tmp/repo/.cache/spec-trace/..",
				phys = "/tmp/repo/.cache/spec-trace/..",
			},
			{
				label = "space in leaf",
				entry = "/tmp/repo/.cache/spec-trace/a b",
				phys = "/tmp/repo/.cache/spec-trace/a b",
			},
		}
		for _, c in badCases do
			local rok, rerr = spectrace.validPath(c.entry, c.phys)
			t.expect(`{c.label}: ok={rok}`).toBe(`{c.label}: ok=false`)
			t.expect(rerr ~= nil and string.find(rerr, "ZN_SPEC_TRACE", 1, true) ~= nil).toBe(true)
		end
	end)

	it("validates command and usage trace names", function()
		t.expect(spectrace.validName("stamp")).toBe(true)
		t.expect(spectrace.validName("worktree-prune")).toBe(true)
		t.expect(spectrace.validName("usage")).toBe(true)
		t.expect(spectrace.validName("")).toBe(false)
		t.expect(spectrace.validName("../escape")).toBe(false)
		t.expect(spectrace.validName("BadCase")).toBe(false)
		t.expect(spectrace.validName("-flag")).toBe(false)
	end)
end)
