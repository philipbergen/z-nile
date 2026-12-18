--!strict
-- c0650 AC2: the rules the narrowed specs lean on. @tests/lib/layout reads Pickman's layout once from its project file
-- and its entry files, and refuses a half-moved tree; its stub helpers nest the remotes under Pickman and start an
-- entry the way its place does, only in the namespaced layout. The fake engine serves Logic under the built place's
-- own root and keeps the remotes where that place keeps them, refuses a place with both roots, still takes the plain
-- tables specs stand in for a place, and gives a view module the root of the game project's layout. pickman-test says
-- so. Every case runs in memory: no file is written.
local fake = require("@tests/lib/fakeengine")
local fs = require("@lune/fs")
local layout = require("@tests/lib/layout")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local REQ = "req" .. "uire" -- spelled apart: a literal call in a string would read as a real one

local LEGACY = {
	namespaced = false,
	root = "Shared",
	logic = "@game/ReplicatedStorage/Shared/Logic/",
	remotes = { "ReplicatedStorage", "Remotes" },
	server = { "ServerScriptService", "Server" },
	client = { "StarterPlayer", "StarterPlayerScripts", "Client" },
	serverMain = { "ServerScriptService", "Server", "Main" },
	clientMain = { "StarterPlayer", "StarterPlayerScripts", "Client", "Main" },
	serverMainFile = "src/server/Main.server.luau",
	clientMainFile = "src/client/Main.client.luau",
}

local NAMESPACED = {
	namespaced = true,
	root = "Pickman",
	logic = "@game/ReplicatedStorage/Pickman/Logic/",
	remotes = { "ReplicatedStorage", "Pickman", "Remotes" },
	server = { "ServerStorage", "Games", "pickman" },
	client = { "ReplicatedStorage", "Games", "pickman" },
	serverMain = { "ServerStorage", "Games", "pickman" },
	clientMain = { "ReplicatedStorage", "Games", "pickman" },
	serverMainFile = "src/server/init.luau",
	clientMainFile = "src/client/init.luau",
}

local MAINS = { "src/server/Main.server.luau", "src/client/Main.client.luau" }
local INITS = { "src/server/init.luau", "src/client/init.luau" }

-- a decoded project file whose ReplicatedStorage maps the given children
local function project(children: { string }): any
	local storage: { [string]: any } = { Arcade = { ["$path"] = "../arcade/src/shared" } }
	for _, name in children do
		storage[name] = { ["$path"] = "src/shared" }
	end
	return { name = "pickman", tree = { ["$className"] = "DataModel", ReplicatedStorage = storage } }
end

-- an isFile that answers true for exactly `present`
local function files(present: { string }): (string) -> boolean
	return function(path: string): boolean
		return table.find(present, path) ~= nil
	end
end

local function joined(a: { string }, b: { string }): { string }
	local out = table.clone(a)
	for _, x in b do
		table.insert(out, x)
	end
	return out
end

local function fails(fn: () -> ...any): string
	local ok, err = pcall(fn)
	t.expect(ok).toBe(false)
	return tostring(err)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

-- a plain table standing in for a built place, as a spec may give the fake engine: its ReplicatedStorage children,
-- and a ServerScriptService with no attributes
local function plainPlace(storage: { [string]: any }): any
	return {
		ReplicatedStorage = storage,
		ServerScriptService = {
			GetAttributes = function(_: any): { [string]: any }
				return {}
			end,
		},
	}
end

local function remotesOf(names: { string }): any
	return {
		GetChildren = function(_: any): { any }
			local out = {}
			for _, name in names do
				table.insert(out, { Name = name })
			end
			return out
		end,
	}
end

-- a module whose start requires `spec` and looks the remote `remote` up along `path` (each name by WaitForChild)
local function probe(spec: string, path: { string }, remote: string): string
	local walk = 'game:GetService("ReplicatedStorage")'
	for _, name in path do
		walk ..= `:WaitForChild("{name}")`
	end
	return `local M = \{\}\nfunction M.start()\n\tM.logic = {REQ}("{spec}")\n\tM.remote = {walk}:WaitForChild("{remote}")\nend\nreturn M`
end

return t.spec("c0650 the layout helper and the fake engine", function(it)
	it(
		"a project mapping Shared, with both Main scripts and no init, is the legacy layout, path for path",
		function()
			t.expect(layout.of(project({ "Shared" }), files(MAINS))).toEqual(LEGACY)
		end
	)

	it(
		"a project mapping Pickman, with both init modules and no Main, is the namespaced layout, path for path",
		function()
			t.expect(layout.of(project({ "Pickman" }), files(INITS))).toEqual(NAMESPACED)
		end
	)

	it("a half-moved tree is an error, never a fallback to either layout", function()
		t.expect(has(
			fails(function()
				return layout.of(project({ "Shared", "Pickman" }), files(MAINS))
			end),
			"both"
		)).toBe(true)
		t.expect(has(
			fails(function()
				return layout.of(project({}), files(MAINS))
			end),
			"neither"
		)).toBe(true)
		for _, missing in INITS do
			local present = table.clone(INITS)
			table.remove(present, table.find(present, missing) :: number)
			t.expect(has(
				fails(function()
					return layout.of(project({ "Pickman" }), files(present))
				end),
				missing
			)).toBe(true)
		end
		for _, missing in MAINS do
			local present = table.clone(MAINS)
			table.remove(present, table.find(present, missing) :: number)
			t.expect(has(
				fails(function()
					return layout.of(project({ "Shared" }), files(present))
				end),
				missing
			)).toBe(true)
		end
		for _, left in MAINS do
			t.expect(has(
				fails(function()
					return layout.of(project({ "Pickman" }), files(joined(INITS, { left })))
				end),
				left
			)).toBe(true)
		end
		for _, left in INITS do
			t.expect(has(
				fails(function()
					return layout.of(project({ "Shared" }), files(joined(MAINS, { left })))
				end),
				left
			)).toBe(true)
		end
	end)

	it("layout.get is the layout of this home's default.project.json and entry files", function()
		local here = serde.decode("json", fs.readFile("default.project.json"))
		t.expect(layout.get()).toEqual(layout.of(here, fs.isFile))
		t.expect(layout.get().namespaced).toBe(here.tree.ReplicatedStorage.Pickman ~= nil)
	end)

	it("under appends names to a copy, and find walks a built tree or gives nil", function()
		local path = { "A", "B" }
		t.expect(layout.under(path, "C", "D")).toEqual({ "A", "B", "C", "D" })
		t.expect(path).toEqual({ "A", "B" })
		local leaf = { Name = "C" }
		local tree = {
			FindFirstChild = function(_: any, name: string): any
				return if name == "A"
					then {
						FindFirstChild = function(_: any, n: string): any
							return if n == "C" then leaf else nil
						end,
					}
					else nil
			end,
		}
		t.expect(layout.find(tree, { "A", "C" })).toBe(leaf)
		t.expect(layout.find(tree, { "A", "X", "C" })).toBe(nil)
		t.expect(layout.find(tree, { "B" })).toBe(nil)
	end)

	it(
		"nest puts the remotes under Pickman only in the namespaced layout, and only for the name Pickman",
		function()
			local folder = { Name = "Remotes" }
			t.expect(layout.nest(LEGACY, "Remotes", folder)).toBe(folder)
			t.expect(layout.nest(LEGACY, "Pickman", folder)).toBe(folder)
			t.expect(layout.nest(NAMESPACED, "Remotes", folder)).toBe(folder)
			local pickman = layout.nest(NAMESPACED, "Pickman", folder)
			t.expect(pickman == folder).toBe(false)
			t.expect(pickman:WaitForChild("Remotes")).toBe(folder)
			t.expect(has(
				fails(function()
					return pickman:WaitForChild("Logic")
				end),
				"would wait for ever"
			)).toBe(true)
		end
	)

	it(
		"start runs a namespaced entry's start once with its arguments, and takes nothing from a legacy Main",
		function()
			local got: { { any } } = {}
			local entry = {
				start = function(...: any)
					table.insert(got, { ... })
				end,
			}
			local context = { game = "pickman" }
			layout.start(NAMESPACED, entry, context)
			t.expect(#got).toBe(1)
			t.expect(got[1][1]).toBe(context)
			layout.start(LEGACY, nil)
			t.expect(#got).toBe(1)
			fails(function()
				layout.start(LEGACY, entry)
			end)
			fails(function()
				layout.start(NAMESPACED, nil)
			end)
			fails(function()
				layout.start(NAMESPACED, {})
			end)
			t.expect(#got).toBe(1)
		end
	)

	it(
		"the fake server serves Logic and finds the remotes where a namespaced place keeps them, and nowhere else",
		function()
			local namespaced = plainPlace({ Pickman = { Remotes = remotesOf({ "Ready" }) } })
			local loaded = fake.server(namespaced, {}).boot(
				probe("@game/ReplicatedStorage/Pickman/Logic/Session", { "Pickman", "Remotes" }, "Ready")
			)
			t.expect(loaded.logic).toBe(require("@logic/Session"))
			t.expect(loaded.remote.Name).toBe("Ready")
			fails(function()
				fake.server(namespaced, {})
					.boot(probe("@game/ReplicatedStorage/Shared/Logic/Session", { "Pickman", "Remotes" }, "Ready"))
			end)
			fails(function()
				fake.server(namespaced, {})
					.boot(probe("@game/ReplicatedStorage/Pickman/Logic/Session", { "Remotes" }, "Ready"))
			end)
		end
	)

	it(
		"the fake engine still takes a legacy plain place as before, and refuses one with both roots",
		function()
			local legacy = plainPlace({ Remotes = remotesOf({ "Ready" }) })
			local loaded = fake.server(legacy, {})
				.boot(probe("@game/ReplicatedStorage/Shared/Logic/Session", { "Remotes" }, "Ready"))
			t.expect(loaded.logic).toBe(require("@logic/Session"))
			t.expect(loaded.remote.Name).toBe("Ready")
			fails(function()
				fake.server(legacy, {})
					.boot(probe("@game/ReplicatedStorage/Pickman/Logic/Session", { "Remotes" }, "Ready"))
			end)
			local both = plainPlace({
				Remotes = remotesOf({ "Ready" }),
				Pickman = { Remotes = remotesOf({ "Ready" }) },
				Shared = {},
			})
			t.expect(has(
				fails(function()
					fake.server(both, {})
				end),
				"both"
			)).toBe(true)
			t.expect(has(
				fails(function()
					fake.client(both)
				end),
				"both"
			)).toBe(true)
		end
	)

	it("the fake client hears a namespaced place's remotes where it keeps them", function()
		local c = fake.client(plainPlace({ Pickman = { Remotes = remotesOf({ "Snapshot" }) } }))
		local heard = 0
		local view = c.boot(
			`local M = \{\}\nfunction M.start()\n\tgame:GetService("ReplicatedStorage"):WaitForChild("Pickman"):WaitForChild("Remotes"):WaitForChild("Snapshot").OnClientEvent:Connect(function() M.heard += 1 end)\nend\nM.heard = 0\nreturn M`
		)
		c.receive("Snapshot")
		heard = view.heard
		t.expect(heard).toBe(1)
	end)

	it("a view module gets the Logic root of the game project's layout, and not the other", function()
		local own = layout.get()
		local other = if own.namespaced then LEGACY else NAMESPACED
		local mod = fake.module(`return \{ View = {REQ}("{own.logic}View") \}`, "probe")
		t.expect(mod.View).toBe(require("@logic/View"))
		fails(function()
			fake.module(`return \{ View = {REQ}("{other.logic}View") \}`, "probe")
		end)
	end)

	it("pickman-test names the layout helper and its rule", function()
		local skill = fs.readFile("skills/pickman-test/SKILL.md")
		for _, needle in
			{
				"`@tests/lib/layout`",
				"`layout.get()` reads `default.project.json` once",
				"`layout.start`",
				"is an error, never a fallback",
				"the lobby place keeps its own names",
			}
		do
			t.expect(`{needle}: {has(skill, needle)}`).toBe(`{needle}: true`)
		end
	end)
end)
