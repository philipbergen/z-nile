--!strict
-- Shared tracker CLI helpers (guard), split from z-nile/engine/main.luau (c0441).
local gitroot = require("./gitroot")
local process = require("@lune/process")
local sh = require("../lib/sh")
local stdio = require("@lune/stdio")

local guardLib = {}

-- A check run protects this repository (the repository guards, c0640): tracker state is never published from
-- inside one (c0650). Asked once per command; the guards' own script answers, so no variable is named here.
-- Only one answer publishes: exit 0 with exactly `unguarded` on stdout. Every other outcome (fence.sh missing or
-- broken, pickman_guarded missing, a crash, any other output) counts as guarded and publishes nothing (c0114:
-- a guard's "no" is one explicit answer).
local guardedRun: boolean? = nil

local guardedSaying: string? = nil -- what to say, once, when a caller that publishes asks (not `reap --auto`, which asks quietly)

function guardLib.guarded(quiet: boolean?): boolean
	if guardedRun == nil then
		local ok, r = pcall(process.exec, "bash", {
			"-c",
			'[ -f z-nile/lib/fence.sh ] || { echo "z-nile/lib/fence.sh is missing" >&2; exit 3; }; '
				.. 'source z-nile/lib/fence.sh && pickman_guarded "$PWD"',
		})
		local answer = if ok then sh.trim(r.stdout) else ""
		guardedRun = not (ok and r.ok and answer == "unguarded")
		if ok and r.ok and answer == "guarded" then
			guardedSaying =
				`not publishing: {process.cwd} is protected by the repository guards (a check run)\n`
		elseif guardedRun then
			local why = if ok then sh.trim(r.stderr) else tostring(r)
			guardedSaying =
				`not publishing: cannot ask z-nile/lib/fence.sh whether a check runs in {process.cwd} (exit {if ok
					then r.code
					else "none"}{if why ~= "" then ": " .. why else ""})\n`
		end
	end
	if quiet ~= true and guardedSaying ~= nil then
		stdio.ewrite(guardedSaying)
		guardedSaying = nil
	end
	return guardedRun == true
end

-- Whether this process runs inside a guarded run (a spec, or a check.sh fenced through ac.sh), asked of the guards'
-- own script like `guarded` (c0117): only the exact answer `free` means no; inside one, ./zn dispatch starts no model
-- CLI but a fake one under the checkout's .cache.
function guardLib.checking(): boolean
	local ok, r = pcall(process.exec, "bash", {
		"-c",
		"[ -f z-nile/lib/fence.sh ] || exit 3; source z-nile/lib/fence.sh && pickman_checking",
	})
	return not (ok and r.ok and sh.trim(r.stdout) == "free")
end

function guardLib.publishing(quiet: boolean?): boolean
	local v = process.env.PICKMAN_PUBLISH
	return gitroot.hasOrigin() and (v == nil or v == "" or v ~= "0") and not guardLib.guarded(quiet)
end

return guardLib
