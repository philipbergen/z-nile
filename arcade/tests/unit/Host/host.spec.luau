--!strict
-- Unit tests for arcade/src/shared/Logic/Host (f0550).
local Host = require("@logic/Host")
local t = require("@tests/lib/t")

local LIST = {
	{ name = "pickman", seats = { { mode = "solo", cap = 8 } } },
	{ name = "snake", seats = { { mode = "solo", cap = 8 }, { mode = "arena", cap = 24 } } },
	{ name = "invaders", seats = { { mode = "solo", cap = 8 }, { mode = "pair", cap = 2 } } },
}
local LINEUP = Host.lineup(LIST, { pickman = true, snake = true, invaders = true })

return t.spec("Host unit", function(it)
	it("lineup includes only hosted entries and ignores unhosted ones", function()
		local only = Host.lineup(LIST, { invaders = true })
		t.expect(only).toEqual({ invaders = { solo = 8, pair = 2 } })
		t.expect(Host.lineup(LIST, { pickman = false })).toEqual({})
	end)

	it("parse checks title, mode, and whole cap in 1..limit", function()
		local r = Host.record("invaders", "pair", 2)
		t.expect(Host.parse(r, LINEUP)).toEqual({ title = "invaders", mode = "pair", cap = 2 })
		t.expect(Host.parse({ title = "invaders", mode = "pair", cap = 1 }, LINEUP))
			.toEqual({ title = "invaders", mode = "pair", cap = 1 })
		t.expect(Host.parse({ title = "invaders", mode = "pair", cap = 3 }, LINEUP)).toBe(nil)
		t.expect(Host.parse({ title = "invaders", mode = "pair", cap = 0 }, LINEUP)).toBe(nil)
		t.expect(Host.parse({ title = "invaders", mode = "pair", cap = 1.5 }, LINEUP)).toBe(nil)
		t.expect(Host.parse({ title = "invaders", mode = "arena", cap = 2 }, LINEUP)).toBe(nil)
	end)

	it("starts reading with a read due immediately and retries every RETRY_SECONDS", function()
		local s = Host.new(100)
		t.expect(Host.phase(s)).toBe("reading")
		t.expect(Host.due(s, 100)).toBe(true)
		t.expect(Host.read(s, nil, LINEUP, 100)).toEqual({})
		t.expect(Host.due(s, 100 + Host.RETRY_SECONDS - 0.1)).toBe(false)
		t.expect(Host.due(s, 100 + Host.RETRY_SECONDS)).toBe(true)
	end)

	it("read -> starting -> started(true) admits waiting up to cap and refuses overflow full", function()
		local s = Host.new(10)
		t.expect(Host.arrive(s, "p1")).toBe("wait")
		t.expect(Host.arrive(s, "p2")).toBe("wait")
		t.expect(Host.arrive(s, "p3")).toBe("wait")
		t.expect(Host.arrive(s, "p1")).toBe("wait")
		t.expect(Host.read(s, Host.record("invaders", "pair", 2), LINEUP, 11)).toEqual({})
		t.expect(Host.phase(s)).toBe("starting")
		t.expect(Host.due(s, 12)).toBe(false)
		t.expect(Host.started(s, true, 12)).toEqual({
			{ id = "p1", answer = "admit" },
			{ id = "p2", answer = "admit" },
			{ id = "p3", answer = "full" },
		})
		t.expect(Host.phase(s)).toBe("hosting")
		t.expect(Host.arrive(s, "p1")).toBe("admit")
		t.expect(Host.arrive(s, "p4")).toBe("full")
		Host.leave(s, "p3")
		t.expect(Host.arrive(s, "p4")).toBe("full")
		Host.leave(s, "p2")
		t.expect(Host.arrive(s, "p4")).toBe("admit")
	end)

	it("leave drops waiting players before started resolves", function()
		local s = Host.new(10)
		Host.arrive(s, "a")
		Host.arrive(s, "b")
		Host.leave(s, "a")
		Host.read(s, Host.record("invaders", "pair", 1), LINEUP, 11)
		Host.arrive(s, "c")
		Host.leave(s, "b")
		t.expect(Host.started(s, true, 12)).toEqual({ { id = "c", answer = "admit" } })
	end)

	it("read timeout, bad record, failed start, and start timeout refuse permanently", function()
		local s1 = Host.new(0)
		Host.arrive(s1, "a")
		t.expect(Host.tick(s1, Host.READ_SECONDS - 0.1)).toEqual({})
		t.expect(Host.tick(s1, Host.READ_SECONDS)).toEqual({ { id = "a", answer = "unknown" } })
		t.expect(Host.phase(s1)).toBe("refusing")
		t.expect(Host.arrive(s1, "b")).toBe("unknown")

		local s2 = Host.new(0)
		Host.arrive(s2, "a")
		t.expect(Host.read(s2, { title = "bad", mode = "solo", cap = 1 }, LINEUP, 1))
			.toEqual({ { id = "a", answer = "unknown" } })
		t.expect(Host.phase(s2)).toBe("refusing")

		local s3 = Host.new(0)
		Host.arrive(s3, "a")
		Host.read(s3, Host.record("pickman", "solo", 2), LINEUP, 5)
		t.expect(Host.started(s3, false, 6)).toEqual({ { id = "a", answer = "unknown" } })
		t.expect(Host.phase(s3)).toBe("refusing")
		t.expect(Host.started(s3, true, 7)).toEqual({})

		local s4 = Host.new(0)
		Host.arrive(s4, "a")
		Host.read(s4, Host.record("pickman", "solo", 2), LINEUP, 10)
		t.expect(Host.tick(s4, Host.READ_SECONDS)).toEqual({})
		t.expect(Host.tick(s4, 10 + Host.START_SECONDS)).toEqual({ { id = "a", answer = "unknown" } })
		t.expect(Host.phase(s4)).toBe("refusing")
	end)
end)
