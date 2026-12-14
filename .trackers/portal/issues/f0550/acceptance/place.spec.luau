--!strict
-- f0550 AC7: the shared game place, built from portal/games.project.json (beside the portal's default.project.json,
-- the plan's "the game place's Rojo project lives in portal/"). It maps the arcade library once
-- (ReplicatedStorage.Arcade, ServerStorage.Arcade). Exactly two scripts run in it: the server's
-- ServerScriptService.Host.Main, which starts the arcade's Host with the games this place holds, and the client's
-- StarterPlayerScripts.Dispatch.Main, which starts the client's dispatcher; nothing else is a Script or a LocalScript,
-- so no game runs unless the host starts it. The publisher's place ids are ServerScriptService attributes,
-- PortalPlaceId and GamesPlaceId, 0 as checked in. The host's rules are a Logic leaf that requires nothing; the
-- host's server module is server-only and reaches only ReplicatedStorage and its own folder; the dispatcher reaches
-- nothing server-only. A game is in the shared place when its two entries are mounted, under ServerStorage.Games and
-- ReplicatedStorage.Games (Hosted.mounted reads that from the project file, and the publisher tells the portal); both
-- Mains start exactly those games, each through a string require of its mounted entry, so what the host can start and
-- what the portal offers cannot drift (no case pins how many games it holds). The portal's own place is unchanged:
-- it holds no host and no dispatcher.
local Hosted = require("@arcade/Hosted")
local fs = require("@lune/fs")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local PROJECT = "games.project.json"

-- the shared place, built once; a missing project file fails as an assertion, not as a build error
local function shared(): any
	t.expect(`{PROJECT} exists: {tostring(fs.isFile(PROJECT))}`).toBe(`{PROJECT} exists: true`)
	return place.load(PROJECT)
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

-- the source with comments removed and every string's text blanked
local function code(src: string): string
	local s = string.gsub(src, "%-%-%[(=*)%[.-%]%1%]", "")
	s = string.gsub(s, "%-%-[^\n]*", "")
	s = string.gsub(s, '"[^"\n]*"', '""')
	return s
end

local function scripts(root: any): { any }
	local out = {}
	for _, d in root:GetDescendants() do
		if d.ClassName == "Script" or d.ClassName == "LocalScript" then
			table.insert(out, d)
		end
	end
	return out
end

-- Runs a Main's source in a stub environment and answers how it drifts from `mounted` (empty: none). `resolve` names
-- what a require path reaches: "starter" (the Host or the dispatcher module), "entry:<name>" (a mounted entry) or
-- anything else. The Main must call the starter's start once with a table whose keys are exactly the mounted names,
-- each a function answering the require of that name's entry, and require no entry before that function is called.
local function drift(source: string, resolve: (string) -> string, mounted: { string }): { string }
	local out: { string } = {}
	local calls = 0
	local given: any = nil
	local calling = false
	local starter = {
		start = function(games: any)
			calls += 1
			given = games
		end,
	}
	local env: { [string]: any } = {}
	env.require = function(spec: string): any
		local what = resolve(spec)
		if what == "starter" then
			return starter
		end
		if not calling then
			table.insert(out, `required at load: {what}`)
		end
		return { reached = what }
	end
	local ok, err = pcall(function()
		luau.load(source, { debugName = "Main", environment = env })()
	end)
	if not ok then
		table.insert(out, `raised: {tostring(err)}`)
		return out
	end
	if calls ~= 1 then
		table.insert(out, `start called {calls} times`)
	end
	if type(given) ~= "table" then
		table.insert(out, "start got no table")
		return out
	end
	local keys = {}
	for k in given do
		table.insert(keys, tostring(k))
	end
	table.sort(keys)
	local want = table.clone(mounted)
	table.sort(want)
	if table.concat(keys, ",") ~= table.concat(want, ",") then
		table.insert(out, `keys {table.concat(keys, ",")}, want {table.concat(want, ",")}`)
	end
	for _, name in keys do
		local fn = given[name]
		if type(fn) ~= "function" then
			table.insert(out, `{name} is not a function`)
		else
			calling = true
			local okCall, answer = pcall(fn)
			calling = false
			local reached = if okCall and type(answer) == "table" then answer.reached else nil
			if reached ~= `entry:{name}` then
				table.insert(out, `{name} answers {tostring(reached)}`)
			end
		end
	end
	return out
end

return t.spec("f0550 the shared game place", function(it)
	it("it builds, mapping the arcade library once on each side", function()
		local game = shared()
		local rs = game:GetService("ReplicatedStorage")
		local ss = game:GetService("ServerStorage")
		t.expect(rs:FindFirstChild("Arcade") ~= nil).toBe(true)
		t.expect(ss:FindFirstChild("Arcade") ~= nil).toBe(true)
		t.expect(rs:FindFirstChild("Arcade"):FindFirstChild("GameTable") ~= nil).toBe(true)
		t.expect(rs:FindFirstChild("Arcade"):FindFirstChild("Logic"):FindFirstChild("Host") ~= nil).toBe(true)
		t.expect(ss:FindFirstChild("Arcade"):FindFirstChild("Host") ~= nil).toBe(true)
		local n = 0
		for _, child in rs:GetChildren() do
			if child.Name == "Arcade" then
				n += 1
			end
		end
		t.expect(n).toBe(1)
	end)

	it("exactly two scripts run: the host's server Main and the dispatcher's client Main", function()
		local game = shared()
		local found = {}
		for _, s in scripts(game) do
			table.insert(found, `{s.ClassName} {s.Parent.Name}.{s.Name}`)
		end
		table.sort(found)
		t.expect(found).toEqual({ "LocalScript Dispatch.Main", "Script Host.Main" })
		local sss = game:GetService("ServerScriptService")
		local host = sss:FindFirstChild("Host")
		t.expect(host ~= nil and host:FindFirstChild("Main") ~= nil).toBe(true)
		local sps = game:GetService("StarterPlayer"):FindFirstChild("StarterPlayerScripts")
		local dispatch = sps and sps:FindFirstChild("Dispatch")
		t.expect(dispatch ~= nil and dispatch:FindFirstChild("Main") ~= nil).toBe(true)
	end)

	it("the server's Main starts the arcade's Host from ServerStorage, once", function()
		local game = shared()
		local main = game:GetService("ServerScriptService"):FindFirstChild("Host"):FindFirstChild("Main")
		local hostModule = game:GetService("ServerStorage"):FindFirstChild("Arcade"):FindFirstChild("Host")
		local hits = 0
		for _, spec in place.requireSpecs(main.Source) do
			if place.resolveRequire(main, spec) == hostModule then
				hits += 1
			end
		end
		t.expect(hits).toBe(1)
		local _, starts = string.gsub(code(main.Source), "%.start%(", "")
		t.expect(starts).toBe(1)
	end)

	it("the client's Main starts the dispatcher, and the dispatcher reaches nothing server-only", function()
		local game = shared()
		local dispatch =
			game:GetService("StarterPlayer"):FindFirstChild("StarterPlayerScripts"):FindFirstChild("Dispatch")
		local main = dispatch:FindFirstChild("Main")
		local module = dispatch:FindFirstChild("Dispatch")
		t.expect(module ~= nil and module.ClassName).toBe("ModuleScript")
		local reached = false
		for _, spec in place.requireSpecs(main.Source) do
			if place.resolveRequire(main, spec) == module then
				reached = true
			end
		end
		t.expect(reached).toBe(true)
		local ss = game:GetService("ServerStorage")
		local sss = game:GetService("ServerScriptService")
		for _, m in { main, module } do
			for _, spec in place.requireSpecs(m.Source) do
				local target = place.resolveRequire(m, spec)
				t.expect(`{m.Name} -> {spec} resolves`)
					.toBe(`{m.Name} -> {spec} {if target then "resolves" else "nowhere"}`)
				t.expect(target ~= nil and (under(target, ss) or under(target, sss))).toBe(false)
			end
		end
	end)

	it(
		"the host's rules are a Logic leaf, and its server module reaches only ReplicatedStorage and its folder",
		function()
			local game = shared()
			local rs = game:GetService("ReplicatedStorage")
			local logic = rs:FindFirstChild("Arcade"):FindFirstChild("Logic"):FindFirstChild("Host")
			t.expect(logic.ClassName).toBe("ModuleScript")
			t.expect(place.requireSpecs(logic.Source)).toEqual({})
			local arcadeServer = game:GetService("ServerStorage"):FindFirstChild("Arcade")
			local host = arcadeServer:FindFirstChild("Host")
			for _, spec in place.requireSpecs(host.Source) do
				local target = place.resolveRequire(host, spec)
				t.expect(target ~= nil and (under(target, rs) or under(target, arcadeServer))).toBe(true)
			end
		end
	)

	it(
		"the place ids are ServerScriptService attributes, PortalPlaceId and GamesPlaceId, 0 as checked in",
		function()
			local game = shared()
			local sss = game:GetService("ServerScriptService")
			t.expect(sss:GetAttribute("PortalPlaceId")).toBe(0)
			t.expect(sss:GetAttribute("GamesPlaceId")).toBe(0)
		end
	)

	it(
		"the shared place has its two Games folders, and both Mains start exactly the games mounted in them",
		function()
			local game = shared()
			local mounted = Hosted.mounted(serde.decode("json", fs.readFile(PROJECT)))
			local sides = {
				{
					side = "ServerStorage",
					main = game:GetService("ServerScriptService")
						:FindFirstChild("Host")
						:FindFirstChild("Main"),
					starter = game:GetService("ServerStorage")
						:FindFirstChild("Arcade")
						:FindFirstChild("Host"),
					folder = game:GetService("ServerStorage"):FindFirstChild("Games"),
				},
				{
					side = "ReplicatedStorage",
					main = game:GetService("StarterPlayer")
						:FindFirstChild("StarterPlayerScripts")
						:FindFirstChild("Dispatch")
						:FindFirstChild("Main"),
					starter = game:GetService("StarterPlayer")
						:FindFirstChild("StarterPlayerScripts")
						:FindFirstChild("Dispatch")
						:FindFirstChild("Dispatch"),
					folder = game:GetService("ReplicatedStorage"):FindFirstChild("Games"),
				},
			}
			for _, side in sides do
				t.expect(side.folder ~= nil and side.folder.ClassName).toBe("Folder")
				local children = {}
				for _, child in side.folder:GetChildren() do
					table.insert(children, child.Name)
				end
				table.sort(children)
				local want = table.clone(mounted)
				table.sort(want)
				t.expect(children).toEqual(want)
				-- what each require of the real Main reaches in the built place
				local function resolve(spec: string): string
					local target = place.resolveRequire(side.main, spec)
					if target ~= nil and target == side.starter then
						return "starter"
					elseif target ~= nil and target.Parent == side.folder then
						return `entry:{target.Name}`
					end
					return `other:{spec}`
				end
				t.expect(`{side.side}: {table.concat(drift(side.main.Source, resolve, mounted), "; ")}`)
					.toBe(`{side.side}: `)
			end
		end
	)

	it("the Mains check fails for a Main that drifts from the mounts", function()
		-- a stand-in project with one game mounted, and Main texts built from parts (a quoted require path in a spec's
		-- text is read as a real require by the require scanner)
		local project = {
			tree = {
				ServerStorage = { Games = { pickman = { ["$path"] = "x" } } },
				ReplicatedStorage = { Games = { pickman = { ["$path"] = "y" } } },
			},
		}
		local mounted = Hosted.mounted(project)
		t.expect(mounted).toEqual({ "pickman" })
		local Q = string.char(34)
		local function req(path: string): string
			return "requ" .. "ire(" .. Q .. path .. Q .. ")"
		end
		local HOST = "@" .. "game/ServerStorage/Arcade/Host"
		local function entryPath(name: string): string
			return "@" .. "game/ServerStorage/Games/" .. name
		end
		local function resolve(spec: string): string
			if spec == HOST then
				return "starter"
			end
			local name = string.match(spec, "^@game/ServerStorage/Games/(.+)$")
			if name ~= nil and project.tree.ServerStorage.Games[name] ~= nil then
				return `entry:{name}`
			end
			return `other:{spec}`
		end
		local function main(body: string): string
			return req(HOST) .. ".start({" .. body .. "})"
		end
		local right = main(" pickman = function() return " .. req(entryPath("pickman")) .. " end ")
		t.expect(drift(right, resolve, mounted)).toEqual({})
		local cases = {
			{
				"another key",
				main(" pacman = function() return " .. req(entryPath("pickman")) .. " end "),
				"keys pacman, want pickman",
			},
			{ "the line missing", main(""), "keys , want pickman" },
			{
				"another game's entry",
				main(" pickman = function() return " .. req(entryPath("snake")) .. " end "),
				"pickman answers other:" .. entryPath("snake"),
			},
			{
				"the entry required at load",
				"local e = " .. req(entryPath("pickman")) .. " " .. main(
					" pickman = function() return e end "
				),
				"required at load: entry:pickman",
			},
			{
				"started twice",
				main(" pickman = function() return " .. req(entryPath("pickman")) .. " end ") .. " " .. main(
					" pickman = function() return " .. req(entryPath("pickman")) .. " end "
				),
				"start called 2 times",
			},
		}
		for _, c in cases do
			local got = drift(c[2], resolve, mounted)
			t.expect(`{c[1]}: {tostring(table.find(got, c[3]) ~= nil)} ({table.concat(got, "; ")})`)
				.toBe(`{c[1]}: true ({table.concat(got, "; ")})`)
		end
	end)

	it("the portal's own place is unchanged: no host and no dispatcher run there", function()
		local game = place.load()
		local found = {}
		for _, s in scripts(game) do
			table.insert(found, `{s.ClassName} {s.Parent.Name}.{s.Name}`)
		end
		table.sort(found)
		t.expect(found).toEqual({ "LocalScript Client.Main", "Script Server.Main" })
	end)
end)
