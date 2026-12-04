--!strict
-- c0492 AC4 (updated by c0500): frozen pin fixtures stay byte-identical while models-pin-agy-ultra.expected.txt
-- satisfies structural modelspin invariants (all CLIs and activities, sorted non-empty agy session list, zero
-- xhigh, and no retired flash-high or argon-high ids) without hard-pinning current root .models.toml strings.
local fs = require("@lune/fs")
local models = require("@znile/engine/models")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local FIXTURES = `{TOP}/z-nile/tests/fixtures/models`
local FROZEN_TOML_SHA256 = "10ef778b859b72230687aaaf0909e4f521d11ed18b6de0052797a42b0e4024be"
local FROZEN_PIN_SHA256 = "f590901e79eedce49103cc523c929420cb2ac229120e05be8a68da72dba233dd"

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("c0492 pin fixture and frozen snapshots", function(it)
	it(
		"AC4: root-5e8f5eaa4.models.toml and models-pin.expected.txt stay frozen while models-pin-agy-ultra.expected.txt holds a valid zero-xhigh agy lineup",
		function()
			local frozenRaw = fs.readFile(`{FIXTURES}/root-5e8f5eaa4.models.toml`)
			local wantRaw = fs.readFile(`{FIXTURES}/models-pin.expected.txt`)
			t.expect(serde.hash("sha256", frozenRaw)).toBe(FROZEN_TOML_SHA256)
			t.expect(serde.hash("sha256", wantRaw)).toBe(FROZEN_PIN_SHA256)

			local ultraPin = fs.readFile(`{FIXTURES}/models-pin-agy-ultra.expected.txt`)
			t.expect(#ultraPin > 0).toBe(true)
			for _, cli in models.CLIS do
				t.expect(has(ultraPin, `cli {cli} `)).toBe(true)
			end
			for _, act in models.ACTIVITIES do
				t.expect(has(ultraPin, `activity {act} `)).toBe(true)
			end

			-- Extract agy's `  models <csv> needsSession=true` line and verify it is non-empty and sorted
			local agyStart = string.find(ultraPin, "cli agy subagents=false\n", 1, true)
			t.expect(agyStart ~= nil).toBe(true)
			local csv = string.match(ultraPin, "  models ([^%s]+) needsSession=true\n", agyStart :: number)
			t.expect(csv ~= nil and csv ~= "").toBe(true)
			local list = string.split(csv :: string, ",")
			t.expect(#list >= 2).toBe(true)
			local sorted = table.clone(list)
			table.sort(sorted)
			t.expect(list).toEqual(sorted)

			-- Zero xhigh and no retired flash-high or argon-high ids anywhere in the fixture
			t.expect(has(string.lower(ultraPin), "xhigh")).toBe(false)
			t.expect(has(ultraPin, "gemini-3.8-flash-high")).toBe(false)
			t.expect(has(ultraPin, "gemini-4-argon-high")).toBe(false)
		end
	)
end)
