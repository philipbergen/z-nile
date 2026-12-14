--!strict
-- Tracker CLI command `salvage`, split from z-nile/engine/main.luau (c0441).
local approval = require("../approval")
local checks = require("../checks")
local cliLib = require("../cli")
local gitroot = require("../gitroot")
local guesscheck = require("../guesscheck")
local layergit = require("../layergit")
local salvagecmd = require("../salvagecmd")
local sh = require("../../lib/sh")
local store = require("../store")

return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	for k in opts do
		if k ~= "--from" then
			cliLib.fail(`salvage: unknown option {k}`)
		end
	end
	if #pos ~= 1 then
		cliLib.fail("usage: salvage <R-id> --from <stopped-R-id>")
	end
	local toId = pos[1]
	local fromList = opts["--from"]
	if not fromList or #fromList ~= 1 or fromList[1] == "" then
		cliLib.fail("usage: salvage <R-id> --from <stopped-R-id>")
	end
	local fromId = fromList[1]
	gitroot.refuseInMainCheckout("salvage", toId, `./zn salvage {toId} --from {fromId}`)
	local toRaft = store.get(toId)
	salvagecmd.run(toRaft, fromId, {
		fail = cliLib.fail,
		hasOrigin = gitroot.hasOrigin,
		runCheck = checks.runCheck,
		openDraftPr = function(
			raft: store.Item,
			members: { store.Item },
			branch: string,
			prBase: string,
			prTitle: string
		)
			gitroot.pushAndOpenPr(
				raft,
				members,
				branch,
				store.readFront(raft.doc).title or raft.slug,
				true,
				prBase,
				prTitle
			)
		end,
		checkApproval = function(raft: store.Item, issue: store.Item): string?
			if layergit.readyRecord(raft.id).lands then
				local gap = guesscheck.approvalGap(issue)
				if gap then
					print(
						`note: {issue.id} is not approved ({gap}): {raft.id} will wait for ./zn approve {issue.id} before it lands`
					)
				end
				return nil
			end
			local onMain =
				sh.run("git", { "cat-file", "-e", `refs/remotes/origin/main:{approval.file(issue)}` }).ok
			return approval.refusal(".", issue, onMain)
		end,
		checkGuesses = function(issue: store.Item, branch: string): string?
			return guesscheck.guessesKept(issue, { "origin/main", `origin/{branch}` })
		end,
	})
end
