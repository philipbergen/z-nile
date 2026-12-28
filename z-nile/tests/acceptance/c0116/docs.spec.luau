--!strict
-- c0116 AC6: the skills, the README, AGENTS.md and the usage say what c0116's Design says. z-design designs one issue
-- and makes no raft (its reviews, harvest and spend on the issue, `size:` and `solo:` recorded, next step z-raft); the
-- new z-raft skill holds the policy, the lock, the commands, the raft's design and the coherence review; zz-rules,
-- zz-review, zz-stats and z-ready move with it; the README draws z-raft as built. Reads the real tree, plain finds only.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local SKILLS = "z-nile/skills"
-- c0116 runs from its project's home, z-nile/ (c0120): every path this spec reads is the repository's, from its top
local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local function read(path: string): string
	return fs.readFile(`{TOP}/{path}`)
end
local function at(text: string, needle: string, where: string)
	if string.find(text, needle, 1, true) == nil then
		error(`{where} is missing: {needle}`, 2)
	end
end
local function absent(text: string, needle: string, where: string)
	if string.find(text, needle, 1, true) ~= nil then
		error(`{where} still says: {needle}`, 2)
	end
end

return t.spec("c0116 the docs split rafting out of design", function(it)
	it("z-design designs one issue, claims it alone, keeps its reviews on it, and makes no raft", function()
		local s = read(`{SKILLS}/z-design/SKILL.md`)
		local w = "z-design"
		absent(s, "./zn new raft", w)
		absent(s, "Form the raft", w)
		absent(s, "spend <R-id>", w)
		absent(s, "promote-check <R-id>", w)
		absent(s, "status <R-id> prepared", w)
		at(
			s,
			"z-design designs one issue to `design: ready` and status `prepared`, and does not create a raft",
			w
		)
		-- c0636 override: accept either legacy origin/main or f0617 refs/zn/state/status claim wording
		at(s, "- **Claim it**: `./zn status <id> preparing`", w)
		local claimLine = string.match(s, "%- %*%*Claim it%*%*:[^\n]+") or ""
		t.expect(
			string.find(claimLine, "publishes the claim on `origin/main` at once", 1, true) ~= nil
				or string.find(claimLine, "`refs/zn/state/status`", 1, true) ~= nil
		).toBe(true)
		-- c0468 override: drop pins of the retired default z-raft handoff
		at(s, "z-design makes no raft: it ends at a prepared issue with no raft", w)
		at(s, "It writes `design-review-001.md` in the issue's folder", w)
		-- c0466 override: spend is written automatically by the commands
		absent(s, "`./zn spend <id> --phase design-review --note design-review-NNN`", w)
		at(s, "to `harvest.md` in the issue's folder", w)
		at(s, "`./zn promote-check <id>`", w)
		at(s, "`./zn lessons --uncovered <id>`", w)
		at(s, "- **Size and solo** (frontmatter", w)
		at(s, "`size: <n>`", w)
		at(s, "`solo: true` only when a recorded user decision says the issue lands as its own raft", w)
		at(s, "**then run `./zn status <id> prepared`**", w)
		at(s, "Leave `raft:` empty:", w)
		at(
			s,
			"An issue already in a raft is redesigned through its raft: the claim refuses it until z-raft takes it out (`./zn unfold <R-id> <id>`).",
			w
		)
		-- c0466 override: prep spend is written at status prepared
		at(s, "The `prep` spend row is written by the commands (c0466) at `./zn status <id> prepared`.", w)
		at(s, "- **Next step**: ", w)
	end)

	it(
		"z-raft holds the policy, the lock, the commands, the raft's design and the coherence review",
		function()
			local s = read(`{SKILLS}/z-raft/SKILL.md`)
			local w = "z-raft"
			at(s, "---\nname: z-raft\n", w)
			at(s, "An issue's raft is its own `raft:` line.", w)
			at(
				s,
				"The published claim (`preparing-…`) stamps the raft only: a prepared issue is never restamped.",
				w
			)
			-- c0468 override: drop pins of the retired no-argument default raft policy and raft-plan --apply run line
			at(s, "- **No argument**: ", w)
			at(s, "`./zn raft-plan`", w)
			at(s, "- **With arguments, it does what was asked**", w)
			-- c0716 override: accept either single-type or f0715 supporting-chore wording
			at(s, "backlog only, one project, and solo issues alone", w)
			t.expect(
				string.find(s, "one type, backlog only, one project, and solo issues alone", 1, true) ~= nil
					or string.find(s, "supporting chore", 1, true) ~= nil
			).toBe(true)
			for _, cmd in
				{
					"`./zn fold <R-id> <ids…>`",
					"`./zn recombine <keeper> <other> [<ids>…]`",
					"`./zn release <R-id>`",
				}
			do
				at(s, cmd, w)
			end
			-- c0638 override: where the rafting is made (a branch today, f0618's plumbing after) is not pinned
			at(
				s,
				"retires the other only when it ends up empty: its folder moves to `<root>/rafts/retired/<R-id>`",
				w
			)
			at(s, 'makes `./zn status <R-id> prepared` refuse with "claimed by another terminal"', w)
			at(s, "a conflict on a member's `status:` line means the same", w)
			at(s, "Never take your own side of a `status:` conflict.", w)
			at(s, "whenever this rafting changed its record", w)
			at(s, "- `./zn unfold <R-id> <ids…>` takes members out of a raft", w)
			at(s, "**Redesigned members.**", w)
			at(s, "changed on origin/main since <R-id> grouped it", w)
			at(s, "record in the raft's `grouped:` line a hash of each prepared member's design", w)
			at(s, "`./zn status <id> new`, then claim it again", w)
			at(s, "- **Theme**:", w)
			at(s, "- **Whole-raft design**: the interfaces between the members", w)
			at(s, "- **Order & dependencies**: the members in `depends_on` order, then by id", w)
			at(s, "z-raft sets a raft's `design:`; z-design sets an issue's.", w)
			at(
				s,
				"one short, raft-only coherence review before it is prepared, always for features that share a surface",
				w
			)
			at(s, "zz-review skill in **raft mode**", w)
			at(s, "this skill never edits a member's design", w)
			at(s, "One challenge of this record", w)
			at(s, "a review file is never edited after it is written", w)
			at(s, "an `unfold` alone needs none", w)
			at(s, "the engine refuses the raft until a review quotes the new record", w)
			at(s, "`./zn status <R-id> prepared`", w)
			-- c0638 override: how the other rafting landed (a pull request today) is not pinned
			at(s, "A conflict on an issue's `raft:` line when you sync means another rafting", w)
		end
	)

	it("zz-rules states the lock, the commands in every list, and who sets design:", function()
		local s = read(`{SKILLS}/zz-rules/SKILL.md`)
		local w = "zz-rules"
		-- c0638 override: what edits it (the rafting pull request today) is not pinned, only that one thing does
		at(s, "- **Rafting** (z-raft). An issue's raft is its own `raft:` line, edited only ", w)
		at(
			s,
			"A raft move (`status <R-id> preparing|new`) never restamps a member that is `prepared` on `origin/main`",
			w
		)
		at(
			s,
			"A conflict on `raft:` or `depends_on:` (they are adjacent lines) after a sync means rerun z-raft",
			w
		)
		at(s, "| raft-plan | `./zn raft-plan [--apply]` |", w)
		at(
			s,
			"takes a `preparing` member only when it carries the raft's own stamp or a claim this checkout made",
			w
		)
		at(
			s,
			"z-design's `status <id> preparing` refuses an issue whose `raft:` names a raft on `origin/main`",
			w
		)
		at(s, "`<root>/rafts/retired/<ID>` is a raft `recombine` retired", w)
		at(s, "| unfold | `./zn unfold <R-id> <issue>...` |", w)
		at(
			s,
			"`renumber`, `migrate`, `start`, `salvage`, `release`, `raft-plan --apply`, `compact`, `remap`",
			w
		)
		at(s, "A raft's `grouped:` line records a hash of each prepared member's design", w)
		at(s, "`compact` and `renumber` re-record every entry that matched before they rewrote its ids", w)
		at(s, "It also gives back the issue claims this checkout remembers for the raft's members", w)
		at(s, "| fold | `./zn fold <R-id> <issue>...` |", w)
		at(s, "| recombine | `./zn recombine <keeper> <other> [<issue>...]` |", w)
		at(s, "| release | `./zn release <R-id> [--force]` |", w)
		at(
			s,
			"`lessons`, `raft-plan` (without `--apply`), `plan show|check` (they only read), `decision show|check` (read-only), `skills --check` and `capture <id>` (they only read)",
			w
		)
		at(
			s,
			"`renumber`, `migrate`, `start`, `salvage`, `release`, `raft-plan --apply`, `compact`, `remap`",
			w
		)
		at(s, "`./zn release <R-id> [--force]`\n", w)
		at(s, "`z-design` sets an issue's and `z-raft` a raft's", w)
		-- c0468 override: drop pins that every raftless issue goes to z-raft and z-raft makes every raft
		-- c0466 override: zz-rules states the commands write capture, prep, design-review and deliver
		at(s, "written by the commands (c0466)", w)
		at(s, "from z-design, on the issue; z-raft's coherence review, on the raft", w)
		-- c0638 override: the rafting's branch name (none after f0618) is not pinned
		at(s, "| rafting (z-raft) | ", w)
		absent(s, "made by z-design in its prep worktree", w)
		absent(s, "goes back to z-design", w)
	end)

	it("zz-review, zz-stats, z-ready, the README, AGENTS.md and the usage move with it", function()
		local review = read(`{SKILLS}/zz-review/SKILL.md`)
		at(review, "## Raft mode (from z-raft)", "zz-review")
		at(review, "as `Grouped: [<the value>]`", "zz-review")
		at(review, "Never edit a review once it is written.", "zz-review")
		at(
			review,
			"- Design mode: `design-review-NNN.md`, in the issue's folder (z-design reviews one issue)",
			"zz-review"
		)
		absent(review, "in the raft's directory (`./zn metrics` counts rounds from there)", "zz-review")
		local stats = read(`{SKILLS}/zz-stats/SKILL.md`)
		at(stats, "**design rounds per issue**", "zz-stats")
		at(stats, "**size estimates**", "zz-stats")
		local ready = read(`{SKILLS}/z-ready/SKILL.md`)
		-- c0468 override: drop pin that z-ready stops on a raftless issue for z-raft
		absent(ready, "z-design makes one", "z-ready")
		local readme = read("z-nile/README.md")
		at(readme, 'zraft["z-raft"]', "the README")
		absent(readme, "z-raft (c0116, planned)", "the README")
		-- c0638 override: where z-raft works (`raft-<slug>` today) is not pinned
		at(readme, "3. **z-raft**", "the README")
		-- c0476 override: 17-row skill table removed from AGENTS.md; z-raft stays named
		at(read("AGENTS.md"), "`z-raft`", "AGENTS.md")
		-- c0524 override: the usage is the Go zn's (z-nile/engine/main.luau is deleted)
		local main = read("z-nile/go/cmd/zn/main.go")
		for _, line in
			{
				"  fold <R-id> <issue>...",
				"  unfold <R-id> <issue>...",
				"  recombine <keeper> <other> [<issue>...]",
				"  release <R-id> [--force]",
				"  raft-plan [--apply]",
				"  promote-check <R-id|issue-id>",
			}
		do
			at(main, line, "the usage")
		end
	end)
end)
