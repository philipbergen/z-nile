--!strict
-- c0826 AC2: verifies tests/acceptance/f0213/adapters.spec.luau still requires mode="bogus" to throw.
local Hosted = require("@arcade/Hosted")
local Look = require("@arcade/Logic/Look")
local Maps = require("@logic/Maps")
local Pad = require("@arcade/Logic/Pad")
local Places = require("@arcade/Places")
local Rng = require("@arcade/Logic/Rng")
local SnakeSession = require("@logic/SnakeSession")
local SnakeView = require("@logic/SnakeView")
local Touch = require("@arcade/Logic/Touch")
local Travel = require("@arcade/Logic/Travel")
local World = require("@logic/World")
local fs = require("@lune/fs")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local BOGUS_ALLOWED_SERVER = [[
--!strict
local Server = {}
local started = false

function Server.start(context: any)
	if started then
		return
	end
	if context.mode == "bogus" or context.mode == "arena" then
		return
	end
	if context.mode ~= "solo" then
		error(`snake: unsupported mode "{tostring(context.mode)}"`, 2)
	end
	started = true
	local Sessions = require("@self" .. "/Sessions")
	Sessions.start(context)
end

return Server
]]

local function wrapPlace(serverSource: string): any
	return {
		load = function(): any
			local realBuilt: any = place.load()
			return {
				GetService = function(_self: any, svcName: string): any
					local realSvc = realBuilt:GetService(svcName)
					if svcName ~= "ServerStorage" then
						return realSvc
					end
					return {
						FindFirstChild = function(_s: any, childName: string): any
							local realGames = realSvc:FindFirstChild(childName)
							if childName ~= "Games" or realGames == nil then
								return realGames
							end
							return {
								FindFirstChild = function(_g: any, gameName: string): any
									local realSnake = realGames:FindFirstChild(gameName)
									if gameName ~= "snake" or realSnake == nil then
										return realSnake
									end
									return {
										Source = serverSource,
										FindFirstChild = function(_sn: any, subName: string): any
											return realSnake:FindFirstChild(subName)
										end,
									}
								end,
							}
						end,
					}
				end,
			}
		end,
	}
end

return t.spec("c0826 AC2 bogus mode rejected", function(it)
	it("fails f0213 server-entry case when Server.start accepts mode=bogus without throwing", function()
		local cases: { { name: string, fn: () -> () } } = {}
		local fakeT = {
			expect = t.expect,
			spec = function(_suiteName: string, body: ((string, () -> ()) -> ()) -> ())
				body(function(caseName: string, fn: () -> ())
					table.insert(cases, { name = caseName, fn = fn })
				end)
				return { name = _suiteName, cases = cases }
			end,
		}
		local modules: { [string]: any } = {
			["@arcade/Hosted"] = Hosted,
			["@arcade/Logic/Look"] = Look,
			["@logic/Maps"] = Maps,
			["@arcade/Logic/Pad"] = Pad,
			["@arcade/Places"] = Places,
			["@arcade/Logic/Rng"] = Rng,
			["@logic/SnakeSession"] = SnakeSession,
			["@logic/SnakeView"] = SnakeView,
			["@arcade/Logic/Touch"] = Touch,
			["@arcade/Logic/Travel"] = Travel,
			["@logic/World"] = World,
			["@lune/fs"] = fs,
			["@lune/luau"] = luau,
			["@lune/serde"] = serde,
			["@tests/lib/place"] = wrapPlace(BOGUS_ALLOWED_SERVER),
			["@tests/lib/t"] = fakeT,
		}
		local src = fs.readFile("tests/acceptance/f0213/adapters.spec.luau")
		local fn = luau.load(src, {
			debugName = "f0213_adapters_ac2",
			environment = {
				require = function(spec: string): any
					local mod = modules[spec]
					if mod == nil then
						error(`unexpected require in f0213 adapters.spec.luau: {spec}`)
					end
					return mod
				end,
			},
		})
		fn()

		local target: { name: string, fn: () -> () }? = nil
		for _, c in cases do
			if string.find(c.name, "server entry", 1, true) ~= nil then
				t.expect(target == nil).toBe(true)
				target = c
			end
		end
		t.expect(target ~= nil).toBe(true)

		local ok: boolean, err: any = (pcall :: any)((target :: { name: string, fn: () -> () }).fn)
		local rejected = (not ok) and string.find(tostring(err), "expected function to throw", 1, true) ~= nil
		t.expect(
			if rejected
				then "rejected"
				else `expected bogus throw failure, got ok={tostring(ok)} err={tostring(err)}`
		).toBe("rejected")
	end)
end)
