--!strict
-- f0187 AC2: pickman/default.project.json and portal/games.project.json expose ToPortal/PortalStatus remotes
-- (no ToLobby/LobbyStatus/PlayAgain) and PortalPlaceId = 0 (no LobbyPlaceId).
local fs = require("@lune/fs")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local SHARED_PROJECT = "../portal/games.project.json"

local function find(root: any, path: { string }): any
	local node = root
	for _, part in path do
		node = node and node:FindFirstChild(part)
	end
	return node
end

local function checkPlace(root: any, label: string)
	local remotes = find(root, { "ReplicatedStorage", "Pickman", "Remotes" })
	t.expect(`{label} Pickman.Remotes: {if remotes then remotes.ClassName else "nil"}`)
		.toBe(`{label} Pickman.Remotes: Folder`)
	local toPortal = remotes:FindFirstChild("ToPortal")
	local portalStatus = remotes:FindFirstChild("PortalStatus")
	t.expect(`{label} ToPortal: {if toPortal then toPortal.ClassName else "nil"}`)
		.toBe(`{label} ToPortal: RemoteEvent`)
	t.expect(`{label} PortalStatus: {if portalStatus then portalStatus.ClassName else "nil"}`)
		.toBe(`{label} PortalStatus: RemoteEvent`)
	t.expect(`{label} ToLobby: {tostring(remotes:FindFirstChild("ToLobby"))}`).toBe(`{label} ToLobby: nil`)
	t.expect(`{label} LobbyStatus: {tostring(remotes:FindFirstChild("LobbyStatus"))}`)
		.toBe(`{label} LobbyStatus: nil`)
	t.expect(`{label} PlayAgain: {tostring(remotes:FindFirstChild("PlayAgain"))}`)
		.toBe(`{label} PlayAgain: nil`)

	local sss = root:GetService("ServerScriptService")
	t.expect(`{label} PortalPlaceId: {tostring(sss:GetAttribute("PortalPlaceId"))}`)
		.toBe(`{label} PortalPlaceId: 0`)
	t.expect(`{label} LobbyPlaceId: {tostring(sss:GetAttribute("LobbyPlaceId"))}`)
		.toBe(`{label} LobbyPlaceId: nil`)
end

return t.spec("f0187 place configs use Portal return contract", function(it)
	it("defines ToPortal, PortalStatus and PortalPlaceId = 0 in standalone and shared places", function()
		checkPlace(place.load(), "standalone")
		t.expect(`{SHARED_PROJECT} exists: {tostring(fs.isFile(SHARED_PROJECT))}`)
			.toBe(`{SHARED_PROJECT} exists: true`)
		checkPlace(place.load(SHARED_PROJECT), "shared")
	end)
end)
