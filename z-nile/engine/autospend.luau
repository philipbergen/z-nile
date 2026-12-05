--!strict
-- Pure rules for automatic spend rows, marks, pieces and raft subjects (c0466). No reads, no writes.
local buffer = require("./buffer")
local ledger = require("./ledger")

local autospend = {}

export type Row = { phase: string, subject: string, [string]: any }
export type ItemInfo = {
	kind: string,
	dir: string,
	members: { string }?,
	memberDirs: { [string]: string }?,
}
export type SpanReading = {
	tokens: number?,
	ai: number?,
	model: string?,
	note: string,
	unmeasured: string?,
}
export type IO = {
	inMainCheckout: () -> string?,
	env: () -> { [string]: string? },
	ewrite: (string) -> (),
	nowMs: () -> number,
	nowWhen: () -> string,
	readBuffer: () -> { buffer.Line },
	writeBuffer: ({ buffer.Line }) -> (),
	branchAndHead: () -> (string, string),
	kimiTotals: () -> { [string]: number },
	readSpan: (sinceMs: number, atMark: { [string]: number }?) -> SpanReading,
	readItem: (id: string) -> ItemInfo?,
	readRows: (dir: string) -> { ledger.Row },
	readFiles: (dir: string) -> { string },
	readFiledLog: (id: string) -> string,
	prepStats: (
		id: string,
		dir: string
	) -> ({ string }, { { path: string, added: number, removed: number } }),
	writeRows: (homes: { [string]: string }, extra: { [string]: { ledger.Row } }) -> (),
}

-- The key a round's row is matched by: the file name, or `<raftId> <file>` on a raft; "" for capture and prep.
function autospend.key(file: string?, raftId: string?): string
	if file == nil or file == "" then
		return ""
	end
	if raftId ~= nil and raftId ~= "" then
		return `{raftId} {file}`
	end
	return file
end

-- True when any row of `phase` matches `key` (exact or `<key> <notes>`), or any row of `phase` when `key == ""`.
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

-- Prefixes a raft round's subject with `<raftId> ` once.
function autospend.raftSubject(raftId: string, file: string): string
	if string.sub(file, 1, #raftId + 1) == raftId .. " " then
		return file
	end
	return `{raftId} {file}`
end

-- Newest mark timestamp (ms) for `id`, or nil when none exists.
function autospend.lastMark(marks: { { id: string, phase: string, ms: number } }, id: string): number?
	local best: number? = nil
	for _, m in marks do
		if m.id == id and m.phase == "mark" and (best == nil or m.ms > best) then
			best = m.ms
		end
	end
	return best
end

-- The line the dispatcher appends to filed.log when it lands a review.
function autospend.filedLine(dir: string, name: string): string
	return `dispatch: the review is {dir}/{name}`
end

-- True when `trail` (filed.log) records that the dispatcher filed `<file>.md`.
function autospend.dispatchFiled(trail: string, file: string): boolean
	for line in string.gmatch(trail, "[^\n]+") do
		local name = string.match(line, "^dispatch: the review is .*/([^/]+)%.md$")
		if name == file then
			return true
		end
	end
	return false
end

-- Whether an automatic stage writes a full row ("all"), line counts only ("lines"), or nothing ("none").
function autospend.writes(stage: string, env: { [string]: string? }): string
	if (env.ZN_DISPATCH or "") == "" then
		return "all"
	end
	if stage == "prep" then
		return "lines"
	end
	return "none"
end

-- Token delta from `atMark` to `now` across Kimi wire files; nil with "tokens" if no mark totals or a file shrank.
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

-- Sum of prep piece tokens and the final tail.
function autospend.prepTotal(pieces: { number }, tail: number): number
	local sum = tail
	for _, p in pieces do
		sum += p
	end
	return sum
end

-- What starting review round `round + 1` closes: round 0 closes "prep", round n >= 1 closes "design-refute-NNN".
function autospend.closesAs(round: number): string
	if round == 0 then
		return "prep"
	end
	return string.format("design-refute-%03d", round)
end

-- Shares a raft round's row across members: measure on the lowest id, each prefixed with `raftId`.
function autospend.shareRaft(
	raftId: string,
	file: string,
	members: { string },
	tokens: number?
): { { id: string, subject: string, tokens: number? } }
	local ids = table.clone(members)
	table.sort(ids)
	local out = {}
	for i, id in ids do
		table.insert(out, {
			id = id,
			subject = autospend.raftSubject(raftId, file),
			tokens = if i == 1 then tokens else nil,
		})
	end
	return out
end

-- Sums added/removed line counts only for paths in `owned`.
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

-- Encodes per-file Kimi token totals into a mark subject (`totals <escaped>=<n>;...`).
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

-- Decodes a mark's `totals ...` subject back into path -> token count.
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

-- Highest filed `design-review-NNN.md` with no covering row and not in `trail` (filed.log).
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

-- Prep row carrying only line counts when running under ZN_DISPATCH=1.
function autospend.dispatchedPrep(added: number, removed: number): Row
	return {
		phase = "prep",
		subject = "prep lines; measure in dispatch row",
		added = added,
		removed = removed,
		tokens = nil,
	}
end

-- Drops older marks for `id` and appends `mark`.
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

local function makeMark(io: IO, id: string): buffer.Line
	local branch, head = io.branchAndHead()
	return {
		ms = io.nowMs(),
		kind = "mark",
		phase = "mark",
		subject = autospend.renderTotals(io.kimiTotals()),
		id = id,
		branch = branch,
		head = head,
	}
end

local function writeMark(io: IO, id: string)
	local lines = io.readBuffer()
	io.writeBuffer(autospend.replaceMark(lines :: { any }, id, makeMark(io, id)) :: { buffer.Line })
end

local function readLastMarkLine(lines: { buffer.Line }, id: string): buffer.Line?
	local bestMs = autospend.lastMark(lines :: { any }, id)
	if bestMs == nil then
		return nil
	end
	local found: buffer.Line? = nil
	for _, l in lines do
		if l.kind == "mark" and l.id == id and l.ms == bestMs then
			found = l
		end
	end
	return found
end

local function readSpanFromMark(io: IO, lines: { buffer.Line }, id: string): SpanReading
	local mark = readLastMarkLine(lines, id)
	if mark == nil then
		return { tokens = nil, ai = nil, model = nil, note = "", unmeasured = "wall,cpu,tokens,ai" }
	end
	local atMark: { [string]: number }? = nil
	if string.sub(mark.subject, 1, 7) == "totals " then
		atMark = autospend.parseTotals(mark.subject)
	end
	return io.readSpan(mark.ms, atMark)
end

local function highestPrefix(files: { string }, prefix: string): string?
	local best: string? = nil
	for _, f in files do
		local name = string.match(f, "^(" .. prefix .. "%d+)%.md$")
		if name and (best == nil or name > best) then
			best = name
		end
	end
	return best
end

local function memberRowsOf(io: IO, item: ItemInfo): ({ ledger.Row }, { string }, { [string]: string })
	if item.kind ~= "raft" then
		return io.readRows(item.dir), {}, {}
	end
	local members: { string } = item.members or {}
	local memberDirs: { [string]: string } = item.memberDirs or {}
	local all: { ledger.Row } = {}
	for _, mid in members do
		local dir = memberDirs[mid]
		if dir then
			for _, r in io.readRows(dir) do
				table.insert(all, r)
			end
		end
	end
	return all, members, memberDirs
end

local function markBody(io: IO, id: string)
	if io.inMainCheckout() ~= nil then
		return
	end
	writeMark(io, id)
end

-- Writes a fresh span mark for `id` in the checkout's measure buffer; fails soft.
function autospend.mark(io: IO, id: string)
	local ok, err = pcall(function(): boolean
		markBody(io, id)
		return true
	end)
	if not ok then
		io.ewrite(`spend: not recorded ({err})\n`)
	end
end

local function rowBody(
	io: IO,
	id: string,
	phase: string,
	key: string,
	opts: { into: { [string]: { ledger.Row } }?, skipMark: boolean? }?
)
	local mainWhy = io.inMainCheckout()
	if mainWhy ~= nil then
		io.ewrite(`{mainWhy}\n`)
		return
	end
	local env = io.env()
	if phase == "prep-piece" then
		if autospend.writes("prep", env) ~= "all" then
			return
		end
		local lines = io.readBuffer()
		local reading = readSpanFromMark(io, lines, id)
		local branch, head = io.branchAndHead()
		local piece: buffer.Line = {
			ms = io.nowMs(),
			kind = "piece",
			phase = "prep",
			subject = if reading.tokens ~= nil then tostring(reading.tokens) else "",
			wall = nil,
			cpu = nil,
			ai = reading.ai,
			test = nil,
			tokens = reading.tokens,
			model = reading.model,
			unmeasured = reading.unmeasured,
			id = id,
			branch = branch,
			head = head,
		}
		local updated = autospend.replaceMark(lines :: { any }, id, makeMark(io, id))
		table.insert(updated, piece)
		io.writeBuffer(updated :: { buffer.Line })
		return
	end
	local item = io.readItem(id)
	if not item then
		return
	end
	if phase == "capture" then
		if autospend.writes("capture", env) == "none" then
			return
		end
		local rows = io.readRows(item.dir)
		if autospend.covered(rows :: { Row }, "capture", "") then
			return
		end
		local lines = io.readBuffer()
		local reading = readSpanFromMark(io, lines, id)
		local row: ledger.Row = {
			when = io.nowWhen(),
			subject = if reading.note ~= "" then `capture {reading.note}` else "capture",
			added = 0,
			removed = 0,
			minutes = 0,
			how = "measured",
			phase = "capture",
			tokens = reading.tokens,
			model = reading.model,
			ai = reading.ai,
			unmeasured = reading.unmeasured,
		}
		if opts and opts.into then
			opts.into[id] = { row }
		else
			io.writeRows({ [id] = item.dir }, { [id] = { row } })
		end
		if not (opts and opts.skipMark) then
			writeMark(io, id)
		end
		return
	end
	if phase == "design-review" then
		local stage = if string.find(key, "design-refute-", 1, true) then "design-refute" else "design-review"
		if autospend.writes(stage, env) == "none" then
			return
		end
		local existing, members, memberDirs = memberRowsOf(io, item)
		local raftId = if item.kind == "raft" then id else nil
		local fullKey = autospend.key(key, raftId)
		if autospend.covered(existing :: { Row }, "design-review", fullKey) then
			return
		end
		if stage == "design-review" and autospend.dispatchFiled(io.readFiledLog(id), key) then
			return
		end
		local lines = io.readBuffer()
		local reading = readSpanFromMark(io, lines, id)
		local subj = if reading.note ~= "" then `{fullKey} {reading.note}` else fullKey
		if raftId then
			if #members == 0 then
				return
			end
			local shares = autospend.shareRaft(raftId, key, members, reading.tokens)
			local extra: { [string]: { ledger.Row } } = {}
			local homes: { [string]: string } = {}
			for i, s in shares do
				local dir = memberDirs[s.id]
				if dir then
					homes[s.id] = dir
					local flags = reading.unmeasured or "wall,cpu"
					if i > 1 then
						flags = buffer.flags(`{flags},tokens,ai`) or "tokens,ai"
					end
					extra[s.id] = {
						{
							when = io.nowWhen(),
							subject = if i == 1 and reading.note ~= ""
								then `{s.subject} {reading.note}`
								else s.subject,
							added = 0,
							removed = 0,
							minutes = 0,
							how = "measured",
							phase = "design-review",
							tokens = s.tokens,
							model = reading.model,
							ai = if i == 1 then reading.ai else nil,
							unmeasured = flags,
						},
					}
				end
			end
			if next(homes) ~= nil then
				io.writeRows(homes, extra)
			end
		else
			io.writeRows({ [id] = item.dir }, {
				[id] = {
					{
						when = io.nowWhen(),
						subject = subj,
						added = 0,
						removed = 0,
						minutes = 0,
						how = "measured",
						phase = "design-review",
						tokens = reading.tokens,
						model = reading.model,
						ai = reading.ai,
						unmeasured = reading.unmeasured,
					},
				},
			})
		end
		writeMark(io, id)
		return
	end
	if phase == "prep" then
		local files = io.readFiles(item.dir)
		local filed = io.readFiledLog(id)
		local existing, _, _ = memberRowsOf(io, item)
		local raftId = if item.kind == "raft" then id else nil
		local pendingReviews = autospend.unrowed(files, existing :: { Row }, filed, raftId)
		if #pendingReviews > 0 then
			autospend.row(io, id, "design-review", pendingReviews[1])
		end
		local latestRefute = highestPrefix(files, "design%-refute%-")
		if latestRefute then
			autospend.row(io, id, "design-review", latestRefute)
		end
		if item.kind == "issue" then
			local rows = io.readRows(item.dir)
			local lines = io.readBuffer()
			if not autospend.covered(rows :: { Row }, "prep", "") then
				local wmode = autospend.writes("prep", env)
				local owned, stats = io.prepStats(id, item.dir)
				local counts = autospend.prepCount(owned, stats)
				if wmode == "lines" then
					local drow = autospend.dispatchedPrep(counts.added, counts.removed)
					io.writeRows({ [id] = item.dir }, {
						[id] = {
							{
								when = io.nowWhen(),
								subject = drow.subject,
								added = drow.added,
								removed = drow.removed,
								minutes = 0,
								how = "measured",
								phase = "prep",
								tokens = nil,
								model = nil,
								ai = nil,
								unmeasured = "tokens,wall,cpu,ai",
							},
						},
					})
				elseif wmode == "all" then
					local pieceTokens: { number } = {}
					local sawPieceTok, sawPieceAi = false, false
					local pieceAi = 0
					local pieceModel: string? = nil
					for _, l in lines do
						if l.kind == "piece" and l.id == id then
							local pt = l.tokens or tonumber(l.subject)
							if pt ~= nil then
								table.insert(pieceTokens, pt)
								sawPieceTok = true
							end
							if l.ai ~= nil then
								pieceAi += l.ai
								sawPieceAi = true
							end
							if l.model and not pieceModel then
								pieceModel = l.model
							end
						end
					end
					local tail = readSpanFromMark(io, lines, id)
					local totalTok: number? = if sawPieceTok or tail.tokens ~= nil
						then autospend.prepTotal(pieceTokens, tail.tokens or 0)
						else nil
					local totalAi: number? = if sawPieceAi or tail.ai ~= nil
						then pieceAi + (tail.ai or 0)
						else nil
					local flags = { "wall", "cpu" }
					if totalTok == nil then
						table.insert(flags, "tokens")
					end
					if totalAi == nil then
						table.insert(flags, "ai")
					end
					io.writeRows({ [id] = item.dir }, {
						[id] = {
							{
								when = io.nowWhen(),
								subject = if tail.note ~= "" then `prep {tail.note}` else "prep",
								added = counts.added,
								removed = counts.removed,
								minutes = 0,
								how = "measured",
								phase = "prep",
								tokens = totalTok,
								model = tail.model or pieceModel,
								ai = totalAi,
								unmeasured = table.concat(flags, ","),
							},
						},
					})
				end
			end
		end
		-- Drop all piece and mark lines for `id` once prepared finishes.
		local after = io.readBuffer()
		local kept: { buffer.Line } = {}
		for _, l in after do
			if not (l.id == id and (l.kind == "piece" or l.kind == "mark")) then
				table.insert(kept, l)
			end
		end
		io.writeBuffer(kept)
	end
end

-- Writes an automatic spend row (or prep piece) for `id` and moves its mark; fails soft.
function autospend.row(
	io: IO,
	id: string,
	phase: string,
	key: string,
	opts: { into: { [string]: { ledger.Row } }?, skipMark: boolean? }?
)
	local ok, err = pcall(function(): boolean
		rowBody(io, id, phase, key, opts)
		return true
	end)
	if not ok then
		io.ewrite(`spend: not recorded ({err})\n`)
	end
end

return autospend
