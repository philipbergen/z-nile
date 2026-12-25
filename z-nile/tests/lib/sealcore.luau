--!strict
-- Pure contract, approval, openlist, guesses, trace, and item-path helpers for seal.luau (c0557).
-- Zero Engine Luau imports and zero while/repeat loops (zz-arch rules 1, 3-9).
local fs = require("@lune/fs")
local serde = require("@lune/serde")
local testprojects = require("./testprojects")

local sealcore = {}

export type Item = {
	id: string,
	kind: string,
	state: string,
	dir: string,
	doc: string,
	slug: string,
	root: string,
}

export type ClaimRow = {
	rawClaim: string,
	claimId: string,
	design: string,
	test: string,
	code: string,
}

export type SourceRow = {
	file: string,
	claims: string,
}

export type ParsedTable = {
	raftId: string?,
	commit: string?,
	claims: { ClaimRow },
	sources: { SourceRow },
}

export type Verdict = {
	state: string,
	changed: { string },
	err: string?,
}

type Parts = { [string]: string }
type ApprovalRow = { when: string, who: string, hash: string, parts: Parts }

local APPROVAL_FILE = "approval.md"
local GUESSES_FILE = "guesses.md"
local CONTRACT_HEADS = { "Problem", "Solution", "Design", "Acceptance criteria", "Test plan" }
local HEX = string.rep("%x", 64)
local WHEN = "%d%d%d%d%-%d%d%-%d%dT%d%d:%d%d:%d%dZ"
local APPROVAL_HEADER = "# approval\nwhen\twho\thash\tparts\n"
local RULED = "Ruled %(user, %d%d%d%d%-%d%d%-%d%d%):"
local GUESS_HEADER = "# guesses"
local GUESS_STEPS = { "design", "raft", "build" }
local GUESS_CHOSE = " Chose: "
local GUESS_WHY = " Why: "
local GUESS_DAY = "^%d%d%d%d%-%d%d%-%d%d$"

local function sha256(text: string): string
	return serde.hash("sha256", text)
end

local function trim(s: string): string
	return string.match(s, "^%s*(.-)%s*$") or ""
end

local function normalizeInline(s: string): string
	local collapsed = string.gsub(trim(s), "%s+", " ")
	local safePipes = string.gsub(collapsed, "|", "/")
	return safePipes
end

local function normalizeContract(text: string): string
	local n = (string.gsub(text, "\r\n", "\n"))
	n = (string.gsub(n, "\r", "\n"))
	if n ~= "" and string.sub(n, -1) ~= "\n" then
		n ..= "\n"
	end
	return n
end

local function canonCheck(text: string): string
	local n = normalizeContract(text)
	n = (string.gsub(n, "/issues/active/", "/issues/"))
	n = (string.gsub(n, "/issues/done/", "/issues/"))
	n = (string.gsub(n, "/rafts/active/", "/rafts/"))
	n = (string.gsub(n, "/rafts/done/", "/rafts/"))
	return n
end

local function contractLinesOf(text: string): { string }
	local out: { string } = {}
	for line in string.gmatch(text .. "\n", "(.-)\n") do
		table.insert(out, line)
	end
	if #out > 0 and out[#out] == "" then
		table.remove(out)
	end
	return out
end

local function bodyOf(text: string, heading: string): string
	local lines = contractLinesOf(text)
	local start: number? = nil
	for i, line in lines do
		if line == "## " .. heading then
			start = i
			break
		end
	end
	if not start then
		return ""
	end
	local acc: { string } = {}
	for i = start + 1, #lines do
		if string.sub(lines[i], 1, 3) == "## " then
			break
		end
		table.insert(acc, lines[i])
	end
	return table.concat(acc, "\n")
end

local function designText(doc: string): string
	local text = normalizeContract(doc)
	local chunks: { string } = {}
	for _, heading in CONTRACT_HEADS do
		table.insert(chunks, `## {heading}\n{bodyOf(text, heading)}`)
	end
	return normalizeContract(table.concat(chunks, "\n"))
end

function sealcore.contractWho(name: string): string
	local n = (string.gsub(name, "[\t\r\n]", " "))
	n = (string.gsub(n, "^%s+", ""))
	n = (string.gsub(n, "%s+$", ""))
	return n
end

local function partRank(name: string): number
	if name == "design" then
		return 0
	end
	if name == "check.sh" then
		return 1
	end
	if name == "guesses" then
		return 2
	end
	if name == "risk" then
		return 2.5
	end
	return 3
end

local function byPartName(a: string, b: string): boolean
	local ra, rb = partRank(a), partRank(b)
	if ra ~= rb then
		return ra < rb
	end
	return a < b
end

local function orderParts(parts: Parts): { string }
	local names: { string } = {}
	for name in parts do
		table.insert(names, name)
	end
	table.sort(names, byPartName)
	return names
end

local function buildContract(
	doc: string,
	check: string,
	specs: { [string]: string },
	guessesText: string?
): (Parts?, string?)
	local parts: Parts = {
		design = designText(doc),
		["check.sh"] = canonCheck(check),
	}
	for name, text in specs do
		if
			name == ""
			or name == "design"
			or name == "check.sh"
			or name == "guesses"
			or name == "risk"
			or string.match(name, "[=;\r\n]")
		then
			return nil, `a spec path cannot be hashed: "{name}"`
		end
		parts[name] = normalizeContract(text)
	end
	local front = (string.match(doc, "^%-%-%-\n(.-)\n%-%-%-") or "") .. "\n"
	local risk = string.match("\n" .. front, "\nrisk:[ ]*([^\n]-)[ ]*\n")
	if risk ~= nil and risk ~= "" and risk ~= "normal" then
		parts.risk = risk
	end
	if guessesText and normalizeContract(guessesText) ~= "" then
		parts.guesses = normalizeContract(guessesText)
	end
	return parts, nil
end

local function hashParts(parts: Parts): string
	local chunks: { string } = {}
	for _, name in orderParts(parts) do
		local text = parts[name]
		table.insert(chunks, `{name}\n{tostring(#text)}\n{text}`)
	end
	return sha256(table.concat(chunks, "\n"))
end

local function partHashes(parts: Parts): Parts
	local out: Parts = {}
	for name, text in parts do
		out[name] = sha256(text)
	end
	return out
end

-- Computes the SHA-256 contract digest using sealcore's canonical CONTRACT_HEADS list.
-- When riskOverride is given, it replaces the frontmatter risk field for tests that pass risk explicitly.
function sealcore.contractHash(
	doc: string,
	check: string,
	specs: { [string]: string }?,
	guessesText: string?,
	riskOverride: string?
): (string?, string?)
	local parts, err = buildContract(doc, check, specs or {}, guessesText)
	if not parts then
		return nil, err
	end
	if riskOverride ~= nil then
		if riskOverride ~= "" and riskOverride ~= "normal" then
			parts.risk = riskOverride
		else
			parts.risk = nil :: any
		end
	end
	return hashParts(parts), nil
end

local function encodeParts(hashes: Parts): (string?, string?)
	local bits: { string } = {}
	for _, name in orderParts(hashes) do
		local hash = hashes[name]
		if not string.match(hash, "^" .. HEX .. "$") then
			return nil, `part {name} is not a sha256`
		end
		if string.match(name, "[=;\r\n]") then
			return nil, `part name "{name}" cannot be recorded`
		end
		table.insert(bits, `{name}={hash}`)
	end
	return table.concat(bits, ";"), nil
end

local function decodeParts(cell: string): (Parts?, string?)
	if cell == "" then
		return nil, "parts is empty"
	end
	local out: Parts = {}
	for bit in string.gmatch(cell, "[^;]+") do
		local name, hash = string.match(bit, "^([^=]+)=(" .. HEX .. ")$")
		if not name or not hash then
			return nil, `parts has a bad entry "{bit}"`
		end
		if out[name] then
			return nil, `parts repeats {name}`
		end
		out[name] = hash
	end
	return out, nil
end

local function renderApproval(rows: { ApprovalRow }): string
	local lines = { "# approval", "when\twho\thash\tparts" }
	for _, row in rows do
		local cell = encodeParts(row.parts)
		table.insert(lines, `{row.when}\t{row.who}\t{row.hash}\t{cell :: string}`)
	end
	return table.concat(lines, "\n") .. "\n"
end

-- Renders a single-row approval.md document using sealcore's canonical CONTRACT_HEADS list.
function sealcore.approvalRecord(
	doc: string,
	check: string,
	specs: { [string]: string }?,
	guessesText: string?,
	when: string,
	who: string,
	riskOverride: string?
): (string?, string?)
	local parts, err = buildContract(doc, check, specs or {}, guessesText)
	if not parts then
		return nil, err
	end
	if riskOverride ~= nil then
		if riskOverride ~= "" and riskOverride ~= "normal" then
			parts.risk = riskOverride
		else
			parts.risk = nil :: any
		end
	end
	return renderApproval({
		{
			when = when,
			who = who,
			hash = hashParts(parts),
			parts = partHashes(parts),
		},
	}),
		nil
end

local function parseApproval(text: string): ({ ApprovalRow }?, string?)
	local norm = normalizeContract(text)
	if string.sub(norm, 1, #APPROVAL_HEADER) ~= APPROVAL_HEADER then
		return nil, "the first lines must be the approval header"
	end
	local rows: { ApprovalRow } = {}
	local rest = string.sub(norm, #APPROVAL_HEADER + 1)
	if rest == "" then
		return nil, "approval has no row"
	end
	for line in string.gmatch(rest, "(.-)\n") do
		if line ~= "" then
			local when, who, hash, cell = string.match(line, "^([^\t]*)\t([^\t]*)\t([^\t]*)\t([^\t]*)$")
			if not when then
				return nil, `a row is not four tab-separated fields: "{line}"`
			end
			if not string.match(when :: string, "^" .. WHEN .. "$") then
				return nil, `when is not UTC: "{when}"`
			end
			if who == "" then
				return nil, "who is empty"
			end
			if not string.match(hash :: string, "^" .. HEX .. "$") then
				return nil, "hash is not a sha256"
			end
			local parts, err = decodeParts(cell :: string)
			if not parts then
				return nil, err
			end
			table.insert(
				rows,
				{ when = when :: string, who = who :: string, hash = hash :: string, parts = parts }
			)
		end
	end
	if #rows == 0 then
		return nil, "approval has no row"
	end
	return rows, nil
end

local function changedParts(row: ApprovalRow, parts: Parts): { string }
	if row.hash == hashParts(parts) then
		return {}
	end
	local now = partHashes(parts)
	local names: { [string]: boolean } = {}
	for name in now do
		names[name] = true
	end
	for name in row.parts do
		names[name] = true
	end
	local list: { string } = {}
	for name in names do
		if now[name] ~= row.parts[name] then
			table.insert(list, name)
		end
	end
	table.sort(list, byPartName)
	if #list == 0 then
		table.insert(list, "contract")
	end
	return list
end

local function guessFieldProblem(name: string, value: string): string?
	if string.match(value, "^%s*$") then
		return `{name} is empty`
	end
	if string.find(value, "[\r\n]") then
		return `{name} has a line break`
	end
	if string.find(value, GUESS_CHOSE, 1, true) or string.find(value, GUESS_WHY, 1, true) then
		return `{name} holds a mark ("{GUESS_CHOSE}" or "{GUESS_WHY}")`
	end
	return nil
end

local function parseGuesses(text: string): (boolean, string?)
	local norm = (string.gsub(text, "\r\n", "\n"))
	local lines: { string } = {}
	for line in string.gmatch(norm .. "\n", "(.-)\n") do
		table.insert(lines, line)
	end
	for at = #lines, 1, -1 do
		if lines[at] ~= "" then
			break
		end
		lines[at] = nil
	end
	if lines[1] ~= GUESS_HEADER then
		return false, `the first line must be "{GUESS_HEADER}"`
	end
	local count = 0
	for i = 2, #lines do
		local line = lines[i]
		local n, step, when, rest = string.match(line, "^%- G(%d+) %((%a+), ([%d%-]+)%): (.*)$")
		if not n then
			return false, `line {i} is not a guess: "{line}"`
		end
		if tonumber(n) ~= count + 1 or n ~= tostring(count + 1) then
			return false, `line {i} is G{n}, expected G{count + 1}`
		end
		if table.find(GUESS_STEPS, step :: string) == nil then
			return false, `G{n} has an unknown step "{step}"`
		end
		if not string.match(when :: string, GUESS_DAY) then
			return false, `G{n}'s date is not YYYY-MM-DD`
		end
		local body = rest :: string
		local c = string.find(body, GUESS_CHOSE, 1, true)
		local w = c and string.find(body, GUESS_WHY, c + #GUESS_CHOSE, true)
		if not c or not w then
			return false, `G{n} needs "{GUESS_CHOSE}" and then "{GUESS_WHY}"`
		end
		local open = string.sub(body, 1, c - 1)
		local chose = string.sub(body, c + #GUESS_CHOSE, w - 1)
		local why = string.sub(body, w + #GUESS_WHY)
		for name, value in { open = open, chose = chose, why = why } :: { [string]: string } do
			local problem = guessFieldProblem(name, value)
			if problem then
				return false, `G{n}: {problem}`
			end
		end
		count += 1
	end
	return true, nil
end

local function bulletId(line: string): string?
	local stem, qid = string.match(line, "^%- ([%l%-]+%-%d%d%d) (%u+%d+):")
	if stem and qid and (string.match(qid, "^F%d+$") or string.match(qid, "^JC%d+$")) then
		return `{stem} {qid}`
	end
	return string.match(line, "^%- (F%d+):") or string.match(line, "^%- (JC%d+):")
end

local function sectionOf(doc: string, heading: string): string?
	local hay = "\n" .. doc
	local mark = "\n## " .. heading
	local s = string.find(hay, mark, 1, true)
	if not s then
		return nil
	end
	local body = s + #mark
	local nxt = string.find(hay, "\n## ", body, true)
	return if nxt then string.sub(hay, body, nxt - 1) else string.sub(hay, body)
end

function sealcore.openlistPending(doc: string): { string }
	local section = sectionOf(doc, "Open to the human")
	if not section then
		return {}
	end
	local pending: { string } = {}
	local current: string? = nil
	local ruled = false
	local function flush()
		if current and not ruled then
			table.insert(pending, current :: string)
		end
		current = nil
		ruled = false
	end
	for line in string.gmatch(section .. "\n", "(.-)\n") do
		local id = bulletId(line)
		if id then
			flush()
			current = id
			ruled = string.match(line, RULED) ~= nil
		elseif current and string.match(line, RULED) then
			ruled = true
		end
	end
	flush()
	return pending
end

function sealcore.pathsRootOf(dir: string): string?
	return string.match(dir, "^(.+)/issues/[^/]+$")
		or string.match(dir, "^(.+)/issues/[^/]+/[^/]+$")
		or string.match(dir, "^(.+)/rafts/[^/]+$")
		or string.match(dir, "^(.+)/rafts/[^/]+/[^/]+$")
end

local function rooted(root: string, rel: string): string
	if root == "." or root == "" then
		return rel
	end
	return `{root}/{rel}`
end

local function walkSpecs(
	root: string,
	dir: string,
	prefix: string,
	specs: { [string]: string },
	paths: { string }
)
	local base = rooted(root, dir)
	if not fs.isDir(base) then
		return
	end
	local names = fs.readDir(base)
	table.sort(names)
	for _, name in names do
		if name ~= "." and name ~= ".." then
			local rel = if prefix == "" then name else `{prefix}/{name}`
			local path = `{dir}/{name}`
			local full = rooted(root, path)
			if fs.isDir(full) then
				walkSpecs(root, path, rel, specs, paths)
			elseif fs.isFile(full) and string.match(name, "%.spec%.luau$") then
				specs[rel] = fs.readFile(full)
				table.insert(paths, path)
			end
		end
	end
end

local function collectParts(root: string, item: Item): (Parts?, string?)
	local paths = { item.doc }
	local files: { [string]: string } = {}
	local docPath = rooted(root, item.doc)
	files[`{item.id}.md`] = if fs.isFile(docPath) then fs.readFile(docPath) else ""
	local checkRel = `{item.dir}/check.sh`
	if fs.isFile(rooted(root, checkRel)) then
		files["check.sh"] = fs.readFile(rooted(root, checkRel))
		table.insert(paths, checkRel)
	end
	local mine: { [string]: string } = {}
	walkSpecs(root, `{item.dir}/acceptance`, "", mine, paths)
	local promoted: { [string]: string }? = nil
	if next(mine) ~= nil then
		for rel, text in mine do
			files[`acceptance/{rel}`] = text
		end
	else
		local base = if root == "" then "." else root
		local found: { [string]: string } = {}
		walkSpecs(
			root,
			testprojects.promotedDir(testprojects.load(base), item.root, item.id),
			"",
			found,
			paths
		)
		promoted = found
	end
	local guessRel = `{item.dir}/{GUESSES_FILE}`
	local guessPath = rooted(root, guessRel)
	if fs.isFile(guessPath) then
		files[GUESSES_FILE] = fs.readFile(guessPath)
		table.insert(paths, guessRel)
	end
	local specs: { [string]: string } = {}
	local foundSpec = false
	for rel, text in files do
		local name = string.match(rel, "^acceptance/(.+%.spec%.luau)$")
		if name then
			specs[name] = text
			foundSpec = true
		end
	end
	if not foundSpec and promoted then
		for rel, text in promoted do
			if string.match(rel, "%.spec%.luau$") then
				specs[rel] = text
			end
		end
	end
	local guessText = files[GUESSES_FILE]
	if guessText then
		local okG, problem = parseGuesses(guessText)
		if not okG then
			return nil, `{item.dir}/{GUESSES_FILE}: {problem}`
		end
	end
	local parts, err = buildContract(files[`{item.id}.md`] or "", files["check.sh"] or "", specs, guessText)
	if not parts then
		return nil, err
	end
	return parts, nil
end

function sealcore.approvalFile(item: Item): string
	return `{item.dir}/{APPROVAL_FILE}`
end

function sealcore.approvalVerdict(root: string, item: Item): (Verdict?, string?)
	local parts, err = collectParts(root, item)
	if not parts then
		return nil, err
	end
	local path = rooted(root, sealcore.approvalFile(item))
	if not fs.isFile(path) then
		return { state = "none", changed = {}, err = nil }, nil
	end
	local rows, perr = parseApproval(fs.readFile(path))
	if not rows then
		return { state = "bad", changed = {}, err = perr }, nil
	end
	local changed = changedParts(rows[#rows], parts)
	if #changed == 0 then
		return { state = "holds", changed = {}, err = nil }, nil
	end
	return { state = "changed", changed = changed, err = nil }, nil
end

function sealcore.approvalAppend(root: string, item: Item, who: string, when: string): (string?, string?)
	local parts, err = collectParts(root, item)
	if not parts then
		return nil, err
	end
	local rows: { ApprovalRow } = {}
	local path = rooted(root, sealcore.approvalFile(item))
	if fs.isFile(path) then
		local parsed, perr = parseApproval(fs.readFile(path))
		if not parsed then
			return nil, `{sealcore.approvalFile(item)} does not parse: {perr}`
		end
		rows = parsed
	end
	local name = sealcore.contractWho(who)
	if name == "" then
		return nil, "approve needs a git identity (git config user.name)"
	end
	table.insert(rows, {
		when = when,
		who = name,
		hash = hashParts(parts),
		parts = partHashes(parts),
	})
	return renderApproval(rows), nil
end

local function splitLines(text: string): { string }
	if text == "" then
		return {}
	end
	local body = if string.sub(text, -1) == "\n" then string.sub(text, 1, -2) else text
	local out: { string } = {}
	for _, line in string.split(body, "\n") do
		if string.sub(line, -1) == "\r" then
			line = string.sub(line, 1, -2)
		end
		table.insert(out, line)
	end
	return out
end

local function traceSectionBody(md: string, heading: string): string?
	local lines = splitLines(md)
	local target = "## " .. string.lower(heading)
	local collecting = false
	local buf: { string } = {}
	for _, line in lines do
		local trimmed = trim(line)
		if string.sub(trimmed, 1, 3) == "## " then
			if collecting then
				break
			end
			if string.lower(trimmed) == target then
				collecting = true
			end
		elseif collecting then
			table.insert(buf, line)
		end
	end
	if not collecting then
		return nil
	end
	return table.concat(buf, "\n")
end

local function isPrepAdditionLine(trimmed: string): boolean
	if string.find(trimmed, "^%(Added in prep") ~= nil then
		return true
	end
	if string.find(trimmed, "^Decided with the user") ~= nil then
		return true
	end
	if string.find(trimmed, "^%*%*Scope decision") ~= nil then
		return true
	end
	return false
end

local function stripHtmlComments(text: string): string
	local stripped = (string.gsub(text, "<!%-%-.-%-%->", ""))
	return (string.gsub(stripped, "<!%-%-.*$", ""))
end

function sealcore.traceExtractSection(md: string, headings: { string }): string?
	for _, heading in headings do
		local body = traceSectionBody(md, heading)
		if body ~= nil then
			return body
		end
	end
	return nil
end

function sealcore.traceExtractOutcomes(body: string?, keepPrepLines: boolean?): { string }
	if body == nil then
		return {}
	end
	local clean = stripHtmlComments(body)
	local items: { string } = {}
	local cur: { string } = {}
	local inFence = false

	local function flush()
		if #cur > 0 then
			local text = normalizeInline(table.concat(cur, " "))
			if text ~= "" and text ~= "-" then
				table.insert(items, text)
			end
			cur = {}
		end
	end

	for _, raw in splitLines(clean) do
		local trimmed = trim(raw)
		if string.sub(trimmed, 1, 3) == "```" then
			flush()
			inFence = not inFence
		elseif not inFence then
			if keepPrepLines ~= true and isPrepAdditionLine(trimmed) then
				flush()
				break
			elseif
				trimmed == ""
				or string.sub(trimmed, 1, 4) == "<!--"
				or string.sub(trimmed, 1, 3) == "###"
			then
				flush()
			else
				local bullet = string.match(trimmed, "^[%-%*]%s+(.+)$")
					or string.match(trimmed, "^%d+%.%s+(.+)$")
				if bullet ~= nil then
					flush()
					table.insert(cur, bullet)
				else
					table.insert(cur, trimmed)
				end
			end
		end
	end
	flush()
	return items
end

sealcore.traceExtractAcs = sealcore.traceExtractOutcomes

local function splitPipeRow(line: string): { string }?
	local trimmed = trim(line)
	if string.sub(trimmed, 1, 1) ~= "|" or string.sub(trimmed, -1) ~= "|" then
		return nil
	end
	local inner = string.sub(trimmed, 2, -2)
	local cells: { string } = {}
	for _, cell in string.split(inner, "|") do
		table.insert(cells, trim(cell))
	end
	return cells
end

local function isSeparatorRow(cells: { string }): boolean
	if #cells == 0 then
		return false
	end
	for _, c in cells do
		if string.match(c, "^:?%-+:?$") == nil then
			return false
		end
	end
	return true
end

local function parseClaimId(raw: string): string
	local id = string.match(trim(raw), "^([A-Za-z0-9_%-]+:[A-Za-z]+%d+)")
	if id ~= nil then
		return id
	end
	local head = string.match(trim(raw), "^([^:]+:%S+)")
	return head or trim(raw)
end

function sealcore.traceParse(text: string): (ParsedTable?, string?)
	local raftId: string? = nil
	local commit: string? = nil
	local claims: { ClaimRow } = {}
	local sources: { SourceRow } = {}
	local section: string? = nil

	for _, line in splitLines(text) do
		local trimmed = trim(line)
		local hdrRaft = string.match(trimmed, "^#%s+Trace:%s*(%S+)")
		if hdrRaft ~= nil then
			raftId = hdrRaft
		end
		local hdrCommit = string.match(trimmed, "^Commit:%s*(%S+)")
		if hdrCommit ~= nil and commit == nil then
			commit = hdrCommit
		end
		if string.lower(trimmed) == "## claims" then
			section = "claims"
		elseif string.lower(trimmed) == "## source files" then
			section = "sources"
		elseif string.sub(trimmed, 1, 3) == "## " then
			section = nil
		elseif section == "claims" then
			local cells = splitPipeRow(trimmed)
			if cells ~= nil and not isSeparatorRow(cells) then
				if #cells >= 4 and string.lower(cells[1]) ~= "claim" then
					table.insert(claims, {
						rawClaim = cells[1],
						claimId = parseClaimId(cells[1]),
						design = cells[2],
						test = cells[3],
						code = cells[4],
					})
				end
			end
		elseif section == "sources" then
			local cells = splitPipeRow(trimmed)
			if cells ~= nil and not isSeparatorRow(cells) then
				if #cells >= 2 and string.lower(cells[1]) ~= "file" then
					table.insert(sources, {
						file = cells[1],
						claims = cells[2],
					})
				end
			end
		end
	end

	return {
		raftId = raftId,
		commit = commit,
		claims = claims,
		sources = sources,
	}, nil
end

return sealcore
