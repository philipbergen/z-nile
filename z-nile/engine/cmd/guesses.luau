--!strict
-- Tracker CLI command `guesses`, split from z-nile/engine/main.luau (c0441).
local approval = require("../approval")
local cliLib = require("../cli")
local fs = require("@lune/fs")
local gitroot = require("../gitroot")
local guesscheck = require("../guesscheck")
local layergit = require("../layergit")
local process = require("@lune/process")
local stdio = require("@lune/stdio")
local store = require("../store")

-- `guesses <issue-id|R-id> [--check]` (f0399, read-only): each issue's guesses as written, under a head line with
-- its approval state in this checkout. `--check` only says whether every guesses.md parses.
return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	for k in opts do
		if k ~= "--check" then
			cliLib.fail(`usage: guesses <issue-id|R-id> [--check] (unknown option {k})`)
		end
	end
	if #pos ~= 1 then
		cliLib.fail("usage: guesses <issue-id|R-id> [--check]")
	end
	local target = store.get(pos[1])
	local issues: { store.Item } = if target.kind == "raft"
		then layergit.orderedMembers(target)
		else { target }
	local bad = false
	for _, issue in issues do
		local path = `{issue.dir}/{guesscheck.lib.FILE}`
		local text = if fs.isFile(path) then fs.readFile(path) else nil
		local list, problem = {} :: { any }, nil :: string?
		if text then
			local parsed, perr = guesscheck.lib.parse(text)
			list, problem = parsed or {}, perr
		end
		if opts["--check"] then
			if problem then
				stdio.ewrite(
					`{if process.env.ZN_ABSOLUTE_PATHS == "1" then gitroot.callerPath(path) else path}: {problem}\n`
				)
				bad = true
			end
			continue
		end
		local state = "not approved"
		if problem then
			state = `unreadable ({problem})`
		else
			local found = approval.verdict(".", issue)
			if found and found.state == "holds" then
				state = "approved"
			elseif found and found.state == "changed" then
				state = `changed since approval ({table.concat(found.changed, ", ")})`
			end
		end
		print(`{issue.id}: {#list} guesses, {state}`)
		if text and not problem then
			for line in string.gmatch(text, "[^\n]+") do
				if string.sub(line, 1, 2) == "- " then
					print(line)
				end
			end
		end
	end
	if bad then
		process.exit(1)
	end
end
