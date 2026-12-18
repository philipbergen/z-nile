--!strict
-- c0369 AC4: every text that restates where and how a design is approved says the one command from anywhere, and
-- none still sends the person to a worktree or to a second command. AC5's text half: the approve tooling specs walk
-- the one command and answer the explainer page (c0368's outcome, carried by c0369).
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

-- c0524 override: a folder is a Go package, read as its non-test .go files together (the engine is the Go zn's)
local function read(rel: string): string
	if fs.isDir(`{TOP}/{rel}`) then
		local names = fs.readDir(`{TOP}/{rel}`)
		table.sort(names)
		local out: { string } = {}
		for _, name in names do
			if string.match(name, "%.go$") and not string.match(name, "_test%.go$") then
				table.insert(out, fs.readFile(`{TOP}/{rel}/{name}`))
			end
		end
		return table.concat(out, "\n")
	end
	return fs.readFile(`{TOP}/{rel}`)
end
-- the phrases of `wanted` that `rel` lacks
local function lacks(rel: string, wanted: { string }): { string }
	local text = read(rel)
	local out: { string } = {}
	for _, phrase in wanted do
		if not string.find(text, phrase, 1, true) then
			table.insert(out, phrase)
		end
	end
	return out
end
-- the phrases of `gone` that `rel` still holds
local function holds(rel: string, gone: { string }): { string }
	local text = read(rel)
	local out: { string } = {}
	for _, phrase in gone do
		if string.find(text, phrase, 1, true) then
			table.insert(out, phrase)
		end
	end
	return out
end

return t.spec("c0369 the texts", function(it)
	it("zz-rules' approve row states the placement, the publish and the retry", function()
		t.expect(lacks("z-nile/skills/zz-rules/SKILL.md", {
			"| approve | `./zn approve <issue-id> [--check\\|--publish]` | one command, with a terminal on stdin, and not while `ZN_DISPATCH` is set.",
			"**It finds the design itself**, from the main checkout or any worktree",
			"the worktree of the issue's prep branch (`prep-<slug>`), or the worktree the command is run in",
			"with a contract of its own (not `origin/main`'s, not the one it branched from, not one `origin/main` held since) and no matching approval",
			"else `origin/main`, when the design is merged there with no matching approval",
			"For an issue in `active/` on `origin/main` its one place is its raft's worktree (`.worktree/<R-id>`), found from anywhere: it records only when that worktree is on the raft's top layer with a clean tree, and pushes that layer, never forced",
			"otherwise it refuses, naming the top layer's branch, never a directory.",
			"No other worktree is read, so a prototype or a copy is approved only by running the command inside it",
			"It says where it acts, records there and makes the approval count in the same command",
			-- c0638 override: how a design not on origin/main counts, and where a merged design is recorded (a worktree
			-- today, none after f0618), are not pinned
			"is published (this row appended to `origin/main`'s `approval.md`, one commit)",
			"A merged design is recorded ",
			"the main checkout is never written",
			"is published as it is, never recorded twice",
			"When the publish or push fails, or publishing is off, the record stays, the command fails saying it does not count yet",
			"`./zn approve <id> --publish` retries it from anywhere",
			"`--check` reads the checkout it runs in",
			"Only the prep branch, or a branch already on origin, is pushed, and never forced",
			"a raft's layer branch is pushed, never forced.",
			"An `approval.md` on `origin/main` that does not parse is replaced by the approval (its rows cannot be read); a worktree on no branch is refused before anything is recorded.",
			"While a worktree it reads holds a design of its own, `origin/main`'s older design is not approved behind it.",
		})).toEqual({})
		t.expect(holds("z-nile/skills/zz-rules/SKILL.md", { "in the worktree where the design is" }))
			.toEqual({})
	end)

	it("z-design, z-ready and zz-execute send the person to one command, from anywhere", function()
		-- c0638 override: what the command finds (this worktree, or f0618's worktree-free design) is not pinned
		t.expect(lacks("z-nile/skills/z-design/SKILL.md", {
			"in a terminal of their own, from anywhere in the checkout",
		})).toEqual({})
		t.expect(holds("z-nile/skills/z-design/SKILL.md", { "in a terminal in this worktree" })).toEqual({})
		t.expect(lacks("z-nile/skills/z-ready/SKILL.md", {
			"run by the human in a terminal, from anywhere in the checkout",
		})).toEqual({})
		t.expect(holds("z-nile/skills/z-ready/SKILL.md", { "run by the human in the prep worktree" }))
			.toEqual({})
		-- zz-execute's wait (f0399's text): the person approves from anywhere, and the approval is recorded on the top layer
		t.expect(lacks("z-nile/skills/zz-execute/SKILL.md", {
			"runs `./zn approve <id>` for each member, from anywhere in the checkout (it records in the raft's worktree, on its top layer, and pushes that layer)",
		})).toEqual({})
	end)

	it(
		"no refusal or hint the tooling prints names a worktree to run in or a second command to run",
		function()
			local gone = {
				"from the worktree that holds the design",
				"then ./zn approve {id} --publish",
				"Publish it to origin/main from this worktree",
				"in a terminal, in this worktree",
				"in your own terminal, in this worktree", -- c0283's refusal as it is designed today: its re-prep says it without a worktree
				"From this worktree run: git push origin HEAD",
				"inside the one you mean",
				"has no approval in this worktree",
				"./zn approve <id> in this worktree", -- done's wait for approval (f0399)
				'(cd "$(./zn worktree', -- f0399's refusal of a layer below the top
				"its approval lands with the raft", -- f0399's refusal of --publish for an issue in active/
			}
			-- c0524 override: the engine is the Go zn's (z-nile/engine is deleted): the approval checks are deliveryutil's,
			-- the usage and front door cmd/zn's, and done, approve (with its place) and work are their own packages; a
			-- Go message names its values with format verbs where the Luau interpolated them
			t.expect(holds("z-nile/go/internal/cmd/deliveryutil", gone)).toEqual({})
			-- c0441 override: done and approve moved to z-nile/engine/cmd/{done,approve}.luau
			t.expect(holds("z-nile/go/cmd/zn", gone)).toEqual({})
			t.expect(holds("z-nile/go/internal/cmd/done", gone)).toEqual({})
			t.expect(holds("z-nile/go/internal/cmd/approve", gone)).toEqual({})
			t.expect(holds("zn", gone)).toEqual({})
			t.expect(holds("z-nile/go/internal/cmd/work", gone)).toEqual({})
			-- work next's wait (f0399) named the raft's worktree
			t.expect(holds("z-nile/go/internal/cmd/work", { "in its worktree (" })).toEqual({})
			t.expect(lacks("z-nile/go/internal/cmd/work", {
				"./zn approve %[2]s from anywhere in the checkout (",
			})).toEqual({})
			t.expect(lacks("z-nile/go/internal/cmd/done", {
				"The person runs ./zn approve <id> in a terminal, from anywhere in the checkout;",
			})).toEqual({})
			t.expect(holds("z-nile/go/internal/cmd/approve/place.go", gone)).toEqual({})
			t.expect(holds("z-nile/tests/lib/seal.luau", { "refuses in the fixture's main checkout" }))
				.toEqual({})
			t.expect(lacks("z-nile/go/internal/cmd/deliveryutil/guesscheck.go", {
				"run ./zn approve %s in a terminal, from anywhere in the checkout.",
				"Run ./zn approve %s again.",
			})).toEqual({})
		end
	)

	it("the approve tooling specs approve with one command and answer the explainer page", function()
		-- c0524 override: the tooling specs approve.spec and approve-publish.spec required the Luau engine and are retired
		-- with it (Q3C); the spec that walks approve now is c0283's black-box approve.spec, through ./zn
		for _, rel in { "z-nile/tests/acceptance/c0283/approve.spec.luau" } do
			t.expect(lacks(rel, {
				"explainer.html",
				'<meta name="zn-contract" content="',
				"contract.hash(",
				'{ "open", "xdg-open" }',
				"yes y | script -q /dev/null sh -c './zn approve ",
				"published {ID} to origin/main: it counts now",
			})).toEqual({})
			-- no approve that records runs without the answering terminal: neither the old `script ... ./zn approve`
			-- form nor a second command
			t.expect(holds(rel, {
				'"approve", ID, "--publish"',
				"has(recorded.stdout, `./zn approve {ID} --publish`)",
				'"/dev/null", "./zn", "approve"',
				"'./zn approve {ID} --publish",
			})).toEqual({})
			-- one helper runs every approve that records: the answering line appears once
			local _, helpers = string.gsub(read(rel), "yes y | script %-q /dev/null sh %-c", "")
			t.expect(helpers).toBe(1)
		end
	end)
end)
