--!strict
-- Shared tracker CLI helpers (gitroot), split from z-nile/engine/main.luau (c0441).
local cliLib = require("./cli")
local layergit = require("./layergit")
local process = require("@lune/process")
local sh = require("../lib/sh")
local stack = require("./stack")
local store = require("./store")

local gitroot = {}

function gitroot.hasUpstream(): boolean
	return sh.run("git", { "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}" }).ok
end

function gitroot.push()
	if gitroot.hasUpstream() then
		sh.git({ "push", "--quiet" })
	end
end

function gitroot.move(item: store.Item, state: store.State): store.Item
	local dest = store.dirFor(item.kind, state, item.id, item.root)
	sh.git({ "mv", item.dir, dest })
	return store.get(item.id)
end

function gitroot.raftBranch(raft: store.Item): string
	return `{raft.id}-{raft.slug}`
end

function gitroot.hasOrigin(): boolean
	return sh.run("git", { "remote", "get-url", "origin" }).ok
end

-- Only a GitHub origin gets draft PRs: anything else (a local bare remote in a spec) has no `gh`.
function gitroot.onGitHub(): boolean
	-- the URL as configured, before any insteadOf rewrite (c0117: a spec's GitHub-named origin is a local path)
	local r = sh.run("git", { "config", "--get", "remote.origin.url" })
	return r.ok and string.find(r.stdout, "github.com", 1, true) ~= nil
end

-- One entry per worktree of this repository: its path and, unless detached, its branch.
function gitroot.worktrees(): { { path: string, branch: string? } }
	local out = {}
	local cur: { path: string, branch: string? } = { path = "", branch = nil }
	for line in string.gmatch(sh.git({ "worktree", "list", "--porcelain" }), "[^\n]+") do
		local p = string.match(line, "^worktree (.+)$")
		if p then
			cur = { path = p, branch = nil }
			table.insert(out, cur)
		else
			local b = string.match(line, "^branch refs/heads/(.+)$")
			if b then
				cur.branch = b
			end
		end
	end
	return out
end

-- The main checkout's root: git lists it first, even when asked from a linked worktree.
function gitroot.mainRoot(): string
	return gitroot.worktrees()[1].path
end

-- Tracker commands that change the tree refuse to run in the main checkout of a repo with an origin:
-- every change is made in a worktree (zz-rules skill, "Worktrees").
function gitroot.inMainCheckout(): boolean
	return sh.git({ "rev-parse", "--show-toplevel" }) == gitroot.mainRoot()
end

-- `target` names the worktree and `rerun` the command to run there, when the caller knows them.
function gitroot.refuseInMainCheckout(what: string, target: string?, rerun: string?)
	if gitroot.hasOrigin() and gitroot.inMainCheckout() then
		local there = `cd "$(./zn worktree {target or "<target>"})"`
		cliLib.fail(`{what} must run inside a worktree: {there}{if rerun then " && " .. rerun else ""}`)
	end
end

-- The directory ./zn was run from, relative to the checkout ("" for its root). zn passes it as ZN_CWD with the
-- checkout as ZN_TOP; it counts only when the engine runs in that checkout, so a value inherited by a process that
-- runs another checkout's engine (a spec's fixture) means its root.
function gitroot.hereDir(): string
	local top, rel = process.env.ZN_TOP, process.env.ZN_CWD
	if not top or not rel or top == "" then
		return ""
	end
	local cwd = sh.run("pwd", { "-P" })
	if not cwd.ok or sh.trim(cwd.stdout) ~= top then
		return ""
	end
	return rel
end

-- A repo-relative path as the caller can use it (c0120): relative to the directory ./zn was run from (hereDir, c0114's
-- ZN_CWD in ZN_TOP), so `$(./zn find <id>)/...` works from a project's home as from the root.
function gitroot.callerPath(rel: string): string
	-- started by a host's front door (ZN_ABSOLUTE_PATHS=1), the caller sits outside this checkout: an absolute path is right
	if process.env.ZN_ABSOLUTE_PATHS == "1" then
		return `{(string.gsub(process.cwd, "/+$", ""))}/{rel}`
	end
	local from = gitroot.hereDir()
	if from == "" then
		return rel
	end
	local a = string.split(from, "/")
	local b = string.split(rel, "/")
	local i = 1
	while i <= #a and i <= #b and a[i] == b[i] do
		i += 1
	end
	local parts: { string } = {}
	for _ = i, #a do
		table.insert(parts, "..")
	end
	for j = i, #b do
		table.insert(parts, b[j])
	end
	return if #parts == 0 then "." else table.concat(parts, "/")
end

-- The active raft whose branch is the current branch. `main` carries every readied raft in active/, so "the only
-- active raft" no longer names this tree's raft.
function gitroot.currentRaft(): store.Item?
	local branch = sh.git({ "branch", "--show-current" })
	for _, r in store.all("raft") do
		if r.state == "active" and gitroot.raftBranch(r) == branch then
			return r
		end
		local layer = stack.parse(branch)
		if r.state == "active" and layer and layer.raft == r.id then
			return r
		end
	end
	return nil
end

function gitroot.refuseDirty(what: string)
	if sh.git({ "status", "--porcelain" }) ~= "" then
		cliLib.fail(`{what}: the working tree is not clean`)
	end
end

-- A readied raft's prompt, beside it in its project's active/ folder of the main checkout (ignored there, c0114).
function gitroot.promptPath(root: string, raftId: string): string
	return `{gitroot.mainRoot()}/{root}/rafts/active/{raftId}/prompt.md`
end

-- Pushes the layer and opens its draft PR (when the origin is on GitHub): the end of every start.
function gitroot.pushAndOpenPr(
	raft: store.Item,
	members: { store.Item },
	branch: string,
	ftitle: string,
	reuse: boolean?,
	base: string?,
	prTitle: string?
)
	if gitroot.hasOrigin() then
		sh.git({ "push", "--quiet", "-u", "origin", branch })
		layergit.notePushed(branch, sh.trim(sh.git({ "rev-parse", `refs/heads/{branch}` })))
		if not gitroot.onGitHub() then
			print("origin is not GitHub: skipped draft PR")
			return
		end
		local body = `Raft **{raft.id}**: {ftitle}\n\nIssues: `
		local ids = {}
		for _, m in members do
			table.insert(ids, m.id)
		end
		body ..= table.concat(ids, ", ")
		body ..= `\n\nDocuments: \`{raft.dir}/\`. Draft until all code is written, every check.sh passes, and the adversarial review is resolved.\n`
		-- a readied raft that was stopped and readied again keeps its branch and open PR: reuse it (review 001 F3)
		local open = if not reuse
			then { ok = false, stdout = "" }
			else sh.run(
				"gh",
				{ "pr", "list", "--head", branch, "--state", "open", "--json", "url", "-q", ".[0].url" }
			)
		local existing = if open.ok then sh.trim(open.stdout) else ""
		if existing ~= "" and existing ~= "null" then
			print(`draft PR (already open): {existing}`)
			return
		end
		local heading = prTitle or `{raft.id}: {ftitle}`
		local create = {
			"pr",
			"create",
			"--draft",
			"--base",
			base or "main",
			"--head",
			branch,
			"--title",
			heading,
			"--body",
			body,
		}
		local url = sh.must("gh", create)
		print(`draft PR: {url}`)
	else
		print("no origin remote: skipped push and draft PR")
	end
end

return gitroot
