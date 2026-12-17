--!strict
-- Tracker CLI command `worktree`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local gitroot = require("../gitroot")
local layergit = require("../layergit")
local scratch = require("../scratch")
local sh = require("../../lib/sh")
local stdio = require("@lune/stdio")
local store = require("../store")

return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	local target = pos[1] or cliLib.fail("usage: worktree <R-id|name>")
	local branch: string? = nil
	local detach = false
	local dirName: string
	if string.match(target, "^R%d%d%d%d$") then
		local missing =
			`{target} is not in this tree; if it was just merged, run {gitroot.mainRoot()}/zn sync`
		local raft = store.find(target) or cliLib.fail(missing)
		if raft.state == "done" then
			cliLib.fail(`{target} is done`)
		end
		dirName = target
		-- A raft worktree is on its latest layer, or on no branch until start opens one.
		-- It does not create the old R####-<slug> branch.
		local layers = layergit.layersOf(raft.id)
		if #layers > 0 then
			branch = layers[#layers].name
		else
			detach = true
		end
	elseif string.match(target, "^[fdc]%d%d%d%d$") then
		cliLib.fail("give a raft id or a name")
	elseif #target <= 60 and string.match(target, "^[a-z][a-z0-9%-]*$") then
		branch, dirName = target, target
	else
		cliLib.fail(`invalid worktree name: {target}`)
	end
	local from = opts["--from"] and opts["--from"][1]
	if from then
		if string.match(target, "^R%d%d%d%d$") then
			cliLib.fail("--from is for named worktrees")
		end
		if not sh.run("git", { "rev-parse", "--verify", "--quiet", from .. "^{commit}" }).ok then
			cliLib.fail(`unknown ref {from}`)
		end
	end
	local root = gitroot.mainRoot()
	local path = `{root}/.worktree/{dirName}`
	sh.run("git", { "worktree", "prune" }) -- forget worktrees whose directory was deleted
	if gitroot.hasOrigin() then
		sh.run("git", { "fetch", "--quiet", "--prune", "origin" })
	end
	for _, w in gitroot.worktrees() do
		if w.path == path then
			local ok, err = scratch.stampNoIndex(`{root}/.worktree`)
			if not ok then
				cliLib.fail(err or `cannot stamp {root}/.worktree`)
			end
			print(path)
			return
		elseif branch and w.branch == branch then
			cliLib.fail(`{branch} is already used by worktree at {w.path}`)
		end
	end
	local base = from
		or if sh.run("git", { "show-ref", "--verify", "--quiet", "refs/remotes/origin/main" }).ok
			then "origin/main"
			else "main"
	if detach then
		sh.git({ "worktree", "add", "--detach", path, base })
	elseif branch and sh.run("git", { "show-ref", "--verify", "--quiet", `refs/heads/{branch}` }).ok then
		local track = sh.git({ "for-each-ref", "--format=%(upstream:track)", `refs/heads/{branch}` })
		if track == "[gone]" then
			stdio.ewrite(
				`warning: the upstream of {branch} is gone (merged?); resuming it anyway: git branch -D {branch} gives a fresh start\n`
			)
		end
		sh.git({ "worktree", "add", path, branch })
	elseif
		branch and sh.run("git", { "show-ref", "--verify", "--quiet", `refs/remotes/origin/{branch}` }).ok
	then
		sh.git({ "branch", "--track", branch, `origin/{branch}` })
		sh.git({ "worktree", "add", path, branch })
	else
		-- --no-track: a bare `git push` must not target origin/main before start or landing sets the upstream
		sh.git({ "worktree", "add", "--no-track", "-b", branch :: string, path, base })
	end
	local ok, err = scratch.stampNoIndex(`{root}/.worktree`)
	if not ok then
		cliLib.fail(err or `cannot stamp {root}/.worktree`)
	end
	print(path)
end
