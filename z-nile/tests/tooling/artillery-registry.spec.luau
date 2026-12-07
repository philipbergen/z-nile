--!strict
-- c0548 AC1: artillery is registered as a project, the way c0183 registered the arcade's games. It has the root
-- .trackers/artillery and a tributaries.toml with artillery-work; the deploy workflow ignores its root; AGENTS.md,
-- z-nile/README.md and the zz-rules skill name it; and artillery/game-design.md is the ticket's design, byte for byte.
-- The ticket folder moves to done/ when the item finishes, so the design is looked for in both places. These specs run
-- from z-nile/: the checkout is read from its top.
local fs = require("@lune/fs")
local process = require("@lune/process")
local projects = require("@znile/engine/projects")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function read(path: string): string
	return fs.readFile(`{TOP}/{path}`)
end

-- the first `paths-ignore` line of the push trigger, which is where the workflow lists its ignored roots
local function pushIgnore(): string
	for line in string.gmatch(read(".github/workflows/deploy.yml"), "[^\n]+") do
		if string.find(line, "paths-ignore", 1, true) then
			return line
		end
	end
	error("deploy.yml has no paths-ignore line")
end

-- the ticket's design, wherever its folder is (active while it runs, done once it finishes)
local function ticketDesign(): string
	for _, dir in { "active", "done" } do
		local path = `.trackers/z-nile/issues/{dir}/c0548/game-design.md`
		if fs.isFile(`{TOP}/{path}`) then
			return read(path)
		end
	end
	error("c0548's game-design.md is in neither issues/active nor issues/done")
end

return t.spec("c0548 artillery is registered as a project", function(it)
	it("AC1: the registry lists artillery with the root .trackers/artillery", function()
		local reg, err = projects.parse(read("z-nile/projects.toml"))
		t.expect(err).toBe(nil)
		local found = false
		for _, p in (reg :: projects.Registry).projects do
			if p.name == "artillery" then
				found = true
				t.expect(p.root).toBe(".trackers/artillery")
			end
		end
		t.expect(found).toBe(true)
	end)

	it("AC1: .trackers/artillery/tributaries.toml declares the tributary artillery-work", function()
		t.expect(fs.isFile(`{TOP}/.trackers/artillery/tributaries.toml`)).toBe(true)
		t.expect(
			string.find(read(".trackers/artillery/tributaries.toml"), 'name = "artillery-work"', 1, true)
				~= nil
		)
			.toBe(true)
	end)

	it("AC1: the deploy workflow's push paths-ignore lists .trackers/artillery/**", function()
		t.expect(string.find(pushIgnore(), "'.trackers/artillery/**'", 1, true) ~= nil).toBe(true)
	end)

	it("AC1: AGENTS.md names artillery as a registered project", function()
		t.expect(string.find(read("AGENTS.md"), "`artillery`", 1, true) ~= nil).toBe(true)
	end)

	it("AC1: z-nile/README.md names artillery as a registered project", function()
		t.expect(string.find(read("z-nile/README.md"), "`artillery`", 1, true) ~= nil).toBe(true)
	end)

	it("AC1: the zz-rules skill names artillery as a registered project", function()
		t.expect(string.find(read("z-nile/skills/zz-rules/SKILL.md"), "`artillery`", 1, true) ~= nil)
			.toBe(true)
	end)

	it("AC1: artillery/game-design.md is byte-identical to the ticket's game-design.md", function()
		t.expect(fs.isFile(`{TOP}/artillery/game-design.md`)).toBe(true)
		t.expect(read("artillery/game-design.md")).toBe(ticketDesign())
	end)
end)
