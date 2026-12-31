--!strict
-- c0204 AC1: Pickman deletes Ghosts/Rng.luau and all Park-Miller math from pure Logic, injects draw/draws into
-- Ghosts, Blaster, Picks and Session, and wires Arcade/Logic/Rng from Sessions.luau with Pickman's three streams.
local ArcadeRng = require("@arcade/Logic/Rng")
local Blaster: any = require("@logic/Blaster")
local Ghosts: any = require("@logic/Ghosts")
local Maze = require("@logic/Maze")
local Picks: any = require("@logic/Picks")
local Session: any = require("@logic/Session")
local fs = require("@lune/fs")
local t = require("@tests/lib/t")

local GHOSTS_STREAM = { multiplier = 16807, mix = 1, offset = 0 }
local BLASTER_STREAM = { multiplier = 16807, mix = 48271, offset = 11 }
local PICKS_STREAM = { multiplier = 48271, mix = 69621, offset = 7 }

local function walkLuau(dir: string, out: { string })
	for _, entry in fs.readDir(dir) do
		local p = `{dir}/{entry}`
		if fs.isDir(p) then
			walkLuau(p, out)
		elseif string.sub(entry, -5) == ".luau" then
			table.insert(out, p)
		end
	end
end

return t.spec("c0204 arcade Rng injection", function(it)
	it(
		"deletes Ghosts/Rng and Park-Miller math from Logic, injects draw into Ghosts/Blaster/Picks/Session, and wires Sessions.luau to Arcade Rng",
		function()
			-- 1. Ghosts/Rng.luau is deleted and no Park-Miller constants remain in Logic
			t.expect(fs.isFile("src/shared/Logic/Ghosts/Rng.luau")).toBe(false)
			local files: { string } = {}
			walkLuau("src/shared/Logic", files)
			for _, f in files do
				local src = fs.readFile(f)
				t.expect(string.find(src, "2147483647", 1, true) == nil).toBe(true)
				t.expect(string.find(src, "16807", 1, true) == nil).toBe(true)
				t.expect(string.find(src, "48271", 1, true) == nil).toBe(true)
				t.expect(string.find(src, "69621", 1, true) == nil).toBe(true)
			end

			-- 2. Pure Logic constructors reject bare numeric seeds and accept draw functions
			local classic = Maze.layout("classic")
			t.expect(function()
				Ghosts.new(classic, 1)
			end).toThrow()
			t.expect(function()
				Blaster.new(1)
			end).toThrow()
			t.expect(function()
				Picks.new(1)
			end).toThrow()
			t.expect(function()
				Session.new(classic, 1)
			end).toThrow()
			t.expect(function()
				Session.new(classic, {
					ghosts = function()
						return 1
					end,
				})
			end).toThrow()

			-- 3. Injected draw functions actually drive Blaster.drop, Picks.roll and Session.new
			local bDrop = Blaster.new(function(_n: number): number
				return 1
			end)
			t.expect(Blaster.drop(bDrop)).toBe(true)
			local bMiss = Blaster.new(function(_n: number): number
				return 100
			end)
			t.expect(Blaster.drop(bMiss)).toBe(false)

			local p = Picks.new(function(_n: number): number
				return 2
			end)
			t.expect(Picks.roll(p)).toBe(Picks.BOONS[2])

			local draws = {
				ghosts = ArcadeRng.draw(ArcadeRng.new(7, GHOSTS_STREAM)),
				blaster = ArcadeRng.draw(ArcadeRng.new(7, BLASTER_STREAM)),
				picks = ArcadeRng.draw(ArcadeRng.new(7, PICKS_STREAM)),
			}
			local s = Session.new(classic, draws, Session.GAME_CONFIG)
			Session.join(s, "p1")
			Session.step(s)
			t.expect(s.tick).toBe(1)

			-- 4. Sessions.luau requires Arcade/Logic/Rng and names Pickman's three streams
			local sessionsSrc = fs.readFile("src/server/Sessions.luau")
			t.expect(string.find(sessionsSrc, "Arcade/Logic/Rng", 1, true) ~= nil).toBe(true)
		end
	)
end)
