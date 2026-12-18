--!strict
-- c0493 unit cases for cachepaths.sharedDirs edge cases (trailing-hyphen prefix rejected even before a delimiter).
local cachepaths = require("@tests/lib/cachepaths")
local t = require("@tests/lib/t")

local CACHE = "." .. "cache" -- spelled apart so c0049 never reads test data as a fixture dir

return t.spec("c0493 cachepaths.sharedDirs trailing-hyphen prefix", function(it)
	it("rejects trailing-hyphen prefixes even when followed by a valid delimiter", function()
		local derived = cachepaths.sharedDirs({
			["z-nile/tests/lib/sample.luau"] = {
				[`local p = "{CACHE}/dash-" .. id`] = "trailing-hyphen prefix before closing quote",
				[`local q = "{CACHE}/dash-/" .. id`] = "trailing-hyphen prefix before slash",
				[`local ok = "{CACHE}/ok-dir/file"`] = "hyphen inside runtime folder name is allowed",
			},
			-- c0524: the Go form, a filepath.Join argument of its own (GO_CACHE_DIR_PAT)
			["z-nile/go/internal/sample/sample.go"] = {
				[`p := filepath.Join(root, "{CACHE}", "go-dash-") + id`] = "trailing-hyphen prefix as a Go argument",
				[`q := filepath.Join(root, "{CACHE}", "go-ok-dir", "file")`] = "hyphen inside a Go folder argument is allowed",
			},
		})
		t.expect(derived["dash-"]).toBe(nil)
		t.expect(derived["ok-dir"]).toBe(true)
		t.expect(derived["go-dash-"]).toBe(nil)
		t.expect(derived["go-ok-dir"]).toBe(true)
	end)
end)
