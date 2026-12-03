--!strict
-- c0460: build-time mutant tracking rule for ./zn finish. Pure: texts in, answers out, no reads.
local rounds = require("./rounds")

local mutants = {}

mutants.LINE = "Mutants: mutants.md"

export type Row = {
	n: number,
	cells: number,
	rule: string,
	case: string,
	mutant: string,
	result: string,
}

export type Input = {
	testPlan: string,
	risk: string?,
	paths: { string },
	file: string?,
	name: string,
}

local function trim(s: string): string
	return (string.gsub(s, "^%s*(.-)%s*$", "%1"))
end

-- Scans `## Test plan` outside fenced code blocks. Returns `(true, nil)` when a line (with optional `- ` marker)
-- trims to `Mutants: mutants.md`; `(false, hint)` when a near-miss line starts with `Mutants:` after stripping list
-- markers, backticks and `*`; and `(false, nil)` when no such line is present.
function mutants.carries(testPlan: string): (boolean, string?)
	local fenced = false
	local nearErr: string? = nil
	local norm = (string.gsub(testPlan, "\r\n", "\n"))
	norm = (string.gsub(norm, "\r", "\n"))
	for raw in string.gmatch(norm .. "\n", "([^\n]*)\n") do
		if string.match(raw, "^%s*```") or string.match(raw, "^%s*~~~") then
			fenced = not fenced
		elseif not fenced then
			local noList = trim((string.gsub(trim(raw), "^%-%s+", "")))
			if noList == mutants.LINE then
				return true, nil
			end
			local cleaned = trim((string.gsub(noList, "[`*]", "")))
			if string.sub(cleaned, 1, 8) == "Mutants:" then
				nearErr = "write exactly `Mutants: mutants.md`"
			end
		end
	end
	return false, nearErr
end

-- Splits one markdown table row on unescaped `|`, unescaping `\|` to `|`.
local function splitCells(line: string): { string }
	local parts: { string } = {}
	local buf: { string } = {}
	local escaped = false
	for i = 1, #line do
		local c = string.sub(line, i, i)
		if escaped then
			if c == "|" then
				table.insert(buf, "|")
			else
				table.insert(buf, "\\" .. c)
			end
			escaped = false
		elseif c == "\\" then
			escaped = true
		elseif c == "|" then
			table.insert(parts, table.concat(buf))
			buf = {}
		else
			table.insert(buf, c)
		end
	end
	if escaped then
		table.insert(buf, "\\")
	end
	table.insert(parts, table.concat(buf))
	if #parts > 0 and parts[1] == "" then
		table.remove(parts, 1)
	end
	if #parts > 0 and trim(parts[#parts]) == "" then
		table.remove(parts)
	end
	for i, cell in parts do
		parts[i] = trim(cell)
	end
	return parts
end

local function isSeparator(cells: { string }): boolean
	if #cells == 0 then
		return false
	end
	for _, cell in cells do
		if not string.match(cell, "^:?%-+:?$") then
			return false
		end
	end
	return true
end

local function isHeaderText(cells: { string }): boolean
	if #cells < 2 then
		return false
	end
	return string.lower(cells[1]) == "rule" and string.lower(cells[#cells]) == "result"
end

-- Parses the data rows of `mutants.md`, skipping header and `|---|` separator rows. A row with `cells ~= 4` keeps
-- `result = ""`.
function mutants.rows(text: string): { Row }
	local rawRows: { { cells: { string }, sep: boolean } } = {}
	local norm = (string.gsub(text, "\r\n", "\n"))
	norm = (string.gsub(norm, "\r", "\n"))
	for raw in string.gmatch(norm .. "\n", "([^\n]*)\n") do
		local line = trim(raw)
		if string.sub(line, 1, 1) == "|" then
			local cells = splitCells(line)
			if #cells > 0 then
				table.insert(rawRows, { cells = cells, sep = isSeparator(cells) })
			end
		end
	end
	local firstSep: number? = nil
	for idx, r in rawRows do
		if r.sep then
			firstSep = idx
			break
		end
	end
	local out: { Row } = {}
	local n = 0
	for idx, r in rawRows do
		if r.sep then
			continue
		end
		if firstSep and idx < firstSep then
			continue
		end
		if idx == 1 and not firstSep and isHeaderText(r.cells) then
			continue
		end
		n += 1
		local cells = r.cells
		if #cells == 4 then
			table.insert(out, {
				n = n,
				cells = 4,
				rule = cells[1],
				case = cells[2],
				mutant = cells[3],
				result = cells[4],
			})
		else
			table.insert(out, {
				n = n,
				cells = #cells,
				rule = cells[1] or "",
				case = cells[2] or "",
				mutant = cells[3] or "",
				result = "",
			})
		end
	end
	return out
end

local function isExemptPath(path: string): boolean
	if string.sub(path, -3) == ".md" then
		return true
	end
	if string.sub(path, -10) == ".spec.luau" then
		return true
	end
	if
		string.find("/" .. path, "/.tracker/", 1, true) ~= nil
		or string.find("/" .. path, "/.trackers/", 1, true) ~= nil
	then
		return true
	end
	return false
end

-- True when at least one path is neither `.md`, `*.spec.luau`, nor under a `.tracker` path segment.
function mutants.owed(paths: { string }): boolean
	for _, path in paths do
		if path ~= "" and not isExemptPath(path) then
			return true
		end
	end
	return false
end

-- Returns nil unless `carries` (or a near-miss line), `rounds.level(risk) ~= "easy"`, `owed(paths)`, and `mutants.md`
-- is missing, empty, malformed, or has a row whose `result ~= "killed"`.
function mutants.refusal(i: Input): string?
	local level = rounds.level(i.risk)
	if level == "easy" then
		return nil
	end
	if not mutants.owed(i.paths) then
		return nil
	end
	local armed, nearErr = mutants.carries(i.testPlan)
	if nearErr then
		return `finish: {i.name} Test plan has a misformatted Mutants line: {nearErr} (refused before mutants.md check)`
	end
	if not armed then
		return nil
	end
	if i.file == nil then
		return `finish: {i.name} owes mutants.md: write one row per behavioural rule with result killed`
	end
	local parsed = mutants.rows(i.file)
	if #parsed == 0 then
		return `finish: {i.name} owes mutants.md: mutants.md has no table rows`
	end
	for _, r in parsed do
		if r.cells ~= 4 then
			return `finish: {i.name} owes mutants.md: row {r.n} has {r.cells} cells: escape \`|\` as \`\\|\``
		end
		if r.result ~= "killed" then
			local got = if r.result == "" then "empty" else r.result
			return `finish: {i.name} owes mutants.md: row {r.n} ({r.rule}) is {got}; write a case under tests/ that kills it and set the row to killed`
		end
	end
	return nil
end

return mutants
