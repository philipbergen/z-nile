--!strict
-- The Claude Code and Antigravity PreToolUse hook for Bash/Monitor/run_command (c0191, f0475), run by
-- scripts/hooks/pre-bash.sh: reads the tool call JSON on stdin and refuses a command that starts an interpreter with
-- no time limit, a loop or a follow that never ends, or a background call nothing bounds, naming the wrapper to use
-- (z-nile/engine/boundcmd). Claude exits 2 with stderr on refusal and silent exit 0 on allow; Antigravity exits 0 with
-- JSON decision on stdout. Any unreadable/crash fails open (exit 0) so a broken seatbelt never blocks all work.
local boundcmd = require("./engine/boundcmd")
local process = require("@lune/process")
local projects = require("./engine/projects")
local serde = require("@lune/serde")
local stdio = require("@lune/stdio")

local function emitAndExit(code: number, out: string, err: string): never
	if out ~= "" then
		stdio.write(out)
	end
	if err ~= "" then
		stdio.ewrite(err)
	end
	return process.exit(code)
end

local ok, payload = pcall(function(): any
	return serde.decode("json", stdio.readToEnd())
end)
if not ok or type(payload) ~= "table" then
	process.exit(0)
end
local parsed = boundcmd.parseHookCall(payload :: { [string]: any })
if type(parsed.command) ~= "string" then
	emitAndExit(boundcmd.formatHookResponse(parsed.harness, { ok = true }))
end
local checkout = process.env.ZN_CHECKOUT
-- the registry's homes, from the checkout the hook was told (c0244); any problem reading it leaves `homes` nil and
-- TOOLING's own entries decide, as before
local homes: { string }? = nil
if checkout ~= nil and checkout ~= "" then
	local loaded, reg = pcall(function()
		return projects.load(checkout :: string)
	end)
	if loaded then
		local list = {}
		for _, p in (reg :: projects.Registry).projects do
			table.insert(list, p.home)
		end
		homes = list
	end
end
local verdict = boundcmd.check(parsed.command :: string, {
	monitor = parsed.monitor,
	background = parsed.background,
	zn = if checkout ~= nil and checkout ~= "" then `{checkout}/zn` else nil,
	checkout = if checkout ~= nil and checkout ~= "" then checkout else nil,
	cwd = parsed.cwd,
	homes = homes,
})
emitAndExit(boundcmd.formatHookResponse(parsed.harness, verdict))
