--!strict
-- f0207 AC1: pure Logic/Card free-game timer rules.
-- Formatting (`Card.countdown`), monotonic elapsed countdown (`Card.remaining`, `Card.at`), server read evaluation
-- (`Card.due`), stacked sale + timer badge (`Card.badge`, `Card.WORDS.nextFree`, `Card.BADGE_SPLIT`), `Card.states`
-- and `Card.parse` `wait` validation, `Card.answer` `nextFree` lifecycle, and >= MIN_TEXT px readability on every
-- screen the carousel fits.
local Card = require("@logic/Card")
local Carousel = require("@logic/Carousel")
local Prices = require("@arcade/Prices")
local t = require("@tests/lib/t")

local function entry(name: string, place: string): Card.Entry
	return { name = name, place = place, title = string.upper(name), tagline = "x", preview = {} }
end

local ENTRIES = { entry("pickman", "Pickman"), entry("snake", "Snake"), entry("invaders", "Invaders") }
local WAITS: Card.Waits = { busy = 7, down = 11, most = 50 }
local SCREENS =
	{ { 1920, 1080 }, { 1280, 720 }, { 1024, 768 }, { 844, 390 }, { 390, 844 }, { 320, 480 }, { 2560, 1080 } }

return t.spec("f0207 timer", function(it)
	it("countdown formats mm:ss, rounding fractional seconds up", function()
		t.expect(Card.countdown(3600)).toBe("60:00")
		t.expect(Card.countdown(3599)).toBe("59:59")
		t.expect(Card.countdown(65)).toBe("01:05")
		t.expect(Card.countdown(60)).toBe("01:00")
		t.expect(Card.countdown(9)).toBe("00:09")
		t.expect(Card.countdown(1)).toBe("00:01")
		t.expect(Card.countdown(0.01)).toBe("00:01")
		t.expect(Card.countdown(59.2)).toBe("01:00")
		t.expect(Card.countdown(60.1)).toBe("01:01")
	end)

	it("countdown clamps zero, negative and non-finite seconds to 00:00", function()
		t.expect(Card.countdown(0)).toBe("00:00")
		t.expect(Card.countdown(-1)).toBe("00:00")
		t.expect(Card.countdown(-3600)).toBe("00:00")
		t.expect(Card.countdown(0 / 0)).toBe("00:00")
		t.expect(Card.countdown(math.huge)).toBe("00:00")
		t.expect(Card.countdown(-math.huge)).toBe("00:00")
	end)

	it("remaining counts down on monotonic elapsed time and handles clock anomalies", function()
		local waiting: Card.State = { published = true, free = false, wait = 10 }
		t.expect(Card.remaining(waiting, 100, 100)).toBe(10)
		t.expect(Card.remaining(waiting, 100, 100.4)).toBe(10)
		t.expect(Card.remaining(waiting, 100, 101)).toBe(9)
		t.expect(Card.remaining(waiting, 100, 109.2)).toBe(1)
		t.expect(Card.remaining(waiting, 100, 110)).toBe(0)
		t.expect(Card.remaining(waiting, 100, 150)).toBe(0)
		-- clock went back or non-finite: never flips early
		t.expect(Card.remaining(waiting, 100, 95)).toBe(10)
		t.expect(Card.remaining(waiting, 100, 0 / 0)).toBe(10)
		t.expect(Card.remaining(waiting, 0 / 0, 105)).toBe(10)
		t.expect(Card.remaining(waiting, 100, math.huge)).toBe(10)
		-- non-waiting states return nil
		t.expect(Card.remaining(nil, 100, 105)).toBe(nil)
		t.expect(Card.remaining({ published = false, free = false, wait = 10 }, 100, 105)).toBe(nil)
		t.expect(Card.remaining({ published = true, free = true, wait = 10 }, 100, 105)).toBe(nil)
		t.expect(Card.remaining({ published = true, free = false }, 100, 105)).toBe(nil)
	end)

	it("at flips a waiting state to free when remaining hits zero without mutating it", function()
		local orig: Card.State = { published = true, free = false, wait = 5 }
		local mid = Card.at(orig, 10, 12.2) :: Card.State
		t.expect(mid.published).toBe(true)
		t.expect(mid.free).toBe(false)
		t.expect(mid.wait).toBe(3)
		local done = Card.at(orig, 10, 15) :: Card.State
		t.expect(done.published).toBe(true)
		t.expect(done.free).toBe(true)
		t.expect(done.wait).toBe(nil)
		-- original is untouched
		t.expect(orig.free).toBe(false)
		t.expect(orig.wait).toBe(5)
		-- non-waiting states pass through
		t.expect(Card.at(nil, 10, 20)).toBe(nil)
		local soon: Card.State = { published = false }
		t.expect((Card.at(soon, 10, 20) :: Card.State).published).toBe(false)
	end)

	it("due computes wait from nextFree and flips to free once now reaches nextFree", function()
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
		local f5, w5 = Card.due({ free = false, nextFree = 1300, busy = 0, down = 0 }, 1400)
		t.expect(f5).toBe(true)
		t.expect(w5).toBe(nil)
		local f6, w6 = Card.due({ free = false, nextFree = nil, busy = 0, down = 1 }, 1000)
		t.expect(f6).toBe(false)
		t.expect(w6).toBe(nil)
	end)

	it("badge shows sale and timer together when waiting, and empty timer otherwise", function()
		t.expect(Card.WORDS.nextFree).toBe("Next free game in")
		local b = Card.badge({ published = true, free = false, wait = 125 }, Prices, Card.WORDS)
		t.expect(b.kind).toBe("sale")
		t.expect(b.struck).toBe("<s>5 R$</s>")
		t.expect(b.text).toBe("1 R$ SALE")
		t.expect(b.timer).toBe("Next free game in 02:05")
		-- custom words prefix is respected
		local custom: Card.Words = { free = "GO", soon = "WAIT", nextFree = "Free in" }
		local cb = Card.badge({ published = true, free = false, wait = 65 }, Prices, custom)
		t.expect(cb.timer).toBe("Free in 01:05")
		-- non-waiting badges have empty timer
		t.expect(Card.badge({ published = true, free = false }, Prices, Card.WORDS).timer).toBe("")
		t.expect(Card.badge({ published = true, free = true, wait = 60 }, Prices, Card.WORDS).timer).toBe("")
		t.expect(Card.badge({ published = false, free = false, wait = 60 }, Prices, Card.WORDS).timer)
			.toBe("")
		t.expect(Card.badge(nil, Prices, Card.WORDS).timer).toBe("")
	end)

	it("badge falls back to default prefix when words.nextFree is nil", function()
		local minimal: Card.Words = { free = "GO!", soon = "LATER" }
		local b = Card.badge({ published = true, free = false, wait = 9 }, Prices, minimal)
		t.expect(b.timer).toBe("Next free game in 00:09")
	end)

	it("states attaches positive whole wait only to published non-free titles", function()
		local s = Card.states(
			ENTRIES,
			{ pickman = true, snake = true, invaders = false },
			{ pickman = false, snake = true, invaders = false },
			{ pickman = 900, snake = 500, invaders = 300 }
		)
		t.expect(s.pickman.wait).toBe(900)
		t.expect(s.snake.wait).toBe(nil)
		t.expect(s.invaders.wait).toBe(nil)
		-- invalid waits are ignored
		local bad = Card.states(
			ENTRIES,
			{ pickman = true, snake = true, invaders = true },
			{ pickman = false, snake = false, invaders = false },
			{ pickman = 0, snake = -5, invaders = 1.5 }
		)
		t.expect(bad.pickman.wait).toBe(nil)
		t.expect(bad.snake.wait).toBe(nil)
		t.expect(bad.invaders.wait).toBe(nil)
	end)

	it("parse validates wait, strips it when free or unpublished, and drops malformed entries", function()
		local ok = Card.parse({
			pickman = { published = true, free = false, wait = 3599 },
			snake = { published = true, free = true, wait = 100 },
			invaders = { published = false, free = false, wait = 100 },
		}, ENTRIES)
		t.expect(ok.pickman ~= nil and ok.pickman.wait).toBe(3599)
		t.expect(ok.snake ~= nil and ok.snake.wait).toBe(nil)
		t.expect(ok.invaders ~= nil and ok.invaders.wait).toBe(nil)
		for _, badWait in { 0, -1, 1.5, 0 / 0, math.huge, "10", true, {} } :: { any } do
			local parsed = Card.parse({
				pickman = { published = true, free = false, wait = badWait },
				snake = { published = true, free = false, wait = 42 },
			}, ENTRIES)
			t.expect(parsed.pickman).toBe(nil)
			t.expect(parsed.snake ~= nil and parsed.snake.wait).toBe(42)
		end
	end)

	it(
		"answer stores nextFree on non-free record, keeps it on first busy, clears it on free or failure",
		function()
			local r1, d1 = Card.answer(nil, false, nil, WAITS, 2000)
			t.expect(r1.free).toBe(false)
			t.expect(r1.nextFree).toBe(2000)
			t.expect(d1).toBe(nil)
			-- first busy keeps nextFree
			local r2, d2 = Card.answer(r1, nil, "busy", WAITS)
			t.expect(r2.free).toBe(false)
			t.expect(r2.nextFree).toBe(2000)
			t.expect(d2).toBe(7)
			-- second busy is a failure: clears nextFree
			local r3, d3 = Card.answer(r2, nil, "busy", WAITS)
			t.expect(r3.free).toBe(false)
			t.expect(r3.nextFree).toBe(nil)
			t.expect(d3).toBe(11)
			-- down clears nextFree
			local r4, d4 = Card.answer(r1, nil, "down", WAITS)
			t.expect(r4.free).toBe(false)
			t.expect(r4.nextFree).toBe(nil)
			t.expect(d4).toBe(11)
			-- free clears nextFree even if passed
			local r5, d5 = Card.answer(r1, true, nil, WAITS, 9999)
			t.expect(r5.free).toBe(true)
			t.expect(r5.nextFree).toBe(nil)
			t.expect(d5).toBe(nil)
		end
	)

	it("stacked sale and countdown texts stay at least MIN_TEXT px on every screen", function()
		t.expect(Card.BADGE_SPLIT > 0 and Card.BADGE_SPLIT < 1).toBe(true)
		local inner = 1 - 2 * Card.INSET
		local topShare = Card.BADGE_SPLIT
		local botShare = 1 - Card.BADGE_SPLIT
		local timerText = `{Card.WORDS.nextFree} 60:00`
		for _, sc in SCREENS do
			local box = Carousel.box(0, sc[1], sc[2])
			local w = box.width * inner
			local bh = box.height * Card.REGIONS.Badge.height
			local struckPx = Card.textSize(Prices.struck, w * Card.BADGE.struck, bh * topShare, false)
			local offerPx =
				Card.textSize(`{Prices.price} {Prices.sale}`, w * Card.BADGE.offer, bh * topShare, false)
			local timerPx = Card.textSize(timerText, w, bh * botShare, false)
			if struckPx < Card.MIN_TEXT or offerPx < Card.MIN_TEXT or timerPx < Card.MIN_TEXT then
				error(
					`stacked badge too small on {sc[1]}x{sc[2]}: struck={struckPx}, offer={offerPx}, timer={timerPx}`
				)
			end
		end
	end)
end)
