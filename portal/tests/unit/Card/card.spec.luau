--!strict
local Card = require("@logic/Card")
local t = require("@tests/lib/t")

local function entry(name: string, place: string): Card.Entry
	return { name = name, place = place, title = string.upper(name), tagline = "x", preview = {} }
end

local ENTRIES = { entry("pickman", "Pickman"), entry("snake", "Snake"), entry("invaders", "Invaders") }
local PRICES: Card.Prices = { struck = "5 R$", price = "1 R$", sale = "SALE" }
local WAITS: Card.Waits = { busy = 7, down = 11, most = 50 }

return t.spec("Card", function(it)
	it("shows coming soon for a place that is not published", function()
		local b = Card.badge({ published = false }, { struck = "a", price = "b", sale = "c" }, Card.WORDS)
		t.expect(b.text).toBe(Card.WORDS.soon)
		t.expect(b.timer).toBe("")
	end)

	it("countdown formats mm:ss rounding up and clamps non-positive or non-finite inputs", function()
		t.expect(Card.countdown(3600)).toBe("60:00")
		t.expect(Card.countdown(65)).toBe("01:05")
		t.expect(Card.countdown(0.1)).toBe("00:01")
		t.expect(Card.countdown(59.2)).toBe("01:00")
		t.expect(Card.countdown(0)).toBe("00:00")
		t.expect(Card.countdown(-3)).toBe("00:00")
		t.expect(Card.countdown(0 / 0)).toBe("00:00")
		t.expect(Card.countdown(math.huge)).toBe("00:00")
		t.expect(Card.countdown(-math.huge)).toBe("00:00")
	end)

	it("remaining projects monotonic elapsed seconds and guards clock anomalies", function()
		local waiting: Card.State = { published = true, free = false, wait = 10 }
		t.expect(Card.remaining(waiting, 100, 100)).toBe(10)
		t.expect(Card.remaining(waiting, 100, 100.3)).toBe(10)
		t.expect(Card.remaining(waiting, 100, 101)).toBe(9)
		t.expect(Card.remaining(waiting, 100, 109.1)).toBe(1)
		t.expect(Card.remaining(waiting, 100, 110)).toBe(0)
		t.expect(Card.remaining(waiting, 100, 130)).toBe(0)
		t.expect(Card.remaining(waiting, 100, 99)).toBe(10)
		t.expect(Card.remaining(waiting, 100, 0 / 0)).toBe(10)
		t.expect(Card.remaining(waiting, 0 / 0, 105)).toBe(10)
		t.expect(Card.remaining(nil, 100, 105)).toBe(nil)
		t.expect(Card.remaining({ published = false, free = false, wait = 10 }, 100, 105)).toBe(nil)
		t.expect(Card.remaining({ published = true, free = true, wait = 10 }, 100, 105)).toBe(nil)
		t.expect(Card.remaining({ published = true, free = false }, 100, 105)).toBe(nil)
		t.expect(Card.remaining({ published = true, free = false, wait = 0 }, 100, 105)).toBe(nil)
	end)

	it("at updates remaining wait and flips to free at zero without mutating input", function()
		local orig: Card.State = { published = true, free = false, wait = 5 }
		local mid = Card.at(orig, 10, 12.1) :: Card.State
		t.expect(mid.published).toBe(true)
		t.expect(mid.free).toBe(false)
		t.expect(mid.wait).toBe(3)
		local ready = Card.at(orig, 10, 15) :: Card.State
		t.expect(ready.published).toBe(true)
		t.expect(ready.free).toBe(true)
		t.expect(ready.wait).toBe(nil)
		t.expect(orig.free).toBe(false)
		t.expect(orig.wait).toBe(5)
		t.expect(Card.at(nil, 10, 15)).toBe(nil)
	end)

	it("due computes remaining wait against server now and flips to free at nextFree", function()
		local f1, w1 = Card.due(nil, 1000)
		t.expect(f1).toBe(nil)
		t.expect(w1).toBe(nil)
		local f2, w2 = Card.due({ free = true, busy = 0, down = 0 }, 1000)
		t.expect(f2).toBe(true)
		t.expect(w2).toBe(nil)
		local f3, w3 = Card.due({ free = false, nextFree = 1300, busy = 0, down = 0 }, 1000)
		t.expect(f3).toBe(false)
		t.expect(w3).toBe(300)
		local f4, w4 = Card.due({ free = false, nextFree = 1300, busy = 0, down = 0 }, 1300)
		t.expect(f4).toBe(true)
		t.expect(w4).toBe(nil)
		local f5, w5 = Card.due({ free = false, nextFree = nil, busy = 0, down = 1 }, 1000)
		t.expect(f5).toBe(false)
		t.expect(w5).toBe(nil)
	end)

	it("badge includes timer text on waiting sale cards and falls back when words.nextFree is nil", function()
		t.expect(Card.BADGE_SPLIT > 0 and Card.BADGE_SPLIT < 1).toBe(true)
		t.expect(Card.WORDS.nextFree).toBe("Next free game in")
		local b = Card.badge({ published = true, free = false, wait = 125 }, PRICES, Card.WORDS)
		t.expect(b.kind).toBe("sale")
		t.expect(b.timer).toBe("Next free game in 02:05")
		local minimal: Card.Words = { free = "GO", soon = "SOON" }
		t.expect(Card.badge({ published = true, free = false, wait = 9 }, PRICES, minimal).timer)
			.toBe("Next free game in 00:09")
		t.expect(Card.badge({ published = true, free = false }, PRICES, Card.WORDS).timer).toBe("")
		t.expect(Card.badge({ published = true, free = true, wait = 60 }, PRICES, Card.WORDS).timer).toBe("")
		t.expect(Card.badge(nil, PRICES, Card.WORDS).timer).toBe("")
	end)

	it("states and parse validate positive whole wait values", function()
		local s = Card.states(
			ENTRIES,
			{ pickman = true, snake = true, invaders = false },
			{ pickman = false, snake = true, invaders = false },
			{ pickman = 90, snake = 90, invaders = 90 }
		)
		t.expect(s.pickman.wait).toBe(90)
		t.expect(s.snake.wait).toBe(nil)
		t.expect(s.invaders.wait).toBe(nil)

		local parsed = Card.parse({
			pickman = { published = true, free = false, wait = 90 },
			snake = { published = true, free = true, wait = 90 },
			invaders = { published = true, free = false, wait = 0 },
		}, ENTRIES)
		t.expect(parsed.pickman ~= nil and parsed.pickman.wait).toBe(90)
		t.expect(parsed.snake ~= nil and parsed.snake.wait).toBe(nil)
		t.expect(parsed.invaders).toBe(nil)
	end)

	it("answer tracks nextFree across ok, first busy, second busy, down, and free", function()
		local r1 = Card.answer(nil, false, nil, WAITS, 2000)
		t.expect(r1.nextFree).toBe(2000)
		local r2, d2 = Card.answer(r1, nil, "busy", WAITS)
		t.expect(r2.nextFree).toBe(2000)
		t.expect(d2).toBe(7)
		local r3, d3 = Card.answer(r2, nil, "busy", WAITS)
		t.expect(r3.nextFree).toBe(nil)
		t.expect(d3).toBe(11)
		local r4 = Card.answer(r1, nil, "down", WAITS)
		t.expect(r4.nextFree).toBe(nil)
		local r5 = Card.answer(r1, true, nil, WAITS, 9999)
		t.expect(r5.nextFree).toBe(nil)
	end)
end)
