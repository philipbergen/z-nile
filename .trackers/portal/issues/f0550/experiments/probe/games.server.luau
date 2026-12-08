--!strict
-- f0550 Beta experiment (E4, E5, E8, E9), the game place's half. Throwaway: published to Beta's game place only for
-- the experiment (f0550.md, Unknowns & experiments). At boot, before any player is looked at, it reads the record
-- the start place wrote in the MemoryStore hash map RECORDS, by game.PrivateServerId, once a second for up to
-- READ_SECONDS (f0550's Host rule R7): that read is the question (E4). Everything else (the person's run, the ids the
-- start place sent, what this server saw, its boots and its close) goes through the DataStore LOG, which every
-- place of an experience shares, so a store that is not shared between the places still yields a result.
-- For each arrival it also reads the record by the id the start place sent (shared: is the store shared at all,
-- whatever the ids are), writes what it saw under "result:<UserId>:<step>", shows it, and sends the person back to
-- the start place 8 s later.
local DataStoreService = game:GetService("DataStoreService")
local MemoryStoreService = game:GetService("MemoryStoreService")
local Players = game:GetService("Players")
local ServerScriptService = game:GetService("ServerScriptService")
local TeleportService = game:GetService("TeleportService")

local RECORDS = "F0550ProbeRecords"
local LOG = "F0550ProbeLog"
local READ_SECONDS = 15
local BACK_SECONDS = 8

local booted = os.clock()
local privateId = game.PrivateServerId
local ownerId = game.PrivateServerOwnerId
local records = MemoryStoreService:GetHashMap(RECORDS)
local log = DataStoreService:GetDataStore(LOG)

local record: any = nil
local tries = 0
local foundAt: number? = nil
local reading = true

local function since(): number
	return math.floor((os.clock() - booted) * 10) / 10
end

local function logGet(key: string): any
	local ok, value = pcall(function()
		return log:GetAsync(key)
	end)
	return if ok then value else nil
end

local function logSet(key: string, value: any)
	local ok, err = pcall(function()
		log:SetAsync(key, value)
	end)
	if not ok then
		warn(`[f0550 probe games] log write {key} failed: {err}`)
	end
end

print(
	`[f0550 probe games] boot: PrivateServerId="{privateId}" PrivateServerOwnerId={ownerId} JobId={game.JobId}`
)

if privateId ~= "" then
	task.spawn(function()
		pcall(function()
			log:UpdateAsync(`boots:{privateId}`, function(old: any): any
				local list = if type(old) == "table" then old else {}
				table.insert(list, game.JobId)
				return list
			end)
		end)
	end)
	game:BindToClose(function()
		logSet(`closed:{privateId}`, os.time())
	end)
	task.spawn(function()
		while since() < READ_SECONDS do
			tries += 1
			local ok, value = pcall(function()
				return records:GetAsync(privateId)
			end)
			if ok and value ~= nil then
				record = value
				foundAt = since()
				break
			end
			task.wait(1)
		end
		reading = false
		print(
			`[f0550 probe games] read: found={tostring(record ~= nil)} tries={tries} at={tostring(foundAt)}s`
		)
	end)
else
	reading = false
end

local function show(player: Player, lines: { string })
	local text = table.concat(lines, "\n")
	print(`[f0550 probe games] {player.Name}: {text}`)
	local gui = player:WaitForChild("PlayerGui", 10)
	if gui == nil then
		return
	end
	local screen = Instance.new("ScreenGui")
	screen.Name = "F0550Probe"
	screen.ResetOnSpawn = false
	local label = Instance.new("TextLabel")
	label.Size = UDim2.fromScale(0.9, 0.8)
	label.Position = UDim2.fromScale(0.05, 0.1)
	label.BackgroundColor3 = Color3.fromRGB(10, 30, 50)
	label.TextColor3 = Color3.fromRGB(200, 240, 255)
	label.TextSize = 20
	label.TextWrapped = true
	label.TextXAlignment = Enum.TextXAlignment.Left
	label.TextYAlignment = Enum.TextYAlignment.Top
	label.Text = text
	label.Parent = screen
	screen.Parent = gui
end

local function arrive(player: Player)
	local playerAt = since()
	while reading do
		task.wait(0.5)
	end
	local run = logGet(`run:{player.UserId}`)
	local stepNo = if type(run) == "table" then run.current else nil
	-- the id the start place sent for this step, and whether the record is there under it (the store is shared)
	local sent = if stepNo ~= nil then logGet(`sent:{player.UserId}:{stepNo}`) else nil
	local sentId = if type(sent) == "table" and type(sent.id) == "string" then sent.id else nil
	local shared = false
	if sentId ~= nil then
		local ok, value = pcall(function()
			return records:GetAsync(sentId)
		end)
		shared = ok and value ~= nil
	end
	local result = {
		step = stepNo,
		privateId = privateId,
		ownerId = ownerId,
		jobId = game.JobId,
		found = record ~= nil,
		shared = shared,
		tries = tries,
		foundAt = foundAt or -1,
		playerAt = playerAt,
		maxPlayers = Players.MaxPlayers,
	}
	if stepNo ~= nil then
		logSet(`result:{player.UserId}:{stepNo}`, result)
	end
	show(player, {
		`f0550 probe: game place, step {tostring(stepNo)}`,
		`PrivateServerId "{privateId}"  owner {ownerId}`,
		`sent id "{tostring(sentId)}"  equal: {tostring(sentId ~= nil and sentId == privateId)}`,
		`record by PrivateServerId: {tostring(result.found)} after {tries} reads, {tostring(foundAt)} s after boot`,
		`record by the sent id: {tostring(shared)}`,
		`player arrived {playerAt} s after boot`,
		`Players.MaxPlayers {Players.MaxPlayers}`,
		`back to the start place in {BACK_SECONDS} s`,
	})
	task.wait(BACK_SECONDS)
	if player.Parent ~= nil then
		local ok, err = pcall(function()
			TeleportService:TeleportAsync(
				ServerScriptService:GetAttribute("PortalPlaceId") :: number,
				{ player }
			)
		end)
		if not ok then
			show(player, { `f0550 probe: the way back failed: {err}`, "leave and rejoin Beta to go on" })
		end
	end
end

Players.PlayerAdded:Connect(arrive)
for _, player in Players:GetPlayers() do
	task.spawn(arrive, player)
end
