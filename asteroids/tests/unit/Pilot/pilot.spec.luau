--!strict
-- Unit edge cases for Pilot beyond the acceptance specs.
local Pilot = require("@logic/Pilot")
local t = require("@tests/lib/t")

local C: Pilot.Config = {
	field = { width = 1024, height = 768 },
	ship = { radius = 12, turnRate = 3, thrust = 0.1, drag = 0.01, maxSpeed = 6, startHeading = 64 },
	lives = 3,
	extraLifeEvery = 10000,
	shotLimit = 4,
	shotSpeed = 8,
	shotLife = 60,
	hyperspaceTicks = 30,
	hyperspaceOdds = 6,
	respawnTicks = 120,
	protectTicks = 120,
}

local function noop(_e: Pilot.Event) end
local function one(_n: number): number
	return 1
end

return t.spec("Pilot unit", function(it)
	it("keeps two pilot tables stepped by the same functions independent", function()
		local p1 = Pilot.new(C, 256, 384)
		local p2 = Pilot.new(C, 768, 384)
		Pilot.award(p1, C, 10000, noop)
		Pilot.control(p1, C, Pilot.controls({ turn = 1, fire = true }), one, noop)
		t.expect(p1.score).toBe(10000)
		t.expect(p1.lives).toBe(4)
		t.expect(#p1.shots).toBe(1)
		t.expect(p2.score).toBe(0)
		t.expect(p2.lives).toBe(3)
		t.expect(#p2.shots).toBe(0)
		t.expect(p2.ship.x).toBe(768)
		t.expect(p2.ship.heading).toBe(64)
	end)

	it("returns true from lose only on the last life", function()
		local p = Pilot.new(C, 512, 384)
		local events: { Pilot.Event } = {}
		local function emit(e: Pilot.Event)
			table.insert(events, e)
		end
		t.expect(Pilot.lose(p, C, "rock", emit)).toBe(false)
		t.expect(p.lives).toBe(2)
		t.expect(Pilot.lose(p, C, "saucer", emit)).toBe(false)
		t.expect(p.lives).toBe(1)
		t.expect(Pilot.lose(p, C, "saucershot", emit)).toBe(true)
		t.expect(p.lives).toBe(0)
		t.expect(#events).toBe(3)
	end)

	it("ignores extra keys and non-exact values in controls", function()
		local c = Pilot.controls({ turn = 1, thrust = true, fire = "yes", hyperspace = 1, extra = 99 })
		t.expect(c.turn).toBe(1)
		t.expect(c.thrust).toBe(true)
		t.expect(c.fire).toBe(false)
		t.expect(c.hyperspace).toBe(false)
		local empty = Pilot.controls("not a table")
		t.expect(empty.turn).toBe(0)
		t.expect(empty.thrust).toBe(false)
		t.expect(empty.fire).toBe(false)
		t.expect(empty.hyperspace).toBe(false)
	end)

	it("returns the configured home or falls back to the field centre", function()
		local pDefault = Pilot.new(C, 512, 384)
		local dx, dy = Pilot.home(pDefault, C)
		t.expect(dx).toBe(512)
		t.expect(dy).toBe(384)

		local pCustom = Pilot.new(C, 256, 384)
		pCustom.home = { x = 256, y = 384 }
		local hx, hy = Pilot.home(pCustom, C)
		t.expect(hx).toBe(256)
		t.expect(hy).toBe(384)
	end)

	it("loses and respawns at the pilot home when set", function()
		local p = Pilot.new(C, 256, 384)
		p.home = { x = 256, y = 384 }
		p.ship.x, p.ship.y = 600, 100
		local events: { Pilot.Event } = {}
		local function emit(e: Pilot.Event)
			table.insert(events, e)
		end
		t.expect(Pilot.lose(p, C, "rock", emit)).toBe(false)
		t.expect(p.ship.x).toBe(256)
		t.expect(p.ship.y).toBe(384)
		t.expect(events[1].x).toBe(600)
		t.expect(events[1].y).toBe(100)
		p.timer = 1
		Pilot.clock(p, C, one, function()
			return true
		end, emit)
		t.expect(p.shipState).toBe("alive")
		t.expect(p.ship.x).toBe(256)
		t.expect(p.ship.y).toBe(384)
		t.expect(p.protect).toBe(C.protectTicks)
	end)
end)
