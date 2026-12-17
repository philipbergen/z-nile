--!strict
-- Host (f0550): pure state machine for a server of the shared place. Learns its title, mode and player cap from a
-- server-only record keyed by the reserved server id; holds arrivals while reading and while the title starts, admits
-- up to the cap once started, refuses overflow as "full", and refuses unusable, missing or failed starts as "unknown".
export type Mode = "solo" | "pair" | "arena"
export type Record = { title: string, mode: Mode, cap: number }
export type Lineup = { [string]: { [string]: number } }
export type Reason = "full" | "unknown"
export type Answer = "admit" | "wait" | Reason
export type Phase = "reading" | "starting" | "hosting" | "refusing"
export type Verdict = { id: string, answer: "admit" | Reason }
export type State = {
	phase: Phase,
	record: Record?,
	began: number,
	next: number,
	chosen: number,
	seats: { [string]: boolean },
	count: number,
	waiting: { string },
}

local Host = {}

Host.MAP = "ArcadeServers"
Host.RECORD_SECONDS = 3600
Host.READ_SECONDS = 15
Host.RETRY_SECONDS = 1
Host.START_SECONDS = 10
Host.REFUSE_SECONDS = 15
Host.ATTRIBUTE = "ArcadeGame"
Host.ADMITTED = "ArcadeAdmitted"
Host.REFUSED = "ArcadeRefused"

local function whole(n: any): boolean
	return type(n) == "number" and n == n and n ~= math.huge and n ~= -math.huge and n == math.floor(n)
end

local function refuseAll(s: State): { Verdict }
	s.phase = "refusing"
	local out: { Verdict } = {}
	for _, id in s.waiting do
		table.insert(out, { id = id, answer = "unknown" :: "unknown" })
	end
	s.waiting = {}
	return out
end

function Host.record(title: string, mode: Mode, cap: number): Record
	return { title = title, mode = mode, cap = cap }
end

function Host.lineup(
	list: { { name: string, seats: { { mode: string, cap: number } } } },
	hosted: { [string]: any }
): Lineup
	local out: Lineup = {}
	for _, entry in list do
		if hosted[entry.name] then
			local modes: { [string]: number } = {}
			for _, seat in entry.seats do
				modes[seat.mode] = seat.cap
			end
			out[entry.name] = modes
		end
	end
	return out
end

function Host.parse(raw: any, lineup: Lineup): Record?
	if type(raw) ~= "table" then
		return nil
	end
	local title = raw.title
	if type(title) ~= "string" then
		return nil
	end
	local modes = lineup[title]
	if type(modes) ~= "table" then
		return nil
	end
	local mode = raw.mode
	if type(mode) ~= "string" then
		return nil
	end
	local limit = modes[mode]
	if type(limit) ~= "number" then
		return nil
	end
	local cap = raw.cap
	if not whole(cap) or cap < 1 or cap > limit then
		return nil
	end
	return { title = title, mode = mode :: Mode, cap = cap }
end

function Host.new(now: number): State
	return {
		phase = "reading",
		record = nil,
		began = now,
		next = now,
		chosen = 0,
		seats = {},
		count = 0,
		waiting = {},
	}
end

function Host.phase(s: State): Phase
	return s.phase
end

function Host.due(s: State, now: number): boolean
	return s.phase == "reading" and now >= s.next
end

function Host.read(s: State, raw: any, lineup: Lineup, now: number): { Verdict }
	if s.phase ~= "reading" then
		return {}
	end
	if raw == nil then
		if now - s.began >= Host.READ_SECONDS then
			return refuseAll(s)
		end
		s.next = now + Host.RETRY_SECONDS
		return {}
	end
	local rec = Host.parse(raw, lineup)
	if rec == nil then
		return refuseAll(s)
	end
	s.phase = "starting"
	s.record = rec
	s.chosen = now
	return {}
end

function Host.started(s: State, ok: boolean, _now: number): { Verdict }
	if s.phase ~= "starting" then
		return {}
	end
	if not ok then
		return refuseAll(s)
	end
	s.phase = "hosting"
	local rec = s.record :: Record
	local out: { Verdict } = {}
	local queue = s.waiting
	s.waiting = {}
	for _, id in queue do
		if s.seats[id] then
			table.insert(out, { id = id, answer = "admit" :: "admit" })
		elseif s.count < rec.cap then
			s.seats[id] = true
			s.count += 1
			table.insert(out, { id = id, answer = "admit" :: "admit" })
		else
			table.insert(out, { id = id, answer = "full" :: "full" })
		end
	end
	return out
end

function Host.tick(s: State, now: number): { Verdict }
	if s.phase == "reading" then
		if now - s.began >= Host.READ_SECONDS then
			return refuseAll(s)
		end
	elseif s.phase == "starting" then
		if now - s.chosen >= Host.START_SECONDS then
			return refuseAll(s)
		end
	end
	return {}
end

function Host.arrive(s: State, id: string): Answer
	if s.phase == "reading" or s.phase == "starting" then
		if table.find(s.waiting, id) == nil then
			table.insert(s.waiting, id)
		end
		return "wait"
	end
	if s.phase == "refusing" then
		return "unknown"
	end
	if s.seats[id] then
		return "admit"
	end
	local rec = s.record :: Record
	if s.count < rec.cap then
		s.seats[id] = true
		s.count += 1
		return "admit"
	end
	return "full"
end

function Host.leave(s: State, id: string)
	if s.seats[id] then
		s.seats[id] = nil
		s.count -= 1
	end
	local at = table.find(s.waiting, id)
	if at ~= nil then
		table.remove(s.waiting, at)
	end
end

return table.freeze(Host)
