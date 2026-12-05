--!strict
-- f0461 AC7: the issue template and z-design say what the check reads.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function slice(text: string, from: string, to: string): string
	local a = string.find(text, from, 1, true)
	local b = a and string.find(text, to, (a :: number) + #from, true)
	return if a and b then string.sub(text, a :: number, (b :: number) - 1) else ""
end

return t.spec("f0461 docs", function(it)
	it("the template's Unknowns comment gives the state rule", function()
		local tpl = fs.readFile(`{TOP}/z-nile/templates/issue/doc.md`)
		local comment = slice(tpl, "## Unknowns & experiments", "## Regression guard")
		for _, word in
			{
				"`run`",
				"`not run`",
				"`read`",
				"`reasoned`",
				"`Phase 1`",
				"exactly one",
				"bounded or exempt command",
			}
		do
			t.expect(string.find(comment, word, 1, true) ~= nil).toBe(true)
		end
		t.expect(
			string.find(slice(tpl, "## Test plan", "## Acceptance criteria"), "bare file name", 1, true)
				~= nil
		)
			.toBe(true)
	end)

	it("z-design step 3 runs check-design before each review round", function()
		local skill = fs.readFile(`{TOP}/z-nile/skills/z-design/SKILL.md`)
		local three = slice(skill, "## 3. Design each issue", "## 4. Write the executable acceptance")
		t.expect(string.find(three, "./zn check-design <id>", 1, true) ~= nil).toBe(true)
		t.expect(string.find(three, "before each design review round", 1, true) ~= nil).toBe(true)
	end)

	it("the lesson is gone and the ledger names where it went", function()
		t.expect(
			fs.isFile(`{TOP}/z-nile/skills/z-design/lessons/experiments-record-their-bounded-command.md`)
		)
			.toBe(false)
		-- c0456 override: z-design/spec-design-correspondence graduated into z-design/checklists/feature.md
		t.expect(fs.isFile(`{TOP}/z-nile/skills/z-design/lessons/spec-design-correspondence.md`)).toBe(false)
		local ledger = fs.readFile(`{TOP}/z-nile/skills/graduated.tsv`)
		local row = string.match(ledger, "[^\n]*experiments%-record%-their%-bounded%-command[^\n]*") or ""
		t.expect(string.find(row, "graduated: ./zn check-design (d)", 1, true) ~= nil).toBe(true)
		for _, id in { "c0278", "c0411", "c0249" } do
			t.expect(string.find(row, id, 1, true) ~= nil).toBe(true)
		end
		local specRow = string.match(ledger, "[^\n]*z%-design/spec%-design%-correspondence[^\n]*") or ""
		t.expect(
			string.find(
				specRow,
				"graduated: z-nile/skills/z-design/checklists/feature.md # Design checklist: feature",
				1,
				true
			) ~= nil
		).toBe(true)
	end)
end)
