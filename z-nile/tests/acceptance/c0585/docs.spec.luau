--!strict
-- c0585 AC3: AGENTS.md, z-nile/skills/zz-rules/SKILL.md (## Approval monitor on wait) and z-nile/skills/zz-test/SKILL.md
-- (Bounded commands) state the new limits: `./zn run --time` up to 129600 seconds (36 hours) with `--cpu` at most 3600,
-- and an approval monitor of 7200-second arms (Claude Code `timeout: 7200000`) re-armed with the first arm's deadline
-- until 36 hours (129600 seconds) have passed, ending with exit 3. The old 1800-second monitor and the hour cap are gone.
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

local function paragraph(text: string, mark: string): string
	local at = string.find(text, mark, 1, true)
	t.assert(at ~= nil, `missing paragraph: {mark}`)
	local stop = string.find(text, "\n\n", at :: number, true)
	return string.sub(text, at :: number, if stop then stop - 1 else #text)
end

local function section(text: string, heading: string): string
	local start = string.find(text, "\n" .. heading .. "\n", 1, true)
	t.assert(start ~= nil, `missing heading: {heading}`)
	local after = (start :: number) + #heading + 2
	local nxt = string.find(text, "\n## ", after, true)
	return string.sub(text, after, if nxt then nxt - 1 else #text)
end

local function all(text: string, where: string, needles: { string })
	for _, needle in needles do
		t.assert(has(text, needle), `{where} missing: {needle}`)
	end
end

local function none(text: string, where: string, needles: { string })
	for _, needle in needles do
		t.assert(not has(text, needle), `{where} still says: {needle}`)
	end
end

return t.spec("c0585 AC3 the 36-hour monitor and runner limits are documented", function(it)
	it(
		"AGENTS.md: a subagent's command stops at most after 36 hours, and the monitor re-arms 7200-second arms",
		function()
			local agents = read("AGENTS.md")
			local processes = paragraph(agents, "**Processes:**")
			all(processes, "AGENTS.md Processes", { "`./zn run` limit (at most 36 hours)" })
			none(processes, "AGENTS.md Processes", { "at most an hour" })

			local monitor = paragraph(agents, "**Approval monitor on wait:**")
			all(monitor, "AGENTS.md approval monitor", {
				"./zn run --time 7200",
				"run_in_background: true",
				"timeout: 7200000",
				"7200 seconds",
				"exit 124",
				"re-arm",
				"first arm's deadline",
				"36 hours (129600 seconds)",
				"exit 3",
				"z-nile/skills/zz-rules/SKILL.md",
			})
			none(monitor, "AGENTS.md approval monitor", { "--time 1800" })
		end
	)

	it(
		"zz-rules: the canonical arm takes a 36-hour deadline and the section says how to re-arm and stop",
		function()
			local sec = section(read("z-nile/skills/zz-rules/SKILL.md"), "## Approval monitor on wait")
			local cmd = string.match(sec, "```bash\n(.-)\n```")
			t.assert(cmd ~= nil, "zz-rules ## Approval monitor on wait has no fenced bash command")
			local command = cmd :: string
			local isInline = string.sub(command, 1, #"./zn run --time 7200 -- bash -c '")
				== "./zn run --time 7200 -- bash -c '"
			if isInline then
				t.assert(
					has(command, `' _ "$(( $(date +%s) + 129600 ))" <id1> [<id2> ...]`),
					`the arm does not pass the first deadline before the ids: {command}`
				)
				all(command, "the canonical arm", {
					'case "$1" in ""|*[!0-9]*) exit 2;; esac',
					'echo "approval monitor: until $u"',
					'while [ "$(date +%s)" -lt "$u" ]; do',
					"sleep 20; done; exit 3'",
				})
			else
				t.assert(
					string.sub(command, 1, #"./zn run --time 7200 -- ./zn approve --wait --until ")
						== "./zn run --time 7200 -- ./zn approve --wait --until ",
					`the arm does not start with ./zn run --time 7200 -- ./zn approve --wait --until: {command}`
				)
				t.assert(
					has(command, `--until "$(( $(date +%s) + 129600 ))" <id1> [<id2> ...]`),
					`the arm does not pass the first deadline before the ids: {command}`
				)
			end
			none(command, "the canonical arm", { "--time 1800", "while true" })

			if isInline then
				all(sec, "zz-rules ## Approval monitor on wait", {
					"7200 seconds",
					"129600 seconds (36 hours)",
					"`timeout: 7200000`",
					"600000 ms",
					"`approval monitor: until <epoch>`",
					"at most 18 arms",
					"exit `124`",
					"re-arm with the same deadline",
					"exit `3`",
					"do not re-arm",
					"exit `2`",
					"ZN_DISPATCH=1",
					"WaitMsBeforeAsync",
					"Monitor",
					"schedule",
				})
			else
				all(sec, "zz-rules ## Approval monitor on wait", {
					"7200",
					"129600",
					"36",
					"timeout: 7200000",
					"approval monitor: until <epoch>",
					"18 arms",
					"exit `0`",
					"exit `124`",
					"re-arm",
					"exit `3`",
					"exit `2`",
					"ZN_DISPATCH=1",
					"WaitMsBeforeAsync",
					"Monitor",
					"schedule",
				})
			end
			none(sec, "zz-rules ## Approval monitor on wait", { "--time 1800" })
		end
	)

	it("zz-test: Bounded commands give --time at most 129600 and --cpu at most 3600", function()
		local sec = section(read("z-nile/skills/zz-test/SKILL.md"), "## Bounded commands")
		all(sec, "zz-test Bounded commands", {
			"`./zn run` limit (at most 36 hours)",
			"`--time` wall-clock limit (default 60, at most 129600: 36 hours)",
			"`--cpu` CPU limit by `ulimit -t` (at most 3600; an omitted `--cpu` is `--time`, at most 3600;",
		})
		none(sec, "zz-test Bounded commands", { "at most an hour", "(default 60, at most 3600)" })
	end)
end)
