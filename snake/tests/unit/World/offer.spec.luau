--!strict
local World = require("@logic/World")
local t = require("@tests/lib/t")

return t.spec("World.Offer unit", function(it)
	it("exposes constants and ignores duplicate decline/left after gameover", function()
		local Offer = World.Offer
		t.expect(Offer.OFFER_SECONDS).toBe(10)
		t.expect(Offer.AWAIT_SECONDS).toBe(30)
		t.expect(Offer.LEAVE_WINDOW).toBe(90)

		local o = Offer.new("solo")
		Offer.allow(o)
		Offer.onOver(o, 120, 2)
		local ev1 = Offer.decline(o)
		t.expect(#ev1).toBe(1)
		t.expect(ev1[1].kind).toBe("GameOver")
		t.expect(#Offer.decline(o)).toBe(0)
		t.expect(#Offer.left(o)).toBe(0)
	end)

	it("resets awaitTimer cleanly when hold is released and keeps rank isolated per run", function()
		local Offer = World.Offer
		local o = Offer.new("arena")
		Offer.allow(o)
		Offer.onOver(o, 50, 1)
		Offer.awaitReceipt(o)
		t.expect(o.awaiting).toBe(true)
		t.expect(o.holding).toBe(true)
		Offer.hold(o, false)
		t.expect(o.awaiting).toBe(false)
		t.expect(o.holding).toBe(false)

		local view: World.RankView = { over = 0 }
		view = Offer.hearRank(view, 1, 5, false)
		local wasOver = false
		view, wasOver = Offer.follow(view, true, wasOver)
		t.expect(Offer.shownRank(view, true)).toBe("ALL-TIME #5")
		view, wasOver = Offer.follow(view, false, wasOver)
		view, wasOver = Offer.follow(view, true, wasOver)
		t.expect(Offer.shownRank(view, true)).toBe(nil)
	end)

	it("renders overlay prompt variants for going and cooling trips", function()
		local Offer = World.Offer
		local o = Offer.new("solo")
		Offer.onOver(o, 10, 1)
		local going = Offer.overlay(o, { phase = "going", configured = true }, nil, nil)
		t.expect(going.prompt).toBe("RETURNING TO THE PORTAL...")
		t.expect(going.tap).toBe(false)
		local cooling = Offer.overlay(o, { phase = "cooling", configured = true }, nil, nil)
		t.expect(cooling.prompt).toBe("Could not return. Try again in a moment.")
		t.expect(cooling.tap).toBe(false)
	end)
end)
