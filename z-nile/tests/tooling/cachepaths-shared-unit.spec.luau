--!strict
-- c0493 unit cases for cachepaths.sharedDirs edge cases (trailing-hyphen prefix rejected even before a delimiter).
local cachepaths = require("@tests/lib/cachepaths")
local t = require("@tests/lib/t")

local CACHE = "." .. "cache" -- spelled apart so c0049 never reads test data as a fixture dir

return t.spec("c0493 cachepaths.sharedDirs trailing-hyphen prefix", function(it)
	it("rejects trailing-hyphen prefixes even when followed by a valid delimiter", function()
		local derived = cachepaths.sharedDirs({
			["z-nile/engine/sample.luau"] = {
				[`local p = "{CACHE}/dash-" .. id`] = "trailing-hyphen prefix before closing quote",
				[`local q = "{CACHE}/dash-/" .. id`] = "trailing-hyphen prefix before slash",
				[`local ok = "{CACHE}/ok-dir/file"`] = "hyphen inside runtime folder name is allowed",
			},
		})
		t.expect(derived["dash-"]).toBe(nil)
		t.expect(derived["ok-dir"]).toBe(true)
	end)
end)
