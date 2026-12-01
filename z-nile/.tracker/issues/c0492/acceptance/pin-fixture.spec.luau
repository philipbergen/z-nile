--!strict
-- c0492 AC4: frozen pin fixtures stay byte-identical while models-pin-agy-ultra.expected.txt holds
-- the regenerated agy lineup with no retired ids.
local fs = require("@lune/fs")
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
		"AC4: root-5e8f5eaa4.models.toml and models-pin.expected.txt stay frozen while models-pin-agy-ultra.expected.txt holds the new agy lineup",
		function()
			local frozenRaw = fs.readFile(`{FIXTURES}/root-5e8f5eaa4.models.toml`)
			local wantRaw = fs.readFile(`{FIXTURES}/models-pin.expected.txt`)
			t.expect(serde.hash("sha256", frozenRaw)).toBe(FROZEN_TOML_SHA256)
			t.expect(serde.hash("sha256", wantRaw)).toBe(FROZEN_PIN_SHA256)

			local ultraPin = fs.readFile(`{FIXTURES}/models-pin-agy-ultra.expected.txt`)
			t.expect(
				has(
					ultraPin,
					"  models gemini-4-carbon-high,gemini-4-carbon-medium,gemini-4-hydrogen-high,gemini-4-hydrogen-medium,gemini-4-neon-high,gemini-4-neon-medium needsSession=true"
				)
			).toBe(true)
			t.expect(has(ultraPin, "gemini-4-hydrogen-medium")).toBe(true)
			t.expect(has(ultraPin, "gemini-4-carbon-medium")).toBe(true)
			t.expect(has(ultraPin, "gemini-3.8-flash-high")).toBe(false)
			t.expect(has(ultraPin, "gemini-4-argon-high")).toBe(false)
			t.expect(has(ultraPin, "gemini-4-hydrogen-xhigh")).toBe(false)
		end
	)
end)
