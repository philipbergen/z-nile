--!strict
-- c0470 stand-in check: lives outside acceptance/ so `./zn done` never promotes it.
-- Copied into a throwaway tooling tree under z-nile/.cache/ by standin/run.sh and called from
-- setStatus's carried `prepared` block for every issue it stamps. Refuses if:
--   - light.overridesNone(doc) is false;
--   - the (a) copy reports any mismatch between Checked ACs (or Acceptance criteria before its
--     first ### when there is no ### Checked) and `check "ACn: ..."` lines in check.sh;
--   - the document holds a `## Test plan` list item or an `E<n>` entry outside an HTML comment.
local fs = require("@lune/fs")
local light = require("./light")

local standin = {}

local function stripComments(text: string): string
	return (string.gsub(text, "<!%-%-.-%-%->", ""))
end

local function isFence(line: string): boolean
	return string.match(line, "^%s*```") ~= nil or string.match(line, "^%s*~~~") ~= nil
end

-- Extract the first section matching `wantLevel` and lowercase `wantTitle`.
-- When `stopAnyHeading` is true, stops at any heading (used for Acceptance criteria before its first ###).
local function sectionLines(
	doc: string,
	wantLevel: number,
	wantTitle: string,
	stopAnyHeading: boolean
): (boolean, { string })
	local out: { string } = {}
	local active = false
	local found = false
	local fenced = false
	for line in string.gmatch(doc .. "\n", "([^\n]*)\n") do
		local fence = isFence(line)
		if fence then
			fenced = not fenced
		end
		local hashes, title = string.match(line, "^(#+)%s+(.-)%s*$")
		if not fenced and not fence and hashes then
			local level = #hashes
			if active then
				if stopAnyHeading or level <= wantLevel then
					break
				end
			elseif not found and level == wantLevel and string.lower(title or "") == wantTitle then
				active = true
				found = true
				continue
			end
		end
		if active and not fenced and not fence then
			table.insert(out, line)
		end
	end
	return found, out
end

-- Exact copy of f0461's rule (a) over already-loaded texts.
function standin.problemsA(doc: string, checkSh: string): { string }
	local clean = stripComments(doc)
	local hasChecked, lines = sectionLines(clean, 3, "checked", false)
	if not hasChecked then
		_, lines = sectionLines(clean, 2, "acceptance criteria", true)
	end
	local docSet: { [string]: boolean } = {}
	local docOrder: { string } = {}
	for _, line in lines do
		local ac = string.match(line, "^%s*[-*+]%s+%*?%*?(AC%d+)%*?%*?%s*:")
		if ac and not docSet[ac] then
			docSet[ac] = true
			table.insert(docOrder, ac)
		end
	end
	local checkSet: { [string]: boolean } = {}
	local checkOrder: { string } = {}
	for line in string.gmatch(checkSh .. "\n", "([^\n]*)\n") do
		local ac = string.match(line, '^%s*check%s+"(AC%d+):')
		if ac and not checkSet[ac] then
			checkSet[ac] = true
			table.insert(checkOrder, ac)
		end
	end
	local problems: { string } = {}
	for _, ac in docOrder do
		if not checkSet[ac] then
			table.insert(problems, `(a) {ac} is under ### Checked but check.sh has no check "{ac}: ..." line`)
		end
	end
	for _, ac in checkOrder do
		if not docSet[ac] then
			table.insert(problems, `(a) check.sh has check "{ac}: ..." but ### Checked has no {ac}`)
		end
	end
	return problems
end

function standin.problemsBD(doc: string): { string }
	local clean = stripComments(doc)
	local problems: { string } = {}
	local _, testPlan = sectionLines(clean, 2, "test plan", false)
	for _, line in testPlan do
		if string.match(line, "^%s*[-*+]%s+") then
			table.insert(problems, `(b) Test plan has a list item outside a comment: {line}`)
		end
	end
	local _, unknowns = sectionLines(clean, 2, "unknowns & experiments", false)
	for _, line in unknowns do
		local eid = string.match(line, "^%s*[-*+]%s+%*?%*?(E%d+)%f[%W]")
		if eid then
			table.insert(problems, `(d) Unknowns & experiments has {eid} outside a comment`)
		end
	end
	return problems
end

function standin.problems(doc: string, checkSh: string): { string }
	local out = standin.problemsA(doc, checkSh)
	if not light.overridesNone(doc) then
		table.insert(out, "(c) Regression guard: light.overridesNone is false")
	end
	for _, p in standin.problemsBD(doc) do
		table.insert(out, p)
	end
	return out
end

function standin.refusal(docPath: string, checkPath: string): string?
	local doc = if fs.isFile(docPath) then fs.readFile(docPath) else ""
	local checkSh = if fs.isFile(checkPath) then fs.readFile(checkPath) else ""
	local problems = standin.problems(doc, checkSh)
	if #problems == 0 then
		return nil
	end
	return table.concat(problems, "\n")
end

return standin
