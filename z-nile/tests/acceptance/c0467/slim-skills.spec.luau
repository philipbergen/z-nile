--!strict
-- c0467: Slim skills to judgment rules.
-- Verifies that the four Problem passages plus z-ready step 2's command-enforced bullets and
-- zz-review's redundant --check-review refusal sentence are removed, each replaced with a
-- command-and-moment sentence while keeping unprinted conditions, recovery guidance, and
-- every protected section (Guess mode, Headless, Lessons, and the five unchanged files).
-- Requires only @lune/* and @tests/lib/* (c0460). Read-only over the checkout's own files.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function read(rel: string): string
	return fs.readFile(`{TOP}/{rel}`)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function section(text: string, heading: string): string
	local mark = `\n## {heading}`
	local start = string.find(text, mark, 1, true)
	if not start then
		error(`missing section "## {heading}"`, 2)
	end
	local after = string.find(text, "\n## ", start + #mark, true)
	return string.sub(text, start, if after then after - 1 else #text)
end

local LESSONS_POINTER = "Read the `## Lessons` section of `z-nile/skills/zz-rules/SKILL.md` and follow it."
local HEADLESS_POINTER =
	"Read the `## Headless (under `./zn dispatch`)` section of `z-nile/skills/zz-rules/SKILL.md` and follow it before you do anything else in this step."

return t.spec("c0467 slim skills to judgment rules", function(it)
	it(
		"AC1: zz-execute Phase 5 step 5 drops the ./zn done refusal list and keeps the command, commit record, and recovery",
		function()
			local p5 = section(read("z-nile/skills/zz-execute/SKILL.md"), "Phase 5: Done")
			-- Removed refusal list (all conditions printed by ./zn done)
			t.expect(has(p5, "It refuses a checkout that is not the published top-layer commit")).toBe(false)
			t.expect(has(p5, "an unfinished or unstacked layer, a changed contract")).toBe(false)
			t.expect(
				has(
					p5,
					"and a final review with no `Verdict:` line or whose verdict is not `approve` while an open finding has no human ruling"
				)
			).toBe(false)
			-- Replacement naming command and moment, plus unprinted binding-commit fact and recovery
			t.expect(has(p5, "5. `./zn done R0010` lands the stack once the harvest is confirmed."))
				.toBe(true)
			t.expect(
				has(
					p5,
					"The binding commit records the final review's `Verdict:` line and `Trace: <done-raft-dir>/trace.md`."
				)
			).toBe(true)
			t.expect(
				has(
					p5,
					"The human runs `./zn approve <id>` again when the contract changed, then `./zn done`."
				)
			)
				.toBe(true)
		end
	)

	it(
		"AC2: z-design Claim it drops the ./zn status preparing refusal sentences and keeps unprinted state, legacy, unfold, and rework rules",
		function()
			local s1 = section(read("z-nile/skills/z-design/SKILL.md"), "1. Claim the issue")
			-- Removed refusal sentences (printed by ./zn status <id> preparing)
			t.expect(has(s1, "and refuses an issue another terminal holds.")).toBe(false)
			t.expect(has(s1, "It also refuses an idea that has not been challenged.")).toBe(false)
			t.expect(
				has(
					s1,
					"The review and the document have to be on `origin/main` before the claim, and every bullet under `## Open to the human` has to be `Ruled (user, YYYY-MM-DD):`."
				)
			).toBe(false)
			-- Replacement naming command, moment, and unprinted publish effect
			-- c0637 override: the claim publishes on `origin/main` or on `refs/zn/state/status` (f0617)
			local claimLine = string.match(s1, "%- %*%*Claim it%*%*:[^\n]+") or ""
			t.expect(has(claimLine, "- **Claim it**: `./zn status <id> preparing`")).toBe(true)
			t.expect(
				has(claimLine, "publishes the claim on `origin/main` at once")
					or has(claimLine, "`refs/zn/state/status`")
			).toBe(true)
			t.expect(has(claimLine, "run it before drafting.")).toBe(true)
			-- Kept unprinted conditions, recovery, and workflow rules
			t.expect(
				has(
					s1,
					"`./zn new` writes `idea: unchallenged`; `./zn idea` writes `<issue-dir>/idea-review-001.md` and sets `idea: challenged`."
				)
			).toBe(true)
			t.expect(
				has(
					s1,
					"A ticket with no `idea:` key was captured before this stage and may be claimed as before."
				)
			).toBe(true)
			t.expect(has(s1, "Give a claim back with `./zn status <id> new`.")).toBe(true)
			t.expect(
				has(
					s1,
					"An issue already in a raft is redesigned through its raft: the claim refuses it until z-raft takes it out (`./zn unfold <R-id> <id>`)."
				)
			).toBe(true)
			t.expect(has(s1, "The one exception is when the owner sent it back via `./zn rework`")).toBe(true)
			t.expect(has(s1, "An open `idea` rework must be re-captured first")).toBe(true)
			t.expect(has(s1, "z-design makes no raft: it ends at a prepared issue with no raft")).toBe(true)
		end
	)

	it(
		"AC3: z-design step 5.5 drops the ./zn status prepared refusal clause and keeps carried and offline recovery",
		function()
			local s5 = section(read("z-nile/skills/z-design/SKILL.md"), "5. Adversarial design review")
			-- Removed refusal clause (printed by ./zn status <id> prepared)
			t.expect(has(s5, "and refuses unless the issue is `design: ready`")).toBe(false)
			t.expect(has(s5, "and unless the open list still has an unruled bullet")).toBe(false)
			-- Replacement keeping command, moment, unprinted carried behavior, and offline fallback
			t.expect(
				has(
					s5,
					"When the open list is empty or ruled, set `design: ready` on the issue, **then run `./zn status <id> prepared`** (carried: it edits the local document), and only then make the prep commit (`status` needs an origin: with `PICKMAN_PUBLISH=0` or no origin, edit the `status:` line by hand to `prepared-<three words>` instead)."
				)
			).toBe(true)
			t.expect(has(s5, "Do not run it yourself.")).toBe(true)
		end
	)

	it(
		"AC4: z-ready drops ./zn ready mechanical checks and step 3 check/write recap while keeping unprinted rules and unchecked acceptance specs",
		function()
			local ready = read("z-nile/skills/z-ready/SKILL.md")
			-- Step 2: removed mechanical check bullets and intro
			t.expect(has(ready, "`./zn ready` enforces every rule below except the acceptance specs one"))
				.toBe(false)
			t.expect(has(ready, "- The raft and every member are `design: ready`.")).toBe(false)
			t.expect(has(ready, "- Every issue has a `check.sh` with at least one `check`.")).toBe(false)
			t.expect(
				has(
					ready,
					"- `./zn status <R-id>` prints `prepared`: the prep PR has merged and main is current."
				)
			).toBe(false)
			-- Step 2: replacement intro and kept items (including unchecked acceptance specs and depends_on recovery)
			t.expect(
				has(
					ready,
					"Run `./zn ready <id>` in step 3 to check the raft's mechanical readiness; check the points below before running it."
				)
			).toBe(true)
			t.expect(has(ready, "Pre-code approval (`f0465`):")).toBe(true)
			t.expect(
				has(
					ready,
					"The acceptance specs that each `check.sh` names exist. `ready` doesn't check this one, so look before you run it."
				)
			).toBe(true)
			t.expect(
				has(
					ready,
					"Every `depends_on` of a member issue that isn't a member of this raft names an item in `done/`"
				)
			).toBe(true)
			t.expect(
				has(ready, "The executing agent starts from origin/main, so it must see the same files.")
			)
				.toBe(true)
			t.expect(has(ready, "`./zn ready <R-id> --on <R-id>`")).toBe(true)
			-- Step 3: removed printed checks/writes recap
			t.expect(has(ready, "It checks the main checkout is on `main` and clean")).toBe(false)
			t.expect(has(ready, "It then pulls the main checkout (a fast-forward)")).toBe(false)
			-- Step 3: replacement naming command, moment, and unprinted rewrite/gitignore facts
			t.expect(
				has(
					ready,
					"3. **Ready it.** Once readiness checks pass, run `./zn sync` and then `./zn ready <id>` in the main checkout; its published tracker-only commit rewrites item paths in `check.sh`, and git ignores the written `prompt.md`."
				)
			).toBe(true)
		end
	)

	it(
		"AC5: zz-review drops the ./zn lessons --check-review refusal sentence while keeping the run instruction and send-back rule",
		function()
			local review = read("z-nile/skills/zz-review/SKILL.md")
			t.expect(
				has(
					review,
					"`./zn lessons --check-review` refuses a file that has findings and no step lines (unbolded, at the start of a line)."
				)
			).toBe(false)
			t.expect(has(review, "Before you end, run `./zn lessons --check-review <the file you wrote>`"))
				.toBe(true)
			t.expect(
				has(
					review,
					"A round with no step lines at all is not finished: the author sends it back to you"
				)
			).toBe(true)
		end
	)

	it(
		"AC6: Guess mode, Headless, Lessons pointers, and protected sections of all nine files remain intact",
		function()
			-- Guess mode intact in z-design and z-work
			t.expect(
				has(section(read("z-nile/skills/z-design/SKILL.md"), "Guess mode"), "**Guess (prep) G<n>**")
			)
				.toBe(true)
			t.expect(
				has(
					section(read("z-nile/skills/z-work/SKILL.md"), "Guess mode"),
					"Never guess under `./zn dispatch`"
				)
			).toBe(true)
			-- Headless pointer intact in z-idea, z-design, z-code
			for _, name in { "z-idea", "z-design", "z-code" } do
				t.expect(
					has(
						section(read(`z-nile/skills/{name}/SKILL.md`), "Headless (under `./zn dispatch`)"),
						HEADLESS_POINTER
					)
				).toBe(true)
			end
			-- Lessons pointer intact in all 8 in-scope skills
			for _, name in
				{
					"z-idea",
					"z-design",
					"z-ready",
					"z-work",
					"z-code",
					"zz-execute",
					"zz-review",
					"z-approve",
				}
			do
				t.expect(has(section(read(`z-nile/skills/{name}/SKILL.md`), "Lessons"), LESSONS_POINTER))
					.toBe(true)
			end
			-- Five unchanged in-scope files keep their own steps and sections
			t.expect(
				has(read("z-nile/skills/z-idea/SKILL.md"), "4. **Write the idea**: `./zn idea <id> --text")
			)
				.toBe(true)
			t.expect(
				has(
					read("z-nile/skills/z-work/SKILL.md"),
					"The ordering is `./zn work next`; this skill has none."
				)
			).toBe(true)
			t.expect(has(read("z-nile/skills/z-code/SKILL.md"), "There is no separate run protocol."))
				.toBe(true)
			t.expect(
				has(read("z-nile/skills/z-approve/SKILL.md"), "You are the owner's guide, not the approver.")
			)
				.toBe(true)
			local readme = read("z-nile/README.md")
			t.expect(has(readme, "\n## Intent\n")).toBe(true)
			t.expect(has(readme, "\n## How it should work\n")).toBe(true)
			t.expect(
				has(
					readme,
					"`./zn status <id> preparing` is refused, for a ticket captured since (one with an `idea:` key)"
				)
			).toBe(true)
		end
	)
end)
