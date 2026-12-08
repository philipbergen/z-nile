--!strict
-- f0550 Beta experiment (E4, E5, E8, E9), the start place's half. Throwaway: published to Beta's start place only for
-- the experiment, then Beta's own builds are published again (f0550.md, Unknowns & experiments). It never runs in
-- the shared game place's code and nothing in src/ requires it.
--
-- One person joins Beta once. Each time they arrive here this script takes the next step of their run. The record
-- under test goes in the MemoryStore hash map RECORDS (the store f0550's portal writes); the bookkeeping (the run
-- under "run:<UserId>", the id sent at each step, what the game place saw) goes in the DataStore LOG, which every
-- place of an experience shares, so the summary can tell a store that is not shared (E4) from ids that differ (E5):
--   steps 1..ROUNDS: a fresh reserved server: log "sent:<UserId>:<step>" = the new GUID, write the record
--     { title, mode, cap, id, step } under that GUID with SetAsync, then teleport with it as ReservedServerId (the
--     order f0550's portal uses); the teleport result's PrivateServerId is logged under "resultid:<UserId>:<step>"
--     (E5's fallback key);
--   step ROUNDS + 1: the last round's id again, once its server has closed (the game server logs "closed:<id>"
--     from BindToClose): does a closed reserved server boot again for the same id (E8)?
--   step ROUNDS + 2: a plain teleport with no options, to a public server of the game place (E5's other half);
--   then: the summary, read from what the game place logged under "result:<UserId>:<step>", one PASS or FAIL line
--     per question and the one pass line, shown on screen and printed to the server's output.
local DataStoreService = game:GetService("DataStoreService")
local HttpService = game:GetService("HttpService")
local MemoryStoreService = game:GetService("MemoryStoreService")
local Players = game:GetService("Players")
local ServerScriptService = game:GetService("ServerScriptService")
local TeleportService = game:GetService("TeleportService")

local RECORDS = "F0550ProbeRecords"
local LOG = "F0550ProbeLog"
local ROUNDS = 10
local HOUR = 3600
local CLOSE_WAIT = 180 -- seconds to wait for the last round's server to close before reusing its id
local READ_SECONDS = 15 -- f0550's Host.READ_SECONDS
local MIN_PLAYERS = 8 -- the largest cap of a seat hosted at Milestone A (Pickman's solo)

local gamesPlace = tonumber(ServerScriptService:GetAttribute("GamesPlaceId")) or 0
local records = MemoryStoreService:GetHashMap(RECORDS)
local log = DataStoreService:GetDataStore(LOG)

local function show(player: Player, lines: { string })
	local text = table.concat(lines, "\n")
	print(`[f0550 probe start] {player.Name}: {text}`)
	local gui = player:FindFirstChildOfClass("PlayerGui")
	if gui == nil then
		return
	end
	local screen = gui:FindFirstChild("F0550Probe") :: ScreenGui?
	if screen == nil then
		local made = Instance.new("ScreenGui")
		made.Name = "F0550Probe"
		made.ResetOnSpawn = false
		local label = Instance.new("TextLabel")
		label.Name = "Text"
		label.Size = UDim2.fromScale(0.9, 0.8)
		label.Position = UDim2.fromScale(0.05, 0.1)
		label.BackgroundColor3 = Color3.fromRGB(20, 20, 20)
		label.TextColor3 = Color3.fromRGB(240, 220, 120)
		label.TextSize = 18
		label.TextWrapped = true
		label.TextXAlignment = Enum.TextXAlignment.Left
		label.TextYAlignment = Enum.TextYAlignment.Top
		label.Parent = made
		made.Parent = gui
		screen = made
	end
	local label = (screen :: ScreenGui):FindFirstChild("Text") :: TextLabel
	label.Text = text
end

local function logGet(key: string): any
	local ok, value = pcall(function()
		return log:GetAsync(key)
	end)
	return if ok then value else nil
end

local function logSet(key: string, value: any): boolean
	local ok, err = pcall(function()
		log:SetAsync(key, value)
	end)
	if not ok then
		warn(`[f0550 probe start] log write {key} failed: {err}`)
	end
	return ok
end

local function writeRecord(id: string, value: any): boolean
	local ok, err = pcall(function()
		records:SetAsync(id, value, HOUR)
	end)
	if not ok then
		warn(`[f0550 probe start] record write {id} failed: {err}`)
	end
	return ok
end

-- teleports one player; answers whether it was sent, the error, and the result's PrivateServerId ("" when none)
local function send(player: Player, reserved: string?): (boolean, string, string)
	local last = ""
	for _ = 1, 2 do
		local ok, res = pcall(function(): any
			local options = Instance.new("TeleportOptions")
			if reserved ~= nil then
				options.ReservedServerId = reserved
			end
			return TeleportService:TeleportAsync(gamesPlace, { player }, options)
		end)
		if ok then
			local id = if typeof(res) == "Instance" then (res :: any).PrivateServerId else ""
			return true, "", if type(id) == "string" then id else ""
		end
		last = tostring(res)
		task.wait(2)
	end
	return false, last, ""
end

local function verdict(ok: boolean): string
	return if ok then "PASS" else "FAIL"
end

local function summary(player: Player, run: any)
	local found, shared, same, resultSame, owner0 = 0, 0, 0, 0, 0
	local lines = { "f0550 probe: summary" }
	for step = 1, ROUNDS do
		local r = logGet(`result:{player.UserId}:{step}`)
		local sent = logGet(`sent:{player.UserId}:{step}`)
		local resultId = logGet(`resultid:{player.UserId}:{step}`)
		local sentId = if type(sent) == "table" then sent.id else nil
		if type(r) ~= "table" then
			table.insert(lines, `step {step}: no result (sent {tostring(sentId)})`)
		else
			local inTime = r.found == true and type(r.foundAt) == "number" and r.foundAt <= READ_SECONDS
			local isShared = r.found == true or r.shared == true
			local isSame = type(sentId) == "string" and sentId ~= "" and r.privateId == sentId
			local isResultSame = type(resultId) == "string" and resultId ~= "" and r.privateId == resultId
			found += if inTime then 1 else 0
			shared += if isShared then 1 else 0
			same += if isSame then 1 else 0
			resultSame += if isResultSame then 1 else 0
			owner0 += if r.ownerId == 0 then 1 else 0
			table.insert(
				lines,
				`step {step}: found={tostring(r.found)} at={tostring(r.foundAt)}s tries={tostring(r.tries)} shared={tostring(
					isShared
				)} id=sent:{tostring(isSame)} result:{tostring(isResultSame)} owner={tostring(r.ownerId)}`
			)
		end
	end
	local reopen = logGet(`result:{player.UserId}:{ROUNDS + 1}`)
	local public = logGet(`result:{player.UserId}:{ROUNDS + 2}`)
	local boots = if run.last then logGet(`boots:{run.last}`) else nil
	local reopened = type(reopen) == "table"
		and reopen.found == true
		and reopen.privateId == run.last
		and type(boots) == "table"
		and #boots >= 2
		and boots[1] ~= boots[#boots]
	local publicEmpty = type(public) == "table" and public.privateId == ""
	local max = if type(reopen) == "table"
		then reopen.maxPlayers
		elseif type(public) == "table" then public.maxPlayers
		else "?"
	table.insert(
		lines,
		`E4 {verdict(found == ROUNDS)}: record found by PrivateServerId within {READ_SECONDS} s on {found} of {ROUNDS}; under the sent id on {shared} of {ROUNDS} (the store is shared)`
	)
	table.insert(
		lines,
		`E5 {verdict(same == ROUNDS and publicEmpty)}: PrivateServerId equals the sent id on {same} of {ROUNDS}, the teleport result's id on {resultSame}; public server id empty: {tostring(
			publicEmpty
		)}`
	)
	table.insert(
		lines,
		`R48 {verdict(owner0 == ROUNDS)}: PrivateServerOwnerId is 0 on {owner0} of {ROUNDS} reserved servers`
	)
	table.insert(
		lines,
		`E8 {verdict(reopened == true)}: closed server (closed seen: {tostring(run.closedSeen == true)}) booted again for the same id: {tostring(
			reopened
		)}, boots {if type(boots) == "table" then #boots else 0}`
	)
	table.insert(
		lines,
		`E9 {verdict(type(max) == "number" and max >= MIN_PLAYERS)}: the game place's Players.MaxPlayers is {tostring(
			max
		)} (needs at least {MIN_PLAYERS})`
	)
	local pass =
		`F0550 PROBE: E4 {found}/{ROUNDS} shared={shared}/{ROUNDS}; E5 {same}/{ROUNDS} result-id={resultSame}/{ROUNDS} public-empty={tostring(
			publicEmpty
		)} owner0={owner0}/{ROUNDS}; E8 {tostring(reopened)}; E9 MaxPlayers={tostring(max)}`
	table.insert(lines, pass)
	show(player, lines)
	print(pass)
	logSet(`run:{player.UserId}`, { step = 0, done = true })
end

local function step(player: Player)
	if gamesPlace == 0 then
		show(player, { "f0550 probe: GamesPlaceId is 0; publish with experiments/publish.sh" })
		return
	end
	local run = logGet(`run:{player.UserId}`) or { step = 0 }
	if run.done then
		run = { step = 0 }
	end
	local nextStep = (run.step or 0) + 1
	if nextStep <= ROUNDS then
		local id = HttpService:GenerateGUID(false)
		show(player, { `f0550 probe: step {nextStep} of {ROUNDS + 2}: a fresh reserved server`, `id {id}` })
		if not logSet(`sent:{player.UserId}:{nextStep}`, { id = id }) then
			show(player, { `f0550 probe: step {nextStep}: the log write failed; rejoin to try again` })
			return
		end
		local record = { title = "probe", mode = "solo", cap = 8, id = id, step = nextStep }
		if not writeRecord(id, record) then
			show(player, { `f0550 probe: step {nextStep}: the record write failed; rejoin to try again` })
			return
		end
		logSet(`run:{player.UserId}`, { step = nextStep, current = nextStep, last = id })
		local ok, err, resultId = send(player, id)
		if ok then
			logSet(`resultid:{player.UserId}:{nextStep}`, resultId)
		else
			show(player, { `f0550 probe: step {nextStep}: teleport failed: {err}` })
		end
	elseif nextStep == ROUNDS + 1 then
		local waited = 0
		local closed = logGet(`closed:{run.last}`)
		while closed == nil and waited < CLOSE_WAIT and player.Parent ~= nil do
			show(player, {
				`f0550 probe: step {nextStep} of {ROUNDS + 2}: waiting for step {ROUNDS}'s server to close`,
				`{waited} of {CLOSE_WAIT} s`,
			})
			task.wait(5)
			waited += 5
			closed = logGet(`closed:{run.last}`)
		end
		if player.Parent == nil then
			return
		end
		logSet(`sent:{player.UserId}:{nextStep}`, { id = run.last })
		logSet(
			`run:{player.UserId}`,
			{ step = nextStep, current = nextStep, last = run.last, closedSeen = closed ~= nil }
		)
		show(player, { `f0550 probe: step {nextStep}: the same id again`, `id {run.last}` })
		local ok, err = send(player, run.last)
		if not ok then
			show(player, { `f0550 probe: step {nextStep}: teleport failed: {err}` })
		end
	elseif nextStep == ROUNDS + 2 then
		logSet(
			`run:{player.UserId}`,
			{ step = nextStep, current = nextStep, last = run.last, closedSeen = run.closedSeen }
		)
		show(player, { `f0550 probe: step {nextStep} of {ROUNDS + 2}: a public server (no reserved id)` })
		local ok, err = send(player, nil)
		if not ok then
			show(player, { `f0550 probe: step {nextStep}: teleport failed: {err}` })
		end
	else
		summary(player, run)
	end
end

TeleportService.TeleportInitFailed:Connect(
	function(player: Player, result: Enum.TeleportResult, message: string)
		show(player, { `f0550 probe: teleport failed: {tostring(result)} {message}`, "rejoin to go on" })
	end
)

Players.PlayerAdded:Connect(function(player: Player)
	task.wait(3) -- let the PlayerGui arrive
	step(player)
end)
for _, player in Players:GetPlayers() do
	task.spawn(step, player)
end
