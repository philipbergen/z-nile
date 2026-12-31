--!strict
-- Session defaults and small behaviours the acceptance specs don't pin.
local Maze = require("@logic/Maze")
local Session = require("@logic/Session")
local t = require("@tests/lib/t")

local classic = Maze.layout("classic")

local function stubDraw(seed: number): (n: number) -> number
	local i = seed
	return function(n: number): number
		i += 1
		return (i % n) + 1
	end
end

local function stubDraws(seed: number): Session.Draws
	return {
		ghosts = stubDraw(seed),
		blaster = stubDraw(seed + 3),
		picks = stubDraw(seed + 7),
	}
end

return t.spec("Session extras", function(it)
	it("rejects missing or incomplete draws", function()
		t.expect(function()
			(Session.new :: any)(classic, 1)
		end).toThrow()
		t.expect(function()
			(Session.new :: any)(classic, { ghosts = stubDraw(1) })
		end).toThrow()
		t.expect(function()
			(Session.new :: any)(classic, { ghosts = stubDraw(1), blaster = stubDraw(2) })
		end).toThrow()
	end)
	it("has the designed defaults", function()
		t.expect(Session.DEFAULT_CONFIG.maxIntentsPerTick).toBe(4)
		t.expect(Session.DEFAULT_CONFIG.movement).toEqual({ speed = 30, turnBufferTicks = 24 })
		t.expect(Session.TICK_RATE).toBe(30)
		t.expect(Session.MAX_STEPS_PER_ADVANCE).toBe(5)
		t.expect(Session.SNAPSHOT_VERSION).toBe(1)
	end)

	it("players no longer lists someone who left", function()
		local s = Session.new(classic, stubDraws(1))
		Session.join(s, "a")
		Session.join(s, "b")
		Session.leave(s, "a")
		t.expect(Session.players(s)).toEqual({ "b" })
	end)

	it("step returns each player's events in player id order", function()
		local s = Session.new(classic, stubDraws(1))
		Session.join(s, "b")
		Session.join(s, "a")
		local events
		for _ = 1, 2 do
			events = Session.step(s)
		end
		-- each player enters a tile with a pellet on it: Entered and PelletEaten
		t.expect(#events).toBe(4)
		t.expect(events[1].player).toBe("a")
		t.expect(events[2].player).toBe("a")
		t.expect(events[3].player).toBe("b")
		t.expect(events[4].player).toBe("b")
	end)

	it("a player who leaves gets no more events", function()
		local s = Session.new(classic, stubDraws(1))
		Session.join(s, "a")
		Session.leave(s, "a")
		t.expect(Session.step(s)).toEqual({})
		t.expect(s.tick).toBe(1)
	end)

	it(
		"a pellet eaten on a step that is still paying a pause owes its own pause at the full speed",
		function()
			-- base speed 90 makes a tile take less than two ticks, so a tile is entered while a pause is paid
			local corridor =
				Maze.parse({ "############", "#.........P#", "##########.#", "############" }, "fast")
			local s = Session.new(corridor, stubDraws(1), {
				movement = { speed = 90, turnBufferTicks = 24 },
				maxIntentsPerTick = 4,
				eatSlowdown = true,
			})
			Session.join(s, "p")
			local x: { number } = { Session.snapshot(s, "p").player.x }
			for k = 1, 9 do
				Session.step(s)
				x[k + 1] = Session.snapshot(s, "p").player.x
			end
			t.expect(x[9] - x[10]).toBeNear(0.375, 1e-9)
			t.expect(x[10]).toBeNear(5.125, 1e-9)
		end
	)

	it("a new player's frame carries every pellet of the classic maze", function()
		local s = Session.new(classic, stubDraws(1))
		Session.join(s, "p")
		t.expect(Session.frame(s, "p").pellets).toBe(string.rep("_", 40) .. "P")
	end)

	it("each session's ghosts, blaster and picks receive the injected draws", function()
		local d = stubDraws(1)
		local s = Session.new(classic, d, Session.GAME_CONFIG)
		Session.join(s, "p")
		t.expect((s.members.p.ghosts :: any).draw).toBe(d.ghosts)
		t.expect((s.members.p.blaster :: any).draw).toBe(d.blaster)
		t.expect((s.members.p.picks :: any).draw).toBe(d.picks)
	end)

	-- f0145 (S3): a continue resets the ghosts as a death's respawn does (the house's global counter back to 0,
	-- each ghost's personal counter kept), never as a new level (global nil, personal counters back to 0)
	it("a continue resets the ghost house as after a death, not as a new level", function()
		local s = Session.new(classic, stubDraws(1), Session.GAME_CONFIG)
		Session.join(s, "p")
		Session.allowOffer(s, "p")
		local function stepUntil(phase: string)
			for _ = 1, 400 do
				if Session.frame(s, "p").play.phase == phase then
					return
				end
				Session.step(s)
			end
			error(`never reached {phase}`)
		end
		for _ = 1, 3 do
			stepUntil("playing")
			Session.kill(s, "p")
			Session.step(s)
		end
		stepUntil("offer")
		local house = (s.members.p.ghosts :: any).house
		house.personal.pinky, house.global = 5, 7
		local _, ok = Session.continue(s, "p")
		t.expect(ok).toBe(true)
		house = (s.members.p.ghosts :: any).house
		t.expect(house.global).toBe(0)
		t.expect(house.personal.pinky).toBe(5)
	end)

	it("the frame's revives follow each continue the session grants, nil before the first", function()
		local corridor = Maze.parse({ "#######", "#..P..#", "#######" }, "corridor")
		local s = Session.new(corridor, stubDraws(1), Session.GAME_CONFIG)
		Session.join(s, "p")
		Session.allowOffer(s, "p")
		local function toOffer()
			for _ = 1, 2000 do
				local phase = Session.frame(s, "p").play.phase
				if phase == "offer" then
					return
				end
				if phase == "playing" then
					Session.kill(s, "p")
				end
				Session.step(s)
			end
			error("never reached the offer")
		end
		for n = 1, 2 do
			toOffer()
			t.expect(Session.frame(s, "p").play.revives).toBe(if n == 1 then nil else n - 1)
			local _, given = Session.continue(s, "p")
			t.expect(given).toBe(true)
			t.expect(Session.frame(s, "p").play.revives).toBe(n)
		end
	end)
end)
