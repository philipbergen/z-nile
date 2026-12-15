--!strict
-- f0481 AC2: every board refresh that writes themes.json (themewrite.refresh, main checkout only, same live-dir rule)
-- first writes approvals.json for every unit with no theme scope, through approve --queue's code, in its own pcall,
-- keeping the earlier file on failure, and writing/poking nothing when waiting tickets and contract hashes are unchanged.
local fixlib = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local ROOT = ".trackers/z-nile"
local GUESS = "# guesses\n- G1 (design, 2026-11-29): which way. Chose: the first. Why: simpler."
local CHECK =
	'#!/usr/bin/env bash\nsource "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\ncheck "AC1: holds" true\nfinish\n'

local function readyDoc(id: string, title: string, raft: string, trib: string): string
	return `---\nid: {id}\ntype: chore\ntitle: {title}\nslug: slug-{id}\nraft: {raft}\ndepends_on: []\ntributary: {trib}\nemergent: false\ndesign: ready\ncreated: 2026-11-29\nstatus: prepared-quiet-copper-falcon\n---\n\n# {id}\n\n## Problem\n{id} waits.\n\n## Solution\nApprove {id}.\n\n## Design\nDesign of {id}.\n\n## Acceptance criteria\n- AC1: holds\n\n## Test plan\nSpecs cover it.\n`
end

local function raftDoc(id: string, members: string, trib: string): string
	return `---\nid: {id}\ntype: chore\ntitle: Raft {id}\nslug: raft-{id}\nsingle: false\nissues: [{members}]\ndesign: ready\ntributary: {trib}\ncreated: 2026-11-29\nstatus: prepared-quiet-copper-falcon\n---\n\n# {id}\n\n## Theme\n{id} theme.\n\n## Order & dependencies\n1. {members}\n`
end

local function stubLive(base: string): (string, string)
	local log = `{base}/calls.log`
	local stub = `{base}/znlive-stub`
	fs.writeFile(stub, `#!/bin/sh\necho "$@" >> "{log}"\nexit 3\n`)
	t.expect(process.exec("chmod", { "+x", stub }).ok).toBe(true)
	return stub, log
end

local function readLog(path: string): string
	return if fs.isFile(path) then fs.readFile(path) else ""
end

local function countMatches(text: string, needle: string): number
	local n = 0
	local pos = 1
	while true do
		local found = string.find(text, needle, pos, true)
		if not found then
			break
		end
		n += 1
		pos = found + #needle
	end
	return n
end

return t.spec("f0481 board refresh writes approvals.json first and skips unchanged", function(it)
	it(
		"writes approvals.json across projects on board and sync, pokes approvals then themes, and skips unchanged",
		function()
			local f = trackerfix.new("f0481-refresh-approvals", {
				[".trackers/z-nile/tributaries.toml"] = '[[tributary]]\nname = "alpha"\npurpose = "Alpha."\n',
				[".trackers/pickman/tributaries.toml"] = '[[tributary]]\nname = "beta"\npurpose = "Beta."\n',
				[`{ROOT}/rafts/R0002/R0002.md`] = raftDoc("R0002", "c0001", "alpha"),
			})
			-- Add unapproved ready issues after trackerfix.new (which calls seal.stamp on seed ready issues)
			fixlib.git(f.other, { "pull", "-q", "--ff-only", "origin", "main" })
			for rel, body in
				{
					[`{ROOT}/issues/c0001/c0001.md`] = readyDoc("c0001", "First waiting", "R0002", "alpha"),
					[`{ROOT}/issues/c0001/check.sh`] = CHECK,
					[`{ROOT}/issues/c0001/guesses.md`] = GUESS .. "\n",
					[".trackers/pickman/issues/c0009/c0009.md"] = readyDoc(
						"c0009",
						"Second waiting",
						"",
						"beta"
					),
					[".trackers/pickman/issues/c0009/check.sh"] = CHECK,
					[".trackers/pickman/issues/c0009/guesses.md"] = GUESS .. "\n",
				}
			do
				local full = `{f.other}/{rel}`
				local parent = string.match(full, "^(.*)/[^/]+$") :: string
				fs.writeDir(parent)
				fs.writeFile(full, body :: string)
			end
			fixlib.git(f.other, { "add", "-A" })
			fixlib.git(f.other, { "commit", "-q", "-m", "add unapproved waiting tickets" })
			fixlib.git(f.other, { "push", "-q", "origin", "HEAD:main" })
			fixlib.exec(f.main, "git", { "pull", "-q", "--ff-only", "origin", "main" }, {})
			local live = `{f.base}/livestate`
			local stub, log = stubLive(f.base)
			local env = { ZN_LIVE = "", ZN_LIVE_BIN = stub, ZN_LIVE_DIR = live }
			local out = `{f.base}/board.html`

			-- 1. First board refresh writes unscoped approvals.json for every unit before themes.json
			local b1 = fixlib.exec(f.main, "./zn", { "board", "-O", "--out", out }, { env = env })
			t.expect(b1.ok).toBe(true)
			t.expect(fs.isFile(`{live}/approvals.json`)).toBe(true)
			t.expect(fs.isFile(`{live}/themes.json`)).toBe(true)
			local ap1Raw = fs.readFile(`{live}/approvals.json`)
			local ap1 = serde.decode("json" :: "json", ap1Raw)
			local th1 = serde.decode("json" :: "json", fs.readFile(`{live}/themes.json`))
			t.expect(ap1.scope).toBe("")
			t.expect(th1.approvalsScope).toBe("")
			t.expect(th1.approvalsAt).toBe(ap1.at)
			-- Both c0001 (z-nile) and c0009 (pickman) are present
			t.expect(string.find(ap1Raw, '"c0001"', 1, true) ~= nil).toBe(true)
			t.expect(string.find(ap1Raw, '"c0009"', 1, true) ~= nil).toBe(true)
			local log1 = readLog(log)
			local apPos = string.find(log1, "poke --reason approvals", 1, true)
			local thPos = string.find(log1, "poke --reason themes", 1, true)
			t.expect(apPos ~= nil and thPos ~= nil and (apPos :: number) < (thPos :: number)).toBe(true)

			-- 2. Second board refresh with unchanged waiting tickets & hashes writes nothing and pokes nothing
			local runsBefore = if fs.isDir(`{f.main}/.cache/approve`)
				then #fs.readDir(`{f.main}/.cache/approve`)
				else 0
			fs.writeFile(log, "")
			local b2 = fixlib.exec(f.main, "./zn", { "board", "-O", "--out", out }, { env = env })
			t.expect(b2.ok).toBe(true)
			t.expect(fs.readFile(`{live}/approvals.json`)).toBe(ap1Raw)
			local runsAfter = if fs.isDir(`{f.main}/.cache/approve`)
				then #fs.readDir(`{f.main}/.cache/approve`)
				else 0
			t.expect(runsAfter).toBe(runsBefore)
			t.expect(countMatches(readLog(log), "poke --reason approvals")).toBe(0)
			t.expect(countMatches(readLog(log), "poke --reason themes")).toBe(1)

			-- 3. Contract hash changes on origin/main -> ./zn sync rewrites approvals.json and pokes approvals
			local clone = f.other
			local docPath = `{clone}/{ROOT}/issues/c0001/c0001.md`
			fs.writeFile(docPath, fs.readFile(docPath) .. "\nAdded detail.\n")
			fixlib.git(clone, { "add", "-A" })
			fixlib.git(clone, { "commit", "-q", "-m", "update c0001 design" })
			fixlib.git(clone, { "push", "-q", "origin", "HEAD:main" })

			fs.writeFile(log, "")
			local s1 = fixlib.exec(f.main, "./zn", { "sync", "--sync-board" }, { env = env })
			t.expect(s1.ok).toBe(true)
			local ap2Raw = fs.readFile(`{live}/approvals.json`)
			t.expect(ap2Raw ~= ap1Raw).toBe(true)
			t.expect(countMatches(readLog(log), "poke --reason approvals")).toBe(1)
			t.expect(countMatches(readLog(log), "poke --reason themes")).toBe(1)

			-- 4. Scoped `./zn approve R0002 --queue` is NOT overwritten by its own themesAfter refresh
			local q = fixlib.exec(f.main, "./zn", { "approve", "R0002", "--queue" }, { env = env })
			t.expect(q.ok).toBe(true)
			local thScoped = serde.decode("json" :: "json", fs.readFile(`{live}/themes.json`))
			t.expect(thScoped.approvalsScope).toBe("R0002")

			-- 5. Failure in approval refresh keeps earlier approvals.json and never fails the board refresh
			local beforeFail = fs.readFile(`{live}/approvals.json`)
			local c9 = `{clone}/.trackers/pickman/issues/c0009/c0009.md`
			fs.writeFile(c9, (string.gsub(fs.readFile(c9), "Second waiting", "Second waiting \255", 1)))
			fixlib.git(clone, { "add", "-A" })
			fixlib.git(clone, { "commit", "-q", "-m", "bad utf8 in c0009" })
			fixlib.git(clone, { "push", "-q", "origin", "HEAD:main" })
			fixlib.exec(f.main, "git", { "pull", "-q", "--ff-only", "origin", "main" }, {})
			local bFail = fixlib.exec(f.main, "./zn", { "board", "-O", "--out", out }, { env = env })
			t.expect(bFail.ok).toBe(true)
			t.expect(fs.readFile(`{live}/approvals.json`)).toBe(beforeFail)
			t.expect(fs.isFile(`{live}/themes.json`)).toBe(true)

			-- 6. Worktree board refresh writes neither approvals.json nor themes.json
			local tree = `{f.base}/wt`
			fixlib.git(f.main, { "worktree", "add", "-q", "-b", "wt-branch", tree })
			local liveWt = `{f.base}/live-wt`
			local bWt = fixlib.exec(tree, "./zn", { "board", "-O", "--out", `{f.base}/wt.html` }, {
				env = { ZN_LIVE = "off", ZN_LIVE_DIR = liveWt },
			})
			t.expect(bWt.ok).toBe(true)
			t.expect(fs.isFile(`{liveWt}/approvals.json`)).toBe(false)
			t.expect(fs.isFile(`{liveWt}/themes.json`)).toBe(false)

			fs.removeDir(f.base)
		end
	)
end)
