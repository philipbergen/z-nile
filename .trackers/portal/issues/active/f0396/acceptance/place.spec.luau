--!strict
-- f0396 AC4: the built portal place. StartLevel is a leaf Logic feature; PickmanBests is in ServerScriptService.Server,
-- required by Plays and booted by Main.server once; LevelPicker is in StarterPlayerScripts.Client, required by PlayButtons
-- and booted by Main.client once after CarouselView and PlayButtons; nothing a client can read requires a server module;
-- portal's architecture map declares the feature and tests/inputs.tsv declares that this spec reads that map.
local fs = require("@lune/fs")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local renamed = require("@tests/lib/renamed")
local sel = require("@znile/lib/select")
local t = require("@tests/lib/t")

local game = place.load()
local RS = game:GetService("ReplicatedStorage")
local SSS = game:GetService("ServerScriptService")
local client =
	game:GetService("StarterPlayer"):FindFirstChild("StarterPlayerScripts"):FindFirstChild("Client")

local function standin(): any
	local s: any
	s = setmetatable({}, {
		__index = function(): any
			return s
		end,
		__call = function(): any
			return nil
		end,
	})
	return s
end

local function under(node: any, ancestor: any): boolean
	local p = node
	while p ~= nil do
		if p == ancestor then
			return true
		end
		p = p.Parent
	end
	return false
end

local function targets(m: any): { any }
	local out = {}
	for _, spec in place.requireSpecs(m.Source) do
		table.insert(out, place.resolveRequire(m, spec))
	end
	return out
end

-- runs a Main's real source where `require(target)` is a spy, and answers how many times its start was called
local function starts(main: any, target: string): number
	local count = 0
	local spy = {
		start = function()
			count += 1
		end,
	}
	local env: { [string]: any } = {
		game = standin(),
		script = standin(),
		print = function() end,
		warn = function() end,
		require = function(spec: string): any
			if spec == target then
				return spy
			end
			return standin()
		end,
	}
	luau.load(main.Source, { debugName = main.Name, environment = env })()
	return count
end

-- runs a Main's real source where each of `watched` is a spy, and answers their starts in the order they ran
local function bootOrder(main: any, watched: { string }): { string }
	local order: { string } = {}
	local env: { [string]: any } = {
		game = standin(),
		script = standin(),
		print = function() end,
		warn = function() end,
		require = function(spec: string): any
			if table.find(watched, spec) then
				return {
					start = function()
						table.insert(order, spec)
					end,
				}
			end
			return standin()
		end,
	}
	luau.load(main.Source, { debugName = main.Name, environment = env })()
	return order
end

return t.spec("f0396 place", function(it)
	it("StartLevel is a leaf Logic ModuleScript with no requires", function()
		local logic = RS:FindFirstChild("Shared"):FindFirstChild("Logic")
		local m = logic:FindFirstChild("StartLevel")
		t.expect(m ~= nil and m.ClassName).toBe("ModuleScript")
		t.expect(#place.requireSpecs(m.Source)).toBe(0)
	end)

	it("PickmanBests is a server adapter required by Plays and booted once by Main.server", function()
		local server = SSS:FindFirstChild("Server")
		local bests = server:FindFirstChild("PickmanBests")
		t.expect(bests ~= nil and bests.ClassName).toBe("ModuleScript")
		local plays = server:FindFirstChild("Plays")
		t.expect(table.find(targets(plays), bests) ~= nil).toBe(true)
		local main = server:FindFirstChild("Main")
		t.expect(main ~= nil and main.ClassName).toBe("Script")
		t.expect(starts(main, "./" .. "PickmanBests")).toBe(1)
	end)

	it(
		"LevelPicker is a client adapter required by PlayButtons and booted once by Main.client after CarouselView and PlayButtons",
		function()
			local picker = client:FindFirstChild("LevelPicker")
			t.expect(picker ~= nil and picker.ClassName).toBe("ModuleScript")
			local buttons = client:FindFirstChild("PlayButtons")
			t.expect(table.find(targets(buttons), picker) ~= nil).toBe(true)
			local main = client:FindFirstChild("Main")
			t.expect(main ~= nil and main.ClassName).toBe("LocalScript")
			local carousel, playButtons, levelPicker =
				"./" .. "CarouselView", "./" .. "PlayButtons", "./" .. "LevelPicker"
			local order = bootOrder(main, { carousel, playButtons, levelPicker })
			for _, name in { carousel, playButtons, levelPicker } do
				local n = 0
				for _, started in order do
					if started == name then
						n += 1
					end
				end
				t.expect(n == 1 and name).toBe(name)
			end
			local pickerAt = table.find(order, levelPicker) :: number
			t.expect((table.find(order, carousel) :: number) < pickerAt).toBe(true)
			t.expect((table.find(order, playButtons) :: number) < pickerAt).toBe(true)
		end
	)

	it("nothing a client can read requires a server module", function()
		local bad = {}
		local SS = game:GetService("ServerStorage")
		for _, s in place.scripts(game) do
			if under(s, RS) or under(s, client) then
				for _, spec in place.requireSpecs(s.Source) do
					local target = place.resolveRequire(s, spec)
					if target ~= nil and (under(target, SS) or under(target, SSS)) then
						table.insert(bad, `{s:GetFullName()} -> {spec}`)
					end
				end
			end
		end
		t.expect(table.concat(bad, "\n")).toBe("")
	end)

	it("portal's architecture map declares Start level picker", function()
		local md = fs.readFile(".tracker/architecture.md")
		t.expect(string.find(md, "### Start level picker (" .. renamed.id("f0396") .. ")", 1, true) ~= nil)
			.toBe(true)
	end)

	it("portal's tests/inputs.tsv declares that this spec reads the architecture map", function()
		local inputs, err = sel.parseInputs(fs.readFile("tests/inputs.tsv"), "portal/")
		t.expect(err).toBe(nil)
		local key = "portal/tests/" .. "acceptance/" .. renamed.id("f0396") .. "/place.spec.luau"
		local list = (inputs :: any)[key] or {}
		t.expect(table.find(list, "portal/.tracker/architecture.md") ~= nil).toBe(true)
	end)
end)
