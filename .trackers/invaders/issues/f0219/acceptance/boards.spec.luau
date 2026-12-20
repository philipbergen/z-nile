--!strict
-- f0219 AC2: board submission payload, validation, JSON-safety, client view/formatting, and shared arcade constants.
local HiscoreGames = require("@arcade/HiscoreGames")
local Hiscores = require("@arcade/Logic/Hiscores")
local Places = require("@arcade/Places")
local Prices = require("@arcade/Prices")
local RunEnd = require("@logic/RunEnd")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

return t.spec("f0219 boards and view", function(it)
	it("uses the arcade library constants for Invaders boards, revive price, and portal attribute", function()
		t.expect(HiscoreGames.invaders.prefix).toBe("Invaders")
		t.expect(HiscoreGames.invaders.progress).toBe("Wave")
		local names = Hiscores.names(HiscoreGames.invaders.prefix)
		t.expect(names.ordered).toBe("InvadersHiscores")
		t.expect(names.companion).toBe("InvadersHiscoreEntries")
		t.expect(names.top).toBe("InvadersHiscoreTop")
		t.expect(Prices.revive).toBe("1 R$")
		t.expect(Places.attribute("Portal")).toBe("PortalPlaceId")
	end)

	it("accepts score 0 and non-zero runs and emits valid Hiscores attempts", function()
		local s0 = RunEnd.new("solo", 0)
		local ok0, ev0 = RunEnd.enterGameOver(s0, { score = 0, wave = 1, revives = 0, reason = "lives" })
		t.expect(ok0).toBe(true)
		t.expect(#ev0).toBe(1)
		t.expect(ev0[1].score).toBe(0)
		t.expect(ev0[1].wave).toBe(1)
		t.expect(ev0[1].revives).toBe(0)
		t.expect(Hiscores.valid({
			userId = "42",
			name = "Pilot",
			score = ev0[1].score :: number,
			level = ev0[1].wave :: number,
			revives = ev0[1].revives :: number,
		})).toBe(true)

		local s1 = RunEnd.new("pair", 0)
		local ok1, ev1 =
			RunEnd.enterGameOver(s1, { score = 2450, wave = 5, revives = 2, reason = "invasion" })
		t.expect(ok1).toBe(true)
		t.expect(ev1[1].score).toBe(2450)
		t.expect(ev1[1].wave).toBe(5)
		t.expect(ev1[1].revives).toBe(2)
		t.expect(ev1[1].reason).toBe("invasion")
		t.expect(Hiscores.valid({
			userId = "99",
			name = "Ace",
			score = ev1[1].score :: number,
			level = ev1[1].wave :: number,
			revives = ev1[1].revives :: number,
		})).toBe(true)
	end)

	it("rejects malformed snapshots without leaving playing", function()
		local bad: { any } = {
			nil,
			{ score = -1, wave = 1, revives = 0, reason = "lives" },
			{ score = 10.5, wave = 1, revives = 0, reason = "lives" },
			{ score = 0 / 0, wave = 1, revives = 0, reason = "lives" },
			{ score = math.huge, wave = 1, revives = 0, reason = "lives" },
			{ score = 100, wave = 0, revives = 0, reason = "lives" },
			{ score = 100, wave = 1.2, revives = 0, reason = "lives" },
			{ score = 100, wave = 1, revives = -1, reason = "lives" },
			{ score = 100, wave = 1, revives = 0.5, reason = "lives" },
			{ score = 100, wave = 1, revives = 0, reason = "timeout" },
		}
		for _, snap in bad do
			t.expect(RunEnd.validSnapshot(snap)).toBe(false)
			local s = RunEnd.new("pair", RunEnd.OFFER_TICKS)
			local ok, events = RunEnd.enterGameOver(s, snap)
			t.expect(ok).toBe(false)
			t.expect(#events).toBe(0)
			t.expect(s.phase).toBe("playing")
		end
	end)

	it(
		"builds a JSON-safe client view with nil-snapshot defaults and exact secondsLeft boundaries",
		function()
			local s = RunEnd.new("solo", 61)
			local playing = RunEnd.view(s, Prices.revive)
			t.expect(playing.phase).toBe("playing")
			t.expect(playing.reason).toBe(nil)
			t.expect(playing.score).toBe(0)
			t.expect(playing.wave).toBe(0)
			t.expect(playing.revives).toBe(0)
			t.expect(playing.secondsLeft).toBe(0)
			t.expect(playing.price).toBe("1 R$")
			t.expect(playing.canReturn).toBe(false)

			RunEnd.enterGameOver(s, { score = 1500, wave = 3, revives = 2, reason = "invasion" })
			local at61 = RunEnd.view(s, Prices.revive)
			t.expect(at61.phase).toBe("offer")
			t.expect(at61.reason).toBe("invasion")
			t.expect(at61.score).toBe(1500)
			t.expect(at61.wave).toBe(3)
			t.expect(at61.revives).toBe(2)
			t.expect(at61.secondsLeft).toBe(2) -- ceil(61 / 60)
			t.expect(at61.held).toBe(false)
			t.expect(at61.waitingReceipt).toBe(false)
			t.expect(at61.canReturn).toBe(false)

			RunEnd.step(s)
			t.expect(RunEnd.view(s, Prices.revive).secondsLeft).toBe(1) -- exact 60 -> 1

			s.timer = 1
			t.expect(RunEnd.view(s, Prices.revive).secondsLeft).toBe(1) -- exact 1 -> 1

			RunEnd.awaitReceipt(s)
			local waiting = RunEnd.view(s, Prices.revive)
			t.expect(waiting.held).toBe(true)
			t.expect(waiting.waitingReceipt).toBe(true)

			RunEnd.decline(s)
			local events = RunEnd.step(s)
			local over = RunEnd.view(s, Prices.revive)
			t.expect(over.phase).toBe("over")
			t.expect(over.secondsLeft).toBe(0)
			t.expect(over.canReturn).toBe(true)

			t.expect(type(serde.encode("json", s))).toBe("string")
			t.expect(type(serde.encode("json", over))).toBe("string")
			t.expect(type(serde.encode("json", events))).toBe("string")
		end
	)

	it("formats offerPrice and rankText without hardcoding prices", function()
		t.expect(RunEnd.offerPrice("live", nil, "9 R$")).toBe("9 R$")
		t.expect(RunEnd.offerPrice("test", { revives = 0 }, "9 R$")).toBe("9 R$ (TEST)")
		t.expect(RunEnd.offerPrice("closed", { revives = 0 }, "9 R$")).toBe("REVIVES UNAVAILABLE")
		t.expect(RunEnd.offerPrice("live", { revives = 1 }, "9 R$")).toBe("USE 1 HELD REVIVE")
		t.expect(RunEnd.offerPrice("live", { revives = 3 }, "9 R$")).toBe("USE 1 HELD REVIVE (3 HELD)")

		t.expect(RunEnd.rankText(false, nil, nil)).toBe("RANKING...")
		t.expect(RunEnd.rankText(true, 4, nil)).toBe("RANK #4")
		t.expect(RunEnd.rankText(true, nil, 10)).toBe("OUTSIDE TOP 10")
		t.expect(RunEnd.rankText(true, nil, nil)).toBe("UNRANKED")
	end)

	it("rejects unknown mode in RunEnd.new", function()
		local ok = pcall(function()
			RunEnd.new("arena" :: any)
		end)
		t.expect(ok).toBe(false)
	end)
end)
