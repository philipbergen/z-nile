--!strict
-- Runs inside a real Roblox server of a published live Portal or Games place (f0870), through Open Cloud's Luau
-- Execution API, not under Lune. Returns "PASS"; anything else, or an error, fails.
local env: any = getfenv() :: any
local game: any = env.game
local req: any = env.require

local MAX_ID = 2 ^ 53 - 1

local function isPositiveWhole(v: any): boolean
	return type(v) == "number" and v == v and v >= 1 and v <= MAX_ID and v == math.floor(v)
end

local rs = game:GetService("ReplicatedStorage")
local ss = game:GetService("ServerStorage")
local sss = game:GetService("ServerScriptService")

assert(sss:GetAttribute("PaidPlay") == "live", "ServerScriptService.PaidPlay must be live")

local playId = sss:GetAttribute("PlayProductId")
local contId = sss:GetAttribute("ContinueProductId")
assert(isPositiveWhole(playId), "ServerScriptService.PlayProductId must be a positive whole number")
assert(isPositiveWhole(contId), "ServerScriptService.ContinueProductId must be a positive whole number")
assert(playId ~= contId, "PlayProductId and ContinueProductId must be distinct")

for _, attr in
	{
		"SnakePlayProductId",
		"SnakeReviveProductId",
		"InvadersPlayProductId",
		"InvadersReviveProductId",
		"AsteroidsPlayProductId",
		"AsteroidsReviveProductId",
	}
do
	assert(sss:GetAttribute(attr) == 0, "ServerScriptService." .. attr .. " must be 0")
end

local arcade = ss:FindFirstChild("Arcade")
assert(arcade ~= nil, "ServerStorage.Arcade is missing")
local receiptsMod = arcade:FindFirstChild("Receipts")
local walletMod = arcade:FindFirstChild("Wallet")
assert(receiptsMod ~= nil, "ServerStorage.Arcade.Receipts is missing")
assert(walletMod ~= nil, "ServerStorage.Arcade.Wallet is missing")

local Wallet = req(walletMod)
assert(Wallet.mode("pickman") == "live", "Wallet.mode('pickman') must be live")
for _, title in { "snake", "invaders", "asteroids" } do
	assert(Wallet.mode(title) == "closed", "Wallet.mode('" .. title .. "') must be closed")
end

if sss:FindFirstChild("Host") == nil then
	-- Portal: Plays.start() installs ProcessReceipt at boot and creates ArcadePaidPlay.TestPurchase.
	assert(rs:FindFirstChild("Remotes") ~= nil, "ReplicatedStorage.Remotes is missing on Portal")
	local arcadePaid = rs:FindFirstChild("ArcadePaidPlay")
	assert(arcadePaid ~= nil, "ReplicatedStorage.ArcadePaidPlay is missing on Portal")
	local testRemote = arcadePaid:FindFirstChild("TestPurchase")
	assert(
		testRemote ~= nil and testRemote.ClassName == "RemoteEvent",
		"ReplicatedStorage.ArcadePaidPlay.TestPurchase RemoteEvent is missing on Portal"
	)
	local Receipts = req(receiptsMod)
	assert(Receipts.start() == false, "Receipts.start() must return false (already started on Portal)")
else
	-- Games: Host defers launching a game and calling Receipts.start() until a reserved server record arrives.
	local pickman = rs:FindFirstChild("Pickman")
	assert(
		pickman ~= nil and pickman:FindFirstChild("Remotes") ~= nil,
		"ReplicatedStorage.Pickman.Remotes is missing on Games"
	)
	local serverGames = ss:FindFirstChild("Games")
	assert(
		serverGames ~= nil and serverGames:FindFirstChild("pickman") ~= nil,
		"ServerStorage.Games.pickman is missing on Games"
	)
end

return "PASS"
