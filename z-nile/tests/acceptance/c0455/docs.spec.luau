--!strict
-- c0455 AC7: the harvest rules say `one-off: <reason>` is the default entry (zz-rules Items, z-design, z-raft,
-- zz-execute), name the notes' one-off form, the recurrence key and the ledger, say a `from:` key exempts no lesson,
-- and forbid adding a legacy line; the CLI's usage names --graduate. Reads the real files; writes nothing.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

-- specs run from their project's home: the checkout's files are read from the top
local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function read(path: string): string
	return fs.readFile(`{TOP}/{path}`)
end
local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("c0455 the harvest rules in the skills", function(it)
	it("zz-rules Items, z-design, z-raft and zz-execute make one-off the default entry", function()
		for _, path in
			{
				"z-nile/skills/zz-rules/SKILL.md",
				"z-nile/skills/z-design/SKILL.md",
				"z-nile/skills/z-raft/SKILL.md",
				"z-nile/skills/zz-execute/SKILL.md",
			}
		do
			local text = read(path)
			if not has(text, "`one-off: <reason>` is the default entry") then
				error(`{path} does not say one-off is the default entry`)
			end
		end
	end)

	it(
		"zz-rules says a from: key exempts no lesson, and names the note form, the keys and the two files",
		function()
			local text = read("z-nile/skills/zz-rules/SKILL.md")
			for _, needle in
				{
					"a `from:` key exempts no lesson",
					"- note <text> (erred <skill>): one-off: <reason>",
					"cause: defect",
					"recurs:",
					"graduated.tsv",
					"legacy-lessons.txt",
					"never add a line",
					"./zn lessons --graduate",
				}
			do
				if not has(text, needle) then
					error(`zz-rules does not say: {needle}`)
				end
			end
		end
	)

	it(
		"the lead's rule for a recurrence is in the harvest steps of z-design, z-raft and zz-execute",
		function()
			for _, path in
				{
					"z-nile/skills/z-design/SKILL.md",
					"z-nile/skills/z-raft/SKILL.md",
					"z-nile/skills/zz-execute/SKILL.md",
				}
			do
				local text = read(path)
				if not (has(text, "recurs:") and has(text, "later item")) then
					error(`{path} does not give the recurrence rule`)
				end
			end
		end
	)

	it("AGENTS.md and the README no longer say every finding becomes a lesson", function()
		local agents = read("AGENTS.md")
		t.expect(has(agents, "harvest every review finding into them")).toBe(false)
		-- c0476 override: duplicated harvest prose removed from AGENTS.md
		t.expect(has(agents, "z-nile/skills/zz-rules/SKILL.md")).toBe(true)
		local readme = read("z-nile/README.md")
		t.expect(has(readme, "harvested into a skill's lessons")).toBe(false)
		t.expect(has(readme, "`one-off: <reason>` is the default entry")).toBe(true)
		-- the bounded-probe sentence that tests/meta/bound-every-probe.spec.luau reads is still there, byte for byte
		t.expect(has(agents, "Run every probe, experiment, loop and background command you start yourself"))
			.toBe(true)
	end)

	it("the usage of ./zn lessons names --graduate, in the engine and in the help text", function()
		-- c0441 override: LESSONS_USAGE moved to z-nile/engine/cmd/lessons.luau
		-- c0524 override: the engine is the Go zn's: the help text is cmd/zn/main.go's, the usage lessons' own
		local main = read("z-nile/go/cmd/zn/main.go")
		local first = string.find(main, "--graduate", 1, true)
		t.expect(first ~= nil).toBe(true)
		local lessonsCmd = read("z-nile/go/internal/cmd/lessons/lessons.go")
		local usage = string.match(lessonsCmd, "const lessonsUsage = (.-)\n\n") or ""
		t.expect(has(usage, "--graduate")).toBe(true)
	end)
end)
