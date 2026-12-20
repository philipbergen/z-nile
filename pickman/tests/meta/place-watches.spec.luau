--!strict
-- c0356: every place spec that reads a client script's source lists that script in its .watch.txt,
-- and each such watch file is strictly sorted in ASCII order, deduplicated, free of blank lines, and
-- names only existing files.
local fs = require("@lune/fs")
local layout = require("@tests/lib/layout")
local t = require("@tests/lib/t")

local CLIENT_SCRIPT_WATCHES: { { spec: string, scripts: { string } } } = {
	{ spec = "main-walls", scripts = { "pickman/" .. layout.get().clientMainFile } },
	{ spec = "lobby-pad", scripts = { "pickman/src/lobby/client/LobbyPad.luau" } },
	{ spec = "camera-pad", scripts = { "pickman/src/client/Camera.luau" } },
	{ spec = "flow-rank-prompt", scripts = { "pickman/src/client/FlowView.luau" } },
	{ spec = "hud-shots", scripts = { "pickman/src/client/HudView.luau" } },
	{ spec = "revives-view", scripts = { "pickman/src/client/RevivesView.luau" } },
	{ spec = "sticks-pads", scripts = { "pickman/src/client/Pads.luau", "pickman/src/client/Sticks.luau" } },
	{
		spec = "touch-adapters",
		scripts = {
			"pickman/src/client/Controls.luau",
			"pickman/src/client/Camera.luau",
			"pickman/src/client/HudView.luau",
		},
	},
}

local function readWatchEntries(watchPath: string): { string }
	local text = fs.readFile(watchPath)
	-- Strip a single trailing newline so the EOF newline isn't treated as a blank internal line.
	if string.sub(text, -1) == "\n" then
		text = string.sub(text, 1, -2)
	end
	if text == "" then
		return {}
	end
	return string.split(text, "\n")
end

return t.spec("place-watches", function(it)
	it("lists every client script each place spec reads", function()
		for _, item in CLIENT_SCRIPT_WATCHES do
			local watchPath = `tests/place/{item.spec}.watch.txt`
			t.expect(fs.isFile(watchPath)).toBe(true)
			local entries = readWatchEntries(watchPath)
			local present: { [string]: boolean } = {}
			for _, entry in entries do
				present[entry] = true
			end
			for _, scriptPath in item.scripts do
				local listed = if present[scriptPath]
					then scriptPath
					else `missing {scriptPath} in {watchPath}`
				t.expect(listed).toBe(scriptPath)
			end
		end
	end)

	it("keeps client-script place watch files sorted, unique, non-blank, and valid", function()
		for _, item in CLIENT_SCRIPT_WATCHES do
			local watchPath = `tests/place/{item.spec}.watch.txt`
			local entries = readWatchEntries(watchPath)
			local prev: string? = nil
			for i, entry in entries do
				local nonBlank = if entry ~= "" then "ok" else `blank line {i} in {watchPath}`
				t.expect(nonBlank).toBe("ok")
				local exists = if fs.isFile("../" .. entry)
					then entry
					else `missing file {entry} in {watchPath}`
				t.expect(exists).toBe(entry)
				if prev ~= nil then
					local sorted = if prev < entry then "ok" else `unsorted in {watchPath}: {prev} >= {entry}`
					t.expect(sorted).toBe("ok")
				end
				prev = entry
			end
		end
	end)
end)
