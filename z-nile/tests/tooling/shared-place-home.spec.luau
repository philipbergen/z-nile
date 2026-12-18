--!strict
-- c0648, final review F2 and F4: what holds a mounted game's server folder in its place is Rojo's own view of the
-- place (z-nile/tests/lib/home.luau), judged at every level of the shared-place node, and the gate's refusal of a place
-- list it cannot read names the home. Fixtures under .cache/shared-place-home.
local fs = require("@lune/fs")
local home = require("@tests/lib/home")
local process = require("@lune/process")
local projects = require("@tests/lib/testprojects")
local t = require("@tests/lib/t")

local BASE = ".cache/shared-place-home"

local function put(rel: string, text: string)
	local path = `{BASE}/{rel}`
	fs.writeDir(string.match(path, "^(.*)/[^/]+$") :: string)
	fs.writeFile(path, text)
end

local REGISTRY = '[[project]]\nname = "pickman"\nroot = ".trackers/pickman"\n\n'
	.. '[[project]]\nname = "portal"\nroot = ".trackers/portal"\n\n'
	.. '[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'

-- the shared game place with pickman's server folder at its node, plus `extra` tree nodes
local function problems(extra: string): string
	if fs.isDir(BASE) then
		fs.removeDir(BASE)
	end
	put("pickman/src/server/S.luau", "--!strict\nreturn {}\n")
	put("portal/src/games/server/Main.server.luau", "--!strict\n")
	put(
		"portal/games.project.json",
		'{ "name": "games", "tree": { "$className": "DataModel",\n'
			.. '  "ServerStorage": { "Games": { "$className": "Folder", "pickman": { "$path": "../pickman/src/server" } } },\n'
			.. `  "ServerScriptService": \{ "Host": \{ "$path": "src/games/server" } }{extra} } }`
	)
	local reg, err = projects.parse(REGISTRY)
	t.expect(err).toBe(nil)
	local top = (string.gsub(process.exec("pwd", { "-P" }, { cwd = BASE }).stdout, "%s+$", ""))
	return table.concat(home.problems(top, reg :: projects.Registry, "portal"), "\n")
end

-- portal's games place maps `extra` over a portal folder holding a link into pickman's server folder
local function withLink(extra: string): string
	problems("") -- builds the tree
	fs.writeDir(`{BASE}/portal/src/leak`)
	process.exec("ln", { "-s", "../../../pickman/src/server/S.luau", `{BASE}/portal/src/leak/S.luau` })
	fs.writeFile(
		`{BASE}/portal/games.project.json`,
		'{ "name": "games", "tree": { "$className": "DataModel",\n'
			.. '  "ServerScriptService": { "Host": { "$path": "src/games/server" } }, '
			.. extra
			.. " } }"
	)
	local reg = projects.parse(REGISTRY)
	local top = (string.gsub(process.exec("pwd", { "-P" }, { cwd = BASE }).stdout, "%s+$", ""))
	return table.concat(home.problems(top, reg :: projects.Registry, "portal"), "\n")
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("c0648 a mounted game's folder stays at its shared-place node", function(it)
	it("a mounted server file Rojo would put on a client node is reported, naming the node", function()
		local found = withLink('"ReplicatedStorage": { "Leak": { "$path": "src/leak" } }')
		t.expect(has(found, "which is not pickman's shared-place node (ServerStorage/Games/pickman)"))
			.toBe(true)
		t.expect(has(found, "its first node is a ReplicatedStorage")).toBe(true)
	end)

	it("a mounted file at another game's node is reported, naming the third segment", function()
		local found = withLink(
			'"ServerStorage": { "Games": { "$className": "Folder", "snake": { "$path": "src/leak" } } }'
		)
		t.expect(has(found, "its third node is named snake")).toBe(true)
		t.expect(has(found, "(ServerStorage/Games/pickman)")).toBe(true)
	end)

	it("the gate's unreadable-place refusal names the home", function()
		local gate = fs.readFile("check.sh")
		local from = assert(string.find(gate, "\nroblox_types() {", 1, true))
		local to = assert(string.find(gate, "\n}\n", from, true))
		if fs.isDir(BASE) then
			fs.removeDir(BASE)
		end
		put("z-nile/projects.toml", REGISTRY)
		put("portal/src/a.luau", "")
		put("zn", "#!/usr/bin/env bash\nexit 1\n")
		put("run.sh", string.sub(gate, from, to + 2) .. "\nroblox_types portal\n")
		process.exec("chmod", { "+x", `{BASE}/zn` })
		local got = process.exec("bash", { "run.sh" }, { cwd = BASE })
		t.expect(got.ok).toBe(false)
		t.expect(has(got.stdout, "z-nile/roots: the places of portal cannot be read")).toBe(true)
	end)
end)
