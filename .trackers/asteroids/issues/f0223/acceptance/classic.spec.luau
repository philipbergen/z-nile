--!strict
-- f0223 AC1: Classic.revive restores a finished solo run with config.lives (3) new lives, increments revives,
-- preserves score, nextExtra, wave, and the field, clears shots, leaves the ship dead at the centre with timer 0
-- so Pilot.clock respawns it protected once clear, and leaves Classic.GameOver event fields unchanged.
local Classic = require("@logic/Classic")
local t = require("@tests/lib/t")

local function copy(v: any): any
	if type(v) ~= "table" then
		return v
	end
	local out = {}
	for k, x in v do
		out[k] = copy(x)
	end
	return out
end

local function clearField(g: Classic.Game)
	g.rocks = {}
	g.saucer = nil
	g.saucerShots = {}
	g.waveTimer = 100
end

local function finishRun(g: Classic.Game): { Classic.Event }
	-- put one small rock right on the ship with 1 life left, then step once
	g.lives = 1
	g.protect = 0
	g.shipState = "alive"
	g.saucer = nil
	g.saucerShots = {}
	g.rocks = {
		{ id = 999, size = "small", x = g.ship.x, y = g.ship.y, vx = 0, vy = 0 },
	}
	return Classic.step(g)
end

return t.spec("f0223 classic revive", function(it)
	it("initializes revives to 0 on a new solo run", function()
		local g = Classic.new(42)
		t.expect(g.revives).toBe(0)
	end)

	it("refuses Classic.revive while playing and changes nothing", function()
		local g = Classic.new(42)
		local before = copy(g)
		t.expect(Classic.revive(g)).toBe(false)
		t.expect(copy(g)).toEqual(before)
	end)

	it("leaves Classic.GameOver event fields unchanged on the last life", function()
		local g = Classic.new(42)
		local events = finishRun(g)
		local over: Classic.Event? = nil
		for _, e in events do
			if e.kind == "GameOver" then
				over = e
			end
		end
		t.expect(over ~= nil).toBe(true)
		t.expect(g.phase).toBe("gameover")
		local keys = {}
		for k in over :: any do
			if k ~= "kind" then
				table.insert(keys, k)
			end
		end
		t.expect(table.concat(keys, ",")).toBe("")
	end)

	it("revives a finished solo run preserving score, nextExtra, wave, and field", function()
		local g = Classic.new(42)
		g.score = 12350
		g.nextExtra = 20000
		g.wave = 4
		g.saucerElapsed = 123
		g.waveTimer = 55
		g.shots = { { x = 20, y = 20, vx = 2, vy = 0, life = 30 } }
		local _ = finishRun(g)
		g.saucerShots = { { x = 10, y = 10, vx = 1, vy = 0, life = 20 } }
		t.expect(g.phase).toBe("gameover")
		local rocksBefore = copy(g.rocks)
		local rngBefore = g.rng
		local nextIdBefore = g.nextId
		local scoreBefore = g.score
		local saucerElapsedBefore = g.saucerElapsed
		local waveTimerBefore = g.waveTimer

		t.expect(Classic.revive(g)).toBe(true)
		t.expect(g.phase).toBe("playing")
		t.expect(g.lives).toBe(g.config.lives)
		t.expect(g.revives).toBe(1)
		t.expect(g.shipState).toBe("dead")
		t.expect(g.timer).toBe(0)
		t.expect(g.protect).toBe(0)
		t.expect(#g.shots).toBe(0)
		t.expect(g.score).toBe(scoreBefore)
		t.expect(g.nextExtra).toBe(20000)
		t.expect(g.wave).toBe(4)
		t.expect(g.saucerElapsed).toBe(saucerElapsedBefore)
		t.expect(g.waveTimer).toBe(waveTimerBefore)
		t.expect(#g.saucerShots).toBe(1)
		t.expect(copy(g.rocks)).toEqual(rocksBefore)
		t.expect(g.rng).toBe(rngBefore)
		t.expect(g.nextId).toBe(nextIdBefore)

		-- a second revive while playing is refused
		t.expect(Classic.revive(g)).toBe(false)
		t.expect(g.revives).toBe(1)
	end)

	it("respawns the revived ship protected once the centre is clear", function()
		local g = Classic.new(7)
		finishRun(g)
		t.expect(Classic.revive(g)).toBe(true)
		local cx, cy = g.config.field.width / 2, g.config.field.height / 2

		-- blocked centre: ship waits
		g.rocks = { { id = 50, size = "large", x = cx, y = cy, vx = 0, vy = 0 } }
		local blocked = Classic.step(g)
		t.expect(#blocked).toBe(0)
		t.expect(g.shipState).toBe("dead")

		-- clear centre: ship respawns protected for protectTicks (120)
		clearField(g)
		local events = Classic.step(g)
		local respawn: Classic.Event? = nil
		for _, e in events do
			if e.kind == "Respawn" then
				respawn = e
			end
		end
		t.expect(respawn ~= nil).toBe(true)
		t.expect((respawn :: Classic.Event).lives).toBe(3)
		t.expect(g.shipState).toBe("alive")
		t.expect(g.ship.x).toBe(cx)
		t.expect(g.ship.y).toBe(cy)
		t.expect(g.protect).toBe(g.config.protectTicks)
	end)

	it("counts multiple revives across consecutive losses", function()
		local g = Classic.new(9)
		finishRun(g)
		t.expect(Classic.revive(g)).toBe(true)
		t.expect(g.revives).toBe(1)
		finishRun(g)
		t.expect(Classic.revive(g)).toBe(true)
		t.expect(g.revives).toBe(2)
	end)
end)
