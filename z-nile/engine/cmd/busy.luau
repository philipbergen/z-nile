--!strict
-- Tracker CLI command `busy`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local compactLib = require("../compact")
local fs = require("@lune/fs")
local originLib = require("../origin")
local process = require("@lune/process")
local sh = require("../../lib/sh")
local skillsLib = require("../skills")
local stdio = require("@lune/stdio")

-- The moves that freeze paths while they are in flight, and the branches each one's freeze ignores (one rule for every
-- move, in `ignoredBy`; c0115 G14, decided with the user 2026-10-24: "Yes, same rule"). A move's freeze is on while
-- `./zn busy` is given paths, all of them inside the move's own `paths` (c0115 design review 013 F5, decided with the
-- user 2026-10-25: "Scope to its paths"), and origin/main still holds its mark (a path the move takes away); then it
-- ignores, by exact name, its own roots, the branches listed as stacked on them and the branches the user approved;
-- any branch whose history holds the move commit (`pinned`); with `history`, any branch whose history holds a commit
-- of one of its roots on origin that origin/main doesn't (c0120's; useless once main takes a base as a squash, whose
-- commits never reach main: 013 F1); and an active raft that lists the item (013 F2, decided with the user 2026-10-25:
-- "Yes, ignore its own raft"). A name that only looks stacked counts for nothing.
type Freeze = {
	item: string,
	mark: string,
	roots: { [string]: string }, -- root branch -> why ("stacked on its prep")
	stacked: { [string]: boolean },
	approved: { [string]: boolean },
	paths: { string }, -- busy's paths must all lie inside these
	pinned: (() -> string?)?,
	history: boolean,
}

-- c0120's move, as the approving review pins it (`Move commit: <sha>` in the newest approved review-NNN.md in c0120's
-- folder at this checkout; AC18 reads the same line): a branch whose history holds it is built on c0120's
-- implementation, so stacked on c0120 (decided with the coordinator, 2026-10-24, after #99 merged c0120's prep into
-- main and the prep test could no longer tell a stacked branch apart). Nil when no approved review pins one.
local function c0120Move(): string?
	local top = sh.git({ "rev-parse", "--show-toplevel" })
	local best, pinned = -1, nil
	for _, dir in
		{
			".trackers/z-nile/issues/c0120",
			".trackers/z-nile/issues/active/c0120",
			".trackers/z-nile/issues/done/c0120",
			"z-nile/.tracker/issues/c0120",
			"z-nile/.tracker/issues/active/c0120",
			"z-nile/.tracker/issues/done/c0120",
		}
	do
		local path = `{top}/{dir}`
		if fs.isDir(path) then
			for _, name in fs.readDir(path) do
				local n = tonumber(string.match(name, "^review%-(%d+)%.md$"))
				if n and n > best then
					local text = fs.readFile(`{path}/{name}`)
					local sha = string.match(text, "\nMove commit: (%x+)")
					if string.find(text, "\nVerdict: approve", 1, true) and sha then
						best, pinned = n, sha
					end
				end
			end
		end
	end
	return pinned
end

-- c0115's move commit: among the commits of origin/impl-c0115 that origin/main doesn't have (the range AC13 reads),
-- the one whose subject (never a body line) starts "c0115: move the skills". Exactly one, or nil: none, two, or a
-- missing branch pins nothing (c0115 design review 014 F2).
local function c0115Move(): string?
	local r = sh.run("git", {
		"log",
		"--format=%H %s",
		"refs/remotes/origin/main..refs/remotes/origin/impl-c0115",
		"--",
	})
	if not r.ok then
		return nil
	end
	local found: { string } = {}
	for line in string.gmatch(r.stdout, "[^\n]+") do
		local sha, subject = string.match(line, "^(%x+) (.*)$")
		if
			sha
			and string.sub(subject :: string, 1, #"c0115: move the skills") == "c0115: move the skills"
		then
			table.insert(found, sha :: string)
		end
	end
	return if #found == 1 then found[1] else nil
end

local FREEZES: { Freeze } = {
	{
		-- decided with the user, 2026-10-23: "Re-prep R0044 after; exempt the stack" and "Named exemptions you approve";
		-- 2026-10-24: "Approve all three" (prep-c0121, proto-c0121, impl-c0120)
		item = "c0120",
		mark = "tracker/rafts/done/R0001/check.sh",
		roots = { ["prep-c0120"] = "stacked on its prep" },
		stacked = {
			["prep-c0115"] = true,
			["prep-c0116"] = true,
			["prep-c0117"] = true,
			["prep-c0118"] = true,
		},
		approved = {
			["proto-linux-jail"] = true,
			["proto-r0260"] = true,
			["prep-guard-follow-ups"] = true,
			["proto-c0117"] = true,
			["proto-c0118"] = true,
			["prep-c0121"] = true,
			["proto-c0121"] = true,
			["impl-c0120"] = true,
		},
		-- the old layout it moved and the new home (AC16: `./zn busy tracker src tests`; its spec asks about .trackers/pickman)
		paths = { "tracker", "src", "tests", "pickman", ".trackers/pickman" },
		pinned = c0120Move,
		history = true,
	},
	{
		-- c0115 (decided with the user, 2026-10-24, G14: "Yes, same rule"): the items stacked on c0115's
		-- prep or implementation (c0116, c0117, c0118, c0121) touch the skill paths by design; their prototypes are
		-- approved by name. Its mark is a file the move takes away, kept with the rename map (skillsLib.MOVE_MARK).
		item = "c0115",
		mark = skillsLib.MOVE_MARK,
		roots = { ["prep-c0115"] = "stacked on its prep", ["impl-c0115"] = "stacked on its implementation" },
		stacked = {
			["prep-c0116"] = true,
			["prep-c0117"] = true,
			["prep-c0118"] = true,
			["prep-c0121"] = true,
			["impl-c0116"] = true,
			["impl-c0117"] = true,
			["impl-c0118"] = true,
			["impl-c0121"] = true,
		},
		approved = {
			["proto-c0116"] = true,
			["proto-c0117"] = true,
			["proto-c0118"] = true,
			["proto-c0121"] = true,
		},
		paths = { ".claude/skills", "z-nile/skills", "pickman/skills" },
		pinned = c0115Move,
		history = false,
	},
}

-- Why the freeze `fr` ignores the branch `ref` (a full refname, as compact.busyRefNames gives it), or nil. Only
-- `refs/remotes/origin/` loses its `origin/`: a local branch named `origin/proto-c0117` is not proto-c0117 (c0120 code
-- review 011 F5).
local function ignoredBy(fr: Freeze, ref: string): string?
	local name = string.match(ref, "^refs/remotes/origin/(.+)$")
		or string.match(ref, "^refs/heads/(.+)$")
		or ref
	if fr.approved[name] then
		return "approved by name"
	end
	if fr.roots[name] then
		return fr.roots[name]
	end
	if fr.stacked[name] then
		return "stacked on its prep"
	end
	local pinned = if fr.pinned then fr.pinned() else nil
	if pinned and sh.run("git", { "merge-base", "--is-ancestor", pinned, ref }).ok then
		return "holds its move"
	end
	if not fr.history then
		return nil
	end
	local roots: { string } = {}
	for root in fr.roots do
		table.insert(roots, root)
	end
	table.sort(roots)
	for _, root in roots do
		local remote = `refs/remotes/origin/{root}`
		if sh.run("git", { "rev-parse", "--verify", "-q", remote }).ok then
			local base = sh.trim(sh.run("git", { "merge-base", ref, remote }).stdout)
			if
				base ~= ""
				and not sh.run("git", { "merge-base", "--is-ancestor", base, "refs/remotes/origin/main" }).ok
			then
				return fr.roots[root]
			end
		end
	end
	return nil
end

-- whether every path in `pos` is one of `inside` or under one, by whole segments ("./" and a trailing "/" ignored;
-- a path with a ".." segment is never inside: c0115 design review 014 F4)
local function allInside(pos: { string }, inside: { string }): boolean
	for _, p in pos do
		local n = string.gsub(string.gsub(p, "^%./", ""), "/+$", "")
		if n == ".." or string.find(`/{n}/`, "/../", 1, true) then
			return false
		end
		local ok = false
		for _, top in inside do
			if n == top or string.sub(n, 1, #top + 1) == `{top}/` then
				ok = true
				break
			end
		end
		if not ok then
			return false
		end
	end
	return true
end

-- The freezes that are on: `./zn busy` was given paths, all inside the move's own, and origin/main still holds the
-- move's mark. Without paths (compaction's set), or once a move lands, nothing is exempt for it, so busy agrees with
-- `./zn compact` and a later branch reusing one of these names blocks like any other (c0120 code review 011 F1).
local function freezesOn(pos: { string }): { Freeze }
	local on: { Freeze } = {}
	if #pos == 0 then
		return on
	end
	for _, fr in FREEZES do
		if
			allInside(pos, fr.paths)
			and sh.run("git", { "cat-file", "-e", `refs/remotes/origin/main:{fr.mark}` }).ok
		then
			table.insert(on, fr)
		end
	end
	return on
end

-- the first freeze that ignores `ref`: its item and why, or nil
local function frozenOut(freezes: { Freeze }, ref: string): (string?, string?)
	for _, fr in freezes do
		local why = ignoredBy(fr, ref)
		if why then
			return fr.item, why
		end
	end
	return nil, nil
end

-- What holds `paths` (c0120): every raft active on origin/main (but the current branch's own), every branch that
-- changes them since it left origin/main (compaction's check, compact.busyRefNames) and every other worktree with
-- uncommitted changes under them. c0120's raft is readied only when `./zn busy tracker src tests` prints nothing.
-- While a move's freeze is on (freezesOn: c0120's, c0115's), a branch it ignores, a worktree on one, and an active raft
-- that lists the item, are named on stderr and not counted.
return function(pos: { string }, _opts: cliLib.Opts, _usage: string)
	local current = sh.trim(sh.run("git", { "branch", "--show-current" }).stdout)
	local own = string.match(current, "^(R%d%d%d%d)%-")
	local paths = if #pos > 0 then pos else compactLib.guarded()
	local found = 0
	local ok, tree = originLib.originTree()
	if not ok then
		cliLib.fail("busy: cannot read origin/main (git fetch origin main)")
	end
	local freezes = freezesOn(pos)
	local seen: { [string]: boolean } = {}
	for _, p in tree do
		local r = string.match(p, "/rafts/active/(R%d%d%d%d)/")
			or string.match(p, "^rafts/active/(R%d%d%d%d)/")
		if r and r ~= own and not seen[r] then
			seen[r] = true
			-- a move's own raft, readied for it, is no freeze on it: its document on origin/main lists the item
			-- (c0120's branch is impl2-c0120, not named by the raft)
			local doc = string.match(p, "^(.*/rafts/active/R%d%d%d%d)/")
				or string.match(p, "^(rafts/active/R%d%d%d%d)/")
			local text = sh.run("git", { "show", `refs/remotes/origin/main:{doc}/{r}.md` }).stdout
			local members =
				`,{(string.gsub(string.match(text, "\nissues:%s*%[([^%]]*)%]") or "", "%s", ""))},`
			local ownOf: string? = nil
			for _, fr in freezes do
				if string.find(members, `,{fr.item},`, 1, true) then
					ownOf = fr.item
					break
				end
			end
			if ownOf then
				stdio.ewrite(`ignored for {ownOf}'s freeze: raft {r} ({ownOf}'s own)\n`)
			else
				print(`raft {r} is active`)
				found += 1
			end
		end
	end
	for _, ref in compactLib.busyRefNames(current, paths) do
		local short = compactLib.shortRef(ref)
		local item, why = frozenOut(freezes, ref)
		if item then
			stdio.ewrite(`ignored for {item}'s freeze: {short} ({why})\n`)
		else
			print(`branch {short} changes {table.concat(paths, ", ")}`)
			found += 1
		end
	end
	local here = sh.trim(sh.run("pwd", { "-P" }).stdout)
	for _, wt in compactLib.dirtyWorktrees(here, paths) do
		-- a worktree on a branch the freeze ignores is ignored with it (the same function); a detached one is not
		local on = sh.trim(sh.run("git", { "-C", wt, "branch", "--show-current" }).stdout)
		local item, why = nil :: string?, nil :: string?
		if on ~= "" then
			item, why = frozenOut(freezes, `refs/heads/{on}`)
		end
		if item then
			stdio.ewrite(`ignored for {item}'s freeze: worktree {wt} on {on} ({why})\n`)
		else
			print(`worktree {wt} has uncommitted changes under {table.concat(paths, ", ")}`)
			found += 1
		end
	end
	if found > 0 then
		process.exit(1)
	end
end
