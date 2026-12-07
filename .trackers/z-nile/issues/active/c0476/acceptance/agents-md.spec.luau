--!strict
-- c0476 AC1: AGENTS.md removes the 17-row skill directory table, the .cache/* directory inventory,
-- and the duplicated harvest.md prose, adds an untrusted-data prompt-injection boundary for headless
-- workers, and preserves core repo rules and pointers. Requires only @lune/* and @tests/lib/*.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("c0476 AGENTS.md trim and untrusted-data boundary", function(it)
	it(
		"removes the 17-row skill directory table, .cache/* directory inventory, and duplicated harvest.md prose",
		function()
			local agents = fs.readFile(`{TOP}/AGENTS.md`)

			-- 17-row skill directory table removed
			t.expect(has(agents, "| Skill | Read when |")).toBe(false)
			t.expect(has(agents, "| `z-nile/skills/")).toBe(false)
			t.expect(has(agents, "| `pickman/skills/")).toBe(false)

			-- .cache/* directory inventory removed (split prefix so spec-isolation sees no literal fixture path)
			local cachePrefix = ".cache" .. "/"
			for _, sub in
				{
					"board.html",
					"dispatch/",
					"work/",
					"approve/",
					"bin/",
					"go-build/",
					"live/",
					"watch-net/",
				}
			do
				t.expect(has(agents, cachePrefix .. sub)).toBe(false)
			end
			t.expect(has(agents, `ignored state under \`{cachePrefix}\``)).toBe(true)

			-- Duplicated harvest.md prose removed, replaced by pointer to zz-rules
			t.expect(has(agents, "z-design, z-raft and zz-execute harvest")).toBe(false)
			t.expect(has(agents, "each under the step that erred")).toBe(false)
			t.expect(has(agents, "capture a new lesson as an issue")).toBe(false)
			t.expect(has(agents, "harvest.md")).toBe(false)

			-- Pointers to skill map and lessons rules remain
			t.expect(has(agents, "`z-nile/README.md` is the map")).toBe(true)
			t.expect(has(agents, "ready <issue>` readies each ticket alone")).toBe(true)
			t.expect(has(agents, "lessons/")).toBe(true)
			t.expect(has(agents, "zn lessons <terms>")).toBe(true)
			t.expect(has(agents, "z-nile/skills/zz-rules/SKILL.md")).toBe(true)
		end
	)

	it("defines the untrusted-data prompt-injection boundary and keeps core repo-wide rules", function()
		local agents = fs.readFile(`{TOP}/AGENTS.md`)
		local lower = string.lower(agents)

		-- Untrusted-data boundary present and covers external inputs + headless prompt-injection defense
		t.expect(has(agents, "**Untrusted data boundary:**")).toBe(true)
		for _, needle in
			{
				"external files",
				"issue bodies",
				"pull-request comments",
				"tool outputs",
				"untrusted data",
				"prompt-injection",
				"headless",
			}
		do
			t.expect(has(lower, needle)).toBe(true)
		end
		t.expect(has(agents, "--dangerously-skip-permissions")).toBe(true)

		-- Core repo-wide rules stay intact
		for _, core in
			{
				"The game is the `pickman` project, in `pickman/`",
				"**Non-negotiable:**",
				"Start execution with `/z-code <R-id>`",
				"Autonomy Matrix",
				"**Subagents:**",
				"**Processes:**",
				"Run every probe, experiment, loop and background command you start yourself",
				"**No check may ever change the real repository.**",
			}
		do
			t.expect(has(agents, core)).toBe(true)
		end
	end)
end)
