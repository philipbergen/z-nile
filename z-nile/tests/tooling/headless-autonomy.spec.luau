--!strict
-- c0473: Headless autonomy bar.
-- Dispatched runs decide execution mechanics (ticket ordering, depends_on sequencing, chore splits, review tactics)
-- autonomously by recording each choice in guesses.md via `./zn guess` without halting, while continuing to
-- escalate scope changes, invariant violations, and missing credentials to $ZN_DISPATCH_DIR/questions.md or
-- `## Open to the human`.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function skill(name: string): string
	return fs.readFile(`{TOP}/z-nile/skills/{name}/SKILL.md`)
end

local function sectionBody(text: string, heading: string): string
	local start = string.find(text, heading, 1, true)
	if not start then
		error(`missing heading: {heading}`, 2)
	end
	local after = (start :: number) + #heading
	local nextHeading = string.find(text, "\n## ", after, true)
	if nextHeading then
		return string.sub(text, after, nextHeading - 1)
	end
	return string.sub(text, after)
end

local function has(text: string, needle: string, where: string)
	if string.find(text, needle, 1, true) == nil then
		error(`{where} lacks: {needle}`, 2)
	end
end

return t.spec("c0473: headless autonomy bar in skills", function(it)
	it(
		"zz-rules Headless section allows autonomous execution mechanics via ./zn guess without halting",
		function()
			local headless = sectionBody(skill("zz-rules"), "## Headless (under `./zn dispatch`)")
			has(headless, "ticket ordering", "zz-rules Headless")
			has(headless, "`depends_on` sequencing", "zz-rules Headless")
			has(headless, "chore splits", "zz-rules Headless")
			has(headless, "review tactics", "zz-rules Headless")
			has(headless, "guesses.md", "zz-rules Headless")
			has(headless, "./zn guess", "zz-rules Headless")
			has(headless, "without halting", "zz-rules Headless")
		end
	)

	it(
		"zz-rules Headless section still escalates scope changes, invariant violations, and missing credentials",
		function()
			local headless = sectionBody(skill("zz-rules"), "## Headless (under `./zn dispatch`)")
			has(headless, "scope change", "zz-rules Headless")
			has(headless, "invariant violation", "zz-rules Headless")
			has(headless, "missing credential", "zz-rules Headless")
			has(headless, "$ZN_DISPATCH_DIR/questions.md", "zz-rules Headless")
			has(headless, "## Open to the human", "zz-rules Headless")
			has(
				headless,
				"Never decide what you would ask the user, and never guess a ruling.",
				"zz-rules Headless"
			)
		end
	)

	it(
		"z-design clarifies that mechanical sequencing and review tactics use ./zn guess without halting",
		function()
			local design = skill("z-design")
			has(design, "review tactics", "z-design")
			has(design, "mechanical", "z-design")
			has(design, "./zn guess", "z-design")
			has(design, "without halting", "z-design")
			has(design, "$ZN_DISPATCH_DIR/questions.md", "z-design")
		end
	)

	it(
		"zz-review clarifies that review tactics and mechanical sequencing use ./zn guess without halting",
		function()
			local review = skill("zz-review")
			has(review, "review tactics", "zz-review")
			has(review, "mechanical", "zz-review")
			has(review, "./zn guess", "zz-review")
			has(review, "without halting", "zz-review")
			has(review, "scope", "zz-review")
			has(review, "invariant violation", "zz-review")
			has(review, "missing credential", "zz-review")
		end
	)
end)
