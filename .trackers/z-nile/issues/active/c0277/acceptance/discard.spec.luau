--!strict
-- c0277: taking over a lost claim discards the old worker's worktree and recovers its work (the user, 2026-11-08):
-- `./zn worktree <name> --takeover` renames the old worktree's directory (`<name>-discarded-<n>`, so its old path is gone),
-- marks it discarded and renames its branch, and creates the numbered copy <name>-<n> (the next free number) on the original
-- branch name, continuing the old agent's PUSHED branch (so the PR head keeps working), listing what the old worktree still
-- holds (uncommitted files, unpushed commits). A plain `./zn worktree <name>` finds the copy and says who was discarded.
-- Only a lost claim, in a worktree no taker is still starting in, can be taken over. Time is ZN_NOW. Fixture under
-- .cache/c0277-discard.
local fakecli = require("@tests/lib/fakecli")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local heartbeat = require("@znile/engine/heartbeat")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local h: fakecli.Harness
local T0 = os.time()
local STALE = heartbeat.STALE
local LATE = T0 + 3 * STALE
local P = ".trackers/pickman/issues"
local GH =
	'#!/bin/sh\nif [ "$1" = pr ] && [ "$2" = list ]; then\n  [ -f "$FAKE_DIR/ghfail" ] && { echo "gh: fake failure" >&2; exit 1; }\n  cat "$FAKE_DIR/prs.json" 2>/dev/null || echo "[]"\n  exit 0\nfi\nexit 0\n'
local NAME = "prep-hello"

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end
local function zn(cwd: string, args: { string }, now: number?): fixture.Result
	local env: { [string]: string } = {
		FAKE_DIR = h.fakes,
		PATH = `{h.bin}:{process.env.PATH}`,
		ZN_AGENT_TOKEN_FILE = h.token,
		ZN_WATERMARK_DIR = `{h.f.base}/watermark`,
	}
	if now then
		env.ZN_NOW = tostring(now)
	end
	return fixture.exec(cwd, "bash", { "scripts/tracker.sh", table.unpack(args) }, { env = env })
end
local function must(r: fixture.Result, what: string): string
	if not r.ok then
		error(`{what} failed ({r.code}): {r.stderr}{r.stdout}`, 2)
	end
	return r.stdout
end
local function trim(s: string): string
	return (string.gsub(s, "%s+$", ""))
end
local function dir(name: string): string
	return `{h.f.main}/.worktree/{name}`
end
local function branchOf(path: string): string
	return trim(fixture.git(path, { "branch", "--show-current" }))
end
local function gone(name: string, n: number): string -- the renamed directory of a discarded worktree
	return dir(`{name}-discarded-{n}`)
end
local function originTip(): string
	return trim(fixture.git(h.f.origin, { "rev-parse", `refs/heads/{NAME}` }))
end

return t.spec("c0277 discarded worktrees", function(it)
	it(
		"sets up a claim worked in a worktree whose branch is pushed, with an unpushed commit and a dirty file",
		function()
			h = fakecli.new("c0277-discard", {
				[`{P}/c0010/c0010.md`] = trackerfix.stub("c0010", "c0010", "new-a-b-c"),
				[`{P}/c0020/c0020.md`] = trackerfix.stub("c0020", "c0020", "new-a-b-c"),
				[`{P}/c0040/c0040.md`] = trackerfix.stub("c0040", "c0040", "new-a-b-c"),
				[`{P}/c0050/c0050.md`] = trackerfix.stub("c0050", "c0050", "new-a-b-c"),
				[`{P}/c0060/c0060.md`] = trackerfix.stub("c0060", "c0060", "new-a-b-c"),
			})
			fs.writeFile(`{h.bin}/gh`, GH)
			process.exec("chmod", { "+x", `{h.bin}/gh` })
			local wt = trim(must(zn(h.f.main, { "worktree", NAME }), "worktree"))
			t.expect(wt).toBe(dir(NAME))
			must(zn(wt, { "status", "c0010", "preparing" }, T0), "claim")
			fs.writeFile(`{wt}/pickman/pushed.txt`, "pushed work\n")
			fixture.git(wt, { "add", "-A" })
			fixture.git(wt, { "commit", "-q", "-m", "pushed work" })
			fixture.git(wt, { "push", "-q", "origin", `HEAD:refs/heads/{NAME}` })
			fs.writeFile(`{wt}/pickman/unpushed.txt`, "local only\n")
			fixture.git(wt, { "add", "-A" })
			fixture.git(wt, { "commit", "-q", "-m", "unpushed work" })
			fs.writeFile(`{wt}/pickman/dirty.txt`, "not even committed\n")
			-- c0020 is claimed from another worktree that is then removed: a claim with no worktree on this host
			local elsewhere = trim(must(zn(h.f.main, { "worktree", "prep-elsewhere" }), "worktree"))
			must(zn(elsewhere, { "status", "c0020", "preparing" }, T0), "claim c0020")
			fixture.git(h.f.main, { "worktree", "remove", "--force", elsewhere })
			fixture.git(h.f.main, { "branch", "-D", "prep-elsewhere" })
		end
	)

	it("a live claim cannot be taken over, and a name with no worktree is just created", function()
		local live = zn(h.f.main, { "worktree", NAME, "--takeover" }, T0 + 60)
		t.expect(live.ok).toBe(false)
		t.expect(has(live.stderr, "alive")).toBe(true)
		t.expect(fs.isDir(dir(`{NAME}-1`))).toBe(false)
		must(zn(h.f.main, { "worktree", "prep-fresh", "--takeover" }, LATE), "no worktree to take over")
		t.expect(fs.isDir(dir("prep-fresh"))).toBe(true)
		-- by id, with no worktree holding the claim: prep-<slug> is created, marked fresh; a second taker is refused
		local byId = zn(h.f.main, { "worktree", "--takeover", "c0020" }, LATE)
		must(byId, "by-id takeover with no worktree")
		t.expect(trim(byId.stdout)).toBe(dir("prep-c0020"))
		t.expect(fs.isFile(`{dir("prep-c0020")}/.cache/fresh`)).toBe(true)
		local twice = zn(h.f.main, { "worktree", "--takeover", "c0020" }, LATE)
		t.expect(twice.ok).toBe(false)
		t.expect(has(twice.stderr, "fresh")).toBe(true)
	end)

	it(
		"a parked claim, an unreadable verdict and a worktree with no claim memory are refused and nothing moves",
		function()
			fs.writeFile(`{h.fakes}/prs.json`, '[{"title":"tracker: prep c0010","headRefName":"x"}]')
			local parked = zn(h.f.main, { "worktree", NAME, "--takeover" }, LATE)
			t.expect(parked.ok).toBe(false)
			t.expect(has(parked.stderr, "parked")).toBe(true)
			fs.writeFile(`{h.fakes}/prs.json`, "[]")
			fs.writeFile(`{h.fakes}/ghfail`, "1")
			local blind = zn(h.f.main, { "worktree", NAME, "--takeover" }, LATE)
			t.expect(blind.ok).toBe(false)
			t.expect(has(blind.stderr, "no heartbeat verdict")).toBe(true)
			t.expect(has(blind.stderr, "pull requests unreadable")).toBe(true) -- and says why it is unreadable
			fs.removeFile(`{h.fakes}/ghfail`)
			local young = zn(h.f.main, { "worktree", "prep-fresh", "--takeover" }, LATE) -- created by a takeover: a taker is starting in it
			t.expect(young.ok).toBe(false)
			t.expect(has(young.stderr, "fresh")).toBe(true)
			must(zn(h.f.main, { "worktree", "prep-plain" }), "a plain worktree") -- no claim memory, no fresh marker
			local none = zn(h.f.main, { "worktree", "prep-plain", "--takeover" }, LATE)
			t.expect(none.ok).toBe(false)
			t.expect(has(none.stderr, "--item")).toBe(true)
			-- --item is accepted only for the item's own branch: prep-plain is an unrelated worktree with no claim
			local unrelated =
				zn(h.f.main, { "worktree", "prep-plain", "--takeover", "--item", "c0010" }, LATE)
			t.expect(unrelated.ok).toBe(false)
			t.expect(has(unrelated.stderr, "prep-plain")).toBe(true)
			t.expect(branchOf(dir("prep-plain"))).toBe("prep-plain")
			t.expect(fs.isDir(dir(`{NAME}-1`))).toBe(false)
			t.expect(branchOf(dir(NAME))).toBe(NAME)
		end
	)

	it(
		"a lost claim's worktree is marked discarded and a numbered copy continues the pushed branch",
		function()
			local pushed = originTip()
			-- the claim memory of a worktree made before this lands is only tracker-claim-<id>
			fs.removeFile(`{dir(NAME)}/` .. "." .. "cache/tracker-stamp-c0010")
			local r = zn(h.f.main, { "worktree", NAME, "--takeover" }, LATE)
			must(r, "takeover")
			t.expect(trim(r.stdout)).toBe(dir(`{NAME}-1`)) -- the taker works in the numbered copy
			t.expect(branchOf(dir(`{NAME}-1`))).toBe(NAME) -- which keeps the PR's branch name
			t.expect(branchOf(gone(NAME, 1))).toBe(`{NAME}-discarded-1`) -- the old worktree's branch gave up its name
			t.expect(fs.isDir(dir(NAME))).toBe(false) -- and its directory is renamed: its old path is gone
			t.expect(trim(fixture.git(dir(`{NAME}-1`), { "rev-parse", "HEAD" }))).toBe(pushed) -- it continues the pushed work
			t.expect(originTip()).toBe(pushed) -- the PR head is untouched
			t.expect(fs.isFile(`{dir(`{NAME}-1`)}/pickman/pushed.txt`)).toBe(true)
			t.expect(fs.isFile(`{dir(`{NAME}-1`)}/.cache/fresh`)).toBe(true)
			-- nothing is lost: the old worktree keeps its dirty file and its unpushed commit, and the message says so
			t.expect(fs.isFile(`{gone(NAME, 1)}/pickman/dirty.txt`)).toBe(true)
			t.expect(fs.isFile(`{gone(NAME, 1)}/pickman/unpushed.txt`)).toBe(true)
			t.expect(has(r.stderr, `discarded worktree: {gone(NAME, 1)}`)).toBe(true)
			t.expect(has(r.stderr, "dirty.txt")).toBe(true)
			t.expect(has(r.stderr, "unpushed work")).toBe(true)
			-- a plain lookup finds the copy, never the discarded worktree
			local looked = zn(h.f.main, { "worktree", NAME })
			t.expect(trim(must(looked, "worktree"))).toBe(dir(`{NAME}-1`))
			-- the lookup says who was discarded, so an old process that looks its worktree up again is told
			t.expect(has(looked.stderr, "you were discarded")).toBe(true)
			t.expect(has(looked.stderr, gone(NAME, 1))).toBe(true)
			-- a second taker cannot discard the copy while the first is still starting in it
			local second = zn(h.f.main, { "worktree", NAME, "--takeover" }, LATE)
			t.expect(second.ok).toBe(false)
			t.expect(has(second.stderr, "fresh")).toBe(true)
			local byIdTwice = zn(h.f.main, { "worktree", "--takeover", "c0010" }, LATE)
			t.expect(byIdTwice.ok).toBe(false)
			t.expect(has(byIdTwice.stderr, "fresh")).toBe(true)
			-- the lookup keeps its old refusal for a branch checked out elsewhere (c0005): `worktree main` is still refused
			local main = zn(h.f.main, { "worktree", "main" })
			t.expect(main.ok).toBe(false)
			t.expect(has(main.stderr, "already used by worktree at")).toBe(true)
		end
	)

	it(
		"the old process that wakes up is told it was discarded, by every command, the beat included",
		function()
			local old = gone(NAME, 1)
			for _, args in
				{ { "lessons", "--tags" }, { "beat", "c0010" }, { "status", "c0010", "preparing" } }
			do
				local r = zn(old, args, LATE + 5)
				t.expect(r.ok).toBe(false)
				t.expect(has(r.stderr, "was discarded")).toBe(true)
				t.expect(has(r.stderr, "pick up something new")).toBe(true)
			end
			t.expect(fs.isFile(`{old}/.cache/discarded`)).toBe(true)
			-- cleanup is not refused: the session-end reaper of a session in this directory still runs
			local reap = zn(old, { "reap", "--quiet" }, LATE + 5)
			t.expect(has(reap.stderr, "was discarded")).toBe(false)
		end
	)

	it(
		"the taker claims in its copy, and ./zn busy names the discarded worktree while it holds changes",
		function()
			must(zn(dir(`{NAME}-1`), { "status", "c0010", "preparing" }, LATE), "the takeover claim")
			t.expect(fs.isFile(`{dir(`{NAME}-1`)}/.cache/fresh`)).toBe(false) -- it holds claim memory now
			local busy = zn(h.f.main, { "busy", "pickman" }, LATE)
			t.expect(has(busy.stdout .. busy.stderr, `{NAME}-discarded-1`)).toBe(true) -- its renamed branch holds the unpushed commit
		end
	)

	it(
		"the next takeover discards the copy and numbers the new one -2, leaving the first discarded worktree alone",
		function()
			local again = LATE + 3 * STALE
			local r = zn(h.f.main, { "worktree", "--takeover", "c0010" }, again) -- by id: found by its claim
			must(r, "second takeover")
			t.expect(trim(r.stdout)).toBe(dir(`{NAME}-2`))
			t.expect(branchOf(dir(`{NAME}-2`))).toBe(NAME)
			t.expect(branchOf(gone(NAME, 2))).toBe(`{NAME}-discarded-2`)
			t.expect(branchOf(gone(NAME, 1))).toBe(`{NAME}-discarded-1`) -- the first one is untouched
			local told = zn(gone(NAME, 2), { "lessons", "--tags" }, again + 5)
			t.expect(told.ok).toBe(false)
			t.expect(has(told.stderr, "was discarded")).toBe(true)
			t.expect(trim(must(zn(h.f.main, { "worktree", NAME }), "worktree"))).toBe(dir(`{NAME}-2`))
			-- the copy had an upstream (origin/prep-hello): the discarded branch has none, so a bare push cannot move the PR head
			local upstream =
				fixture.exec(h.f.main, "git", { "config", "--get", `branch.{NAME}-discarded-2.remote` })
			t.expect(trim(upstream.stdout)).toBe("")
		end
	)

	it("a fresh copy whose taker never claimed can be taken over after the limit", function()
		local r = zn(h.f.main, { "worktree", "--takeover", "c0020" }, LATE + 2 * STALE)
		must(r, "takeover of a stale fresh copy")
		t.expect(trim(r.stdout)).toBe(dir("prep-c0020-1"))
	end)

	it(
		"a worktree that cannot be renamed is taken over by nothing: path, branch and marker are as they were",
		function()
			local wt = trim(must(zn(h.f.main, { "worktree", "prep-locked" }), "worktree"))
			must(zn(wt, { "status", "c0040", "preparing" }, T0), "claim c0040")
			fixture.git(h.f.main, { "worktree", "lock", wt })
			local r = zn(h.f.main, { "worktree", "prep-locked", "--takeover" }, LATE)
			t.expect(r.ok).toBe(false)
			t.expect(has(r.stderr, "cannot rename")).toBe(true)
			t.expect(branchOf(wt)).toBe("prep-locked") -- the branch gave its name back
			t.expect(fs.isFile(`{wt}/.cache/discarded`)).toBe(false) -- the marker is gone again
			t.expect(fs.isDir(dir("prep-locked-1"))).toBe(false) -- and no copy was made
			fixture.git(h.f.main, { "worktree", "unlock", wt })
			-- unlocked, the same takeover goes through
			must(zn(h.f.main, { "worktree", "prep-locked", "--takeover" }, LATE), "takeover")
			t.expect(fs.isDir(dir("prep-locked-discarded-1"))).toBe(true)
		end
	)

	it(
		"a worktree that remembers an older stamp of the claim is not the one by id; the one matching main is",
		function()
			-- a second worktree that still remembers c0010 under a stamp main no longer shows (nobody ran anything there since)
			local ghost = trim(must(zn(h.f.main, { "worktree", "prep-ghost" }), "worktree"))
			fs.writeDir(`{ghost}/` .. "." .. "cache")
			fs.writeFile(`{ghost}/` .. "." .. "cache/tracker-stamp-c0010", "preparing-ghost-of-a-claim")
			local holder = zn(h.f.main, { "worktree", "--takeover", "c0010" }, LATE + 12 * STALE)
			must(holder, "by id")
			-- it was the taker's copy that was taken over (and discarded), not the ghost
			t.expect(trim(holder.stdout)).toBe(dir(`{NAME}-3`))
			t.expect(branchOf(ghost)).toBe("prep-ghost")
			t.expect(fs.isFile(`{gone(NAME, 3)}/` .. "." .. "cache/discarded")).toBe(true)
		end
	)

	it(
		"a family that has had a discard is not given its bare name again, even when its copy was removed by hand",
		function()
			local copy = dir(`{NAME}-3`)
			fixture.git(h.f.main, { "worktree", "remove", "--force", copy })
			fixture.git(h.f.main, { "branch", "-D", NAME }) -- the copy's branch goes too: nothing of the family is live
			local again = trim(must(zn(h.f.main, { "worktree", NAME }), "worktree"))
			t.expect(again).toBe(dir(`{NAME}-4`)) -- three discards numbered 1 to 3: the next free number, not the old bare name
			t.expect(fs.isDir(dir(NAME))).toBe(false)
		end
	)

	it("the discard is run from another checkout, never from the worktree it discards", function()
		local wt = trim(must(zn(h.f.main, { "worktree", "prep-inside" }), "worktree"))
		local r = zn(wt, { "worktree", "prep-inside", "--takeover" }, LATE)
		t.expect(r.ok).toBe(false)
		t.expect(has(r.stderr, "run it from another checkout")).toBe(true)
		t.expect(fs.isDir(wt)).toBe(true)
		t.expect(branchOf(wt)).toBe("prep-inside")
	end)

	it(
		"a taker that loses the race for the marker moves nothing and undoes nothing of the winner's",
		function()
			local wt = trim(must(zn(h.f.main, { "worktree", "prep-race" }), "worktree"))
			must(zn(wt, { "status", "c0050", "preparing" }, T0), "claim c0050")
			-- the git shim plants the winner's marker when this taker reads the worktree's status, as a racing taker would
			local gitShim = fs.readFile(`{h.bin}/git`)
			fs.writeFile(
				`{h.bin}/git`,
				(
					string.gsub(
						gitShim,
						"^#!/bin/sh\n",
						'#!/bin/sh\nif [ -f "$FAKE_DIR/plant" ] && [ "$1" = -C ] && [ "$3" = status ]; then dest=$(cat "$FAKE_DIR/plant"); rm -f "$FAKE_DIR/plant"; echo "the winner" > "$dest"; fi\n',
						1
					)
				)
			)
			fs.writeFile(`{h.fakes}/plant`, `{wt}/` .. "." .. "cache/discarded")
			local r = zn(h.f.main, { "worktree", "prep-race", "--takeover" }, LATE)
			t.expect(r.ok).toBe(false)
			t.expect(has(r.stderr, "another takeover")).toBe(true)
			t.expect(branchOf(wt)).toBe("prep-race") -- the winner's rename is not this taker's to undo
			t.expect(fs.readFile(`{wt}/` .. "." .. "cache/discarded")).toBe("the winner\n") -- and its marker is untouched
			t.expect(fs.isDir(dir("prep-race-1"))).toBe(false)
			fs.writeFile(`{h.bin}/git`, gitShim)
		end
	)

	it(
		"an unrelated worktree named like a copy is no member of the family, and a copy named by its own name stands for its family",
		function()
			-- another item's worktree `prep-foo-2` on its own branch does not make `./zn worktree prep-foo` return it
			local other = trim(must(zn(h.f.main, { "worktree", "prep-foo-2" }), "worktree"))
			local bare = trim(must(zn(h.f.main, { "worktree", "prep-foo" }), "worktree"))
			t.expect(bare).toBe(dir("prep-foo"))
			t.expect(branchOf(other)).toBe("prep-foo-2")
			-- and its number is taken when the family numbers a copy
			t.expect(heartbeat.nextSuffix("prep-foo", { "prep-foo", "prep-foo-2" })).toBe("prep-foo-1")
			-- a takeover by the copy's own name numbers the family, not the copy: prep-hello-N on branch prep-hello
			local c = trim(must(zn(h.f.main, { "worktree", NAME }), "worktree"))
			local copyName = string.match(c, "([^/]+)$") :: string
			must(zn(c, { "status", "c0010", "preparing" }, LATE + 20 * STALE), "the taker claims")
			local r = zn(h.f.main, { "worktree", copyName, "--takeover" }, LATE + 40 * STALE)
			must(r, "takeover by the copy's name")
			local newCopy = trim(r.stdout)
			t.expect(string.match(newCopy, "[^/]+$") :: string).toBe(`{NAME}-5`)
			t.expect(branchOf(newCopy)).toBe(NAME) -- the original branch name, not a new `{copyName}` branch
		end
	)

	it(
		"a copy that cannot be created, and a worktree whose contents cannot be read, leave everything as it was",
		function()
			local wt = trim(must(zn(h.f.main, { "worktree", "prep-shim" }), "worktree"))
			must(zn(wt, { "status", "c0060", "preparing" }, T0), "claim c0060")
			local gitShim = fs.readFile(`{h.bin}/git`)
			local function shim(body: string)
				fs.writeFile(`{h.bin}/git`, (string.gsub(gitShim, "^#!/bin/sh\n", `#!/bin/sh\n{body}\n`, 1)))
			end
			-- the status read fails: refused before anything moves
			shim(
				'if [ -f "$FAKE_DIR/nostatus" ] && [ "$1" = -C ] && [ "$3" = status ]; then echo "fatal: fake" >&2; exit 128; fi'
			)
			fs.writeFile(`{h.fakes}/nostatus`, "1")
			local blind = zn(h.f.main, { "worktree", "prep-shim", "--takeover" }, LATE)
			t.expect(blind.ok).toBe(false)
			t.expect(has(blind.stderr, "cannot read what it holds")).toBe(true)
			t.expect(branchOf(wt)).toBe("prep-shim")
			t.expect(fs.isFile(`{wt}/` .. "." .. "cache/discarded")).toBe(false)
			fs.removeFile(`{h.fakes}/nostatus`)
			-- the copy cannot be created (after the directory and the branch were renamed): everything is put back
			shim(
				'if [ -f "$FAKE_DIR/noadd" ] && [ "$1" = worktree ] && [ "$2" = add ]; then echo "fatal: fake" >&2; exit 128; fi'
			)
			fs.writeFile(`{h.fakes}/noadd`, "1")
			local r = zn(h.f.main, { "worktree", "prep-shim", "--takeover" }, LATE)
			t.expect(r.ok).toBe(false)
			t.expect(has(r.stderr, "cannot create")).toBe(true)
			t.expect(fs.isDir(wt)).toBe(true) -- the directory is back at its path
			t.expect(branchOf(wt)).toBe("prep-shim") -- the branch has its name again
			t.expect(fs.isFile(`{wt}/` .. "." .. "cache/discarded")).toBe(false) -- and the marker is gone
			fs.removeFile(`{h.fakes}/noadd`)
			fs.writeFile(`{h.bin}/git`, gitShim)
		end
	)
end)
