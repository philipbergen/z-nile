--!strict
-- c0474 AC4: frozen pin stays unchanged, models-pin-agy-ultra.expected.txt matches the new root table, and restoring
-- only the exact keys c0474 sets reproduces models-pin.expected.txt (nothing else moved).
local fs = require("@lune/fs")
local models = require("@znile/engine/models")
local modelspin = require("@tests/lib/modelspin")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local FIXTURES = `{TOP}/z-nile/tests/fixtures/models`
-- SHA-256 of the frozen 5e8f5eaa4 snapshot and its expected output (neither is edited by c0474).
local FROZEN_TOML_SHA256 = "10ef778b859b72230687aaaf0909e4f521d11ed18b6de0052797a42b0e4024be"
local FROZEN_PIN_SHA256 = "f590901e79eedce49103cc523c929420cb2ac229120e05be8a68da72dba233dd"

local function linesOf(text: string): { string }
	local out: { string } = {}
	for line in string.gmatch(text, "[^\n]+") do
		table.insert(out, line)
	end
	return out
end

local function sectionBounds(text: string, header: string): (number, number)
	local a, b = string.find(text, header, 1, true)
	if not a or not b then
		error(`missing section {header}`, 2)
	end
	local nextSec = string.find(text, "\n%[", b + 1)
	return a, (nextSec or (#text + 1)) - 1
end

local function replaceSectionKey(src: string, frozen: string, header: string, pattern: string): string
	local a1, e1 = sectionBounds(src, header)
	local a2, e2 = sectionBounds(frozen, header)
	local sec1 = string.sub(src, a1, e1)
	local sec2 = string.sub(frozen, a2, e2)
	local frozenLine = string.match(sec2, pattern)
	if not frozenLine then
		error(`missing pattern {pattern} in frozen {header}`, 2)
	end
	local replaced, n = string.gsub(sec1, pattern, frozenLine, 1)
	if n ~= 1 then
		error(`missing pattern {pattern} in root {header}`, 2)
	end
	return string.sub(src, 1, a1 - 1) .. replaced .. string.sub(src, e1 + 1)
end

local function replaceSection(src: string, frozen: string, header: string): string
	local a1, e1 = sectionBounds(src, header)
	local a2, e2 = sectionBounds(frozen, header)
	return string.sub(src, 1, a1 - 1) .. string.sub(frozen, a2, e2) .. string.sub(src, e1 + 1)
end

return t.spec("c0474 pin scope and frozen snapshot", function(it)
	it(
		"AC4: root-5e8f5eaa4.models.toml and models-pin.expected.txt stay frozen and only c0474 keys moved",
		function()
			local frozenRaw = fs.readFile(`{FIXTURES}/root-5e8f5eaa4.models.toml`)
			local wantRaw = fs.readFile(`{FIXTURES}/models-pin.expected.txt`)
			t.expect(serde.hash("sha256", frozenRaw)).toBe(FROZEN_TOML_SHA256)
			t.expect(serde.hash("sha256", wantRaw)).toBe(FROZEN_PIN_SHA256)

			local raw = fs.readFile(`{TOP}/.models.toml`)
			local restored = raw
			-- 1. agy block ([clis.agy] + [clis.agy.review])
			local fa = (string.find(frozenRaw, "\n%[clis%.agy%]\n") :: number) + 1
			local fb = string.find(frozenRaw, "\n%[activities%.idea%]", fa) :: number
			local la = (string.find(restored, "\n%[clis%.agy%]\n") :: number) + 1
			local lb = string.find(restored, "\n%[activities%.idea%]", la) :: number
			restored = string.sub(restored, 1, la - 1)
				.. string.sub(frozenRaw, fa, fb - 1)
				.. string.sub(restored, lb)
			-- 2. [clis.claude].ultra (only ultra line)
			restored = replaceSectionKey(restored, frozenRaw, "\n[clis.claude]\n", "\nultra = [^\n]+")
			-- 3. three roles' effort
			for _, role in { "idea-challenge", "design-challenge", "final-review" } do
				restored = replaceSectionKey(restored, frozenRaw, `\n[roles.{role}]\n`, "\neffort = [^\n]+")
			end
			-- 4. [activities.idea] and [activities.idea-challenge]
			restored = replaceSection(restored, frozenRaw, "\n[activities.idea]\n")
			restored = replaceSection(restored, frozenRaw, "\n[activities.idea-challenge]\n")
			-- 5. [activities.design].normal only
			restored = replaceSectionKey(restored, frozenRaw, "\n[activities.design]\n", "\nnormal = [^\n]+")
			-- 6. [activities.final-review].max_tokens only
			restored = replaceSectionKey(
				restored,
				frozenRaw,
				"\n[activities.final-review]\n",
				"\nmax_tokens = [^\n]+"
			)

			local got = modelspin.lines({ models.parse(restored, ".models.toml") })
			local want = linesOf(wantRaw)
			local first = 0
			for i = 1, math.max(#got, #want) do
				if got[i] ~= want[i] then
					first = i
					break
				end
			end
			t.expect(
				if first == 0
					then ""
					else `line {first}: got {tostring(got[first])}; want {tostring(want[first])}`
			).toBe("")
			t.expect(#got).toBe(#want)
		end
	)

	it("AC4: models-pin-agy-ultra.expected.txt matches the updated root .models.toml", function()
		local raw = fs.readFile(`{TOP}/.models.toml`)
		local layers = { models.parse(raw, ".models.toml") }
		local got = modelspin.lines(layers)
		local wantText = fs.readFile(`{FIXTURES}/models-pin-agy-ultra.expected.txt`)
		t.expect(string.find(wantText, "gemini-4-neon-medium", 1, true) ~= nil).toBe(true)
		t.expect(string.find(wantText, "gemini-4-hydrogen-xhigh", 1, true) == nil).toBe(true)
		local want = linesOf(wantText)
		local first = 0
		for i = 1, math.max(#got, #want) do
			if got[i] ~= want[i] then
				first = i
				break
			end
		end
		t.expect(
			if first == 0
				then ""
				else `line {first}: got {tostring(got[first])}; want {tostring(want[first])}`
		)
			.toBe("")
		t.expect(#got).toBe(#want)
	end)
end)
