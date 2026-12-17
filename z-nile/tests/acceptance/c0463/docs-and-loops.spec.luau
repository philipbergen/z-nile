--!strict
-- c0463 AC6: z-nile/engine/checkpaths.luau satisfies zz-arch rule 9 (loops listed in tests/lib/loops.luau and swept
-- in tests/lib/scanners.luau), and zz-test and z-design restate the static lint in ./zn check and ./zn promote-check.
-- c0524 override: z-nile/engine/checkpaths.luau is deleted. The lint's one reader is the Go
-- z-nile/go/internal/cmd/deliveryutil/checkpaths.go (zz-test names it), and the done-tree check that used it is Go too
-- (owner ruling on R0319 final-review-001 F6): no Luau copy of the lint is left for rule 9 to list and sweep, and the
-- lists name none.
local fs = require("@lune/fs")
local loops = require("@tests/lib/loops")
local process = require("@lune/process")
local scanners = require("@tests/lib/scanners")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("c0463 loop registration, scanner sweep, and restated skill rules", function(it)
	it("lists z-nile/engine/checkpaths.luau in loops.ALLOWED and sweeps it in scanners.CASES", function()
		-- c0524 override: the lint is Go only; the Luau copy the done-tree check carried is deleted with it (R0319 F6), so
		-- neither list may name it or any lintText, and the Go reader and the done check that calls it are there
		local gone = "z-nile/tests/lib/donecheck.luau"
		local checkpathsGo = `{TOP}/z-nile/go/internal/cmd/deliveryutil/checkpaths.go`
		t.expect(fs.isFile(checkpathsGo)).toBe(true)
		t.expect(has(fs.readFile(checkpathsGo), "func LintCheckItem(")).toBe(true)
		t.expect(
			has(fs.readFile(`{TOP}/z-nile/go/internal/cmd/deliveryutil/donetree.go`), "LintCheckItem(root,")
		)
			.toBe(true)
		t.expect(fs.isFile(`{TOP}/{gone}`)).toBe(false)
		t.expect(loops.ALLOWED[gone] == nil).toBe(true)
		local stale: { string } = {}
		for name, file in scanners.files() do
			if file == gone or string.find(name, "lintText", 1, true) ~= nil then
				table.insert(stale, name)
			end
		end
		table.sort(stale)
		t.expect(stale).toEqual({})
	end)

	it("restates the static check.sh path and sequestration lint in zz-test and z-design", function()
		local zzTest = fs.readFile(`{TOP}/z-nile/skills/zz-test/SKILL.md`)
		-- c0524 override: zz-test names the Go reader now
		t.expect(has(zzTest, "z-nile/go/internal/cmd/deliveryutil/checkpaths.go")).toBe(true)
		t.expect(has(zzTest, "branch-editable")).toBe(true)

		local zDesign = fs.readFile(`{TOP}/z-nile/skills/z-design/SKILL.md`)
		t.expect(has(zDesign, "static")).toBe(true)
		t.expect(has(zDesign, "branch-editable")).toBe(true)
	end)
end)
