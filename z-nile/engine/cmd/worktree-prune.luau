--!strict
-- Tracker CLI command `worktree-prune`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local dc = require("../discardedge")
local fs = require("@lune/fs")
local gitroot = require("../gitroot")
local heartbeat = require("../heartbeat")
local process = require("@lune/process")
local projects = require("../projects")
local sh = require("../../lib/sh")
local stdio = require("@lune/stdio")

return function(_pos: { string }, _opts: cliLib.Opts, _usage: string)
	local root = gitroot.mainRoot()
	sh.run("git", { "worktree", "prune" })
	if gitroot.hasOrigin() then
		sh.run("git", { "fetch", "--quiet", "--prune", "origin" })
	end
	local base = if sh.run("git", { "show-ref", "--verify", "--quiet", "refs/remotes/origin/main" }).ok
		then "origin/main"
		else "main"
	local here = sh.git({ "rev-parse", "--show-toplevel" })
	local prefix = root .. "/.worktree/"
	local failed = false
	-- a raft is finished when it is in done/ under any project root of the base branch (c0114)
	local baseReg, regErr = projects.at(base, root)
	if not baseReg then
		cliLib.fail(`worktree-prune: {regErr}`) -- prune nothing rather than guess which rafts are done (c0114)
	end
	local doneRoots: { string } = projects.allRoots(baseReg :: projects.Registry)
	local function isDone(name: string): boolean
		for _, r in doneRoots do
			if sh.git({ "-C", root, "ls-tree", "-d", base, `{r}/rafts/done/{name}` }) ~= "" then
				return true
			end
		end
		return false
	end
	for _, w in gitroot.worktrees() do
		local name = if string.sub(w.path, 1, #prefix) == prefix then string.sub(w.path, #prefix + 1) else nil
		-- c0277: a discarded worktree is judged by the sweep below, not by its name
		if
			name
			and not string.find(name, "/", 1, true)
			and not fs.isFile(`{w.path}/{heartbeat.DISCARDED}`)
		then
			local family = string.match(name, "^(R%d%d%d%d)%-%d+$") or name -- c0277: R0010-1 is R0010's copy
			if not string.match(family, "^R%d%d%d%d$") then
				print(`kept {w.path} (named worktree: remove it when its PR has merged)`)
			elseif isDone(family) then
				-- finished: the raft is in done/ on the base branch, whatever merge strategy landed it
				if w.path == here then
					print(`skipped {w.path} (it is the current directory)`)
				else
					local r = sh.run("git", { "-C", root, "worktree", "remove", w.path })
					if r.ok then
						if w.branch then
							sh.git({ "-C", root, "branch", "-D", w.branch })
						end
						print(`removed {w.path}`)
					else
						stdio.ewrite(`kept {w.path}: {sh.trim(r.stderr)}\n`)
						failed = true
					end
				end
			end
		end
	end
	-- c0277: discarded worktrees go when the work they were discarded for ended and nothing in them is unrecovered
	local swept, sweep = pcall(dc.sweepDiscarded, true)
	if swept then
		for _, path in (sweep :: any).removed do
			print(`removed {path}`)
		end
		for _, line in (sweep :: any).left do
			print(`kept {line}`)
		end
		for _, line in (sweep :: any).holding do
			print(`kept {line}`)
		end
	end
	-- worktrees belong under .worktree/: flag (never move or remove) any other than the main checkout
	for _, w in gitroot.worktrees() do
		if w.path ~= root and string.sub(w.path, 1, #prefix) ~= prefix then
			stdio.ewrite(
				`warning: {w.path} is outside .worktree/: move it with git worktree move, or remove it\n`
			)
		end
	end
	if failed then
		process.exit(1)
	end
end
