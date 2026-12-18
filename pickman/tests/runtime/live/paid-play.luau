--!strict
-- Runs inside a real Roblox server of a live published place (Open Cloud Luau Execution), not under Lune.
-- Verifies paid play is configured live, both Developer Product ids are valid and distinct, the remotes exist,
-- Wallet reports live mode, and Receipts already installed ProcessReceipt at server boot (f0169).
local env: any = getfenv()
local game: any = env.game
local loadModule: any = env.require

local sss = game:GetService("ServerScriptService")
local paidPlay = sss:GetAttribute("PaidPlay")
assert(paidPlay == "live", "ServerScriptService.PaidPlay must be 'live', got " .. tostring(paidPlay))

local playId = sss:GetAttribute("PlayProductId")
local contId = sss:GetAttribute("ContinueProductId")
assert(
	type(playId) == "number" and playId >= 1 and playId == math.floor(playId),
	"ServerScriptService.PlayProductId must be a positive whole number"
)
assert(
	type(contId) == "number" and contId >= 1 and contId == math.floor(contId),
	"ServerScriptService.ContinueProductId must be a positive whole number"
)
assert(playId ~= contId, "PlayProductId and ContinueProductId must be distinct")

local rs = game:GetService("ReplicatedStorage")
local arcadePaid = rs:FindFirstChild("ArcadePaidPlay")
assert(arcadePaid, "ReplicatedStorage.ArcadePaidPlay is missing")
local testPurchase = arcadePaid:FindFirstChild("TestPurchase")
assert(
	testPurchase and testPurchase.ClassName == "RemoteEvent",
	"ReplicatedStorage.ArcadePaidPlay.TestPurchase RemoteEvent is missing"
)
assert(rs:FindFirstChild("Remotes"), "ReplicatedStorage.Remotes is missing")

local ss = game:GetService("ServerStorage")
local arcade = ss:FindFirstChild("Arcade")
assert(arcade, "ServerStorage.Arcade is missing")
local receiptsMod = arcade:FindFirstChild("Receipts")
assert(receiptsMod, "ServerStorage.Arcade.Receipts is missing")
local walletMod = arcade:FindFirstChild("Wallet")
assert(walletMod, "ServerStorage.Arcade.Wallet is missing")

local Wallet = loadModule(walletMod)
assert(Wallet.mode("pickman") == "live", "Wallet.mode('pickman') must be 'live'")
local Receipts = loadModule(receiptsMod)
assert(Receipts.start() == false, "Receipts.start() must already have been called at server boot")

return "PASS"
