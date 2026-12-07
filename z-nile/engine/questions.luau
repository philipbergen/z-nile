--!strict
-- Pure parser and writer for blocking questions.md files (dispatch cache and tracker issues/rafts).
-- Fail-closed: an existing questions.md with zero sections or any unanswered section counts as unanswered.
local serde = require("@lune/serde")

local questions = {}

export type Option = {
	key: string,
	label: string,
	cost: string,
}

export type Section = {
	key: string,
	heading: string,
	prompt: string,
	options: { Option },
	answer: string?,
}

export type ParsedDoc = {
	sha256: string,
	sections: { Section },
	answered: boolean,
}

export type AnswerInput = {
	key: string?,
	choice: string?,
	note: string?,
}

local function trim(s: string): string
	return (string.gsub(s, "^%s*(.-)%s*$", "%1"))
end

local function normalizeNewlines(s: string): string
	local a = string.gsub(s, "\r\n", "\n")
	return (string.gsub(a, "\r", "\n"))
end

local function splitLines(norm: string): { string }
	local out: { string } = {}
	for line in string.gmatch(norm .. "\n", "(.-)\n") do
		table.insert(out, line)
	end
	if #out > 0 and out[#out] == "" and string.sub(norm, -1) == "\n" then
		table.remove(out)
	end
	return out
end

local function answerLineStart(line: string): string?
	local s = trim(line)
	local bold1 = string.match(s, "^%*%*Answer:%*%*%s*(.*)$")
	if bold1 ~= nil then
		return bold1
	end
	local bold2 = string.match(s, "^%*%*Answer%*%*:%s*(.*)$")
	if bold2 ~= nil then
		return bold2
	end
	local plain = string.match(s, "^Answer:%s*(.*)$")
	if plain ~= nil then
		return plain
	end
	return nil
end

local function parseOption(line: string): Option?
	local label, paren, _desc = string.match(line, "^%s*[-*]%s+%*%*([^%*]+)%*%*%s*%(([^%)]*)%)%s*:?%s*(.*)$")
	if label then
		local lbl = trim(label)
		local cost = trim((string.gsub(trim(paren or ""), "^[Cc]ost:%s*", "")))
		if lbl ~= "" then
			return { key = lbl, label = lbl, cost = cost }
		end
	end
	local label2, _desc2 = string.match(line, "^%s*[-*]%s+%*%*([^%*]+)%*%*%s*:?%s*(.*)$")
	if label2 then
		local lbl = trim(label2)
		if lbl ~= "" then
			return { key = lbl, label = lbl, cost = "" }
		end
	end
	local optKey, paren3 = string.match(line, "^%s*[-*]%s+Option%s+([%w%-]+)%s*%(([^%)]*)%)")
	if optKey then
		local lbl = "Option " .. optKey
		local cost = trim((string.gsub(trim(paren3 or ""), "^[Cc]ost:%s*", "")))
		return { key = lbl, label = lbl, cost = cost }
	end
	local optKey2 = string.match(line, "^%s*[-*]%s+Option%s+([%w%-]+)%s*:")
	if optKey2 then
		local lbl = "Option " .. optKey2
		return { key = lbl, label = lbl, cost = "" }
	end
	return nil
end

local function parseBody(key: string, heading: string, bodyLines: { string }): Section
	local promptLines: { string } = {}
	local options: { Option } = {}
	local answerLines: { string } = {}
	local inAnswer = false
	for _, line in bodyLines do
		if not inAnswer then
			local first = answerLineStart(line)
			if first ~= nil then
				inAnswer = true
				if first ~= "" then
					table.insert(answerLines, first)
				end
			else
				local opt = parseOption(line)
				if opt then
					table.insert(options, opt)
				else
					table.insert(promptLines, line)
				end
			end
		else
			table.insert(answerLines, line)
		end
	end
	local ansText = trim(table.concat(answerLines, "\n"))
	return {
		key = key,
		heading = heading,
		prompt = trim(table.concat(promptLines, "\n")),
		options = options,
		answer = if ansText ~= "" then ansText else nil,
	}
end

function questions.parse(raw: string): ParsedDoc
	local hash = serde.hash("sha256", raw)
	local norm = normalizeNewlines(raw)
	local lines = splitLines(norm)
	local rawSections: { { key: string, heading: string, lines: { string } } } = {}
	local cur: { key: string, heading: string, lines: { string } }? = nil

	for _, line in lines do
		local heading = string.match(line, "^##%s+(.-)%s*$")
		if heading and string.sub(line, 1, 3) == "## " then
			local idx = #rawSections + 1
			local qKey = string.match(heading, "^(Q%d+)") or `Q{idx}`
			cur = { key = qKey, heading = heading, lines = {} }
			table.insert(rawSections, cur :: { key: string, heading: string, lines: { string } })
		elseif cur then
			table.insert((cur :: { key: string, heading: string, lines: { string } }).lines, line)
		end
	end

	local sections: { Section } = {}
	local hasDupKey = false
	if #rawSections > 0 then
		local seenKeys: { [string]: boolean } = {}
		for _, rs in rawSections do
			local low = string.lower(rs.key)
			if seenKeys[low] then
				hasDupKey = true
			end
			seenKeys[low] = true
			table.insert(sections, parseBody(rs.key, rs.heading, rs.lines))
		end
	else
		local bodyLines: { string } = {}
		local hasNonHeading = false
		for _, line in lines do
			local trimmed = trim(line)
			if trimmed ~= "" and not string.match(trimmed, "^#%s+") and trimmed ~= "#" then
				hasNonHeading = true
				table.insert(bodyLines, line)
			end
		end
		if hasNonHeading then
			table.insert(sections, parseBody("Q1", "Question", bodyLines))
		end
	end

	local answered = #sections > 0 and not hasDupKey
	for _, sec in sections do
		if not sec.answer or sec.answer == "" then
			answered = false
			break
		end
	end

	return {
		sha256 = hash,
		sections = sections,
		answered = answered,
	}
end

function questions.isUnanswered(raw: string): boolean
	return not questions.parse(raw).answered
end

local function formatAnswer(input: AnswerInput): (string?, string?)
	local choice = trim(input.choice or "")
	local note = trim(input.note or "")
	if choice == "" and note == "" then
		return nil, "answer is empty"
	end
	if string.find(choice, "\0", 1, true) or string.find(note, "\0", 1, true) then
		return nil, "answer contains NUL byte"
	end
	local c = normalizeNewlines(choice)
	local n = normalizeNewlines(note)
	local text = if c ~= "" and n ~= "" then `{c} — {n}` elseif c ~= "" then c else n
	return `**Answer:** {text}`, nil
end

function questions.applyAnswers(raw: string, inputs: { AnswerInput }): (string?, string?)
	if #inputs == 0 then
		return nil, "at least one answer is required"
	end
	local norm = normalizeNewlines(raw)
	local lines = splitLines(norm)
	local preamble: { string } = {}
	local chunks: { { key: string, heading: string, lines: { string } } } = {}
	local cur: { key: string, heading: string, lines: { string } }? = nil

	for _, line in lines do
		local heading = string.match(line, "^##%s+(.-)%s*$")
		if heading and string.sub(line, 1, 3) == "## " then
			local idx = #chunks + 1
			local qKey = string.match(heading, "^(Q%d+)") or `Q{idx}`
			cur = { key = qKey, heading = heading, lines = { line } }
			table.insert(chunks, cur :: { key: string, heading: string, lines: { string } })
		elseif cur then
			table.insert((cur :: { key: string, heading: string, lines: { string } }).lines, line)
		else
			table.insert(preamble, line)
		end
	end

	if #chunks == 0 then
		local formatted, err = formatAnswer(inputs[1])
		if not formatted then
			return nil, err
		end
		local keepLines: { string } = {}
		for _, line in lines do
			if answerLineStart(line) ~= nil then
				break
			end
			table.insert(keepLines, line)
		end
		local base = string.gsub(table.concat(keepLines, "\n"), "%s+$", "")
		local out = if base == "" then formatted .. "\n" else base .. "\n\n" .. formatted .. "\n"
		return out, nil
	end

	-- Refuse ambiguous duplicate section keys before mutating any section.
	local seenKeys: { [string]: boolean } = {}
	for _, ch in chunks do
		local low = string.lower(ch.key)
		if seenKeys[low] then
			return nil, `duplicate question section "{ch.key}"`
		end
		seenKeys[low] = true
	end

	local applied = 0
	local matchedIdx: { [number]: boolean } = {}
	for _, inp in inputs do
		local formatted, err = formatAnswer(inp)
		if not formatted then
			if err == "answer contains NUL byte" then
				return nil, err
			end
			continue
		end
		local wanted = trim(inp.key or "")
		local target: number? = nil
		if wanted ~= "" then
			local wantLow = string.lower(wanted)
			for i, ch in chunks do
				if string.lower(ch.key) == wantLow or string.lower(ch.heading) == wantLow then
					target = i
					break
				end
			end
			if target == nil then
				return nil, `unknown question section "{wanted}"`
			end
		else
			for i = 1, #chunks do
				if not matchedIdx[i] then
					target = i
					break
				end
			end
			if target == nil then
				target = #chunks
			end
		end
		local idx = target :: number
		matchedIdx[idx] = true
		local ch = chunks[idx]
		-- Replace any existing Answer: / **Answer:** tail in this section instead of appending duplicates.
		local cutAt: number? = nil
		for k = 2, #ch.lines do
			if answerLineStart(ch.lines[k]) ~= nil then
				cutAt = k
				break
			end
		end
		if cutAt ~= nil then
			for k = #ch.lines, cutAt :: number, -1 do
				table.remove(ch.lines, k)
			end
		end
		-- Trim trailing blank lines inside this section before appending the answer cleanly.
		for k = #ch.lines, 2, -1 do
			if trim(ch.lines[k]) == "" then
				table.remove(ch.lines, k)
			else
				break
			end
		end
		table.insert(ch.lines, "")
		table.insert(ch.lines, formatted :: string)
		applied += 1
	end

	if applied == 0 then
		return nil, "at least one non-empty answer is required"
	end

	local outParts: { string } = {}
	if #preamble > 0 then
		local pre = string.gsub(table.concat(preamble, "\n"), "%s+$", "")
		if pre ~= "" then
			table.insert(outParts, pre)
		end
	end
	for _, ch in chunks do
		table.insert(outParts, table.concat(ch.lines, "\n"))
	end
	return table.concat(outParts, "\n\n") .. "\n", nil
end

return questions
