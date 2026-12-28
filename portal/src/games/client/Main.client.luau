--!strict
-- Shared game place client boot (f0550): starts the client dispatcher with the games mounted in ReplicatedStorage.Games.
-- To host a game, mount its client entry at ReplicatedStorage.Games.<name> in games.project.json and add a loader
-- `<name> = function() ... end` returning that entry here.
require("./Dispatch").start({
	pickman = function()
		return require("@game/ReplicatedStorage/Games/pickman")
	end,
	snake = function()
		return require("@game/ReplicatedStorage/Games/snake")
	end,
	invaders = function()
		return require("@game/ReplicatedStorage/Games/invaders")
	end,
	asteroids = function()
		return require("@game/ReplicatedStorage/Games/asteroids")
	end,
})
