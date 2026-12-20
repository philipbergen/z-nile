--!strict
-- Unit specs for Logic/Maps: helpers not covered directly by the acceptance specs.
local Maps = require("@logic/Maps")
local t = require("@tests/lib/t")

local function drawOf(seed: number): Maps.Draw
	local s = seed % 2147483646 + 1
	return function(n: number): number
		if type(n) ~= "number" or n < 1 or n ~= math.floor(n) then
			error(`draw: n must be a whole number of at least 1, got {n}`, 2)
		end
		s = (s * 48271) % 2147483647
		return s % n + 1
	end
end

return t.spec("Maps unit", function(it)
	it("TUNING is frozen with the design's values", function()
		t.expect(table.isfrozen(Maps.TUNING)).toBe(true)
		t.expect(Maps.TUNING.baseArea).toBe(400)
		t.expect(Maps.TUNING.areaPerPlayer).toBe(250)
		t.expect(Maps.TUNING.speedStart).toBe(4)
		t.expect(Maps.TUNING.speedStep).toBe(0.25)
		t.expect(Maps.TUNING.speedCap).toBe(7)
		t.expect(Maps.TUNING.goalBase).toBe(10)
		t.expect(Maps.TUNING.goalStep).toBe(2)
		t.expect(Maps.TUNING.startLength).toBe(4)
		t.expect(Maps.TUNING.clearAhead).toBe(3)
		t.expect(Maps.TUNING.wallMin).toBe(3)
		t.expect(Maps.TUNING.wallMaxFloor).toBe(4)
		t.expect(Maps.TUNING.middleReach).toBe(2)
		t.expect(Maps.TUNING.wallTries).toBe(100)
		t.expect(Maps.TUNING.grow).toBe(2)
	end)

	it("HEADINGS is N, E, S, W", function()
		t.expect(Maps.HEADINGS).toEqual({ "N", "E", "S", "W" })
	end)

	it("step returns unit vectors for every heading", function()
		t.expect(Maps.step("N")).toEqual({ x = 0, y = -1 })
		t.expect(Maps.step("E")).toEqual({ x = 1, y = 0 })
		t.expect(Maps.step("S")).toEqual({ x = 0, y = 1 })
		t.expect(Maps.step("W")).toEqual({ x = -1, y = 0 })
	end)

	it("turn rotates Left and Right around the compass", function()
		t.expect(Maps.turn("N", "Left")).toBe("W")
		t.expect(Maps.turn("W", "Left")).toBe("S")
		t.expect(Maps.turn("S", "Left")).toBe("E")
		t.expect(Maps.turn("E", "Left")).toBe("N")
		t.expect(Maps.turn("N", "Right")).toBe("E")
		t.expect(Maps.turn("E", "Right")).toBe("S")
		t.expect(Maps.turn("S", "Right")).toBe("W")
		t.expect(Maps.turn("W", "Right")).toBe("N")
	end)

	it("wallCount and wallMax follow the formulas", function()
		t.expect(Maps.wallCount(1)).toBe(0)
		t.expect(Maps.wallCount(2)).toBe(1)
		t.expect(Maps.wallCount(10)).toBe(9)
		t.expect(Maps.wallMax(9)).toBe(4)
		t.expect(Maps.wallMax(12)).toBe(4)
		t.expect(Maps.wallMax(15)).toBe(5)
		t.expect(Maps.wallMax(20)).toBe(6)
		t.expect(Maps.wallMax(79)).toBe(26)
	end)

	it("wallTiles lists every tile along H and V walls", function()
		t.expect(Maps.wallTiles({ x = 4, y = 5, dir = "H", length = 3 })).toEqual({
			{ x = 4, y = 5 },
			{ x = 5, y = 5 },
			{ x = 6, y = 5 },
		})
		t.expect(Maps.wallTiles({ x = 4, y = 5, dir = "V", length = 3 })).toEqual({
			{ x = 4, y = 5 },
			{ x = 4, y = 6 },
			{ x = 4, y = 7 },
		})
	end)

	it("spawnTiles lists the 4 body tiles head-first then the 3 tiles ahead", function()
		t.expect(Maps.spawnTiles({ x = 5, y = 10, heading = "E" })).toEqual({
			{ x = 5, y = 10 },
			{ x = 4, y = 10 },
			{ x = 3, y = 10 },
			{ x = 2, y = 10 },
			{ x = 6, y = 10 },
			{ x = 7, y = 10 },
			{ x = 8, y = 10 },
		})
		t.expect(Maps.spawnTiles({ x = 5, y = 5, heading = "N" })).toEqual({
			{ x = 5, y = 5 },
			{ x = 5, y = 6 },
			{ x = 5, y = 7 },
			{ x = 5, y = 8 },
			{ x = 5, y = 4 },
			{ x = 5, y = 3 },
			{ x = 5, y = 2 },
		})
	end)

	it("nearMiddle checks midpoint within 2 tiles of centre on both axes", function()
		-- side 20 => centre is 10.5
		t.expect(Maps.nearMiddle({ x = 9, y = 10, dir = "H", length = 3 }, 20)).toBe(true) -- mid (10, 10)
		t.expect(Maps.nearMiddle({ x = 10, y = 12, dir = "H", length = 3 }, 20)).toBe(true) -- mid (11, 12)
		t.expect(Maps.nearMiddle({ x = 2, y = 10, dir = "H", length = 3 }, 20)).toBe(false) -- mid (3, 10)
		t.expect(Maps.nearMiddle({ x = 10, y = 13, dir = "V", length = 3 }, 20)).toBe(false) -- mid (10, 14)
	end)

	it("rejects non-integer or < 1 inputs with errors naming the function", function()
		t.expect(function()
			Maps.side(0)
		end).toThrow("side")
		t.expect(function()
			Maps.side(1.5)
		end).toThrow("side")
		t.expect(function()
			Maps.speed(0)
		end).toThrow("speed")
		t.expect(function()
			Maps.goal(0)
		end).toThrow("goal")
		t.expect(function()
			Maps.wallCount(0)
		end).toThrow("wallCount")
		t.expect(function()
			Maps.spawns(20, 0)
		end).toThrow("spawns")
		t.expect(function()
			Maps.roll(0, 1, drawOf(1))
		end).toThrow("roll")
		t.expect(function()
			Maps.roll(1, 0, drawOf(1))
		end).toThrow("roll")
	end)
end)
