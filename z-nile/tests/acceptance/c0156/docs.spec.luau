--!strict
-- c0156 AC4: the documents that restate the pin rule say what it is now. The testing skill lists `pin` among the shared
-- test libraries; the narrowing lesson sends a pin that tolerates formatting to `pin.digest`, says c0103's gap is
-- closed, and no longer calls c0103's normalisation a model or a gap. The needles are the Design's sentences.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("c0156 the documents name the shared pin rule", function(it)
	it("the testing skill lists pin among the shared libraries, with what it does", function()
		local s = fs.readFile(`{TOP}/z-nile/skills/zz-test/SKILL.md`)
		t.expect(
			has(
				s,
				"The assertions (`z-nile/tests/lib/t`), `renamed` and `pin` (the whole-file pin rule: `pin.digest` keeps every line break, `pin.joined` and `pin.without` build the comment-join and deleted-assertion mutants) are shared too (`pickman/tests/lib/` re-exports them)"
			)
		).toBe(true)
		t.expect(has(s, "The assertions (`z-nile/tests/lib/t`) and `renamed` are shared too")).toBe(false)
	end)

	it("the narrowing lesson points to pin.digest and says both pins are fixed", function()
		-- c0456 override: zz-test/narrowing-pins-the-whole-file graduated into zz-test/SKILL.md ## Spec layout
		t.expect(fs.isFile(`{TOP}/z-nile/skills/zz-test/lessons/narrowing-pins-the-whole-file.md`))
			.toBe(false)
		local ledger = fs.readFile(`{TOP}/z-nile/skills/graduated.tsv`)
		local row = string.match(ledger, "[^\n]*zz%-test/narrowing%-pins%-the%-whole%-file[^\n]*") or ""
		t.expect(string.find(row, "graduated: z-nile/skills/zz-test/SKILL.md ## Spec layout", 1, true) ~= nil)
			.toBe(true)
		local s = fs.readFile(`{TOP}/z-nile/skills/zz-test/SKILL.md`)
		t.expect(has(s, "**Pin narrowed promoted specs whole.**")).toBe(true)
		t.expect(has(s, "`pin.digest` and `pin.normalise` from `@tests/lib/pin` which keep every line break"))
			.toBe(true)
	end)
end)
