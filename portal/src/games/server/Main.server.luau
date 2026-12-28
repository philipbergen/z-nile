--!strict
-- Shared game place server boot (f0550): starts the arcade Host with the games mounted in ServerStorage.Games.
-- To host a game, mount its server entry at ServerStorage.Games.<name> in games.project.json and add a loader
-- `<name> = function() ... end` returning that entry here.
require("@game/ServerStorage/Arcade/Host").start({
	pickman = function()
		return require("@game/ServerStorage/Games/pickman")
	end,
	snake = function()
		return require("@game/ServerStorage/Games/snake")
	end,
	invaders = function()
		return require("@game/ServerStorage/Games/invaders")
	end,
	asteroids = function()
		return require("@game/ServerStorage/Games/asteroids")
	end,
})
