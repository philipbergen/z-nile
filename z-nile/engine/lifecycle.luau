--!strict
-- Shared tracker CLI helpers (lifecycle), split from z-nile/engine/main.luau (c0441).
local cliLib = require("./cli")
local fs = require("@lune/fs")
local process = require("@lune/process")
local provenance = require("./provenance")
local sh = require("../lib/sh")

local lifecycle = {}

function lifecycle.prov()
	return provenance
end

-- The live actor of a command that records: --actor, then ZN_ACTOR, then an agent-session hint, then the git name
-- (c0263's rule; `./zn provenance record` and every lifecycle command read it here).
function lifecycle.actor(opts: { [string]: { string } }?): string
	local prov = lifecycle.prov()
	local flagList = if opts then opts["--actor"] else nil
	local ident = sh.run("git", { "var", "GIT_AUTHOR_IDENT" })
	local name = if ident.ok then string.match(ident.stdout, "^(.-) <") else nil
	local env: { [string]: string? } = { CLAUDE_EFFORT = process.env.CLAUDE_EFFORT }
	for _, marker in prov.AGENT_MARKERS do
		env[marker] = process.env[marker]
	end
	local actor, why =
		prov.resolve(if flagList then flagList[1] else nil, process.env.ZN_ACTOR, prov.hint(env), name)
	if not actor then
		cliLib.fail(why or "not an actor")
	end
	return actor :: string
end

function lifecycle.who(opts: { [string]: { string } }?): (string, string?)
	local prov = lifecycle.prov()
	local actor = lifecycle.actor(opts)
	if not prov.isLive(actor) then
		cliLib.fail("no git identity to record: set user.name or pass --actor")
	end
	local via, why = prov.via(process.env.ZN_VIA)
	if why then
		cliLib.fail(why)
	end
	return actor, via
end

function lifecycle.now(): string
	return os.date("!%Y-%m-%d %H:%M", os.time()) :: string
end

-- c0282: refuses a member whose record does not parse, naming the file, before the command publishes or moves anything
-- (appending would refuse it later, after a claim was published or the folders moved).
function lifecycle.check(dir: string)
	local path = `{dir}/provenance.md`
	if fs.isFile(path) then
		local rows, why = lifecycle.prov().parse(fs.readFile(path))
		if not rows then
			cliLib.fail(`{path}: {why}`)
		end
	end
end

-- c0282: appends one row to the record in `dir` (an item's folder in this worktree) and stages it, so the commit the
-- caller makes (a pull request carries it) holds the row with the change it records. The record is created when the
-- folder has none.
function lifecycle.append(dir: string, id: string, event: string, actor: string, detail: string)
	local path = `{dir}/provenance.md`
	local text, why =
		lifecycle
			.prov()
			.record(if fs.isFile(path) then fs.readFile(path) else nil, id, event, actor, detail, lifecycle.now())
	if not text then
		error(`{path}: {why or "not a record"}`, 0)
	end
	fs.writeFile(path, text :: string)
	sh.git({ "add", path })
end

return lifecycle
