--!strict
-- f0219 AC1: RunEnd revive offer state machine (solo and two-player, lives and invasion).
local RunEnd = require("@logic/RunEnd")
local t = require("@tests/lib/t")

local function kinds(events: { RunEnd.Event }): { string }
	local out = {}
	for _, e in events do
		table.insert(out, e.kind)
	end
	return out
end

local function stepMany(s: RunEnd.State, n: number): { RunEnd.Event }
	local all: { RunEnd.Event } = {}
	for _ = 1, n do
		for _, e in RunEnd.step(s) do
			table.insert(all, e)
		end
	end
	return all
end

local function snap(score: number, wave: number, revives: number, reason: RunEnd.Reason): RunEnd.Snapshot
	return { score = score, wave = wave, revives = revives, reason = reason }
end

local function expectSubmit(
	e: RunEnd.Event,
	run: number,
	score: number,
	wave: number,
	revives: number,
	reason: RunEnd.Reason
)
	t.expect(e.kind).toBe("Submit")
	t.expect(e.run).toBe(run)
	t.expect(e.score).toBe(score)
	t.expect(e.wave).toBe(wave)
	t.expect(e.revives).toBe(revives)
	t.expect(e.reason).toBe(reason)
end

return t.spec("f0219 offer", function(it)
	it("exports 60 Hz constants matching the 10 s offer, 30 s receipt wait, and input priorities", function()
		t.expect(RunEnd.TICK_RATE).toBe(60)
		t.expect(RunEnd.OFFER_TICKS).toBe(600)
		t.expect(RunEnd.RECEIPT_WAIT_TICKS).toBe(1800)
		t.expect(RunEnd.REVIVE_LIVES).toBe(3)
		t.expect(RunEnd.RETURN_PRIORITY).toBe(1000)
		t.expect(RunEnd.OFFER_PRIORITY).toBe(2000)
		t.expect(RunEnd.RETURN_PRIORITY < RunEnd.OFFER_PRIORITY).toBe(true)
		t.expect(RunEnd.OFFER_PRIORITY < 3000).toBe(true)
	end)

	it(
		"starts in playing with pending arrival, validates mode and offerTicks, and gates allowOffer",
		function()
			local s = RunEnd.new("solo")
			t.expect(s.mode).toBe("solo")
			t.expect(s.phase).toBe("playing")
			t.expect(s.arrival).toBe("pending")
			t.expect(s.offerTicks).toBe(0)
			for _, bad in { -1, 1.5, 0 / 0, math.huge, "600" :: any } do
				local ok = RunEnd.allowOffer(s, bad)
				t.expect(ok).toBe(false)
				t.expect(s.arrival).toBe("pending")
				t.expect(s.offerTicks).toBe(0)
				local ctorOk = pcall(function()
					RunEnd.new("solo", bad)
				end)
				t.expect(ctorOk).toBe(false)
			end
			local okZero, zeroEvents = RunEnd.allowOffer(s, 0)
			t.expect(okZero).toBe(true)
			t.expect(#zeroEvents).toBe(0)
			t.expect(s.arrival).toBe("allowed")
			t.expect(s.offerTicks).toBe(0)
			local ok600, ev600 = RunEnd.allowOffer(s, RunEnd.OFFER_TICKS)
			t.expect(ok600).toBe(true)
			t.expect(#ev600).toBe(0)
			t.expect(s.offerTicks).toBe(600)
			-- allowOffer rejects after refuse or leave
			local refused = RunEnd.new("solo")
			RunEnd.refuse(refused)
			t.expect((RunEnd.allowOffer(refused, 600))).toBe(false)
			local left = RunEnd.new("pair")
			RunEnd.leave(left)
			t.expect((RunEnd.allowOffer(left, 600))).toBe(false)
		end
	)

	it("holds a pre-arrival death until allowOffer or refuse settles", function()
		-- Case 1: allowOffer with >0 ticks opens the offer
		local allowPos = RunEnd.new("pair")
		local ok1, ev1 = RunEnd.enterGameOver(allowPos, snap(150, 2, 0, "lives"))
		t.expect(ok1).toBe(true)
		t.expect(#ev1).toBe(0)
		t.expect(allowPos.phase).toBe("offer")
		t.expect(allowPos.held).toBe(true)
		t.expect(allowPos.waitingArrival).toBe(true)
		t.expect(RunEnd.canReturn(allowPos)).toBe(false)
		-- step, hold, awaitReceipt, decline, revive are ignored while waitingArrival
		t.expect(#stepMany(allowPos, 20)).toBe(0)
		RunEnd.hold(allowPos, false)
		t.expect(allowPos.held).toBe(true)
		RunEnd.awaitReceipt(allowPos)
		t.expect(allowPos.waiting).toBe(0)
		t.expect(RunEnd.decline(allowPos)).toBe(false)
		t.expect((RunEnd.revive(allowPos))).toBe(false)
		local settled, offerEv = RunEnd.allowOffer(allowPos, RunEnd.OFFER_TICKS)
		t.expect(settled).toBe(true)
		t.expect(allowPos.waitingArrival).toBe(false)
		t.expect(allowPos.held).toBe(false)
		t.expect(allowPos.timer).toBe(600)
		t.expect(kinds(offerEv)).toEqual({ "Offer" })
		t.expect(offerEv[1].ticks).toBe(600)
		t.expect(offerEv[1].reason).toBe("lives")

		-- Case 2: allowOffer with 0 ticks finishes immediately with Submit + Retire
		local allowZero = RunEnd.new("pair")
		RunEnd.enterGameOver(allowZero, snap(220, 2, 0, "invasion"))
		local okZ, zEv = RunEnd.allowOffer(allowZero, 0)
		t.expect(okZ).toBe(true)
		t.expect(allowZero.phase).toBe("over")
		t.expect(kinds(zEv)).toEqual({ "Submit", "Retire" })
		expectSubmit(zEv[1], 1, 220, 2, 0, "invasion")

		-- Case 3: refuse discards pending death without Submit and retires in pair mode
		local denied = RunEnd.new("pair")
		RunEnd.enterGameOver(denied, snap(90, 1, 0, "lives"))
		local rEv = RunEnd.refuse(denied)
		t.expect(kinds(rEv)).toEqual({ "Retire" })
		t.expect(denied.submitted).toBe(true)
		t.expect(denied.waitingArrival).toBe(false)
		t.expect(RunEnd.canReturn(denied)).toBe(false)

		-- Case 4: leaving while waitingArrival emits Retire only (no unauthorized Submit)
		local leftPending = RunEnd.new("pair")
		RunEnd.enterGameOver(leftPending, snap(75, 1, 0, "lives"))
		local lEv = RunEnd.leave(leftPending)
		t.expect(kinds(lEv)).toEqual({ "Retire" })
		t.expect(leftPending.waitingArrival).toBe(false)
		t.expect(leftPending.submitted).toBe(false)
	end)

	it("offers a revive on both lives and invasion game over and clones the snapshot", function()
		for i = 1, 2 do
			local reason: RunEnd.Reason = if i == 1 then "lives" else "invasion"
			local s = RunEnd.new("solo", RunEnd.OFFER_TICKS)
			local input = snap(450, 2, 0, reason)
			local ok, events = RunEnd.enterGameOver(s, input)
			-- mutate caller table to verify clone
			input.score = 9999
			input.wave = 99
			t.expect(ok).toBe(true)
			t.expect(s.phase).toBe("offer")
			t.expect(s.timer).toBe(600)
			t.expect(kinds(events)).toEqual({ "Offer" })
			t.expect(events[1].ticks).toBe(600)
			t.expect(events[1].reason).toBe(reason)
			t.expect(RunEnd.canReturn(s)).toBe(false)
			t.expect(s.snapshot ~= nil and s.snapshot.score == 450 and s.snapshot.wave == 2).toBe(true)
			-- repeated enterGameOver during offer is ignored
			local again, againEvents = RunEnd.enterGameOver(s, snap(999, 9, 5, "lives"))
			t.expect(again).toBe(false)
			t.expect(#againEvents).toBe(0)
			t.expect(s.snapshot ~= nil and s.snapshot.score == 450).toBe(true)
		end
	end)

	it(
		"counts down 600 ticks and emits Submit (and Retire in pair mode) with full payload at expiry",
		function()
			local solo = RunEnd.new("solo", RunEnd.OFFER_TICKS)
			RunEnd.enterGameOver(solo, snap(120, 1, 0, "lives"))
			t.expect(#stepMany(solo, 599)).toBe(0)
			t.expect(solo.phase).toBe("offer")
			t.expect(solo.timer).toBe(1)
			local soloEnd = RunEnd.step(solo)
			t.expect(kinds(soloEnd)).toEqual({ "Submit" })
			expectSubmit(soloEnd[1], 1, 120, 1, 0, "lives")
			t.expect(solo.phase).toBe("over")
			t.expect(RunEnd.canReturn(solo)).toBe(true)
			t.expect(#stepMany(solo, 10)).toBe(0)

			local pair = RunEnd.new("pair", RunEnd.OFFER_TICKS)
			RunEnd.enterGameOver(pair, snap(340, 3, 1, "invasion"))
			t.expect(#stepMany(pair, 599)).toBe(0)
			local pairEnd = RunEnd.step(pair)
			t.expect(kinds(pairEnd)).toEqual({ "Submit", "Retire" })
			expectSubmit(pairEnd[1], 1, 340, 3, 1, "invasion")
			t.expect(pair.phase).toBe("over")
			t.expect(pair.submitted).toBe(true)
			t.expect(pair.retired).toBe(true)
			t.expect(RunEnd.canReturn(pair)).toBe(true)
			t.expect(#RunEnd.step(pair)).toBe(0)
		end
	)

	it("ignores hold and awaitReceipt outside offer", function()
		local s = RunEnd.new("solo", 10)
		RunEnd.hold(s, true)
		RunEnd.awaitReceipt(s)
		t.expect(s.held).toBe(false)
		t.expect(s.waiting).toBe(0)
		RunEnd.enterGameOver(s, snap(10, 1, 0, "lives"))
		RunEnd.decline(s)
		RunEnd.step(s)
		t.expect(s.phase).toBe("over")
		RunEnd.hold(s, true)
		RunEnd.awaitReceipt(s)
		t.expect(s.held).toBe(false)
		t.expect(s.waiting).toBe(0)
	end)

	it("holds the countdown while a purchase screen is open and resumes on release", function()
		local s = RunEnd.new("pair", 10)
		RunEnd.enterGameOver(s, snap(100, 1, 0, "lives"))
		t.expect(#stepMany(s, 4)).toBe(0)
		t.expect(s.timer).toBe(6)
		RunEnd.hold(s, true)
		t.expect(#stepMany(s, 50)).toBe(0)
		t.expect(s.timer).toBe(6)
		t.expect(s.held).toBe(true)
		RunEnd.hold(s, false)
		t.expect(s.held).toBe(false)
		t.expect(s.waiting).toBe(0)
		t.expect(#stepMany(s, 5)).toBe(0)
		local ended = RunEnd.step(s)
		t.expect(kinds(ended)).toEqual({ "Submit", "Retire" })
		expectSubmit(ended[1], 1, 100, 1, 0, "lives")
	end)

	it("hold(false) clears an active receipt wait", function()
		local s = RunEnd.new("pair", 5)
		RunEnd.enterGameOver(s, snap(200, 2, 0, "lives"))
		RunEnd.awaitReceipt(s)
		t.expect(s.waiting).toBe(1800)
		RunEnd.hold(s, false)
		t.expect(s.held).toBe(false)
		t.expect(s.waiting).toBe(0)
		t.expect(#stepMany(s, 4)).toBe(0)
		t.expect(kinds(RunEnd.step(s))).toEqual({ "Submit", "Retire" })
	end)

	it("bounds awaitReceipt to 1800 ticks so a missing receipt never stalls a match", function()
		local s = RunEnd.new("pair", 5)
		RunEnd.enterGameOver(s, snap(500, 4, 1, "lives"))
		RunEnd.awaitReceipt(s)
		t.expect(s.held).toBe(true)
		t.expect(s.waiting).toBe(1800)
		t.expect(#stepMany(s, 1799)).toBe(0)
		t.expect(s.held).toBe(true)
		t.expect(s.waiting).toBe(1)
		t.expect(s.timer).toBe(5)
		-- tick 1800 clears waiting and held without deducting timer
		t.expect(#RunEnd.step(s)).toBe(0)
		t.expect(s.waiting).toBe(0)
		t.expect(s.held).toBe(false)
		t.expect(s.timer).toBe(5)
		t.expect(#stepMany(s, 4)).toBe(0)
		t.expect(kinds(RunEnd.step(s))).toEqual({ "Submit", "Retire" })
	end)

	it("decline ends the offer on the next step even during awaitReceipt", function()
		local s = RunEnd.new("pair", RunEnd.OFFER_TICKS)
		t.expect(RunEnd.decline(s)).toBe(false)
		RunEnd.enterGameOver(s, snap(250, 2, 0, "invasion"))
		RunEnd.awaitReceipt(s)
		t.expect(RunEnd.decline(s)).toBe(true)
		t.expect(s.held).toBe(false)
		t.expect(s.waiting).toBe(0)
		t.expect(s.timer).toBe(1)
		local events = RunEnd.step(s)
		t.expect(kinds(events)).toEqual({ "Submit", "Retire" })
		expectSubmit(events[1], 1, 250, 2, 0, "invasion")
		t.expect(RunEnd.decline(s)).toBe(false)
	end)

	it("revives only during offer, supports dying again, and keeps one run id until final end", function()
		local s = RunEnd.new("pair", RunEnd.OFFER_TICKS)
		local bad, badEvents = RunEnd.revive(s)
		t.expect(bad).toBe(false)
		t.expect(#badEvents).toBe(0)

		RunEnd.enterGameOver(s, snap(300, 2, 0, "invasion"))
		RunEnd.awaitReceipt(s)
		local ok, revived = RunEnd.revive(s)
		t.expect(ok).toBe(true)
		t.expect(kinds(revived)).toEqual({ "Revive" })
		t.expect(s.phase).toBe("playing")
		t.expect(s.timer).toBe(0)
		t.expect(s.held).toBe(false)
		t.expect(s.waiting).toBe(0)
		t.expect(s.snapshot).toBe(nil)
		t.expect(s.submitted).toBe(false)
		t.expect(s.retired).toBe(false)

		-- second game over in the same run carries revives = 1
		local ok2 = RunEnd.enterGameOver(s, snap(950, 4, 1, "lives"))
		t.expect(ok2).toBe(true)
		RunEnd.decline(s)
		local finalEvents = RunEnd.step(s)
		t.expect(kinds(finalEvents)).toEqual({ "Submit", "Retire" })
		expectSubmit(finalEvents[1], 1, 950, 4, 1, "lives")

		local afterOver = RunEnd.revive(s)
		t.expect(afterOver).toBe(false)
	end)

	it("leave during offer submits and retires once in pair mode and only submits in solo mode", function()
		local midOffer = RunEnd.new("pair", RunEnd.OFFER_TICKS)
		RunEnd.enterGameOver(midOffer, snap(610, 3, 2, "lives"))
		local offerLeave = RunEnd.leave(midOffer)
		t.expect(kinds(offerLeave)).toEqual({ "Submit", "Retire" })
		expectSubmit(offerLeave[1], 1, 610, 3, 2, "lives")
		t.expect(midOffer.left).toBe(true)
		t.expect(RunEnd.canReturn(midOffer)).toBe(false)
		t.expect(#RunEnd.leave(midOffer)).toBe(0)
		t.expect(#RunEnd.step(midOffer)).toBe(0)

		local soloOffer = RunEnd.new("solo", RunEnd.OFFER_TICKS)
		RunEnd.enterGameOver(soloOffer, snap(310, 2, 1, "invasion"))
		local soloLeave = RunEnd.leave(soloOffer)
		t.expect(kinds(soloLeave)).toEqual({ "Submit" })
		expectSubmit(soloLeave[1], 1, 310, 2, 1, "invasion")
		t.expect(RunEnd.canReturn(soloOffer)).toBe(false)

		-- leaving after already over emits nothing and disables canReturn
		local alreadyOver = RunEnd.new("solo", 0)
		RunEnd.enterGameOver(alreadyOver, snap(80, 1, 0, "lives"))
		t.expect(RunEnd.canReturn(alreadyOver)).toBe(true)
		t.expect(#RunEnd.leave(alreadyOver)).toBe(0)
		t.expect(RunEnd.canReturn(alreadyOver)).toBe(false)
	end)

	it("leave during playing only retires in pair mode and emits nothing in solo mode", function()
		local midPlay = RunEnd.new("pair", RunEnd.OFFER_TICKS)
		local playLeave = RunEnd.leave(midPlay)
		t.expect(kinds(playLeave)).toEqual({ "Retire" })
		t.expect(midPlay.submitted).toBe(false)
		t.expect(midPlay.retired).toBe(true)
		t.expect(RunEnd.canReturn(midPlay)).toBe(false)
		t.expect(#RunEnd.leave(midPlay)).toBe(0)

		local soloLeave = RunEnd.new("solo", RunEnd.OFFER_TICKS)
		t.expect(#RunEnd.leave(soloLeave)).toBe(0)
	end)

	it("refuse ends without offer or submit in both modes and clears active offer state", function()
		local pair = RunEnd.new("pair", RunEnd.OFFER_TICKS)
		RunEnd.enterGameOver(pair, snap(400, 2, 0, "lives"))
		RunEnd.awaitReceipt(pair)
		local events = RunEnd.refuse(pair)
		t.expect(kinds(events)).toEqual({ "Retire" })
		t.expect(pair.phase).toBe("over")
		t.expect(pair.timer).toBe(0)
		t.expect(pair.held).toBe(false)
		t.expect(pair.waiting).toBe(0)
		t.expect(pair.refused).toBe(true)
		t.expect(pair.submitted).toBe(true)
		t.expect(RunEnd.canReturn(pair)).toBe(false)
		t.expect((RunEnd.enterGameOver(pair, snap(10, 1, 0, "lives")))).toBe(false)
		t.expect(#RunEnd.refuse(pair)).toBe(0)

		local solo = RunEnd.new("solo", RunEnd.OFFER_TICKS)
		t.expect(#RunEnd.refuse(solo)).toBe(0)
		t.expect(solo.phase).toBe("over")
		t.expect(solo.refused).toBe(true)
		t.expect(solo.submitted).toBe(true)
		t.expect(RunEnd.canReturn(solo)).toBe(false)
	end)

	it("with offerTicks 0 ends immediately on game over with Submit (and Retire in pair mode)", function()
		local solo = RunEnd.new("solo", 0)
		local ok, events = RunEnd.enterGameOver(solo, snap(0, 1, 0, "lives"))
		t.expect(ok).toBe(true)
		t.expect(solo.phase).toBe("over")
		t.expect(kinds(events)).toEqual({ "Submit" })
		expectSubmit(events[1], 1, 0, 1, 0, "lives")
		t.expect(RunEnd.canReturn(solo)).toBe(true)

		local pair = RunEnd.new("pair", 0)
		local ok2, events2 = RunEnd.enterGameOver(pair, snap(50, 2, 1, "invasion"))
		t.expect(ok2).toBe(true)
		t.expect(pair.phase).toBe("over")
		t.expect(kinds(events2)).toEqual({ "Submit", "Retire" })
		expectSubmit(events2[1], 1, 50, 2, 1, "invasion")
		t.expect(RunEnd.canReturn(pair)).toBe(true)
	end)
end)
