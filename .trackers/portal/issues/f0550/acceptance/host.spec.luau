--!strict
-- f0550 AC3: the host's rules (arcade/src/shared/Logic/Host, a pure leaf). A server of the shared game place learns
-- its game from a server-only record keyed by its reserved server's id, { title, mode, cap }, which the portal writes
-- before its teleport (Host.record) in the MemoryStore hash map Host.MAP. The record counts only when the place hosts
-- that game in that mode and the cap is a whole number from 1 to the table's cap (Host.parse over Host.lineup).
-- While the record is being read, arrivals wait; a record decides: the waiting are admitted in arrival order up to
-- the cap and the rest refused "full" once the game's start returned (a record moves the host to starting; a start
-- that raised, or is not back within START_SECONDS, refuses everyone "unknown"); a record that is there but makes no
-- sense refuses everyone "unknown" at once; no record (or a raised read) is read again RETRY_SECONDS later until
-- READ_SECONDS after boot, then everyone is refused "unknown", for good. While hosting, an arrival is admitted while
-- fewer than cap admitted players are here, else refused "full"; a leave frees its seat. Nothing mutates its input.
-- The texts a refused player sees are the Design's (Guess G9), exactly; they are config outside Logic (Hosted), as
-- is every player-facing text, and Logic never names the engine's words (the record names its game `title`, G14).
local Host = require("@arcade/Logic/Host")
local Hosted = require("@arcade/Hosted")
local t = require("@tests/lib/t")

local LIST = {
	{ name = "pickman", seats = { { mode = "solo", cap = 8 } } },
	{ name = "snake", seats = { { mode = "solo", cap = 8 }, { mode = "arena", cap = 24 } } },
	{ name = "invaders", seats = { { mode = "solo", cap = 8 }, { mode = "pair", cap = 2 } } },
}
local ALL = Host.lineup(LIST, { pickman = true, snake = true, invaders = true })
local T0 = 5000

local function answers(verdicts: { any }): string
	local out = {}
	for _, v in verdicts do
		table.insert(out, `{v.id}:{v.answer}`)
	end
	return table.concat(out, " ")
end

-- a state already hosting `record`: read, then its game's start returned
local function hosting(record: any): any
	local s = Host.new(T0)
	Host.read(s, record, ALL, T0)
	t.expect(Host.phase(s)).toBe("starting")
	Host.started(s, true, T0)
	t.expect(Host.phase(s)).toBe("hosting")
	return s
end

return t.spec("f0550 host rules", function(it)
	it(
		"the record lives in ArcadeServers for an hour, the read tries each second for 15 s, a start has 10 s",
		function()
			t.expect(Host.MAP).toBe("ArcadeServers")
			t.expect(Host.RECORD_SECONDS).toBe(3600)
			t.expect(Host.RETRY_SECONDS).toBe(1)
			t.expect(Host.READ_SECONDS).toBe(15)
			t.expect(Host.START_SECONDS).toBe(10)
			t.expect(Host.REFUSE_SECONDS).toBe(15)
			t.expect(Host.ATTRIBUTE).toBe("ArcadeGame")
			t.expect(Host.ADMITTED).toBe("ArcadeAdmitted")
			t.expect(Host.REFUSED).toBe("ArcadeRefused")
		end
	)

	it("the four texts a refused player sees, exactly (Guess G9)", function()
		t.expect(Hosted.MESSAGE).toEqual({
			full = "This game is full. Taking you back to the arcade. Your play is still yours.",
			unknown = "No game is running here. Taking you back to the arcade. Your play is still yours.",
		})
		t.expect(Hosted.KICK).toEqual({
			full = "This game is full. Rejoin the arcade to play. Your play is still yours.",
			unknown = "No game is running here. Rejoin the arcade to play. Your play is still yours.",
		})
	end)

	it("record is the value the portal writes: exactly title, mode and cap", function()
		local r = Host.record("snake", "arena", 24)
		t.expect(r).toEqual({ title = "snake", mode = "arena", cap = 24 })
		t.expect(Host.parse(r, ALL)).toEqual(r)
	end)

	it("lineup holds only the hosted games, each mode at the table's cap", function()
		local l = Host.lineup(LIST, { snake = function() end })
		t.expect(l).toEqual({ snake = { solo = 8, arena = 24 } })
		t.expect(Host.lineup(LIST, {})).toEqual({})
		t.expect(ALL.invaders).toEqual({ solo = 8, pair = 2 })
	end)

	it(
		"parse accepts a hosted game's mode with a cap from 1 to the table's, and answers a fresh copy",
		function()
			local raw = { title = "invaders", mode = "pair", cap = 2, extra = "ignored" }
			local r = Host.parse(raw, ALL)
			t.expect(r).toEqual({ title = "invaders", mode = "pair", cap = 2 })
			t.expect(r ~= (raw :: any)).toBe(true)
			t.expect(raw.extra).toBe("ignored")
			t.expect(Host.parse({ title = "snake", mode = "arena", cap = 1 }, ALL) ~= nil).toBe(true)
			t.expect(Host.parse({ title = "snake", mode = "arena", cap = 24 }, ALL) ~= nil).toBe(true)
			t.expect(Host.parse({ title = "pickman", mode = "solo", cap = 3 }, ALL)).toEqual({
				title = "pickman",
				mode = "solo",
				cap = 3,
			})
		end
	)

	it("parse refuses anything else: not a table, a game or mode not hosted, a cap out of range", function()
		-- a nil inside a table literal ends Luau's iteration, so it is called on its own
		t.expect(Host.parse(nil, ALL)).toBe(nil)
		local bads: { any } = {
			"snake",
			42,
			{},
			{ title = "tetris", mode = "solo", cap = 1 },
			{ title = "pickman", mode = "pair", cap = 2 },
			{ title = "snake", mode = "pair", cap = 2 },
			{ title = "snake", mode = "arena", cap = 25 },
			{ title = "snake", mode = "arena", cap = 0 },
			{ title = "snake", mode = "arena", cap = -1 },
			{ title = "snake", mode = "arena", cap = 2.5 },
			{ title = "snake", mode = "arena", cap = 0 / 0 },
			{ title = "snake", mode = "arena", cap = math.huge },
			{ title = "snake", mode = "arena", cap = "24" },
			{ title = "snake", mode = "arena" },
			{ title = "snake", cap = 4 },
			{ mode = "solo", cap = 4 },
			{ title = "Snake", mode = "arena", cap = 4 },
		}
		for i, bad in bads do
			t.expect(`{i}: {tostring(Host.parse(bad, ALL))}`).toBe(`{i}: nil`)
		end
		local unhosted = Host.lineup(LIST, { pickman = true })
		t.expect(Host.parse({ title = "snake", mode = "solo", cap = 1 }, unhosted)).toBe(nil)
	end)

	it("a new host is reading, and a read is due at once", function()
		local s = Host.new(T0)
		t.expect(Host.phase(s)).toBe("reading")
		t.expect(Host.due(s, T0)).toBe(true)
	end)

	it("while reading, arrivals wait, each player waits once", function()
		local s = Host.new(T0)
		t.expect(Host.arrive(s, "1")).toBe("wait")
		t.expect(Host.arrive(s, "2")).toBe("wait")
		t.expect(Host.arrive(s, "1")).toBe("wait")
		t.expect(answers(Host.read(s, { title = "pickman", mode = "solo", cap = 8 }, ALL, T0 + 1))).toBe("")
		t.expect(answers(Host.started(s, true, T0 + 1))).toBe("1:admit 2:admit")
	end)

	it("a record moves the host to starting and admits nobody yet", function()
		local s = Host.new(T0)
		Host.arrive(s, "a")
		t.expect(answers(Host.read(s, { title = "pickman", mode = "solo", cap = 8 }, ALL, T0 + 1))).toBe("")
		t.expect(Host.phase(s)).toBe("starting")
		t.expect(Host.due(s, T0 + 5)).toBe(false)
		t.expect(answers(Host.tick(s, T0 + 1 + Host.START_SECONDS - 0.01))).toBe("")
		t.expect(Host.phase(s)).toBe("starting")
	end)

	it("arrivals while starting wait, each once", function()
		local s = Host.new(T0)
		Host.read(s, { title = "pickman", mode = "solo", cap = 8 }, ALL, T0)
		t.expect(Host.arrive(s, "a")).toBe("wait")
		t.expect(Host.arrive(s, "b")).toBe("wait")
		t.expect(Host.arrive(s, "a")).toBe("wait")
		t.expect(answers(Host.started(s, true, T0 + 1))).toBe("a:admit b:admit")
	end)

	it(
		"a start that returned admits the waiting in arrival order up to the cap and refuses the rest full",
		function()
			local s = Host.new(T0)
			for _, id in { "a", "b", "c", "d" } do
				Host.arrive(s, id)
			end
			Host.read(s, { title = "invaders", mode = "pair", cap = 2 }, ALL, T0 + 2)
			t.expect(answers(Host.started(s, true, T0 + 3))).toBe("a:admit b:admit c:full d:full")
			t.expect(Host.phase(s)).toBe("hosting")
			t.expect(answers(Host.started(s, true, T0 + 4))).toBe("")
			t.expect(answers(Host.started(s, false, T0 + 4))).toBe("")
			t.expect(Host.phase(s)).toBe("hosting")
		end
	)

	it("a start that raised refuses everyone unknown, and for good", function()
		local s = Host.new(T0)
		Host.arrive(s, "a")
		Host.arrive(s, "b")
		Host.read(s, { title = "pickman", mode = "solo", cap = 8 }, ALL, T0 + 1)
		t.expect(answers(Host.started(s, false, T0 + 2))).toBe("a:unknown b:unknown")
		t.expect(Host.phase(s)).toBe("refusing")
		t.expect(Host.arrive(s, "c")).toBe("unknown")
		t.expect(answers(Host.started(s, true, T0 + 3))).toBe("")
		t.expect(Host.phase(s)).toBe("refusing")
	end)

	it(
		"a start not back within START_SECONDS refuses everyone unknown, and its late answer changes nothing",
		function()
			local s = Host.new(T0)
			Host.arrive(s, "a")
			Host.read(s, { title = "pickman", mode = "solo", cap = 8 }, ALL, T0 + 3)
			t.expect(answers(Host.tick(s, T0 + 3 + Host.START_SECONDS))).toBe("a:unknown")
			t.expect(Host.phase(s)).toBe("refusing")
			t.expect(answers(Host.started(s, true, T0 + 3 + Host.START_SECONDS + 1))).toBe("")
			t.expect(Host.arrive(s, "b")).toBe("unknown")
		end
	)

	it("a start is not ended by the read's deadline", function()
		-- a record read at 10 s after boot starts a game that may take START_SECONDS: READ_SECONDS (15 s) ends only
		-- a read, so the start runs on until 10 + START_SECONDS
		local s = Host.new(T0)
		Host.arrive(s, "a")
		Host.read(s, { title = "pickman", mode = "solo", cap = 8 }, ALL, T0 + 10)
		t.expect(answers(Host.tick(s, T0 + Host.READ_SECONDS))).toBe("")
		t.expect(Host.phase(s)).toBe("starting")
		t.expect(answers(Host.tick(s, T0 + 10 + Host.START_SECONDS - 0.01))).toBe("")
		t.expect(Host.phase(s)).toBe("starting")
		t.expect(answers(Host.tick(s, T0 + 10 + Host.START_SECONDS))).toBe("a:unknown")
		t.expect(Host.phase(s)).toBe("refusing")
	end)

	it("a record the place cannot use refuses everyone unknown at once, and for good", function()
		local s = Host.new(T0)
		Host.arrive(s, "a")
		Host.arrive(s, "b")
		local v = Host.read(s, { title = "snake", mode = "pair", cap = 2 }, ALL, T0 + 1)
		t.expect(answers(v)).toBe("a:unknown b:unknown")
		t.expect(Host.phase(s)).toBe("refusing")
		t.expect(Host.arrive(s, "c")).toBe("unknown")
		t.expect(answers(Host.read(s, { title = "pickman", mode = "solo", cap = 8 }, ALL, T0 + 2))).toBe("")
		t.expect(Host.phase(s)).toBe("refusing")
	end)

	it("no record is read again RETRY_SECONDS later, while READ_SECONDS have not passed", function()
		local s = Host.new(T0)
		Host.arrive(s, "a")
		t.expect(answers(Host.read(s, nil, ALL, T0))).toBe("")
		t.expect(Host.phase(s)).toBe("reading")
		t.expect(Host.due(s, T0 + Host.RETRY_SECONDS - 0.01)).toBe(false)
		t.expect(Host.due(s, T0 + Host.RETRY_SECONDS)).toBe(true)
		t.expect(answers(Host.read(s, nil, ALL, T0 + Host.READ_SECONDS - 0.01))).toBe("")
		t.expect(Host.phase(s)).toBe("reading")
		local v =
			Host.read(s, { title = "pickman", mode = "solo", cap = 8 }, ALL, T0 + Host.READ_SECONDS - 0.005)
		t.expect(answers(v)).toBe("")
		t.expect(Host.phase(s)).toBe("starting")
		t.expect(answers(Host.started(s, true, T0 + Host.READ_SECONDS))).toBe("a:admit")
	end)

	it("no record by READ_SECONDS after boot refuses the waiting unknown, and every later arrival", function()
		local s = Host.new(T0)
		Host.arrive(s, "a")
		Host.arrive(s, "b")
		t.expect(answers(Host.read(s, nil, ALL, T0 + Host.READ_SECONDS))).toBe("a:unknown b:unknown")
		t.expect(Host.phase(s)).toBe("refusing")
		t.expect(Host.due(s, T0 + 100)).toBe(false)
		t.expect(Host.arrive(s, "c")).toBe("unknown")
	end)

	it("tick ends a read that never answers at READ_SECONDS, and not a moment before", function()
		local s = Host.new(T0)
		Host.arrive(s, "a")
		t.expect(answers(Host.tick(s, T0 + Host.READ_SECONDS - 0.01))).toBe("")
		t.expect(Host.phase(s)).toBe("reading")
		t.expect(answers(Host.tick(s, T0 + Host.READ_SECONDS))).toBe("a:unknown")
		t.expect(answers(Host.tick(s, T0 + Host.READ_SECONDS + 5))).toBe("")
		local h = hosting({ title = "pickman", mode = "solo", cap = 8 })
		t.expect(answers(Host.tick(h, T0 + 1000))).toBe("")
		t.expect(Host.phase(h)).toBe("hosting")
	end)

	it("a late read after the host decided changes nothing", function()
		local s = hosting({ title = "pickman", mode = "solo", cap = 1 })
		t.expect(Host.arrive(s, "a")).toBe("admit")
		t.expect(answers(Host.read(s, { title = "snake", mode = "arena", cap = 24 }, ALL, T0 + 2))).toBe("")
		t.expect(Host.arrive(s, "b")).toBe("full")
	end)

	it(
		"while hosting, arrivals are admitted until cap admitted players are here, then refused full",
		function()
			local s = hosting({ title = "snake", mode = "arena", cap = 3 })
			t.expect(Host.arrive(s, "1")).toBe("admit")
			t.expect(Host.arrive(s, "2")).toBe("admit")
			t.expect(Host.arrive(s, "3")).toBe("admit")
			t.expect(Host.arrive(s, "4")).toBe("full")
			t.expect(Host.arrive(s, "5")).toBe("full")
		end
	)

	it("a leave frees a seat, a refused player's leave frees none", function()
		local s = hosting({ title = "invaders", mode = "pair", cap = 2 })
		Host.arrive(s, "1")
		Host.arrive(s, "2")
		t.expect(Host.arrive(s, "3")).toBe("full")
		Host.leave(s, "3")
		t.expect(Host.arrive(s, "4")).toBe("full")
		Host.leave(s, "1")
		t.expect(Host.arrive(s, "5")).toBe("admit")
		t.expect(Host.arrive(s, "6")).toBe("full")
		Host.leave(s, "nobody")
		t.expect(Host.arrive(s, "7")).toBe("full")
	end)

	it("an admitted player arriving again keeps their one seat", function()
		local s = hosting({ title = "invaders", mode = "pair", cap = 2 })
		t.expect(Host.arrive(s, "1")).toBe("admit")
		t.expect(Host.arrive(s, "1")).toBe("admit")
		t.expect(Host.arrive(s, "2")).toBe("admit")
		t.expect(Host.arrive(s, "3")).toBe("full")
	end)

	it(
		"a player who left while waiting or starting is neither admitted nor refused, and takes no seat",
		function()
			local s = Host.new(T0)
			Host.arrive(s, "a")
			Host.arrive(s, "b")
			Host.arrive(s, "c")
			Host.leave(s, "a")
			Host.read(s, { title = "invaders", mode = "pair", cap = 2 }, ALL, T0 + 1)
			Host.arrive(s, "d")
			Host.leave(s, "c")
			t.expect(answers(Host.started(s, true, T0 + 2))).toBe("b:admit d:admit")
		end
	)

	it("nothing mutates the record, the table or the lineup it is given", function()
		local raw = { title = "snake", mode = "arena", cap = 4 }
		local list = table.clone(LIST)
		local lineup = Host.lineup(list, { snake = true })
		local s = Host.new(T0)
		Host.read(s, raw, lineup, T0)
		t.expect(raw).toEqual({ title = "snake", mode = "arena", cap = 4 })
		t.expect(lineup).toEqual({ snake = { solo = 8, arena = 24 } })
		t.expect(list).toEqual(LIST)
	end)
end)
