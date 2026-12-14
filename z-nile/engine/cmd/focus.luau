--!strict
-- Tracker CLI command `focus`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local fs = require("@lune/fs")
local recording = require("../recording")
local sh = require("../../lib/sh")
local store = require("../store")

return function(pos: { string }, _opts: cliLib.Opts, _usage: string)
	local issue = store.get(pos[1] or cliLib.fail("usage: focus <issue-id>"))
	fs.writeDir(".cache")
	sh.writeReplacing(recording.FOCUS_FILE, issue.id)
	print(`focus: {issue.id}`)
end
