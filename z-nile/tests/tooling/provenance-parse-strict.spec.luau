--!strict
-- R0099 final-review-001 F3: provenance.parse must reject records missing their final newline even when a trailing
-- character follows `|`, and must reject `\r` anywhere in the record (including inside `detail`).
local provenance = require("@znile/engine/provenance")
local t = require("@tests/lib/t")

local function oneRow(detail: string): string
	local text, err = provenance.record(nil, "c0010", "ranked", "human:Ann", detail, "2026-10-20 12:00")
	if not text then
		error(`record failed: {err}`)
	end
	return text
end

return t.spec("provenance.parse strict newline and CR checks", function(it)
	it("accepts a rendered record and roundtrips it", function()
		local text = oneRow("rank=1")
		local rows, why = provenance.parse(text)
		t.expect(why).toBe(nil)
		t.expect(rows ~= nil and #rows == 1).toBe(true)
		t.expect(provenance.render("c0010", rows :: { provenance.Row })).toBe(text)
		t.expect(#provenance.problems(".trackers/pickman/issues/c0010/provenance.md", text)).toBe(0)
	end)

	it("rejects missing final newline with trailing space, character, CR, or empty text", function()
		local valid = oneRow("rank=1")
		local bare = string.sub(valid, 1, -2) -- drop final "\n"
		for _, bad in { "", bare, bare .. " ", bare .. "X", bare .. "\r" } do
			local rows, why = provenance.parse(bad)
			t.expect(rows).toBe(nil)
			t.expect(string.find(why or "", "newline", 1, true) ~= nil).toBe(true)
			t.expect(#provenance.problems(".trackers/pickman/issues/c0010/provenance.md", bad)).toBe(1)
			t.expect(provenance.publishProblem(nil, bad, "c0010", provenance.PUBLISHED) ~= nil).toBe(true)
		end
	end)

	it("rejects carriage returns inside detail or CRLF line endings", function()
		local valid = oneRow("aXb")
		local crDetail = (string.gsub(valid, "aXb", "a\rb"))
		local crlf = (string.gsub(valid, "\n", "\r\n"))
		for _, bad in { crDetail, crlf } do
			local rows, why = provenance.parse(bad)
			t.expect(rows).toBe(nil)
			t.expect(string.find(why or "", "carriage return", 1, true) ~= nil).toBe(true)
			t.expect(#provenance.problems(".trackers/pickman/issues/c0010/provenance.md", bad)).toBe(1)
			t.expect(provenance.publishProblem(nil, bad, "c0010", provenance.PUBLISHED) ~= nil).toBe(true)
		end
	end)
end)
