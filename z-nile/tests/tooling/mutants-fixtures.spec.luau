--!strict
-- c0460: engine.copy strips Mutants: mutants.md from the copied issue template while the checkout's own template keeps it.
local engine = require("@tests/lib/engine")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local here = (string.gsub(process.exec("pwd", { "-P" }).stdout, "%s+$", ""))
local top = engine.TOP

return t.spec("engine.copy strips Mutants: mutants.md (c0460)", function(it)
	it("the copied template has no Mutants: line, and the checkout's template has it", function()
		local shipped = fs.readFile(`{top}/z-nile/templates/issue/doc.md`)
		t.expect(string.find(shipped, "\nMutants: mutants.md\n", 1, true) ~= nil).toBe(true)

		local dir = `{here}/.cache/c0460-mutants-fixtures`
		if fs.isDir(dir) then
			fs.removeDir(dir)
		end
		fs.writeDir(dir)
		engine.copy(top, dir)
		local copied = fs.readFile(`{dir}/z-nile/templates/issue/doc.md`)
		t.expect((string.find(copied, "Mutants:", 1, true))).toBe(nil)
		fs.removeDir(dir)
	end)
end)
