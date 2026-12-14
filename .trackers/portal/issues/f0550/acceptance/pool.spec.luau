--!strict
-- f0550 AC10: the server pools generalize the portal's arenas (Logic/Arena, Guess G4). Arena.open and Arena.join take
-- the pool's cap (the game table's cap for that game's mode); with no cap, or one that is not a whole number of at
-- least 1, the cap is Arena.CAP as before, so f0208's arena rules hold unchanged. Arena.key names a pool's record in
-- the PortalArenas map: an arena keeps its title as its key (f0208's), every other mode is "<title>:<mode>". A pool
-- takes players until cap were sent or OPEN_SECONDS passed, then the next player opens a new server.
-- typed loosely: key and the cap argument are what this issue adds to Arena
local Arena: any = require("@logic/Arena")
local t = require("@tests/lib/t")

return t.spec("f0550 server pools", function(it)
	it("key: an arena's key is its title, a solo or pair pool's is '<title>:<mode>'", function()
		t.expect(type(Arena.key)).toBe("function")
		t.expect(Arena.key("snake", "arena")).toBe("snake")
		t.expect(Arena.key("pickman", "solo")).toBe("pickman:solo")
		t.expect(Arena.key("snake", "solo")).toBe("snake:solo")
		t.expect(Arena.key("invaders", "pair")).toBe("invaders:pair")
		t.expect(Arena.key("snake", "solo") ~= Arena.key("snake", "arena")).toBe(true)
	end)

	it("a pool with cap 8 takes its eighth player and sends the ninth to a new server", function()
		t.expect(Arena.join({ id = "s1", count = 7, opened = 900 }, "fresh", 1000, 8))
			.toEqual({ id = "s1", count = 8, opened = 900 })
		t.expect(Arena.join({ id = "s1", count = 8, opened = 900 }, "fresh", 1000, 8))
			.toEqual({ id = "fresh", count = 1, opened = 1000 })
		t.expect(Arena.open({ id = "s1", count = 7, opened = 900 }, 1000, 8) ~= nil).toBe(true)
		t.expect(Arena.open({ id = "s1", count = 8, opened = 900 }, 1000, 8)).toBe(nil)
	end)

	it("the cap given wins over Arena.CAP both ways: above it and below it", function()
		t.expect(Arena.join({ id = "a", count = 24, opened = 900 }, "fresh", 1000, 30).id).toBe("a")
		t.expect(Arena.join({ id = "a", count = 1, opened = 900 }, "fresh", 1000, 1).id).toBe("fresh")
		t.expect(Arena.join({ id = "a", count = 2, opened = 900 }, "fresh", 1000, 3).id).toBe("a")
	end)

	it("no cap, or a cap that is not a whole number of at least 1, is Arena.CAP", function()
		-- a nil inside a table literal ends Luau's iteration, so the missing cap is called on its own
		t.expect(Arena.join({ id = "a", count = 23, opened = 900 }, "fresh", 1000).id).toBe("a")
		t.expect(Arena.join({ id = "a", count = 24, opened = 900 }, "fresh", 1000).id).toBe("fresh")
		t.expect(Arena.join({ id = "a", count = 24, opened = 900 }, "fresh", 1000, nil).id).toBe("fresh")
		for _, bad in { 0, -1, 2.5, 0 / 0, math.huge, "8" } :: { any } do
			t.expect(
				`{tostring(bad)}: {Arena.join({ id = "a", count = 23, opened = 900 }, "fresh", 1000, bad).id}`
			)
				.toBe(`{tostring(bad)}: a`)
			t.expect(
				`{tostring(bad)}: {Arena.join({ id = "a", count = 24, opened = 900 }, "fresh", 1000, bad).id}`
			)
				.toBe(`{tostring(bad)}: fresh`)
		end
	end)

	it("a pool closes OPEN_SECONDS after it opened, whatever its cap", function()
		t.expect(Arena.join({ id = "s", count = 1, opened = 1000 }, "fresh", 1599, 8).id).toBe("s")
		t.expect(Arena.join({ id = "s", count = 1, opened = 1000 }, "fresh", 1600, 8).id).toBe("fresh")
	end)

	it("nothing mutates the record it is given", function()
		local r = { id = "s", count = 3, opened = 900 }
		Arena.join(r, "fresh", 1000, 8)
		t.expect(r).toEqual({ id = "s", count = 3, opened = 900 })
	end)
end)
