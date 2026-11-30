--!strict
-- Lobby: what the lobby screen shows. Pure view models: the hiscore panel (empty until the boards exist) and
-- the start button for a travel status.

-- `revives`: the paid revives the run used (f0186), nil is none; `lives`: f0145's lives spent, which the rows the
-- server sends still carry but no board shows since f0186
export type Row =
	{ rank: number, name: string, score: number, level: number, lives: number?, revives: number? }
export type Panel = { title: string, rows: { Row }, empty: string? }
export type TravelPhase = "idle" | "going" | "cooling"
export type Button = { text: string, enabled: boolean, message: string? }
-- c0202: what the server says of a player's paid play (the arcade library's PaidPlay.Status, read by its fields)
export type PayStatus = { free: boolean, nextFree: number?, plays: number }
-- c0202: the price words (the arcade library's Prices table, which the adapter passes in)
export type Price = { struck: string, price: string, sale: string }

local Lobby = {}
Lobby.TITLE = "HISCORES"
Lobby.EMPTY = "No scores yet"
Lobby.MAX_ROWS = 10
Lobby.BUTTON_MIN_PX = 44 -- the smallest touch target (design: Mobile)
Lobby.READ_GAP = 1 -- seconds before the screen asks again after a failed answer; a copy of Hiscores.READ_GAP
Lobby.MAX_RETRIES = 3 -- failed answers in a row that are asked for again
Lobby.REVIVES = "REVIVES" -- the word before a run's revive count, on every board and at the end of a run (f0186)

-- The panel for the rows the boards give (nil or none: the empty state). Rows are shown in rank order, at most MAX_ROWS.
function Lobby.panel(rows: { Row }?): Panel
	local shown: { Row } = {}
	local given: { Row } = rows or {}
	for _, r in given do
		table.insert(
			shown,
			{ rank = r.rank, name = r.name, score = r.score, level = r.level, revives = r.revives }
		)
	end
	table.sort(shown, function(a: Row, b: Row): boolean
		return a.rank < b.rank
	end)
	while #shown > Lobby.MAX_ROWS do
		table.remove(shown)
	end
	return { title = Lobby.TITLE, rows = shown, empty = if #shown == 0 then Lobby.EMPTY else nil }
end

-- A board id the screen may ask for: "all", "day" or "week", and nothing else (a number or a table is nil).
function Lobby.board(raw: any): ("all" | "day" | "week")?
	if raw == "all" then
		return "all"
	elseif raw == "day" then
		return "day"
	elseif raw == "week" then
		return "week"
	end
	return nil
end

function Lobby.boardTitle(id: string?): string
	if id == "day" then
		return "TODAY"
	elseif id == "week" then
		return "THIS WEEK"
	end
	return Lobby.TITLE
end

-- The panel of one board: the same rows, cap and empty state as `panel`, under that board's title.
function Lobby.boardPanel(rows: { Row }?, id: string?): Panel
	local p = Lobby.panel(rows)
	p.title = Lobby.boardTitle(id)
	return p
end

-- A run's revive count as the boards and the end of a run show it: "REVIVES n", and "REVIVES 0" for none, which is
-- also what a row stored before f0186 (no count) or a count that is not a whole number of at least one shows.
function Lobby.revivesText(n: any): string
	local count = if type(n) == "number"
			and n == n
			and n == math.floor(n)
			and n >= 1
			and n <= 2 ^ 53 - 1
		then n
		else 0
	return `{Lobby.REVIVES} {string.format("%d", count)}`
end

-- The price of a play as rich text (f0186): the list price struck through, the price charged and the sale word.
-- c0202: the words are the arcade library's Prices, passed in by the adapter
function Lobby.salePrice(prices: Price): string
	return `<s>{prices.struck}</s> {prices.price} {prices.sale}`
end

-- f0145: the line under START GAME: a free start due, else the plays held, else the price (or the store
-- unavailable on a closed server) and the minutes to the next free start; the test note in test mode; nothing
-- before the server has said anything
function Lobby.payLine(status: PayStatus?, mode: string?, now: number, prices: Price): string?
	if status == nil then
		return nil
	end
	local line: string
	if status.free then
		line = "FREE GAME"
	elseif status.plays > 0 then
		line = if status.plays == 1 then "1 GAME YOU BOUGHT" else `{status.plays} GAMES YOU BOUGHT`
	else
		line = if mode == "closed" then "STORE UNAVAILABLE" else `A GAME: {Lobby.salePrice(prices)}`
		local at = status.nextFree
		if at ~= nil and at > now then
			line ..= `, NEXT FREE GAME IN {math.ceil((at - now) / 60)} MIN`
		end
	end
	if mode ~= "live" and mode ~= "closed" then
		line ..= " (TEST: NOTHING IS CHARGED)"
	end
	return line
end

-- The panel as text, one row per line. The highlighted rank is one the server sent, marked with "> ".
function Lobby.lines(p: Panel, highlightRank: number?): string
	if p.empty then
		return p.empty
	end
	local out: { string } = {}
	for _, r in p.rows do
		local mark = if highlightRank ~= nil and r.rank == highlightRank then "> " else ""
		table.insert(out, `{mark}{r.rank} {r.name} {r.score} {r.level} {Lobby.revivesText(r.revives)}`)
	end
	return table.concat(out, "\n")
end

-- The viewer's own best under the all-time panel, from what the server sent; nil on other boards or without one.
function Lobby.bestLine(best: any, id: string?): string?
	if id ~= "all" or type(best) ~= "table" then
		return nil
	end
	local score, level = best.score, best.level
	if type(score) ~= "number" or score < 0 or score ~= math.floor(score) or score == math.huge then
		return nil
	end
	if type(level) ~= "number" or level < 1 or level ~= math.floor(level) or level == math.huge then
		return nil
	end
	return `YOUR BEST {string.format("%d", score)} {string.format("%d", level)} {Lobby.revivesText(
		best.revives
	)}`
end

-- The whole list text: the panel's lines, then the viewer's best line when there is one.
function Lobby.text(p: Panel, highlightRank: number?, best: any, id: string?): string
	local body = Lobby.lines(p, highlightRank)
	local line = Lobby.bestLine(best, id)
	if line == nil then
		return body
	end
	return `{body}\n{line}`
end

-- How long to wait before asking again after the nth failed answer in a row: 1, 2, 4 s, then stop.
function Lobby.retryAfter(failures: number): number?
	if failures ~= math.floor(failures) or failures < 1 or failures > Lobby.MAX_RETRIES then
		return nil
	end
	return Lobby.READ_GAP * 2 ^ (failures - 1)
end

-- The start button: live only when a destination is set and nothing is under way.
-- `level` (f0148): the picker's level when it is shown; the idle button then says which level it starts.
function Lobby.button(status: TravelPhase, configured: boolean, level: number?): Button
	if not configured then
		return { text = "UNAVAILABLE", enabled = false, message = "Starting is not set up yet." }
	elseif status == "going" then
		return { text = "STARTING...", enabled = false, message = nil }
	elseif status == "cooling" then
		return { text = "START GAME", enabled = false, message = "Could not start. Try again in a moment." }
	end
	return { text = if level then `START LEVEL {level}` else "START GAME", enabled = true, message = nil }
end

return Lobby
