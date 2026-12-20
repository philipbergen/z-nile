--!strict
-- f0715 AC9: skills, README.md, and AGENTS.md document the concept-boundary rule (removing the ~1,500-line cap),
-- concept-coupled rafting, supporting chore layers, resilient raise-stop grouping, and cohort / tributary
-- prompting.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function read(rel: string): string
	return fs.readFile(`{TOP}/{rel}`)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("f0715 docs carry concept-coupled rafting rules", function(it)
	it("AC9: z-design and z-raft replace the 1,500-line cap with the concept-boundary rule", function()
		local design = read("z-nile/skills/z-design/SKILL.md")
		local raft = read("z-nile/skills/z-raft/SKILL.md")
		t.expect(has(design, "cap of about 1,500 lines")).toBe(false)
		t.expect(has(design, "one cohesive concept stays one ticket")).toBe(true)
		t.expect(has(raft, "one cohesive concept stays one ticket")).toBe(true)
		t.expect(has(raft, "supporting chore")).toBe(true)
		t.expect(
			has(
				raft,
				"A ticket that depends on another is not put in its raft: it is readied alone once that one has landed"
			)
		).toBe(false)
	end)

	it("AC9: z-idea documents --cohort and open same-tributary sibling prompt", function()
		local idea = read("z-nile/skills/z-idea/SKILL.md")
		t.expect(has(idea, "--cohort")).toBe(true)
		t.expect(has(idea, "cohort:")).toBe(true)
		t.expect(has(idea, "open backlog siblings in that tributary")).toBe(true)
	end)

	it(
		"AC9: z-work, z-ready, zz-rules, zz-review, README.md, and AGENTS.md document coupled packing, mixed chores, and salvage grouping",
		function()
			local rules = read("z-nile/skills/zz-rules/SKILL.md")
			t.expect(has(rules, "over-cap issue")).toBe(false)
			t.expect(has(rules, "supporting chore")).toBe(true)
			t.expect(has(rules, "cohort:")).toBe(true)
			t.expect(has(rules, "salvage-")).toBe(true)

			local review = read("z-nile/skills/zz-review/SKILL.md")
			t.expect(has(review, "salvage")).toBe(true)

			local work = read("z-nile/skills/z-work/SKILL.md")
			t.expect(has(work, "coupled")).toBe(true)

			local ready = read("z-nile/skills/z-ready/SKILL.md")
			t.expect(has(ready, "coupled")).toBe(true)

			local readme = read("z-nile/README.md")
			t.expect(has(readme, "One type per raft:")).toBe(false)
			t.expect(has(readme, "supporting chore")).toBe(true)

			local agents = read("AGENTS.md")
			t.expect(has(agents, "by default `./zn ready <issue>` readies each ticket alone")).toBe(false)
			t.expect(has(agents, "concept-coupled")).toBe(true)
			-- preserve c0476/agents-md.spec.luau anchor
			t.expect(has(agents, "ready <issue>` readies each ticket alone")).toBe(true)
		end
	)
end)
