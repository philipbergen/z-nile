--!strict
-- Narrowed by c0558: drops the five-place name/order pins that f0550 removes. Attributes and published
-- names are derived from Places.NAMES so the same cases pass on today's five places and on f0550's
-- Portal+Games. Surviving rules stay here: Places.read reads attributes, 0/invalid means unpublished,
-- each answer is fresh and frozen, NAMES is frozen, an unknown name raises. f0550's places.spec takes
-- the new shape's exact pins and Places.game.
-- f0199 AC2: a place learns every place's id from attributes (arcade/architecture.md, Places and publishing):
-- `<Name>PlaceId` for each of Places.NAMES, where 0 means not published. Places (arcade/src/shared/Places.luau,
-- a config module outside Logic) is pure: the adapter passes the read (ServerScriptService:GetAttribute), and
-- every value goes through Travel's place-id check. The expected answers are written out here, never computed
-- with Travel.destination.
local Places = require("@shared/Places")
local Travel = require("@logic/Travel")
local t = require("@tests/lib/t")

-- a read over a table of attribute values that records every name it was asked for
local function reader(values: { [string]: any }): ((string) -> any, { string })
	local asked: { string } = {}
	return function(attribute: string): any
		table.insert(asked, attribute)
		return values[attribute]
	end,
		asked
end

local function count(places: { [any]: any }): number
	local n = 0
	for _ in places do
		n += 1
	end
	return n
end

local function attributesOf(names: { any }): { string }
	local out: { string } = {}
	for _, name in names do
		table.insert(out, name .. "PlaceId")
	end
	return out
end

return t.spec("f0199 place ids", function(it)
	it("NAMES is frozen, non-empty, and starts with Portal", function()
		t.expect(table.isfrozen(Places.NAMES)).toBe(true)
		t.expect(#Places.NAMES >= 1).toBe(true)
		t.expect(Places.NAMES[1]).toBe("Portal")
	end)

	it("each place's attribute is its name and PlaceId", function()
		for _, name in Places.NAMES do
			t.expect(Places.attribute(name :: any)).toBe(name .. "PlaceId")
		end
	end)

	it(
		"a name that is not a place raises, naming it, rather than reading an attribute nobody writes",
		function()
			-- names that are never a place on today's tree or on f0550's Portal+Games
			for _, bad in { "Lobby", "Game", "portal", "", "PortalPlaceId" } do
				local ok, err = pcall(Places.attribute, bad :: any)
				t.expect(ok).toBe(false)
				t.expect(string.find(tostring(err), `"{bad}"`, 1, true) ~= nil).toBe(true)
			end
		end
	)

	it("read reads each of NAMES' attributes once, in order, and nothing else", function()
		local read, asked = reader({ LobbyPlaceId = 7, GamePlaceId = 8 })
		Places.read(read)
		t.expect(asked).toEqual(attributesOf(Places.NAMES))
	end)

	it("a published place's id comes back under its name, as a number or as digits", function()
		local values: { [string]: any } = {}
		local expected: { [string]: number } = {}
		local goods: { any } = { 101, "202", 303, Travel.MAX_PLACE_ID, "505" }
		for i, name in Places.NAMES do
			local raw = goods[((i - 1) % #goods) + 1]
			values[name .. "PlaceId"] = raw
			expected[name] = if type(raw) == "number" then raw :: number else tonumber(raw) :: number
		end
		local places: any = Places.read((reader(values)))
		for name, id in expected do
			t.expect(places[name]).toBe(id)
		end
		t.expect(count(places)).toBe(#Places.NAMES)
	end)

	it("0 means not published, and so does a missing attribute or anything that is not a place id", function()
		local values: { [string]: any } = {}
		-- Portal unpublished; first other name (if any) published; rest missing or invalid
		values.PortalPlaceId = 0
		if Places.NAMES[2] ~= nil then
			values[Places.NAMES[2] .. "PlaceId"] = 4242
		end
		if Places.NAMES[3] ~= nil then
			values[Places.NAMES[3] .. "PlaceId"] = "0"
		end
		if Places.NAMES[4] ~= nil then
			values[Places.NAMES[4] .. "PlaceId"] = 1.5
		end
		-- further names (if any) stay missing
		local places: any = Places.read((reader(values)))
		t.expect(places.Portal).toBe(nil)
		if Places.NAMES[2] ~= nil then
			t.expect(places[Places.NAMES[2]]).toBe(4242)
			t.expect(count(places)).toBe(1)
		else
			t.expect(count(places)).toBe(0)
		end
		for i = 3, #Places.NAMES do
			t.expect(places[Places.NAMES[i]]).toBe(nil)
		end
	end)

	it("every value goes through the place-id check, for every place alone", function()
		-- the same non-ids f0061 lists for Travel.destination, and 2^53 (where tonumber rounds 2^53 + 1)
		local bads: { any } = {
			0,
			-1,
			1.5,
			0 / 0,
			math.huge,
			Travel.MAX_PLACE_ID + 2,
			"0",
			"",
			"12a",
			"-5",
			" 7",
			"1.5",
			"0x10",
			"1e3",
			"١٢٣",
			"9007199254740992",
			"9007199254740993",
			true,
			{},
		}
		local goods: { { any } } = {
			{ 1, 1 },
			{ "987654321", 987654321 },
			{ Travel.MAX_PLACE_ID, 9007199254740991 },
			{ "9007199254740991", 9007199254740991 },
		}
		for _, name in Places.NAMES do
			local attribute = name .. "PlaceId"
			for _, bad in bads do
				local places = Places.read((reader({ [attribute] = bad })))
				t.expect(`{name} {tostring(bad)}: {count(places)}`).toBe(`{name} {tostring(bad)}: 0`)
			end
			for _, good in goods do
				local places: any = Places.read((reader({ [attribute] = good[1] })))
				t.expect(`{name} {tostring(good[1])}: {tostring(places[name])}`)
					.toBe(`{name} {tostring(good[1])}: {tostring(good[2])}`)
				t.expect(count(places)).toBe(1)
			end
		end
	end)

	it("as checked in (every attribute 0), no place is published", function()
		local values: { [string]: any } = {}
		for _, attribute in attributesOf(Places.NAMES) do
			values[attribute] = 0
		end
		local places = Places.read((reader(values)))
		t.expect(count(places)).toBe(0)
	end)

	it(
		"every read gives a fresh, frozen answer: what was read once is never changed by a later read",
		function()
			local first = Places.read((reader({ PortalPlaceId = 11 })))
			local secondValues: { [string]: any } = { PortalPlaceId = 22 }
			if Places.NAMES[2] ~= nil then
				secondValues[Places.NAMES[2] .. "PlaceId"] = 33
			end
			local second: any = Places.read((reader(secondValues)))
			t.expect(table.isfrozen(first)).toBe(true)
			t.expect(table.isfrozen(second)).toBe(true)
			t.expect((first :: any).Portal).toBe(11)
			t.expect(second.Portal).toBe(22)
			if Places.NAMES[2] ~= nil then
				t.expect((first :: any)[Places.NAMES[2]]).toBe(nil)
				t.expect(second[Places.NAMES[2]]).toBe(33)
			end
		end
	)
end)
