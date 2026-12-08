--!strict
-- c0560 AC1: AGENTS.md and z-nile/skills/zz-rules/SKILL.md document the approval monitor on wait rule,
-- canonical bounded poll command, worktree/main placement, host-CLI equivalents, and interactive-only /
-- non-self-approval boundaries while keeping existing zz-rules sections intact.
-- Requires only @tests/lib/* and @lune/*.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function read(rel: string): string
	return fs.readFile(`{TOP}/{rel}`)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function sectionBody(text: string, heading: string): string
	local start = string.find(text, "\n" .. heading .. "\n", 1, true)
	t.assert(start ~= nil, `missing heading: {heading}`)
	local after = (start :: number) + #heading + 2
	local nxt = string.find(text, "\n## ", after, true)
	return string.sub(text, after, if nxt then nxt - 1 else #text)
end

return t.spec("c0560 approval monitor documentation", function(it)
	it("AGENTS.md states the approval monitor on wait rule and points to zz-rules", function()
		local agents = read("AGENTS.md")
		local mark = string.find(agents, "**Approval monitor on wait:**", 1, true)
		t.assert(mark ~= nil, "AGENTS.md missing **Approval monitor on wait:** paragraph")
		local paraEnd = string.find(agents, "\n\n", mark :: number, true)
		local para = string.sub(agents, mark :: number, if paraEnd then paraEnd - 1 else #agents)

		for _, needle in
			{
				"./zn approve <id>",
				"ZN_DISPATCH=1",
				"--check",
				"./zn run --time 1800",
				"schedule",
				"Monitor",
				"git fetch -q origin",
				"20 seconds",
				"exiting 0",
				"z-nile/skills/zz-rules/SKILL.md",
				"## Approval monitor on wait",
			}
		do
			t.assert(has(para, needle), `AGENTS.md approval monitor paragraph missing: {needle}`)
		end
	end)

	it(
		"zz-rules defines ## Approval monitor on wait with canonical command, placement, and boundaries",
		function()
			local rules = read("z-nile/skills/zz-rules/SKILL.md")
			local sec = sectionBody(rules, "## Approval monitor on wait")

			-- Placed after Autonomy Matrix and before Headless (preserving existing section ordering)
			local matAt = string.find(rules, "\n## Autonomy Matrix\n", 1, true)
			local monAt = string.find(rules, "\n## Approval monitor on wait\n", 1, true)
			local hdAt = string.find(rules, "\n## Headless (under `./zn dispatch`)\n", 1, true)
			local lsAt = string.find(rules, "\n## Lessons\n", 1, true)
			t.assert(
				matAt ~= nil and monAt ~= nil and hdAt ~= nil and lsAt ~= nil,
				"missing zz-rules sections"
			)
			t.expect((matAt :: number) < (monAt :: number)).toBe(true)
			t.expect((monAt :: number) < (hdAt :: number)).toBe(true)
			t.expect((hdAt :: number) < (lsAt :: number)).toBe(true)

			-- Canonical fenced bash poll command
			local cmd = string.match(sec, "```bash\n(.-)\n```")
			t.assert(cmd ~= nil and #(cmd :: string) > 0, "zz-rules missing fenced ```bash poll command")
			local command = cmd :: string
			for _, part in
				{
					"./zn run --time 1800 -- bash -c '",
					"git fetch -q origin",
					"./zn sync",
					"./zn approve",
					"--check",
					"exit 0",
					"sleep 20",
				}
			do
				t.assert(has(command, part), `canonical poll command missing: {part}`)
			end

			-- Placement, host-CLI equivalents, interactive-only, non-self-approval, and timeout/wakeup rules
			for _, needle in
				{
					"ZN_DISPATCH=1",
					"prep-",
					"./zn worktree",
					"main checkout",
					"Monitor",
					"schedule",
					"run_in_background",
					"WaitMsBeforeAsync",
					"124",
				}
			do
				t.assert(has(sec, needle), `zz-rules ## Approval monitor on wait missing: {needle}`)
			end
		end
	)
end)
