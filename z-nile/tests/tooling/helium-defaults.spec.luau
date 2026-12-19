--!strict
-- c0669: the agy preset and .models.toml name Gemini Helium, and no live Gemini Hydrogen id is left.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function section(text: string, header: string): string
	local s = string.find(text, header .. "\n", 1, true)
	t.assert(s ~= nil, `missing {header}`)
	local e = string.find(text, "\n%[", (s :: number) + #header)
	return string.sub(text, s :: number, e or #text)
end

return t.spec("c0669: Helium model support", function(it)
	it("the agy preset names Helium and no Hydrogen", function()
		local models = fs.readFile(`{TOP}/z-nile/go/internal/setup/models.go`)
		t.expect(has(models, "gemini-4-hydrogen")).toBe(false)
		for _, row in
			{
				'"idea", Level: "all"',
				'"design", Level: "normal"',
				'"design", Level: "risky"',
				'"raft", Level: "normal"',
				'"raft", Level: "risky"',
				'"code", Level: "normal"',
				'"code", Level: "risky"',
				'"design-review", Level: "easy"',
				'"raft-review", Level: "easy"',
				'"final-review", Level: "easy"',
			}
		do
			t.expect(has(models, `Activity: {row}, CLI: "agy", Model: "gemini-helium-high"`)).toBe(true)
		end
		local agy = section(models, "[clis.agy]")
		t.expect(has(agy, 'light = { model = "gemini-helium-high" }')).toBe(true)
		t.expect(has(agy, 'heavy = { model = "gemini-helium-high" }')).toBe(true)
		local review = section(models, "[clis.agy.review]")
		t.expect(has(review, 'light = { model = "gemini-helium-high" }')).toBe(true)
	end)

	it(".models.toml names Helium for agent light and agy review light", function()
		local toml = fs.readFile(`{TOP}/.models.toml`)
		t.expect(has(toml, "gemini-4-hydrogen")).toBe(false)
		local agent = section(toml, "[clis.agent]")
		t.expect(has(agent, 'light = { model = "gemini-helium" }')).toBe(true)
		local review = section(toml, "[clis.agy.review]")
		t.expect(has(review, 'light = { model = "gemini-helium-medium" }')).toBe(true)
	end)
end)
