--!strict
-- Tracker CLI command `doctor`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local doctorLib = require("../doctor")
local guardLib = require("../guard")
local process = require("@lune/process")
local sh = require("../../lib/sh")

-- f0475, c0494: fast read-only host/parity diagnostics and live CLI model preflight (engine/doctor.luau)
return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	local function physicalCache(): string
		local cwd = sh.trim(process.exec("pwd", { "-P" }).stdout) .. "/"
		local at = string.find(cwd, "/.cache/", 1, true)
		return if at then string.sub(cwd, 1, at + 7) else cwd .. ".cache/"
	end
	local function guard(bin: string): string?
		if not guardLib.checking() then
			return nil
		end
		if string.sub(bin, 1, #physicalCache()) ~= physicalCache() then
			local argv = { bin }
			return `refusing to start {argv[1]}: inside a check run only a CLI under this checkout's .cache may start (found {bin})`
		end
		return nil
	end
	doctorLib.run(pos, opts, guard)
end
