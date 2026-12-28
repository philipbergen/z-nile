--!strict
-- Unit edge cases for Classic beyond the acceptance specs.
local Classic = require("@logic/Classic")
local t = require("@tests/lib/t")

return t.spec("Classic unit", function(it)
	it("ignores extra keys on the input table", function()
		local g = Classic.new(42)
		local extra: any = { turn = -1, thrust = false, fire = false, hyperspace = false, cheat = true }
		local before = g.ship.heading
		Classic.step(g, extra)
		t.expect(g.ship.heading).toBe((before - 3) % 256)
		t.expect(#g.shots).toBe(0)
		t.expect(g.shipState).toBe("alive")
	end)

	it("treats a seed of -0 the same as 0", function()
		local a = Classic.new(-0)
		local b = Classic.new(0)
		t.expect(a.rng).toBe(b.rng)
		t.expect(#a.rocks).toBe(#b.rocks)
		for i = 1, #a.rocks do
			t.expect(a.rocks[i].x).toBe(b.rocks[i].x)
			t.expect(a.rocks[i].y).toBe(b.rocks[i].y)
			t.expect(a.rocks[i].vx).toBe(b.rocks[i].vx)
			t.expect(a.rocks[i].vy).toBe(b.rocks[i].vy)
		end
	end)

	it("caps rockCount at maxRocks", function()
		t.expect(Classic.rockCount(Classic.CONFIG, 1)).toBe(4)
		t.expect(Classic.rockCount(Classic.CONFIG, 2)).toBe(6)
		t.expect(Classic.rockCount(Classic.CONFIG, 5)).toBe(11)
		t.expect(Classic.rockCount(Classic.CONFIG, 99)).toBe(11)
	end)

	it("spawns a wave with no ships and with two ships", function()
		local g = Classic.new(7)
		g.rocks = {}
		Classic.spawnWave(g, {})
		t.expect(#g.rocks).toBe(Classic.rockCount(g.config, 1))

		g.rocks = {}
		Classic.spawnWave(g, {
			{ x = 256, y = 384, vx = 0, vy = 0, heading = 64 },
			{ x = 768, y = 384, vx = 0, vy = 0, heading = 64 },
		})
		t.expect(#g.rocks).toBe(Classic.rockCount(g.config, 1))
	end)

	it("checks clearAt at points off the field centre", function()
		local g = Classic.new(1)
		g.rocks = { { id = 1, size = "large", x = 256, y = 384, vx = 0, vy = 0 } }
		g.saucer = nil
		-- large radius 40 + clearRadius 80 = 120
		t.expect(Classic.clearAt(g, 256, 384)).toBe(false)
		t.expect(Classic.clearAt(g, 375, 384)).toBe(false)
		t.expect(Classic.clearAt(g, 376, 384)).toBe(true)
		t.expect(Classic.clearAt(g, 768, 384)).toBe(true)
	end)

	it("holds saucer fire when target is nil", function()
		local g = Classic.new(1)
		g.rocks = {}
		g.saucer = {
			kind = "small",
			x = 200,
			y = 200,
			vx = 3,
			vy = 0,
			travelled = 0,
			fireElapsed = g.config.saucers.small.fireTicks,
			turnElapsed = 0,
		}
		local events: { Classic.Event } = {}
		Classic.saucerStep(g, nil, events)
		t.expect(#g.saucerShots).toBe(0)
		t.expect(#events).toBe(0)
	end)

	it("initializes revives to 0 and ignores revive while playing", function()
		local g = Classic.new(12)
		t.expect(g.revives).toBe(0)
		t.expect(Classic.revive(g)).toBe(false)
		t.expect(g.revives).toBe(0)
	end)

	it("revives a gameover run preserving score, wave, and nextExtra", function()
		local g = Classic.new(12)
		g.phase = "gameover"
		g.lives = 0
		g.score = 4200
		g.wave = 3
		g.nextExtra = 10000
		g.shots = { { x = 1, y = 2, vx = 3, vy = 4, life = 10 } }
		t.expect(Classic.revive(g)).toBe(true)
		t.expect(g.phase).toBe("playing")
		t.expect(g.lives).toBe(g.config.lives)
		t.expect(g.revives).toBe(1)
		t.expect(g.score).toBe(4200)
		t.expect(g.wave).toBe(3)
		t.expect(g.nextExtra).toBe(10000)
		t.expect(#g.shots).toBe(0)
		t.expect(g.shipState).toBe("dead")
		t.expect(g.timer).toBe(0)
		t.expect(g.protect).toBe(0)
	end)
end)
