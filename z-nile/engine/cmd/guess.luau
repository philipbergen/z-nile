--!strict
-- Tracker CLI command `guess`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local fs = require("@lune/fs")
local gitroot = require("../gitroot")
local guesscheck = require("../guesscheck")
local sh = require("../../lib/sh")
local store = require("../store")

-- `guess <issue-id> --step design|raft|build --open <text> --chose <text> --why <text>` (f0399): one more line in
-- the issue's guesses.md in this worktree. It commits nothing: the guess rides with the work it belongs to.
return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	local usage = "usage: guess <issue-id> --step design|raft|build --open <text> --chose <text> --why <text>"
	for k in opts do
		if k ~= "--step" and k ~= "--open" and k ~= "--chose" and k ~= "--why" then
			cliLib.fail(`{usage} (unknown option {k})`)
		end
	end
	if #pos ~= 1 then
		cliLib.fail(usage)
	end
	gitroot.refuseInMainCheckout("guess")
	local id = pos[1]
	local item = if store.isIssueId(id) then store.find(id) else nil
	if not item then
		cliLib.fail(`{id} is not an issue in this checkout`)
	end
	local issue = item :: store.Item
	if issue.state == "done" then
		cliLib.fail(`{id} is done: nothing left to guess`)
	end
	local function value(name: string): string
		local got = opts[name]
		return if got then got[#got] else ""
	end
	local path = `{issue.dir}/{guesscheck.lib.FILE}`
	local was = if fs.isFile(path) then fs.readFile(path) else nil
	local day = os.date("!%Y-%m-%d") :: string
	local text, problem =
		guesscheck.lib.append(was, value("--step"), day, value("--open"), value("--chose"), value("--why"))
	if not text then
		cliLib.fail(`guess: {problem}`)
	end
	sh.writeReplacing(path, text :: string)
	local list = guesscheck.lib.parse(text :: string) :: { any }
	print(`{list[#list].id} recorded for {id}: commit it with your work`)
end
