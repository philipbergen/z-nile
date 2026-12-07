--!strict
-- c0527: Consolidated autonomy matrix in zz-rules and references from AGENTS.md, z-design, z-work, and zz-execute.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function read(path: string): string
	return fs.readFile(`{TOP}/{path}`)
end

local function sectionBody(text: string, heading: string): string
	local start = string.find(text, heading, 1, true)
	t.assert(start ~= nil, `missing heading: {heading}`)
	local after = (start :: number) + #heading
	local nextHeading = string.find(text, "\n## ", after, true)
	if nextHeading then
		return string.sub(text, after, nextHeading - 1)
	end
	return string.sub(text, after)
end

local function has(text: string, needle: string, where: string)
	t.assert(string.find(text, needle, 1, true) ~= nil, `{where} lacks: {needle}`)
end

return t.spec("c0527: consolidated autonomy matrix", function(it)
	it("zz-rules defines the Autonomy Matrix table with Tier 1, Tier 2, and Tier 3", function()
		local rules = read("z-nile/skills/zz-rules/SKILL.md")
		local matrix = sectionBody(rules, "## Autonomy Matrix")
		has(matrix, "| Tier |", "zz-rules Autonomy Matrix")
		has(matrix, "Tier 1", "zz-rules Autonomy Matrix")
		has(matrix, "Act autonomously", "zz-rules Autonomy Matrix")
		has(matrix, "reversible execution mechanics", "zz-rules Autonomy Matrix")
		has(matrix, "local naming", "zz-rules Autonomy Matrix")
		has(matrix, "test layout", "zz-rules Autonomy Matrix")
		has(matrix, "`depends_on` sequencing", "zz-rules Autonomy Matrix")
		has(matrix, "chore splits", "zz-rules Autonomy Matrix")
		has(matrix, "review tactics", "zz-rules Autonomy Matrix")

		has(matrix, "Tier 2", "zz-rules Autonomy Matrix")
		has(matrix, "./zn guess", "zz-rules Autonomy Matrix")
		has(matrix, "guess mode", "zz-rules Autonomy Matrix")
		has(matrix, "./zn approve", "zz-rules Autonomy Matrix")

		has(matrix, "Tier 3", "zz-rules Autonomy Matrix")
		has(matrix, "Hard stop", "zz-rules Autonomy Matrix")
		has(matrix, "interactive mode", "zz-rules Autonomy Matrix")
		has(matrix, "scope cuts", "zz-rules Autonomy Matrix")
		has(matrix, "missing credentials", "zz-rules Autonomy Matrix")
		has(matrix, ".models.toml", "zz-rules Autonomy Matrix")
	end)

	it("AGENTS.md, z-design, z-work, and zz-execute reference the Autonomy Matrix in zz-rules", function()
		local targets = {
			"AGENTS.md",
			"z-nile/skills/z-design/SKILL.md",
			"z-nile/skills/z-work/SKILL.md",
			"z-nile/skills/zz-execute/SKILL.md",
		}
		for _, path in targets do
			local text = read(path)
			has(text, "Autonomy Matrix", path)
			has(text, "zz-rules", path)
		end
	end)
end)
