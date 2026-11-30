--!strict
-- Mystery unit specs: right-to-left crossing length and value wrap.
local Mystery = require("@logic/Mystery")
local t = require("@tests/lib/t")

return t.spec("Mystery unit", function(it)
	it("crosses from right to left in the same number of ticks as left to right", function()
		local m = Mystery.new(Mystery.CLASSIC)
		for _ = 1, Mystery.CLASSIC.every do
			Mystery.tick(m, 10)
		end
		t.expect(m.dir).toBe(1)
		local ticksLR = 0
		local left = false
		for _ = 1, 1000 do
			ticksLR += 1
			if Mystery.tick(m, 10) == "leave" then
				left = true
				break
			end
		end
		t.expect(left).toBe(true)
		local c = Mystery.CLASSIC
		t.expect(ticksLR).toBe((c.fieldWidth + c.width) // c.speed)
		for _ = 1, Mystery.CLASSIC.every do
			Mystery.tick(m, 10)
		end
		t.expect(m.dir).toBe(-1)
		local ticksRL = 0
		left = false
		for _ = 1, 1000 do
			ticksRL += 1
			if Mystery.tick(m, 10) == "leave" then
				left = true
				break
			end
		end
		t.expect(left).toBe(true)
		t.expect(ticksRL).toBe(ticksLR)
	end)
end)
