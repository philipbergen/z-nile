--!strict
-- c0466 prototype: the pure rules of the automatic spend rows. No reads, no writes.
local autospend = {}

type Row = { phase: string, subject: string, [string]: any }

function autospend.key(file: string?, raftId: string?): string
	if file == nil or file == "" then
		return ""
	end
	if raftId ~= nil and raftId ~= "" then
		return `{raftId} {file}`
	end
	return file
end

function autospend.covered(rows: { Row }, phase: string, key: string): boolean
	for _, r in rows do
		if r.phase == phase then
			if key == "" or r.subject == key or string.sub(r.subject, 1, #key + 1) == key .. " " then
				return true
			end
		end
	end
	return false
end

function autospend.raftSubject(raftId: string, file: string): string
	if string.sub(file, 1, #raftId + 1) == raftId .. " " then
		return file
	end
	return `{raftId} {file}`
end

function autospend.lastMark(marks: { { id: string, phase: string, ms: number } }, id: string): number?
	local best: number? = nil
	for _, m in marks do
		if m.id == id and m.phase == "mark" and (best == nil or m.ms > best) then
			best = m.ms
		end
	end
	return best
end

function autospend.filedLine(dir: string, name: string): string
	return `dispatch: the review is {dir}/{name}`
end

function autospend.dispatchFiled(trail: string, file: string): boolean
	for line in string.gmatch(trail, "[^\n]+") do
		local name = string.match(line, "^dispatch: the review is .*/([^/]+)%.md$")
		if name == file then
			return true
		end
	end
	return false
end

function autospend.writes(stage: string, env: { [string]: string? }): string
	if (env.ZN_DISPATCH or "") == "" then
		return "all"
	end
	if stage == "prep" then
		return "lines"
	end
	return "none"
end

function autospend.delta(atMark: { [string]: number }?, now: { [string]: number }): (number?, string?)
	if atMark == nil then
		return nil, "tokens"
	end
	local total = 0
	for path, n in now do
		local was = atMark[path] or 0
		if n < was then
			return nil, "tokens"
		end
		total += n - was
	end
	return total, nil
end

function autospend.prepTotal(pieces: { number }, tail: number): number
	local sum = tail
	for _, p in pieces do
		sum += p
	end
	return sum
end

function autospend.closesAs(round: number): string
	if round == 0 then
		return "prep"
	end
	return string.format("design-refute-%03d", round)
end

function autospend.shareRaft(
	raftId: string,
	file: string,
	members: { string },
	tokens: number
): { { id: string, subject: string, tokens: number? } }
	local ids = table.clone(members)
	table.sort(ids)
	local out = {}
	for i, id in ids do
		table.insert(
			out,
			{
				id = id,
				subject = autospend.raftSubject(raftId, file),
				tokens = if i == 1 then tokens else nil,
			}
		)
	end
	return out
end

function autospend.prepCount(
	owned: { string },
	stats: { { path: string, added: number, removed: number } }
): { added: number, removed: number }
	local added, removed = 0, 0
	for _, s in stats do
		for _, p in owned do
			if s.path == p then
				added += s.added
				removed += s.removed
			end
		end
	end
	return { added = added, removed = removed }
end

function autospend.renderTotals(totals: { [string]: number }): string
	local keys = {}
	for k in totals do
		table.insert(keys, k)
	end
	table.sort(keys)
	local parts = {}
	for _, k in keys do
		local esc = string.gsub(k, "[%%;=\t]", function(c)
			return string.format("%%%02X", string.byte(c))
		end)
		table.insert(parts, `{esc}={totals[k]}`)
	end
	return "totals " .. table.concat(parts, ";")
end

function autospend.parseTotals(text: string): { [string]: number }
	local out: { [string]: number } = {}
	local body = string.match(text, "^totals (.*)$") or ""
	for part in string.gmatch(body, "[^;]+") do
		local k, v = string.match(part, "^(.*)=(%d+)$")
		if k and v then
			local plain = string.gsub(k, "%%(%x%x)", function(h)
				return string.char(tonumber(h, 16) :: number)
			end)
			out[plain] = tonumber(v) :: number
		end
	end
	return out
end

-- Filed review names with no row, minus those the dispatcher filed; only the highest remaining one gets the span.
function autospend.unrowed(files: { string }, rows: { Row }, trail: string, raftId: string?): { string }
	local names = {}
	for _, f in files do
		local name = string.match(f, "^(design%-review%-%d+)%.md$")
		if
			name
			and not autospend.covered(rows, "design-review", autospend.key(name, raftId))
			and not autospend.dispatchFiled(trail, name)
		then
			table.insert(names, name)
		end
	end
	table.sort(names)
	if #names == 0 then
		return {}
	end
	return { names[#names] }
end

function autospend.dispatchedPrep(added: number, removed: number): Row
	return {
		phase = "prep",
		subject = "prep lines; measure in dispatch row",
		added = added,
		removed = removed,
		tokens = nil,
	}
end

-- Writing a mark drops the item's older marks (lines are { kind, id, ms }).
function autospend.replaceMark(lines: { any }, id: string, mark: any): { any }
	local out = {}
	for _, l in lines do
		if not (l.kind == "mark" and l.id == id) then
			table.insert(out, l)
		end
	end
	table.insert(out, mark)
	return out
end

return autospend
