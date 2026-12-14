--!strict
-- c0485: the instructions a session reads (AGENTS.md, the z-nile and project skills, the prompt templates) name the
-- shared PATH `zn`, not the worktree's `./zn`; .claude/settings.json pre-approves the bare `zn <sub>` forms beside the
-- `./zn <sub>` ones it keeps; boundcmd's default name for the command is `zn`. A line that still says `./zn` is allowed
-- only when it is the worktree note (it says the word "unmerged").
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function read(rel: string): string
	return fs.readFile(`{TOP}/{rel}`)
end

-- Every file under a folder of the repository, relative to the repository root.
local function filesUnder(rel: string, out: { string }): { string }
	for _, name in fs.readDir(`{TOP}/{rel}`) do
		local path = `{rel}/{name}`
		if fs.isDir(`{TOP}/{path}`) then
			filesUnder(path, out)
		else
			table.insert(out, path)
		end
	end
	return out
end

local SWEPT_FOLDERS = {
	"z-nile/skills",
	"pickman/skills",
	"arcade/skills",
	"portal/skills",
	"snake/skills",
	"invaders/skills",
	"asteroids/skills",
}

-- The swept instructions: AGENTS.md, the markdown of every skill folder (lessons included), and the one prompt
-- template. The check.sh and raft templates are not swept: checkdesign reads their `./zn run` forms as a guard.
local function sweptPaths(): { string }
	local paths = { "AGENTS.md", "z-nile/templates/prompt.md" }
	for _, folder in SWEPT_FOLDERS do
		for _, path in filesUnder(folder, {}) do
			if string.sub(path, -3) == ".md" then
				table.insert(paths, path)
			end
		end
	end
	return paths
end

-- The lines of the swept instructions that still name `./zn` with no worktree note on them.
local function staleLines(): { string }
	local found: { string } = {}
	for _, path in sweptPaths() do
		local n = 0
		for line in string.gmatch(read(path), "([^\n]*)\n?") do
			n += 1
			-- `../zn` names a clone's own binary (zz-rules, the clone's pickman run), not the worktree's `./zn`.
			local bare = string.gsub(line, "%.%./zn", "")
			if string.find(bare, "./zn", 1, true) and not string.find(line, "unmerged", 1, true) then
				table.insert(found, `{path}:{n}`)
			end
		end
	end
	return found
end

return t.spec("path-zn: instructions and settings name the shared PATH zn", function(it)
	it("no swept skill, template or AGENTS.md names ./zn outside the worktree note", function()
		local stale = staleLines()
		t.expect(`{#stale} stale: {table.concat(stale, " ")}`).toBe("0 stale: ")
	end)

	it(
		"AGENTS.md says that ./zn inside a z-nile feature worktree runs that worktree's unmerged edits",
		function()
			t.expect(string.find(read("AGENTS.md"), "unmerged", 1, true) ~= nil).toBe(true)
		end
	)

	it("the bare zn form is what the swept instructions name", function()
		t.expect(string.find(read("z-nile/skills/zz-rules/SKILL.md"), "$(zn worktree", 1, true) ~= nil)
			.toBe(true)
	end)

	it(
		"settings pre-approve bare zn for every subcommand pre-approved as ./zn, and keep the ./zn entries",
		function()
			local settings = serde.decode("json", read(".claude/settings.json"))
			local allow: { string } = settings.permissions.allow
			local have: { [string]: boolean } = {}
			for _, entry in allow do
				have[entry] = true
			end
			local missing: { string } = {}
			for _, entry in allow do
				local sub = string.match(entry, "^Bash%(%./zn (.+)%)$")
				if sub ~= nil and not have[`Bash(zn {sub})`] then
					table.insert(missing, `zn {sub}`)
				end
			end
			t.expect(`missing: {table.concat(missing, ", ")}`).toBe("missing: ")
			t.expect(have["Bash(./zn list:*)"]).toBe(true)
		end
	)

	it("boundcmd's default command name is zn", function()
		local src = read("z-nile/engine/boundcmd.luau")
		t.expect(string.find(src, 'zn = "zn"', 1, true) ~= nil).toBe(true)
		t.expect(string.find(src, 'c.zn or "zn"', 1, true) ~= nil).toBe(true)
	end)
end)
