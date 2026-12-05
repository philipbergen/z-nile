--!strict
-- c0456 AC1: promoted regression spec for the folded lessons in graduated.tsv.
-- Pins durable rules (not today's exact total row count, since later items add more rows).
-- Requires only @tests/lib/* and @lune/*; reads the real checkout read-only.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", "")

local DESIGN_CHECKLISTS: { [string]: string } = {
	["z-nile/skills/z-design/checklists/chore.md"] = "# Design checklist: chore",
	["z-nile/skills/z-design/checklists/defect.md"] = "# Design checklist: defect",
	["z-nile/skills/z-design/checklists/feature.md"] = "# Design checklist: feature",
}

local TARGET_SKILLS: { [string]: boolean } = {
	["z-design"] = true,
	["zz-arch"] = true,
	["zz-test"] = true,
}

type Row = {
	id: string,
	skill: string,
	slug: string,
	title: string,
	reason: string,
	items: { string },
}

local function splitLines(text: string): { string }
	if text == "" then
		return {}
	end
	local lines = string.split(text, "\n")
	if lines[#lines] == "" then
		table.remove(lines)
	end
	return lines
end

local function readLedger(): { Row }
	local path = `{TOP}/z-nile/skills/graduated.tsv`
	t.expect(fs.isFile(path)).toBe(true)
	local rows: { Row } = {}
	for n, line in splitLines(fs.readFile(path)) do
		local cols = string.split(line, "\t")
		t.expect(`line {n} cols={#cols}`).toBe(`line {n} cols=4`)
		local skill, slug = string.match(cols[1], "^([^/]+)/(.+)$")
		t.expect(skill ~= nil and slug ~= nil).toBe(true)
		local items: { string } = {}
		for item in string.gmatch(cols[4], "[^,]+") do
			table.insert(items, item)
		end
		t.expect(#items > 0).toBe(true)
		table.insert(rows, {
			id = cols[1],
			skill = skill :: string,
			slug = slug :: string,
			title = cols[2],
			reason = cols[3],
			items = items,
		})
	end
	return rows
end

local function hasHeading(text: string, section: string): boolean
	local prefix = section .. " ("
	for _, line in splitLines(text) do
		if line == section or string.sub(line, 1, #prefix) == prefix then
			return true
		end
	end
	return false
end

local function validSkillDestination(skill: string, reason: string): (string?, string?)
	local dest, section = string.match(reason, "^graduated: (%S+) (.+)$")
	if not dest or not section then
		return nil, nil
	end
	if skill == "z-design" then
		if DESIGN_CHECKLISTS[dest] == section then
			return dest, section
		end
		return nil, nil
	elseif skill == "zz-arch" then
		if
			dest == "z-nile/skills/zz-arch/SKILL.md"
			and (section == "## Rules" or section == "## Design checklist")
		then
			return dest, section
		end
		return nil, nil
	elseif skill == "zz-test" then
		if
			dest == "z-nile/skills/zz-test/SKILL.md"
			and string.sub(section, 1, 3) == "## "
			and #section > 3
		then
			return dest, section
		end
		return nil, nil
	end
	return nil, nil
end

return t.spec("c0456 top lessons folded into skills", function(it)
	it(
		"at least 20 lessons from z-design, zz-arch and zz-test are graduated into their skill destinations and their files are gone",
		function()
			local rows = readLedger()
			local skillGraduated = 0
			for _, row in rows do
				if
					TARGET_SKILLS[row.skill]
					and string.sub(row.reason, 1, #"graduated: z-nile/skills/")
						== "graduated: z-nile/skills/"
				then
					skillGraduated += 1
					local dest, section = validSkillDestination(row.skill, row.reason)
					t.expect(`{row.id}: {row.reason} valid={dest ~= nil}`)
						.toBe(`{row.id}: {row.reason} valid=true`)
					local destPath = `{TOP}/{dest :: string}`
					t.expect(fs.isFile(destPath)).toBe(true)
					t.expect(
						`{row.id}: heading {section} in {dest}={hasHeading(
							fs.readFile(destPath),
							section :: string
						)}`
					).toBe(`{row.id}: heading {section} in {dest}=true`)
					local lessonFile = `{TOP}/z-nile/skills/{row.skill}/lessons/{row.slug}.md`
					t.expect(`{row.id} file exists={fs.isFile(lessonFile)}`)
						.toBe(`{row.id} file exists=false`)
				end
			end
			t.expect(skillGraduated >= 20).toBe(true)
		end
	)

	it(
		"the four already-stated lessons and spec-design-correspondence are graduated with their destination rules present",
		function()
			local rows = readLedger()
			local byId: { [string]: Row } = {}
			for _, r in rows do
				byId[r.id] = r
			end
			local required = {
				{
					id = "z-design/spec-design-correspondence",
					dest = "z-nile/skills/z-design/checklists/feature.md",
					section = "# Design checklist: feature",
				},
				{
					id = "z-design/restated-rules-move-together",
					dest = "z-nile/skills/z-design/checklists/chore.md",
					section = "# Design checklist: chore",
				},
				{
					id = "z-design/new-rules-migrate-existing-work",
					dest = "z-nile/skills/z-design/checklists/chore.md",
					section = "# Design checklist: chore",
				},
				{
					id = "zz-arch/one-reader-per-format",
					dest = "z-nile/skills/zz-arch/SKILL.md",
					section = "## Rules",
				},
				{
					id = "zz-arch/guard-no-is-explicit",
					dest = "z-nile/skills/zz-arch/SKILL.md",
					section = "## Rules",
				},
			}
			for _, want in required do
				local row = byId[want.id]
				t.expect(`{want.id} in ledger={row ~= nil}`).toBe(`{want.id} in ledger=true`)
				local r = row :: Row
				t.expect(r.reason).toBe(`graduated: {want.dest} {want.section}`)
				local lessonPath = `{TOP}/z-nile/skills/{r.skill}/lessons/{r.slug}.md`
				t.expect(fs.isFile(lessonPath)).toBe(false)
			end

			-- Durable floor: feature.md (7 -> 13), chore.md (7 -> 11) and zz-test's Spec layout section (7 -> 12)
			local function countBulletsIn(text: string): number
				local n = 0
				for _, line in splitLines(text) do
					if string.sub(line, 1, 4) == "- **" then
						n += 1
					end
				end
				return n
			end
			local zzTest = fs.readFile(`{TOP}/z-nile/skills/zz-test/SKILL.md`)
			local specStart = string.find(zzTest, "## Spec layout", 1, true)
			local specEnd = if specStart
				then string.find(zzTest, "\n## ", (specStart :: number) + 1, true)
				else nil
			local specSection = if specStart
				then string.sub(
					zzTest,
					specStart :: number,
					if specEnd then (specEnd :: number) - 1 else #zzTest
				)
				else ""
			t.expect(countBulletsIn(fs.readFile(`{TOP}/z-nile/skills/z-design/checklists/feature.md`)) >= 12)
				.toBe(true)
			t.expect(countBulletsIn(fs.readFile(`{TOP}/z-nile/skills/z-design/checklists/chore.md`)) >= 10)
				.toBe(true)
			t.expect(countBulletsIn(specSection) >= 11).toBe(true)
		end
	)
end)
