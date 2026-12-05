--!strict
-- c0456: prints the exact 20 graduated.tsv rows (and the 20 lesson file paths to delete) for the
-- current checkout in `./zn lessons --graduate` order. Read-only.
local fold = require("./fold-lib")
local lessons = require("@znile/engine/lessons")
local process = require("@lune/process")

local DESTINATIONS: { [string]: string } = {
	["z-design/spec-design-correspondence"] = "graduated: z-nile/skills/z-design/checklists/feature.md # Design checklist: feature",
	["z-design/restated-rules-move-together"] = "graduated: z-nile/skills/z-design/checklists/chore.md # Design checklist: chore",
	["z-design/quote-other-preps-before-promising"] = "graduated: z-nile/skills/z-design/checklists/chore.md # Design checklist: chore",
	["z-design/prove-specs-pass-on-a-prototype"] = "graduated: z-nile/skills/z-design/checklists/feature.md # Design checklist: feature",
	["z-design/never-narrow-captured-scope"] = "graduated: z-nile/skills/z-design/checklists/feature.md # Design checklist: feature",
	["zz-test/seed-every-enumerated-case"] = "graduated: z-nile/skills/zz-test/SKILL.md ## Spec layout",
	["z-design/new-rules-migrate-existing-work"] = "graduated: z-nile/skills/z-design/checklists/chore.md # Design checklist: chore",
	["z-design/instructions-runnable-where-they-run"] = "graduated: z-nile/skills/z-design/checklists/chore.md # Design checklist: chore",
	["z-design/design-the-execution-window"] = "graduated: z-nile/skills/z-design/checklists/chore.md # Design checklist: chore",
	["zz-test/pin-call-site-arguments"] = "graduated: z-nile/skills/zz-test/SKILL.md ## Spec layout",
	["z-design/confirm-overrides-with-a-suite-run"] = "graduated: z-nile/skills/z-design/checklists/chore.md # Design checklist: chore",
	["zz-test/promoted-specs-pin-rules-not-sets"] = "graduated: z-nile/skills/zz-test/SKILL.md ## Spec layout",
	["z-design/rerun-skipped-checks-after-edits"] = "graduated: z-nile/skills/z-design/checklists/chore.md # Design checklist: chore",
	["z-design/reasoned-rows-claim-testable-reasons"] = "graduated: z-nile/skills/z-design/checklists/feature.md # Design checklist: feature",
	["zz-arch/one-reader-per-format"] = "graduated: z-nile/skills/zz-arch/SKILL.md ## Rules",
	["zz-arch/guard-no-is-explicit"] = "graduated: z-nile/skills/zz-arch/SKILL.md ## Rules",
	["zz-test/narrowing-pins-the-whole-file"] = "graduated: z-nile/skills/zz-test/SKILL.md ## Spec layout",
	["zz-test/refusals-tested-on-both-sides"] = "graduated: z-nile/skills/zz-test/SKILL.md ## Spec layout",
	["z-design/required-steps-on-every-path"] = "graduated: z-nile/skills/z-design/checklists/feature.md # Design checklist: feature",
	["z-design/specify-every-named-artifact"] = "graduated: z-nile/skills/z-design/checklists/feature.md # Design checklist: feature",
	-- Boundary fallbacks (#21-#23 at 2026-12-04 re-prep) in case citations shift by 1-2 items before execution:
	["z-design/results-land-on-every-path"] = "graduated: z-nile/skills/z-design/checklists/feature.md # Design checklist: feature",
	["zz-test/pin-fail-safes-where-they-act"] = "graduated: z-nile/skills/zz-test/SKILL.md ## Spec layout",
	["z-design/accepted-risks-checked-and-decided"] = "graduated: z-nile/skills/z-design/checklists/feature.md # Design checklist: feature",
}

local argIndex = if process.args[1] == "--" then 2 else 1
local mode = process.args[argIndex] or "--tsv"
local top = string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", "")
local tree = lessons.load(top)
local picked = fold.selectTop(tree, fold.TARGET_COUNT)

if #picked ~= fold.TARGET_COUNT then
	error(`expected {fold.TARGET_COUNT} eligible lessons, found {#picked}`, 0)
end

for _, c in picked do
	local reason = DESTINATIONS[c.id]
	if not reason then
		error(
			`no destination mapped for {c.id} ({#c.items} items): add it to DESTINATIONS and add its bullet`,
			0
		)
	end
	if mode == "--files" then
		local skill, slug = string.match(c.id, "^([^/]+)/(.+)$")
		print(`z-nile/skills/{skill}/lessons/{slug}.md`)
	else
		print(`{c.id}\t{c.title}\t{reason}\t{table.concat(c.items, ",")}`)
	end
end
