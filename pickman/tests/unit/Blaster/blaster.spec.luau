--!strict
-- Blaster extras the acceptance specs don't pin.
local Blaster = require("@logic/Blaster")
local t = require("@tests/lib/t")

return t.spec("Blaster extras", function(it)
	it("rejects missing or non-function draw", function()
		t.expect(function()
			(Blaster.new :: any)(nil)
		end).toThrow()
		t.expect(function()
			(Blaster.new :: any)(1)
		end).toThrow()
	end)

	it("drops iff draw(100) is at most DROP_PERCENT, rolling even when full", function()
		local asked: { number } = {}
		local roll = 50
		local b = Blaster.new(function(n: number): number
			table.insert(asked, n)
			return roll
		end)
		t.expect(Blaster.drop(b)).toBe(true)
		t.expect(b.shots).toBe(1)
		roll = 51
		t.expect(Blaster.drop(b)).toBe(false)
		t.expect(b.shots).toBe(1)
		roll = 1
		t.expect(Blaster.drop(b)).toBe(true)
		t.expect(Blaster.drop(b)).toBe(true)
		t.expect(b.shots).toBe(Blaster.MAX_SHOTS)
		t.expect(Blaster.drop(b)).toBe(false)
		t.expect(b.shots).toBe(Blaster.MAX_SHOTS)
		t.expect(asked).toEqual({ 100, 100, 100, 100, 100 })
	end)

	it("the intents table is frozen", function()
		t.expect(function()
			(Blaster.INTENTS :: any).N = "x"
		end).toThrow()
	end)
end)
