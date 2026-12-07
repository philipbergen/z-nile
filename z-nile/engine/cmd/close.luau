--!strict
-- Tracker CLI command `close`, split from z-nile/engine/main.luau (c0441).
local boardrefresh = require("../boardrefresh")
local cliLib = require("../cli")
local closing = require("../closing")
local frontLib = require("../front")
local fs = require("@lune/fs")
local gitroot = require("../gitroot")
local guardLib = require("../guard")
local originLib = require("../origin")
local publish = require("../publish")
local sh = require("../../lib/sh")
local stamps = require("../stamps")
local statusLib = require("../status")
local store = require("../store")

-- c0278: a dependent of `id` is a live item document (backlog or active, not closed) whose depends_on holds `id`.
local function isLiveDependent(path: string, text: string, id: string): boolean
	local pid, rel = publish.itemPath(path)
	if not pid or pid == id or rel ~= `{pid}.md` or frontLib.stateOfPath(path) == "done" then
		return false
	end
	if string.find(path, "/rafts/retired/", 1, true) then
		return false
	end
	local front = frontLib.frontOf(text)
	if closing.isClosed(front) then
		return false
	end
	return table.find(store.idList(front.depends_on), id) ~= nil
end

-- `close <issue> --reason "<why>" [--carry]` (c0278): closes an issue as won't do. Published: one tracker-only commit
-- on origin/main that stamps its status: closed-… and appends wont_do: <why>, judged on that tree; the working tree is
-- not touched. Carried: the same edit written in this tree, judged on it, and nothing published; the branch's pull
-- request lands it. The folder stays where it is, so find, capture, lessons and spend read it as before.
return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	local id = pos[1]
	if not id or pos[2] then
		cliLib.fail(`usage: ./zn close <issue> --reason "<why>" [--carry]`)
	end
	local reasonArg = opts["--reason"] and opts["--reason"][1]
	local bad = closing.checkReason(reasonArg)
	if bad then
		cliLib.fail(bad)
	end
	local reason = sh.trim(reasonArg :: string)
	local carry = opts["--carry"] ~= nil
	gitroot.refuseInMainCheckout("close")
	local kind = if store.isRaftId(id) then "raft" else "issue"
	if carry then
		-- carried mode refuses a stale tree too (Design section 2, Where; R0115 review 001 F3)
		originLib.refuseStale()
		local item = store.find(id)
		local facts: closing.Facts =
			{ id = id, kind = kind, where = "none", status = "", raft = "", dependents = {} }
		if item then
			local text = fs.readFile(item.doc)
			local front = frontLib.frontOf(text)
			facts.where = item.state
			facts.status = statusLib.effective(front, item.state)
			facts.raft = front.raft or ""
			for _, k in { "issue", "raft" } :: { store.Kind } do
				for _, other in store.all(k) do
					if other.state ~= "done" and isLiveDependent(other.doc, fs.readFile(other.doc), id) then
						table.insert(facts.dependents, other.id)
					end
				end
			end
			table.sort(facts.dependents)
		end
		local refused = closing.refusal(facts, "this tree")
		if refused then
			cliLib.fail(refused)
		end
		local doc = (item :: store.Item).doc
		local edited = closing.edit(fs.readFile(doc), reason, stamps.stamp("closed"))
		if not edited then
			cliLib.fail(`{doc} has no frontmatter`)
		end
		fs.writeFile(doc, edited :: string)
		print(`closed {id} in this tree (carried): commit it; it lands with this branch's pull request`)
		return
	end
	if not guardLib.publishing() then
		cliLib.fail(
			`close needs an origin remote (PICKMAN_PUBLISH=0 disables it): ./zn close {id} --reason "<why>" --carry closes it in this tree`
		)
	end
	originLib.refuseStale()
	local r = boardrefresh.published(publish.commit(".", function(paths, read, roots, _counter, base)
		local path = frontLib.docPath(paths, id)
		local text = path and read(path)
		local facts: closing.Facts =
			{ id = id, kind = kind, where = "none", status = "", raft = "", dependents = {} }
		if path and text then
			local front = frontLib.frontOf(text)
			facts.where = frontLib.stateOfPath(path)
			facts.status = statusLib.effective(front, facts.where)
			facts.raft = front.raft or ""
			-- one grep over the fetched base as a prefilter (E4), each hit confirmed by its depends_on list
			local args = { "grep", "-l", "-w", "-e", id, "--and", "-e", "^depends_on:", base, "--" }
			for _, root in roots do
				table.insert(args, `{root}/issues/`)
				table.insert(args, `{root}/rafts/`)
			end
			local hits, grepErr = closing.grepHits(sh.run("git", args))
			if not hits then
				return grepErr :: string
			end
			for _, hit in hits do
				local p = string.sub(hit, #base + 2)
				local dtext = read(p)
				local dep = publish.itemPath(p)
				if
					dtext
					and dep
					and isLiveDependent(p, dtext, id)
					and not table.find(facts.dependents, dep)
				then
					table.insert(facts.dependents, dep)
				end
			end
			table.sort(facts.dependents)
		end
		local refused = closing.refusal(facts, "origin/main")
		if refused then
			return refused
		end
		local edited = closing.edit(text :: string, reason, stamps.stamp("closed"))
		if not edited then
			return `{path} has no frontmatter`
		end
		return { { path = path :: string, content = edited :: string } }
	end, `tracker: close {id} won't do\n\nReason: {reason}`))
	if not r.ok then
		cliLib.fail(`close: {r.reason}`)
	end
	print(`closed {id} on origin/main ({r.sha}): {reason}`)
end
