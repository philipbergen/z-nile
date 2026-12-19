--!strict
-- c0569 AC2: arcade/architecture.md keeps PaidPlay and Receipts installed by every place, PaidPlay a leaf, and
-- documents that later Receipts.start calls add their granted and closed handlers to the registered sets while
-- keeping the one install.
local fs = require("@lune/fs")
local t = require("@tests/lib/t")

local function bullet(doc: string, start: string): string?
	local at = string.find(doc, "\n- " .. start, 1, true)
	if at == nil then
		return nil
	end
	local rest = string.sub(doc, at + 1)
	local stop = string.find(rest, "\n[-#]", 2)
	return if stop then string.sub(rest, 1, stop - 1) else rest
end

return t.spec("c0569 architecture documents multi-caller Receipts.start", function(it)
	it(
		"the Receipts bullet keeps every-place install and records handler registration on later calls",
		function()
			local doc = fs.readFile("architecture.md")
			local b = bullet(doc, "`src/server/Receipts.luau`:")
			t.expect(b ~= nil).toBe(true)
			local text = b :: string
			t.expect(string.find(text, "installed by **every place**", 1, true) ~= nil).toBe(true)
			t.expect(string.find(text, "each later call adds", 1, true) ~= nil).toBe(true)
			t.expect(string.find(text, "`granted` and `closed`", 1, true) ~= nil).toBe(true)
			t.expect(string.find(text, "returns `true`", 1, true) ~= nil).toBe(true)
			t.expect(string.find(text, "returns `false`", 1, true) ~= nil).toBe(true)
			t.expect(string.find(text, "c0569", 1, true) ~= nil).toBe(true)
		end
	)

	it("PaidPlay stays a leaf with no new deps edge", function()
		local doc = fs.readFile("architecture.md")
		local deps = string.match(doc, "```deps\n(.-)```") or ""
		t.expect((string.find(deps, "PaidPlay ->", 1, true))).toBe(nil)
		t.expect((string.find(deps, "Receipts ->", 1, true))).toBe(nil)
	end)
end)
