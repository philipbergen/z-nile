--!strict
-- Tracker CLI command `prompt`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local frontLib = require("../front")
local fs = require("@lune/fs")
local gitroot = require("../gitroot")
local originLib = require("../origin")
local publish = require("../publish")
local sh = require("../../lib/sh")
local statusLib = require("../status")
local stdio = require("@lune/stdio")

-- The reader of a readied raft's prompt.md (the z-code skill's input). The decision is made from origin/main's
-- tree, never from the local store; nothing is written.
return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	local id = pos[1]
	if not id or #pos > 1 or not string.match(id, "^R%d%d%d%d$") then
		cliLib.fail("prompt takes a raft id (an issue's raft: ./zn find <id>)")
	end
	local notReadied = `{id} is not readied: run /z-ready {id} (./zn ready {id}) in the main checkout`
	if not gitroot.hasOrigin() then
		cliLib.fail(notReadied)
	end
	sh.git({ "fetch", "--quiet", "origin", "main" })
	local readTree, files = originLib.originTree()
	local theirs = if readTree then frontLib.docPath(files, id) else nil
	local shown = if theirs then sh.run("git", { "show", `origin/main:{theirs}` }) else nil
	if
		not (
			shown
			and shown.ok
			and frontLib.stateOfPath(theirs :: string) == "active"
			and statusLib.effective(frontLib.frontOf(shown.stdout), "active") == "active"
		)
	then
		cliLib.fail(notReadied)
	end
	local path = gitroot.promptPath(select(3, publish.itemPath(theirs :: string)) :: string, id)
	if not fs.isFile(path) then
		cliLib.fail(`no prompt for {id}: run ./zn ready {id} in the main checkout to regenerate it`)
	end
	if opts["--path"] then
		print(path)
	else
		stdio.write(fs.readFile(path))
	end
end
