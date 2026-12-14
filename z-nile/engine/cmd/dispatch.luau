--!strict
-- Tracker CLI command `dispatch`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local dispatchLib = require("../dispatch")
local dispatcherLib = require("../dispatcher")
local frontLib = require("../front")
local gitroot = require("../gitroot")
local guardLib = require("../guard")
local originLib = require("../origin")
local process = require("@lune/process")
local publish = require("../publish")
local sh = require("../../lib/sh")
local stamps = require("../stamps")
local statusLib = require("../status")
local store = require("../store")

-- `dispatch …` (c0117): the dispatcher, dispatcher.luau, with the tracker's readers of origin/main.
return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	local function origin(id: string): dispatcherLib.OriginItem?
		if not gitroot.hasOrigin() then
			return nil
		end
		sh.run("git", { "fetch", "-q", "origin", "main" })
		local readTree, files = originLib.originTree()
		local path = if readTree then frontLib.docPath(files, id) else nil
		if not path then
			return nil
		end
		local shown = sh.run("git", { "show", `origin/main:{path}` })
		if not shown.ok then
			return nil
		end
		local front = frontLib.frontOf(shown.stdout)
		local state = frontLib.stateOfPath(path)
		return { path = path, front = front, state = state, status = statusLib.effective(front, state) }
	end
	local function originIssueIds(): { string }
		sh.run("git", { "fetch", "-q", "origin", "main" })
		local _, files = originLib.originTree()
		local out: { string } = {}
		for _, p in files do
			local pid, rel = publish.itemPath(p)
			if pid and store.isIssueId(pid) and rel == `{pid}.md` then
				table.insert(out, pid)
			end
		end
		return out
	end
	local code = dispatcherLib.main({
		fail = cliLib.fail,
		mainRoot = gitroot.mainRoot,
		onGitHub = gitroot.onGitHub,
		checking = guardLib.checking,
		memoryIn = function(dir: string, id: string): string
			return stamps.stampMemory(id, dir) -- c0275: the dispatcher beats the claim its step's worktree remembers
		end,
		origin = origin,
		originIssueIds = originIssueIds,
		-- a PR's state for the chain's gates (c0117): only on a GitHub origin, through the real gh
		-- a pull request's merge commit (c0117: a commit on main that is vetted without being tracker state)
		prMerged = function(sha: string): boolean
			if not gitroot.onGitHub() then
				return false
			end
			return dispatchLib.checkPrMerged(sha, function(endpoint: string): (boolean, string)
				local r = sh.run("gh", { "api", endpoint })
				return r.ok, r.stdout
			end)
		end,
		prView = function(branch: string): string?
			if not gitroot.onGitHub() then
				return nil
			end
			local r = sh.run("gh", {
				"pr",
				"view",
				branch,
				"--json",
				"number,state,isDraft,mergeable,statusCheckRollup,headRefOid",
			})
			return if r.ok then r.stdout else nil
		end,
	}, pos, opts)
	process.exit(code)
end
