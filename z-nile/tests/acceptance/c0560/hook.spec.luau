--!strict
-- c0560 AC2: The exact poll command extracted from z-nile/skills/zz-rules/SKILL.md passes the real
-- PreToolUse hook (`./zn guard-bash`, the Go form of `z-nile/guard-bash` since c0524) for Claude Code background Bash, Antigravity background
-- run_command, and Claude Code Monitor, while an unwrapped while-loop is refused.
-- Requires only @tests/lib/* and @lune/*.
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function extractCommand(): (string, string, boolean)
	local rules = fs.readFile(`{TOP}/z-nile/skills/zz-rules/SKILL.md`)
	local start = string.find(rules, "\n## Approval monitor on wait\n", 1, true)
	t.assert(start ~= nil, "missing heading: ## Approval monitor on wait")
	local after = (start :: number) + #"\n## Approval monitor on wait\n"
	local nxt = string.find(rules, "\n## ", after, true)
	local sec = string.sub(rules, after, if nxt then nxt - 1 else #rules)
	local cmd = string.match(sec, "```bash\n(.-)\n```")
	t.assert(cmd ~= nil and #(cmd :: string) > 0, "missing fenced ```bash poll command in zz-rules")
	local trimmed = (string.gsub(string.gsub(cmd :: string, "^%s+", ""), "%s+$", ""))
	local concrete = (string.gsub(trimmed, "<id1>.*$", "c0560 c0561"))
	local body = string.match(trimmed, "bash %-c '(.-)'")
	if body ~= nil and #(body :: string) > 0 then
		return concrete, body :: string, true
	end
	t.assert(
		string.find(trimmed, "./zn run --time 7200 -- ./zn approve --wait --until", 1, true) ~= nil,
		"canonical command must be either bash -c poll loop or ./zn approve --wait"
	)
	local inner = string.match(concrete, "^%./zn run %-%-time %d+ %-%- (.+)$")
	t.assert(
		inner ~= nil and #(inner :: string) > 0,
		"cannot extract inner command from canonical wait command"
	)
	return concrete, inner :: string, false
end

local function runHook(payload: { [string]: any }): process.ExecResult
	local json = serde.encode("json", payload)
	return process.exec(`{TOP}/zn`, { "guard-bash" }, {
		cwd = TOP,
		env = { ZN_CHECKOUT = TOP },
		stdio = { stdin = json },
	})
end

return t.spec("c0560 approval monitor hook compatibility", function(it)
	it(
		"accepts the documented command for Claude bg, agy bg, and Claude Monitor, and refuses bare loops",
		function()
			local cmd, body, isInline = extractCommand()

			-- 1. Claude Code background Bash
			local claudeBg = runHook({
				tool_name = "Bash",
				cwd = TOP,
				tool_input = { command = cmd, run_in_background = true },
			})
			t.assert(
				claudeBg.code == 0,
				`Claude background Bash refused ({claudeBg.code}): {claudeBg.stderr}`
			)

			-- 2. Antigravity background run_command (WaitMsBeforeAsync <= 500)
			local agyBg = runHook({
				hookEventName = "PreToolUse",
				cwd = TOP,
				toolCall = {
					args = {
						CommandLine = cmd,
						WaitMsBeforeAsync = 500,
					},
				},
			})
			t.assert(agyBg.code == 0, `agy hook exited {agyBg.code}: {agyBg.stderr}`)
			t.assert(
				string.find(agyBg.stdout, '"deny"', 1, true) == nil,
				`agy background run_command denied: {agyBg.stdout}`
			)

			-- 3. Claude Code Monitor with the inner loop or wait command
			local monitorLoop = body
			if isInline then
				monitorLoop = (string.gsub(body, '"%$@"', "c0560"))
				monitorLoop = (string.gsub(monitorLoop, '%[ "%$#" %-gt 0 %] || exit 2; ', ""))
			end
			local claudeMon = runHook({
				tool_name = "Monitor",
				cwd = TOP,
				tool_input = { command = monitorLoop },
			})
			t.assert(claudeMon.code == 0, `Claude Monitor refused ({claudeMon.code}): {claudeMon.stderr}`)

			-- 4. Negative check: an unwrapped while-loop is refused on Bash
			local bare = runHook({
				tool_name = "Bash",
				cwd = TOP,
				tool_input = {
					command = "while true; do git fetch -q origin; ./zn approve c0560 --check && exit 0; sleep 20; done",
					run_in_background = true,
				},
			})
			t.expect(bare.code).toBe(2)
			t.expect(string.find(bare.stderr, "loop", 1, true) ~= nil).toBe(true)
		end
	)
end)
