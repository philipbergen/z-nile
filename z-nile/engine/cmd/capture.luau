--!strict
-- Tracker CLI command `capture`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local process = require("@lune/process")
local stdio = require("@lune/stdio")
local trailLib = require("../trail")

-- capture <id> (c0119): the item's document as captured, read-only. The capture is the newest commit on origin/main
-- (HEAD without one), under the item's current id, whose subject is `tracker: new` naming it, or else the document's
-- first add; the header line carries a marker for every weaker answer (trail.capture, trail.read).
return function(pos: { string }, _opts: cliLib.Opts, _usage: string)
	local id = pos[1]
	if not id or not string.match(id, "^[fdcR]%d%d%d%d$") then
		cliLib.fail("usage: capture <id>")
	end
	local kind = if string.sub(id, 1, 1) == "R" then "rafts" else "issues"
	local head = if process.exec("git", { "rev-parse", "--verify", "-q", "origin/main" }).ok
		then "origin/main"
		else "HEAD"
	local commits, notes = trailLib.read(kind, id, trailLib.isDoc, head)
	local found, isCapture = nil, false
	if commits then
		found, isCapture = trailLib.capture(commits)
	end
	if not found then
		cliLib.fail(`capture: no history for {id} on {head}`)
	end
	local c = found :: trailLib.Commit
	local shown = process.exec("git", { "show", `{c.sha}:{c.path}` })
	if not shown.ok then
		cliLib.fail(`capture: cannot read {c.path} at {c.sha}`)
	end
	local marks = if isCapture then "" else " (no capture commit: first add)"
	if trailLib.ambiguous(commits :: { trailLib.Commit }) then
		marks ..= " (ambiguous: two items held this id at once)"
	end
	for _, note in notes do
		marks ..= ` (history before {note.sha} not followed: it changed {note.file})`
	end
	print(`capture {c.sha} {c.path} {c.subject}{marks}`)
	stdio.write(shown.stdout)
end
