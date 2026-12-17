--!strict
-- Hosted (f0550): which games the shared game place contains, and the player-facing refusal texts.
-- The truth is the shared place's Rojo project file: a game is mounted when both ServerStorage.Games.<name> and
-- ReplicatedStorage.Games.<name> are present. Requires only GameTable so Lune deploy scripts load it as @arcade/Hosted.
local GameTable = require("./GameTable")

local Hosted = {}

Hosted.ATTRIBUTE = "GamesHosted"
Hosted.FOLDER = "Games"

Hosted.MESSAGE = table.freeze({
	full = "This game is full. Taking you back to the arcade. Your play is still yours.",
	unknown = "No game is running here. Taking you back to the arcade. Your play is still yours.",
})

Hosted.KICK = table.freeze({
	full = "This game is full. Rejoin the arcade to play. Your play is still yours.",
	unknown = "No game is running here. Rejoin the arcade to play. Your play is still yours.",
})

function Hosted.parse(raw: any): { [string]: boolean }
	local out: { [string]: boolean } = {}
	if type(raw) ~= "string" then
		return table.freeze(out)
	end
	for _, part in string.split(raw, ",") do
		local trimmed = string.match(part, "^%s*(.-)%s*$")
		if trimmed ~= nil and GameTable.entry(trimmed) ~= nil then
			out[trimmed] = true
		end
	end
	return table.freeze(out)
end

function Hosted.encode(names: { string }): string
	local present: { [string]: boolean } = {}
	for _, name in names do
		if type(name) == "string" and GameTable.entry(name) ~= nil then
			present[name] = true
		end
	end
	local out: { string } = {}
	for _, e in GameTable.LIST do
		if present[e.name] then
			table.insert(out, e.name)
		end
	end
	return table.concat(out, ",")
end

function Hosted.mounted(project: any): { string }
	if type(project) ~= "table" or type(project.tree) ~= "table" then
		return {}
	end
	local ss = project.tree.ServerStorage
	local rs = project.tree.ReplicatedStorage
	if type(ss) ~= "table" or type(rs) ~= "table" then
		return {}
	end
	local serverGames = ss[Hosted.FOLDER]
	local clientGames = rs[Hosted.FOLDER]
	if type(serverGames) ~= "table" or type(clientGames) ~= "table" then
		return {}
	end
	local out: { string } = {}
	for _, e in GameTable.LIST do
		if type(serverGames[e.name]) == "table" and type(clientGames[e.name]) == "table" then
			table.insert(out, e.name)
		end
	end
	return out
end

return table.freeze(Hosted)
