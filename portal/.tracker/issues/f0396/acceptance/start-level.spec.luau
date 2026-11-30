--!strict
-- f0396 AC1: Logic/StartLevel pure rules: PickmanBest DataStore wire format (decode, valid, choose), picker state and
-- stepping within 1..best, keyboard/gamepad keys disjoint from Carousel/Play/Board, slot layout, and readable text
-- (>= Card.MIN_TEXT) across every screen size.
local Board = require("@logic/Board")
local Card = require("@logic/Card")
local Carousel = require("@logic/Carousel")
local Play = require("@logic/Play")
local Prices = require("@arcade/Prices")
local StartLevel = require("@logic/StartLevel")
local t = require("@tests/lib/t")

local SCREENS =
	{ { 1920, 1080 }, { 1280, 720 }, { 1024, 768 }, { 844, 390 }, { 390, 844 }, { 320, 480 }, { 2560, 1080 } }

return t.spec("f0396 StartLevel", function(it)
	it("store, attribute and title match Pickman", function()
		t.expect(StartLevel.TITLE).toBe("pickman")
		t.expect(StartLevel.STORE).toBe("PickmanBest")
		t.expect(StartLevel.ATTRIBUTE).toBe("PickmanBest")
		t.expect(StartLevel.CHOOSE_WAIT).toBe(5)
		t.expect(table.isfrozen(StartLevel)).toBe(true)
		t.expect(table.isfrozen(StartLevel.KEYS)).toBe(true)
	end)

	it("decode turns missing or malformed records into best 1", function()
		t.expect(StartLevel.decode(nil)).toEqual({ best = 1 })
		t.expect(StartLevel.decode("bad")).toEqual({ best = 1 })
		t.expect(StartLevel.decode({})).toEqual({ best = 1 })
		t.expect(StartLevel.decode({ best = 0 })).toEqual({ best = 1 })
		t.expect(StartLevel.decode({ best = -3 })).toEqual({ best = 1 })
		t.expect(StartLevel.decode({ best = 2.5 })).toEqual({ best = 1 })
		t.expect(StartLevel.decode({ best = 0 / 0 })).toEqual({ best = 1 })
		t.expect(StartLevel.decode({ best = math.huge })).toEqual({ best = 1 })
		t.expect(StartLevel.decode({ best = 5 })).toEqual({ best = 5 })
		t.expect(StartLevel.decode({ best = 5, next = 3 })).toEqual({ best = 5, next = 3 })
		t.expect(StartLevel.decode({ best = 5, next = 0 })).toEqual({ best = 5 })
		t.expect(StartLevel.decode({ best = 5, next = "3" })).toEqual({ best = 5 })
	end)

	it("valid accepts only whole numbers in 1..best", function()
		t.expect(StartLevel.valid(1, 5)).toBe(1)
		t.expect(StartLevel.valid(5, 5)).toBe(5)
		t.expect(StartLevel.valid(3, 5)).toBe(3)
		for _, bad in { 0, -1, 6, 2.5, 0 / 0, math.huge, "3", true, {}, nil } :: { any } do
			t.expect(StartLevel.valid(bad, 5)).toBe(nil)
		end
		t.expect(StartLevel.valid(1, 0)).toBe(nil)
		t.expect(StartLevel.valid(1, 0 / 0)).toBe(nil)
	end)

	it("choose keeps whole 1..best and falls back to 1", function()
		local r = StartLevel.decode({ best = 5 })
		t.expect(StartLevel.choose(r, 4)).toEqual({ best = 5, next = 4 })
		t.expect(StartLevel.choose(r, 1)).toEqual({ best = 5, next = 1 })
		t.expect(StartLevel.choose(r, 5)).toEqual({ best = 5, next = 5 })
		for _, bad in { nil, 0, -2, 6, 2.5, "4", 0 / 0, math.huge, {} } :: { any } do
			t.expect(StartLevel.choose(r, bad)).toEqual({ best = 5, next = 1 })
		end
		t.expect(StartLevel.choose(StartLevel.decode(nil), 2)).toEqual({ best = 1, next = 1 })
	end)

	it("picker hides below best 2 and defaults to best with bounds", function()
		t.expect(StartLevel.picker(1, nil)).toEqual({ shown = false, level = 1, down = false, up = false })
		t.expect(StartLevel.picker(0, nil)).toEqual({ shown = false, level = 1, down = false, up = false })
		t.expect(StartLevel.picker(nil, nil)).toEqual({ shown = false, level = 1, down = false, up = false })
		t.expect(StartLevel.picker(4, nil)).toEqual({ shown = true, level = 4, down = true, up = false })
		t.expect(StartLevel.picker(4, 1)).toEqual({ shown = true, level = 1, down = false, up = true })
		t.expect(StartLevel.picker(4, 2)).toEqual({ shown = true, level = 2, down = true, up = true })
		t.expect(StartLevel.picker(4, 9)).toEqual({ shown = true, level = 4, down = true, up = false })
	end)

	it("step moves one level at a time within 1..best", function()
		t.expect(StartLevel.step(5, nil, -1)).toBe(4)
		t.expect(StartLevel.step(5, 4, -5)).toBe(3)
		t.expect(StartLevel.step(5, 1, -1)).toBe(1)
		t.expect(StartLevel.step(5, 3, 1)).toBe(4)
		t.expect(StartLevel.step(5, 4, 10)).toBe(5)
		t.expect(StartLevel.step(5, 5, 1)).toBe(5)
		t.expect(StartLevel.step(5, 3, 0)).toBe(3)
		t.expect(StartLevel.step(5, 3, 0 / 0)).toBe(3)
		t.expect(StartLevel.step(1, nil, 1)).toBe(1)
	end)

	it(
		"picker keys are clear of Carousel, Play and Board and sit between default and test purchase",
		function()
			t.expect(StartLevel.ACTION).toBe("PortalStartLevel")
			t.expect(StartLevel.PRIORITY > 2000).toBe(true)
			t.expect(StartLevel.PRIORITY < 3000).toBe(true)
			t.expect(StartLevel.ACTION ~= Carousel.ACTION).toBe(true)
			t.expect(StartLevel.ACTION ~= Play.ACTION).toBe(true)
			t.expect(StartLevel.ACTION ~= Board.ACTION).toBe(true)
			t.expect(StartLevel.keyStep("Q")).toBe(-1)
			t.expect(StartLevel.keyStep("Minus")).toBe(-1)
			t.expect(StartLevel.keyStep("KeypadMinus")).toBe(-1)
			t.expect(StartLevel.keyStep("DPadLeft")).toBe(-1)
			t.expect(StartLevel.keyStep("E")).toBe(1)
			t.expect(StartLevel.keyStep("Equals")).toBe(1)
			t.expect(StartLevel.keyStep("KeypadPlus")).toBe(1)
			t.expect(StartLevel.keyStep("DPadRight")).toBe(1)
			t.expect(StartLevel.keyStep("Return")).toBe(nil)
			t.expect(StartLevel.keyStep(123)).toBe(nil)
			for key in StartLevel.KEYS do
				t.expect(Carousel.KEYS[key]).toBe(nil)
				t.expect(Play.KEYS[key]).toBe(nil)
				t.expect((Board.KEYS :: any)[key]).toBe(nil)
			end
		end
	)

	it("buttonText formats PLAY LEVEL n for whole levels and PLAY otherwise", function()
		t.expect(StartLevel.buttonText(1)).toBe("PLAY LEVEL 1")
		t.expect(StartLevel.buttonText(12)).toBe("PLAY LEVEL 12")
		t.expect(StartLevel.buttonText(0)).toBe("PLAY")
		t.expect(StartLevel.buttonText(nil)).toBe("PLAY")
	end)

	it("slots lay out down, play and up without overlapping across the Buttons slot", function()
		local full = StartLevel.slots(false)
		t.expect(full.down.x).toBe(0)
		t.expect(full.down.y).toBe(0)
		t.expect(full.down.height).toBe(1)
		t.expect(full.play.x - (full.down.x + full.down.width)).toBeNear(StartLevel.GAP, 1e-9)
		t.expect(full.up.x - (full.play.x + full.play.width)).toBeNear(StartLevel.GAP, 1e-9)
		t.expect(full.up.x + full.up.width).toBeNear(1, 1e-9)
		local noted = StartLevel.slots(true)
		for _, k in { "down", "play", "up" } do
			t.expect((noted :: any)[k].y).toBe(0.5)
			t.expect((noted :: any)[k].height).toBe(0.5)
		end
	end)

	it("picker and button text stay at least Card.MIN_TEXT on every screen", function()
		local sale = `{Prices.struck} {Prices.price}`
		local label = StartLevel.buttonText(99)
		local smallest, where = math.huge, ""
		for _, sc in SCREENS do
			local box = Carousel.box(0, sc[1], sc[2])
			local width = box.width * (1 - 2 * Card.INSET)
			local height = box.height * Card.REGIONS.Buttons.height
			for _, noted in { false, true } do
				local slots = StartLevel.slots(noted)
				local lines = if noted then 1 else 2
				local pw = slots.play.width * width
				local ph = slots.play.height * height / lines
				local s1 = Card.textSize(label, pw, ph, false)
				if s1 < smallest then
					smallest, where = s1, `{label} noted={tostring(noted)} on {sc[1]}x{sc[2]}`
				end
				if not noted then
					local s2 = Card.textSize(sale, pw, ph, false)
					if s2 < smallest then
						smallest, where = s2, `{sale} on {sc[1]}x{sc[2]}`
					end
				end
				local aw = slots.down.width * width
				local ah = slots.down.height * height
				local s3 = Card.textSize("◀", aw, ah, false)
				if s3 < smallest then
					smallest, where = s3, `arrow noted={tostring(noted)} on {sc[1]}x{sc[2]}`
				end
			end
		end
		t.expect(where ~= "" and smallest >= Card.MIN_TEXT).toBe(true)
	end)
end)
