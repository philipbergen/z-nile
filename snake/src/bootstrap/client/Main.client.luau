--!strict
-- Standalone Snake client bootstrap (f0213): starts ReplicatedStorage.Games.snake.
-- Never mounted in portal/games.project.json, where Dispatch starts the client entry when admitted.
require("@game/ReplicatedStorage/Games/snake").start()
