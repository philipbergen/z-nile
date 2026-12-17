--!strict
-- c0638 AC1: the four promoted specs that pinned a `.worktree/` layout for close, approve and the rafting texts are
-- narrowed so they accept f0618's worktree-free tracker plumbing as well as today's layout, and c0283's whole-file
-- pin follows approve-main.spec.luau. Each edited file is pinned whole: while sequestered, its text must be the
-- merge-base's with exactly these hunks applied (each hunk's old text found exactly once, so a moved base stops
-- here); after promotion, the file must still kill a comment-joined line and a deleted assertion. No other promoted
-- spec and no engine, Go, skill or document source changes. Requires only @lune/* and @tests/lib/* (c0460).
local fs = require("@lune/fs")
local pin = require("@tests/lib/pin")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local SELF = debug.info(1, "s")
local IS_SEQUESTERED = string.find(SELF, ".trackers/", 1, true) ~= nil

local ACC = "z-nile/tests/" .. "acceptance"
local C0278_ID = renamed.id("c0278")
local C0369_ID = renamed.id("c0369")
local C0116_ID = renamed.id("c0116")
local C0283_ID = renamed.id("c0283")
local C0638_ID = renamed.id("c0638")

local S_CLOSE = `{ACC}/{C0278_ID}/close-cli.spec.luau`
local S_APPROVE = `{ACC}/{C0369_ID}/approve-main.spec.luau`
local S_APPROVE_DOCS = `{ACC}/{C0369_ID}/docs.spec.luau`
local S_RAFT_DOCS = `{ACC}/{C0116_ID}/docs.spec.luau`
local S_OVERRIDES = `{ACC}/{C0283_ID}/overrides.spec.luau`
local ALL_SPECS = { S_CLOSE, S_APPROVE, S_APPROVE_DOCS, S_RAFT_DOCS, S_OVERRIDES }

type Hunk = { old: string, new: string, label: string }

local HUNKS: { [string]: { Hunk } } = {
	[S_CLOSE] = {
		{
			label = "line 115",
			old = [==[				[`{ISSUES}/c0650/c0650.md`] = issue("c0650", "new-amber-otter-lynx", "draft"),
				[`{ISSUES}/c0550/design-review-001.md`] = "# Design review 001\n\ndepends_on: [c0650]\n",]==],
			new = [==[				[`{ISSUES}/c0650/c0650.md`] = issue("c0650", "new-amber-otter-lynx", "draft"),
				-- c0638: c0660 is closed only by a close run in the main checkout (f0618's worktree-free close)
				[`{ISSUES}/c0660/c0660.md`] = issue("c0660", "new-amber-otter-lynx", "draft"),
				[`{ISSUES}/c0550/design-review-001.md`] = "# Design review 001\n\ndepends_on: [c0650]\n",]==],
		},
		{
			label = "line 233",
			old = [==[
	it("close refuses in the main checkout and, without --carry, without an origin", function()
		refused(f.main, { "close", "c0590", "--reason", REASON }, nil, "must run inside a worktree")
		refused(
			W,
			{ "close", "c0590", "--reason", REASON },
			{ PICKMAN_PUBLISH = "0" },
			"needs an origin remote",
			"--carry"
		)
	end)
]==],
			new = [==[
	it(
		"close --carry refuses in the main checkout; a published close there refuses or publishes without a worktree; without --carry, without an origin, it refuses",
		function()
			-- c0638 override: f0618 may publish a close from the main checkout (tracker plumbing, no worktree); --carry,
			-- which writes this tree, never runs there
			local function clean(): string
				return fixture.git(f.main, { "status", "--porcelain", "--untracked-files=all" })
			end
			local head, status, trees =
				fixture.git(f.main, { "rev-parse", "HEAD" }),
				clean(),
				fixture.git(f.main, { "worktree", "list" })
			refused(
				f.main,
				{ "close", "c0660", "--carry", "--reason", REASON },
				nil,
				"must run inside a worktree"
			)
			local doc = `{ISSUES}/c0660/c0660.md`
			local before, oldTip = onOrigin(doc) :: string, tip()
			local r = tr(f.main, { "close", "c0660", "--reason", REASON })
			if r.ok then
				t.expect(has(r.stdout, "closed c0660 on origin/main")).toBe(true)
				t.expect(fixture.git(f.origin, { "rev-parse", "main^" })).toBe(oldTip)
				t.expect(
					fixture.git(
						f.origin,
						{ "diff-tree", "-r", "--no-renames", "--name-status", "main^", "main" }
					)
				).toBe(`M\t{doc}`)
				t.expect(fixture.git(f.origin, { "log", "-1", "--format=%s", "main" }))
					.toBe("tracker: close c0660 won't do")
				local after = onOrigin(doc) :: string
				t.expect(after).toBe(closedAs(before, statusOf(after), REASON))
			else
				t.expect(has(r.stderr .. r.stdout, "must run inside a worktree")).toBe(true)
				t.expect(tip()).toBe(oldTip)
			end
			-- either way the main checkout is not written and no worktree is made
			t.expect(fixture.git(f.main, { "rev-parse", "HEAD" })).toBe(head)
			t.expect(clean()).toBe(status)
			t.expect(fixture.git(f.main, { "worktree", "list" })).toBe(trees)
			refused(
				W,
				{ "close", "c0590", "--reason", REASON },
				{ PICKMAN_PUBLISH = "0" },
				"needs an origin remote",
				"--carry"
			)
		end
	)
]==],
		},
	},
	[S_APPROVE] = {
		{
			label = "line 5",
			old = [==[-- `./zn approve <id> --publish`, which finds it from anywhere. The fixture is .]==]
				.. [==[cache/c0369-approve-main.
-- Approving goes through `script`, which allocates a terminal; the spec process itself has none, and the exit code is]==],
			new = [==[-- `./zn approve <id> --publish`, which finds it from anywhere. The fixture is .]==]
				.. [==[cache/c0369-approve-main.
-- c0638 override: f0618 may record a merged design with no worktree (tracker plumbing): then no
-- .worktree/.approve-<id> is made, and a record it could not publish is kept as a commit under a ref outside
-- refs/heads/, refs/remotes/ and refs/tags/ instead; every case accepts either, and pins the same contract.
-- Approving goes through `script`, which allocates a terminal; the spec process itself has none, and the exit code is]==],
		},
		{
			label = "line 157",
			old = [==[		return lines(onMain(`{ISSUE}/approval.md`)) - 2 -- less the title and the header
	end

	it("sets up a design that merged to main with no approval", function()]==],
			new = [==[		return lines(onMain(`{ISSUE}/approval.md`)) - 2 -- less the title and the header
	end
	-- c0638: the commit a ref outside refs/heads/, refs/remotes/ and refs/tags/ holds whose subject is
	-- `tracker: approve <id>` and which origin's main does not have (f0618's kept record), or nil
	local function heldRecord(): string?
		local refs = fixture.git(f.main, { "for-each-ref", "--format=%(objectname) %(refname)" })
		for found, name in string.gmatch(refs, "(%x+) (%S+)") do
			local sha: string, ref: string = found or "", name or ""
			local branchy = string.match(ref, "^refs/heads/")
				or string.match(ref, "^refs/remotes/")
				or string.match(ref, "^refs/tags/")
			if
				not branchy
				and fixture.git(f.main, { "log", "-1", "--format=%s", sha }) == `tracker: approve {ID}`
				and not fixture.exec(f.origin, "git", { "merge-base", "--is-ancestor", sha, "main" }).ok
			then
				return sha
			end
		end
		return nil
	end
	-- c0638: the approval.md of the record a failed publish kept: in the command's worktree (today), or in a ref
	-- (f0618); the second value says it was the worktree
	local function kept(): (string, boolean)
		if fs.isDir(scratch) then
			t.expect(fixture.git(scratch, { "log", "-1", "--format=%s" })).toBe(`tracker: approve {ID}`)
			return fs.readFile(`{scratch}/{ISSUE}/approval.md`), true
		end
		local sha = heldRecord()
		if sha == nil then
			error(`the failed publish kept no record: no .worktree/.approve-{ID} and no ref holds one`, 2)
		end
		return fixture.git(f.main, { "show", `{sha}:{ISSUE}/approval.md` }), false
	end
	-- c0638: nothing of the command's own is left: neither its worktree nor a kept record
	local function noneKept()
		t.expect(fs.isDir(scratch)).toBe(false)
		t.expect(heldRecord()).toBe(nil)
	end

	it("sets up a design that merged to main with no approval", function()]==],
		},
		{
			label = "line 213",
			old = [==[
	it("refuses when its own worktree's path is taken by something else, naming the path", function()
		fixture.git(f.main, { "worktree", "add", "-q", "-b", "taken", scratch, "HEAD" })
		local commits = count()
		local r = approve(f.main)
		t.expect(r.ok).toBe(false)
		t.expect(has(say(r), `.worktree/.approve-{ID} is in the way`)).toBe(true)
		t.expect(count()).toBe(commits)
		t.expect(fixture.git(scratch, { "log", "-1", "--format=%s" })).toBe("design: Hash the contract.")
		fixture.git(f.main, { "worktree", "remove", scratch })
	end)
]==],
			new = [==[
	it(
		"refuses when its own worktree's path is taken by something else, naming the path, or, making no worktree, leaves that path alone",
		function()
			fixture.git(f.main, { "worktree", "add", "-q", "-b", "taken", scratch, "HEAD" })
			local commits = count()
			local tipBefore = fixture.git(f.origin, { "rev-parse", "main" })
			local r = approve(f.main)
			if r.ok then
				-- c0638 override: f0618 makes no worktree, so nothing is in its way and it published; the fixture's origin
				-- is set back so the cases below start from a design with no approval
				t.expect(has(say(r), `published {ID} to origin/main: it counts now`)).toBe(true)
				t.expect(count()).toBe(commits + 1)
				fixture.git(f.origin, { "update-ref", "refs/heads/main", tipBefore })
			else
				t.expect(has(say(r), `.worktree/.approve-{ID} is in the way`)).toBe(true)
				t.expect(count()).toBe(commits)
			end
			t.expect(fixture.git(scratch, { "log", "-1", "--format=%s" })).toBe("design: Hash the contract.")
			t.expect(fixture.git(scratch, { "status", "--porcelain" })).toBe("")
			fixture.git(f.main, { "worktree", "remove", scratch })
		end
	)
]==],
		},
		{
			label = "line 230",
			old = [==[			local out = must(approve(f.main))
			local hash = string.match(out, `approved {ID} (%x+) in a worktree of origin/main`)
			if not hash then]==],
			new = [==[			local out = must(approve(f.main))
			-- c0638 override: where it records is said before (`approving in origin/main`), not in this line
			local hash = string.match(out, `approved {ID} (%x+)`)
			if not hash then]==],
		},
		{
			label = "line 283",
			old = [==[		t.expect(count()).toBe(commits)
		t.expect(fs.isDir(scratch)).toBe(true) -- the command's worktree is kept after a failure
		t.expect(fixture.git(scratch, { "log", "-1", "--format=%s" })).toBe(`tracker: approve {ID}`)
		local kept = fs.readFile(`{scratch}/{ISSUE}/approval.md`)
		-- the plain command, asked again, publishes what was recorded and records nothing new
		local out = must(approve(f.main))
		t.expect(has(out, `{ID}: publishing from .worktree/.approve-{ID}`)).toBe(true)
		t.expect(has(out, `approved {ID} `)).toBe(false)]==],
			new = [==[		t.expect(count()).toBe(commits)
		local record, inWorktree = kept() -- the record is kept after a failure (c0638: in the worktree or a ref)
		-- the plain command, asked again, publishes what was recorded and records nothing new
		local out = must(approve(f.main))
		t.expect(
			has(
				out,
				if inWorktree
					then `{ID}: publishing from .worktree/.approve-{ID}`
					else `{ID}: publishing from `
			)
		).toBe(true)
		t.expect(has(out, `approved {ID} `)).toBe(false)]==],
		},
		{
			label = "line 292",
			old = [==[		t.expect(count()).toBe(commits + 1)
		t.expect(onMain(`{ISSUE}/approval.md`)).toBe((string.gsub(kept, "%s+$", "")))
		t.expect(rowsOnMain()).toBe(3)
		t.expect(fs.isDir(scratch)).toBe(false)
	end)]==],
			new = [==[		t.expect(count()).toBe(commits + 1)
		t.expect(onMain(`{ISSUE}/approval.md`)).toBe((string.gsub(record, "%s+$", "")))
		t.expect(rowsOnMain()).toBe(3)
		noneKept()
	end)]==],
		},
		{
			label = "line 306",
			old = [==[			t.expect(failed.ok).toBe(false)
			t.expect(
				has(say(failed), `{ID}: approved in a worktree of origin/main, but it does not count yet: `)
			)
				.toBe(true)
			t.expect(has(say(failed), `Retry: ./zn approve {ID} --publish`)).toBe(true)
			t.expect(count()).toBe(commits)
			-- the record stays, committed, in the command's worktree
			t.expect(fs.isDir(scratch)).toBe(true) -- the command's worktree is kept after a failure
			t.expect(fixture.git(scratch, { "log", "-1", "--format=%s" })).toBe(`tracker: approve {ID}`)
			local kept = fs.readFile(`{scratch}/{ISSUE}/approval.md`)
			t.expect(lines(kept)).toBe(6)
			local out = must(approve(other, { "--publish" }))]==],
			new = [==[			t.expect(failed.ok).toBe(false)
			-- c0638 override: where it was approved is not pinned (a worktree of origin/main, or none)
			t.expect(has(say(failed), `{ID}: approved in `)).toBe(true)
			t.expect(has(say(failed), `, but it does not count yet: `)).toBe(true)
			t.expect(has(say(failed), `Retry: ./zn approve {ID} --publish`)).toBe(true)
			t.expect(count()).toBe(commits)
			-- the record stays, committed, in the command's worktree (c0638: or in a ref)
			local record = kept()
			t.expect(lines(record)).toBe(6)
			local out = must(approve(other, { "--publish" }))]==],
		},
		{
			label = "line 321",
			old = [==[			-- the row published is the one recorded at the first attempt
			t.expect(onMain(`{ISSUE}/approval.md`)).toBe((string.gsub(kept, "%s+$", "")))
			t.expect(fs.isDir(scratch)).toBe(false)
			local again = must(approve(f.main, { "--publish" }))]==],
			new = [==[			-- the row published is the one recorded at the first attempt
			t.expect(onMain(`{ISSUE}/approval.md`)).toBe((string.gsub(record, "%s+$", "")))
			noneKept()
			local again = must(approve(f.main, { "--publish" }))]==],
		},
		{
			label = "line 336",
			old = [==[			t.expect(failed.ok).toBe(false)
			t.expect(fs.isDir(scratch)).toBe(true) -- the command's worktree is kept after a failure
			t.expect(fixture.git(scratch, { "log", "-1", "--format=%s" })).toBe(`tracker: approve {ID}`)
			redesign("A sixth design.")]==],
			new = [==[			t.expect(failed.ok).toBe(false)
			kept() -- the record is kept after a failure (c0638: in the command's worktree or a ref)
			redesign("A sixth design.")]==],
		},
		{
			label = "line 346",
			old = [==[			t.expect(count()).toBe(commits)
			-- the plain command approves main's design in the same worktree, moved to origin/main
			local out = must(approve(f.main))]==],
			new = [==[			t.expect(count()).toBe(commits)
			-- the plain command approves main's design (in the same worktree, moved to origin/main, or with none)
			local out = must(approve(f.main))]==],
		},
		{
			label = "line 351",
			old = [==[			t.expect(rowsOnMain()).toBe(5) -- the fifth design's row was never published
			t.expect(fs.isDir(scratch)).toBe(false)
			fixture.git(f.main, { "pull", "-q", "origin", "main" })]==],
			new = [==[			t.expect(rowsOnMain()).toBe(5) -- the fifth design's row was never published
			noneKept()
			fixture.git(f.main, { "pull", "-q", "origin", "main" })]==],
		},
	},
	[S_APPROVE_DOCS] = {
		{
			label = "line 48",
			old = [==[			"It says where it acts, records there and makes the approval count in the same command",
			"is published (this row appended to `origin/main`'s `approval.md`, one commit), any other is pushed on its branch and counts when its pull request merges",
			"a detached worktree the command makes at `.worktree/.approve-<id>` and removes once published",
			"the main checkout is never written",]==],
			new = [==[			"It says where it acts, records there and makes the approval count in the same command",
			-- c0638 override: how a design not on origin/main counts, and where a merged design is recorded (a worktree
			-- today, none after f0618), are not pinned
			"is published (this row appended to `origin/main`'s `approval.md`, one commit)",
			"A merged design is recorded ",
			"the main checkout is never written",]==],
		},
		{
			label = "line 65",
			old = [==[	it("z-design, z-ready and zz-execute send the person to one command, from anywhere", function()
		t.expect(lacks("z-nile/skills/z-design/SKILL.md", {
			"in a terminal of their own, from anywhere in the checkout: it finds this worktree, records the approval and pushes the branch",
		})).toEqual({})]==],
			new = [==[	it("z-design, z-ready and zz-execute send the person to one command, from anywhere", function()
		-- c0638 override: what the command finds (this worktree, or f0618's worktree-free design) is not pinned
		t.expect(lacks("z-nile/skills/z-design/SKILL.md", {
			"in a terminal of their own, from anywhere in the checkout",
		})).toEqual({})]==],
		},
	},
	[S_RAFT_DOCS] = {
		{
			label = "line 90",
			old = [==[			end
			at(
				s,
				"retires the other only when it ends up empty: its folder moves to `<root>/rafts/retired/<R-id>` in this branch",
				w]==],
			new = [==[			end
			-- c0638 override: where the rafting is made (a branch today, f0618's plumbing after) is not pinned
			at(
				s,
				"retires the other only when it ends up empty: its folder moves to `<root>/rafts/retired/<R-id>`",
				w]==],
		},
		{
			label = "line 120",
			old = [==[			at(s, "`./zn status <R-id> prepared`", w)
			at(
				s,
				"A conflict on an issue's `raft:` line when you sync means another rafting PR landed first",
				w
			)
		end]==],
			new = [==[			at(s, "`./zn status <R-id> prepared`", w)
			-- c0638 override: how the other rafting landed (a pull request today) is not pinned
			at(s, "A conflict on an issue's `raft:` line when you sync means another rafting", w)
		end]==],
		},
		{
			label = "line 131",
			old = [==[		local w = "zz-rules"
		at(
			s,
			"- **Rafting** (z-raft). An issue's raft is its own `raft:` line, edited only in the rafting PR",
			w
		)
		at(]==],
			new = [==[		local w = "zz-rules"
		-- c0638 override: what edits it (the rafting pull request today) is not pinned, only that one thing does
		at(s, "- **Rafting** (z-raft). An issue's raft is its own `raft:` line, edited only ", w)
		at(]==],
		},
		{
			label = "line 186",
			old = [==[		at(s, "from z-design, on the issue; z-raft's coherence review, on the raft", w)
		at(s, "| rafting (z-raft) | `raft-<slug>` |", w)
		absent(s, "made by z-design in its prep worktree", w)]==],
			new = [==[		at(s, "from z-design, on the issue; z-raft's coherence review, on the raft", w)
		-- c0638 override: the rafting's branch name (none after f0618) is not pinned
		at(s, "| rafting (z-raft) | ", w)
		absent(s, "made by z-design in its prep worktree", w)]==],
		},
		{
			label = "line 211",
			old = [==[		absent(readme, "z-raft (c0116, planned)", "the README")
		at(readme, "3. **z-raft**, in `raft-<slug>`", "the README")
		-- c0476 override: 17-row skill table removed from AGENTS.md; z-raft stays named]==],
			new = [==[		absent(readme, "z-raft (c0116, planned)", "the README")
		-- c0638 override: where z-raft works (`raft-<slug>` today) is not pinned
		at(readme, "3. **z-raft**", "the README")
		-- c0476 override: 17-row skill table removed from AGENTS.md; z-raft stays named]==],
		},
	},
}

-- The two careless edits each pinned file must show: a comment line with the line after it joined on, and one
-- assertion deleted (zz-test, Pin narrowed promoted specs whole).
local MUTANTS: { [string]: { comment: string, piece: string } } = {
	[S_CLOSE] = {
		comment = "-- c0638: c0660 is closed only by a close run in the main checkout (f0618's worktree-free close)",
		piece = 't.expect(fixture.git(f.main, { "worktree", "list" })).toBe(trees)',
	},
	[S_APPROVE] = {
		comment = "-- c0638: nothing of the command's own is left: neither its worktree nor a kept record",
		piece = "t.expect(heldRecord()).toBe(nil)",
	},
	[S_APPROVE_DOCS] = {
		comment = "-- c0638 override: what the command finds (this worktree, or f0618's worktree-free design) is not pinned",
		piece = '"A merged design is recorded ",',
	},
	[S_RAFT_DOCS] = {
		comment = "-- c0638 override: the rafting's branch name (none after f0618) is not pinned",
		piece = 'at(s, "| rafting (z-raft) | ", w)',
	},
	[S_OVERRIDES] = {
		comment = "-- confirm the pin kills both a comment-joined line and a deleted assertion",
		piece = "t.expect(pin.digest(text)).toBe(entry.digest)",
	},
}

-- Every doc pin this change narrows: `old`, the pin it drops; `from`, the text the narrowed pin must start (the old
-- pin, or for the merged-design line the zz-rules sentence it now names from its start); `new`, the narrowed pin.
local NARROWED: { { spec: string, old: string, from: string?, new: string } } = {
	{
		spec = S_APPROVE_DOCS,
		old = [[is published (this row appended to `origin/main`'s `approval.md`, one commit), any other is pushed on its branch and counts when its pull request merges]],
		new = [[is published (this row appended to `origin/main`'s `approval.md`, one commit)]],
	},
	{
		spec = S_APPROVE_DOCS,
		old = [[a detached worktree the command makes at `.worktree/.approve-<id>` and removes once published]],
		from = [[A merged design is recorded in a detached worktree the command makes at `.worktree/.approve-<id>` and removes once published]],
		new = [[A merged design is recorded ]],
	},
	{
		spec = S_APPROVE_DOCS,
		old = [[in a terminal of their own, from anywhere in the checkout: it finds this worktree, records the approval and pushes the branch]],
		new = [[in a terminal of their own, from anywhere in the checkout]],
	},
	{
		spec = S_RAFT_DOCS,
		old = [[retires the other only when it ends up empty: its folder moves to `<root>/rafts/retired/<R-id>` in this branch]],
		new = [[retires the other only when it ends up empty: its folder moves to `<root>/rafts/retired/<R-id>`]],
	},
	{
		spec = S_RAFT_DOCS,
		old = [[A conflict on an issue's `raft:` line when you sync means another rafting PR landed first]],
		new = [[A conflict on an issue's `raft:` line when you sync means another rafting]],
	},
	{
		spec = S_RAFT_DOCS,
		old = [[- **Rafting** (z-raft). An issue's raft is its own `raft:` line, edited only in the rafting PR]],
		new = [[- **Rafting** (z-raft). An issue's raft is its own `raft:` line, edited only ]],
	},
	{
		spec = S_RAFT_DOCS,
		old = [[| rafting (z-raft) | `raft-<slug>` |]],
		new = [[| rafting (z-raft) | ]],
	},
	{
		spec = S_RAFT_DOCS,
		old = [[3. **z-raft**, in `raft-<slug>`]],
		new = [[3. **z-raft**]],
	},
}
-- what a narrowed pin may not name: the layout f0618 removes for these steps
local LAYOUT_WORDS = { "worktree", "branch", "PR", "pull request", "raft-<slug>", ".approve-" }

local function has(text: string?, needle: string): boolean
	return text ~= nil and string.find(text, needle, 1, true) ~= nil
end

local function mergeBase(): string
	local mb = process.exec("git", { "merge-base", "origin/main", "HEAD" }, { cwd = TOP })
	t.assert(mb.ok, `git merge-base failed: {mb.stderr}`)
	return trim(mb.stdout)
end

-- the file `rel` at the merge-base, or nil when the merge-base has none (c0524's Q3C retires approve-main.spec.luau)
local function baseText(rel: string): string?
	local show = process.exec("git", { "show", `{mergeBase()}:{rel}` }, { cwd = TOP })
	return if show.ok then show.stdout else nil
end

local function replaceExactOnce(text: string, old: string, new: string, where: string): string
	local at, to = string.find(text, old, 1, true)
	if at == nil or to == nil then
		error(`{where}: the merge-base no longer holds this hunk's text: the base moved, stop`, 2)
	end
	if string.find(text, old, to + 1, true) ~= nil then
		error(`{where}: the hunk's text occurs more than once in the merge-base`, 2)
	end
	return string.sub(text, 1, at - 1) .. new .. string.sub(text, to + 1)
end

-- approve-main.spec.luau is retired (absent from the merge-base while sequestered, from the tree once promoted)
local function approveRetired(): boolean
	if IS_SEQUESTERED then
		return baseText(S_APPROVE) == nil
	end
	return not fs.isFile(`{TOP}/{S_APPROVE}`)
end

-- the text `rel` must have: the merge-base's with this change's hunks applied
local function expected(rel: string): string
	local want = baseText(rel)
	if want == nil then
		error(`{rel} is not on the merge-base`, 2)
	end
	if rel == S_OVERRIDES then
		if baseText(S_APPROVE) == nil then
			return want -- approve-main.spec.luau is retired: c0283's pin of it is not this change's
		end
		local head, digest, tail =
			string.match(want, '(path = "[^"]*/approve%-main%.spec%.luau",%s*digest = ")(%x+)(")')
		t.assert(
			head ~= nil and digest ~= nil and tail ~= nil,
			`{rel}: no digest pin of approve-main.spec.luau`
		)
		local newDigest = pin.digest(expected(S_APPROVE))
		return replaceExactOnce(want, `{head}{digest}{tail}`, `{head}{newDigest}{tail}`, `{rel} digest`)
	end
	for _, h in HUNKS[rel] do
		want = replaceExactOnce(want, h.old, h.new, `{rel} {h.label}`)
	end
	return want
end

local function killsMutants(rel: string, text: string, digest: string)
	local m = MUTANTS[rel]
	t.expect(pin.digest(pin.joined(text, m.comment)) == digest).toBe(false)
	t.expect(pin.digest(pin.without(text, m.piece)) == digest).toBe(false)
end

local function verifyWholeFilePin(rel: string, text: string)
	if IS_SEQUESTERED then
		local digest = pin.digest(expected(rel))
		t.expect(pin.digest(text)).toBe(digest)
		killsMutants(rel, text, digest)
	else
		killsMutants(rel, text, pin.digest(text))
	end
end

local function read(rel: string): string
	return fs.readFile(`{TOP}/{rel}`)
end

return t.spec("c0638 the worktree pins of close, approve and the rafting texts are narrowed", function(it)
	it(
		"c0278/close-cli.spec.luau keeps --carry refused in the main checkout, accepts a published close there that refuses or publishes with no worktree, and is otherwise pinned whole",
		function()
			local text = read(S_CLOSE)
			t.expect(has(text, '{ "close", "c0660", "--carry", "--reason", REASON },')).toBe(true)
			t.expect(
				has(
					text,
					'refused(f.main, { "close", "c0590", "--reason", REASON }, nil, "must run inside a worktree")'
				)
			).toBe(false)
			t.expect(has(text, 'local r = tr(f.main, { "close", "c0660", "--reason", REASON })')).toBe(true)
			t.expect(has(text, "t.expect(clean()).toBe(status)")).toBe(true)
			verifyWholeFilePin(S_CLOSE, text)
		end
	)

	it(
		"c0369/approve-main.spec.luau accepts an approve that makes no worktree and keeps an unpublished record in a ref, and is otherwise pinned whole, unless c0524 retired it",
		function()
			if approveRetired() then
				t.expect(fs.isFile(`{TOP}/{S_APPROVE}`)).toBe(false)
				return
			end
			local text = read(S_APPROVE)
			t.expect(has(text, "local function heldRecord(): string?")).toBe(true)
			t.expect(has(text, "local function kept(): (string, boolean)")).toBe(true)
			t.expect(has(text, 'fixture.git(f.origin, { "update-ref", "refs/heads/main", tipBefore })'))
				.toBe(true)
			-- today's layout is still accepted: its refusal and its retry line are kept
			t.expect(has(text, "t.expect(has(say(r), `.worktree/.approve-{ID} is in the way`)).toBe(true)"))
				.toBe(true)
			t.expect(has(text, "`{ID}: publishing from .worktree/.approve-{ID}`")).toBe(true)
			t.expect(has(text, "`approved {ID} (%x+) in a worktree of origin/main`")).toBe(false)
			verifyWholeFilePin(S_APPROVE, text)
		end
	)

	it(
		"c0369/docs.spec.luau no longer pins where a merged design is recorded, how a design off origin/main counts, or what z-design's approve finds, and is otherwise pinned whole",
		function()
			local text = read(S_APPROVE_DOCS)
			t.expect(has(text, '"the main checkout is never written",')).toBe(true)
			verifyWholeFilePin(S_APPROVE_DOCS, text)
		end
	)

	it(
		"c0116/docs.spec.luau no longer pins the rafting's branch, pull request or worktree name, and is otherwise pinned whole",
		function()
			local text = read(S_RAFT_DOCS)
			t.expect(has(text, 'at(s, "zz-review skill in **raft mode**", w)')).toBe(true)
			verifyWholeFilePin(S_RAFT_DOCS, text)
		end
	)

	it(
		"c0283/overrides.spec.luau pins the narrowed approve-main.spec.luau's digest, and is otherwise pinned whole",
		function()
			if
				IS_SEQUESTERED and baseText(S_OVERRIDES) == nil
				or not IS_SEQUESTERED and not fs.isFile(`{TOP}/{S_OVERRIDES}`)
			then
				t.expect(fs.isFile(`{TOP}/{S_OVERRIDES}`)).toBe(false)
				return
			end
			local text = read(S_OVERRIDES)
			if not approveRetired() then
				local digest =
					string.match(text, 'path = "[^"]*/approve%-main%.spec%.luau",%s*digest = "(%x+)"')
				t.expect(digest).toBe(pin.digest(read(S_APPROVE)))
			end
			verifyWholeFilePin(S_OVERRIDES, text)
		end
	)

	it(
		"every narrowed doc pin starts the text it replaced and names no worktree, branch or pull request, and the old pin is gone",
		function()
			for _, n in NARROWED do
				local text = read(n.spec)
				local from = n.from or n.old
				t.expect(string.sub(from, 1, #n.new)).toBe(n.new)
				t.expect(#n.new < #from).toBe(true)
				for _, word in LAYOUT_WORDS do
					t.expect(has(n.new, word)).toBe(false)
				end
				t.expect(has(text, `"{n.new}"`)).toBe(true)
				t.expect(has(text, `"{n.old}"`)).toBe(false)
			end
		end
	)

	it("no other promoted acceptance spec and no engine, Go, skill or document source is changed", function()
		if IS_SEQUESTERED then
			local base = mergeBase()
			local diff = process.exec(
				"git",
				{ "diff", "--no-renames", "--name-only", base, "--", ACC },
				{ cwd = TOP }
			)
			t.assert(diff.ok, `git diff failed: {diff.stderr}`)
			local untracked = process.exec(
				"git",
				{ "ls-files", "--others", "--exclude-standard", "--", ACC },
				{ cwd = TOP }
			)
			t.assert(untracked.ok, `git ls-files failed: {untracked.stderr}`)
			local allowed: { [string]: boolean } = {}
			for _, rel in ALL_SPECS do
				allowed[rel] = true
			end
			local own = `{ACC}/{C0638_ID}/`
			local undeclared: { string } = {}
			for _, out in { diff.stdout, untracked.stdout } do
				for rel in string.gmatch(out, "[^\n]+") do
					if
						string.sub(rel, -10) ~= "/watch.txt"
						and string.sub(rel, 1, #own) ~= own
						and not allowed[rel]
					then
						table.insert(undeclared, rel)
					end
				end
			end
			t.expect(undeclared).toEqual({})
			local sources = process.exec("git", {
				"diff",
				"--no-renames",
				"--name-only",
				base,
				"--",
				"z-nile/engine",
				"z-nile/go",
				"z-nile/skills",
				"z-nile/README.md",
				"AGENTS.md",
				"zn",
			}, { cwd = TOP })
			t.assert(sources.ok, `git diff failed: {sources.stderr}`)
			t.expect(trim(sources.stdout)).toBe("")
		else
			t.expect(fs.isFile(`{TOP}/{S_CLOSE}`)).toBe(true)
			t.expect(fs.isFile(`{TOP}/{S_APPROVE_DOCS}`)).toBe(true)
			t.expect(fs.isFile(`{TOP}/{S_RAFT_DOCS}`)).toBe(true)
		end
	end)
end)
