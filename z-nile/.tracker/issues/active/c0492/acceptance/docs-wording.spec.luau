--!strict
-- c0492 AC3: root .models.toml header comment and zz-rules/SKILL.md state the updated agy lineup
-- and drop the retired Gemini 3.8 Flash and Gemini 4 Argon wording.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function has(text: string, needle: string, where: string)
	if string.find(text, needle, 1, true) == nil then
		error(`{where} lacks: {needle}`, 2)
	end
end

local function absent(text: string, needle: string, where: string)
	if string.find(text, needle, 1, true) ~= nil then
		error(`{where} still says: {needle}`, 2)
	end
end

return t.spec("c0492 header comment and restated rule wording", function(it)
	it(
		"AC3: root .models.toml header comment describes the updated agy lineup and drops retired model names",
		function()
			local text = fs.readFile(`{TOP}/.models.toml`)
			has(
				text,
				"# agy (Antigravity) runs xlight on Gemini 4 Hydrogen (medium), light on Gemini 4 Hydrogen (high), heavy on Gemini 4 Neon (high), and",
				".models.toml"
			)
			has(
				text,
				"# ultra on Gemini 4 Carbon (high), and reviews with Gemini 4 Neon medium (review.light) and Gemini 4 Carbon medium (review.heavy),",
				".models.toml"
			)
			has(
				text,
				"# with zero extra-high (xhigh) anywhere: its ids carry the effort, so none is set.",
				".models.toml"
			)
			has(
				text,
				"# agy runs several models and a session runs one: z-nile reads the session's model from the transcript.jsonl that",
				".models.toml"
			)
			has(text, "same-model=yes", ".models.toml")
			absent(text, "Gemini 3.8 Flash", ".models.toml")
			absent(text, "Gemini 4 Argon", ".models.toml")
			absent(text, "gemini-3.8-flash-high", ".models.toml")
			absent(text, "gemini-4-argon-high", ".models.toml")
			absent(text, "gemini-4-hydrogen-xhigh", ".models.toml")
		end
	)

	it("AC3: zz-rules restates the updated agy review models", function()
		local text = fs.readFile(`{TOP}/z-nile/skills/zz-rules/SKILL.md`)
		has(text, "(agy reviews with Gemini 4 Neon and Gemini 4 Carbon)", "z-nile/skills/zz-rules/SKILL.md")
		absent(text, "Gemini 4 Argon", "z-nile/skills/zz-rules/SKILL.md")
		absent(text, "Gemini 3.8 Flash", "z-nile/skills/zz-rules/SKILL.md")
	end)
end)
