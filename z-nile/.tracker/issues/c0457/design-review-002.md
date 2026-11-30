# Review 002: c0457 (design mode)
Inputs: prep worktree `prep-single-source-skill-boilerplate` at f7e92ea73 plus its uncommitted `c0457.md`, `check.sh`, `guesses.md`, `harvest.md`, `acceptance/boilerplate.spec.luau`, `experiments/{proto.py,mutants.sh,prototype.patch}`; `design-review-001.md` and `design-refute-001.md`; `origin/main` a089b51ed; `origin/proto-c0250` b63d94f50 and `origin/proto-c0252` 816ce819a (their Headless sections, and the self-references in them); the sequestered specs of c0250 (`acceptance/docs.spec.luau` AC12, `HEADLESS` and `OLD_HEADLESS`), c0252 (AC13), c0394 (`docs.spec.luau` Lessons case) and c0291; `./zn rounds c0457 --kind design` (round 2 of at most 5). `git apply --check experiments/prototype.patch` applies cleanly to the tree. I did not re-run the spec or the mutants.

Round 1's answers, ruled:
- F1 accepted as the rule: one section, a shared core, `In <steps>` paragraphs. All eight AC3 core phrases are present in z-design's and z-ticket's Headless sections on `origin/main`, `origin/proto-c0250` and `origin/proto-c0252` (checked with grep), so AC3 does not pin text c0250 removes. The parts of the fix that were never run are F2 and F3 below.
- F2 accepted: the Overrides line names the four dependency specs, and `depends_on` has c0252 and c0394. The ordering cost is not "recorded as guess G2" (F6), and AC6 does not run the four dependency specs (F5).
- F3 accepted. AC1's phrases are kept by c0394's sequestered case (`"- **A subagent** ("`, `"lessons/<slug>.md"`, the search sentence), and c0394 does not override c0115, so the real-folder sentence also stays.
- F4 accepted for "as this skill says". The new list of self-references is wrong about "below" (F3).
- F5 accepted.
- F6 only partly done: the prototype ran, but only in today's one-paragraph form (F2). The scripts it keeps write to the real checkout (F1), and AC5's "now body-scoped" is not what the spec does (F4).
- F7 accepted.

### F1 [high] `experiments/mutants.sh` and `proto.py` edit the real checkout in place, and Implementation step 4 tells the executor to run `mutants.sh` in its raft worktree
Where: `experiments/mutants.sh:3,11-21`; `experiments/proto.py` (relative `open(f, "w")` over `glob("*/skills/*/SKILL.md")`); c0457.md Implementation steps 4; E4
Evidence: `mutants.sh` first runs `cd "$(git rev-parse --show-toplevel)"`. It then rewrites tracked skill files in that checkout with `open(f, "w")`, keeps its backup in the shared `/tmp/mut457.bak`, and restores with `cp` only after the spec run returns. `proto.py` writes every `*/skills/*/SKILL.md` relative to wherever it is started. Step 4 says "Re-run `experiments/mutants.sh` on the merged tree", which is the executor's raft worktree. Suppose the spec run hangs and is killed, or a second run (another session, or a retry) overwrites `/tmp/mut457.bak`. The mutant then stays in the worktree, and zz-execute's `git add -A` commits it. E4 does not say which bounded command the prototype and mutants ran under, and neither script is started through `./zn run --time`.
Critique: zz-review design item 9: a script in this raft that changes the repository outside a `.cache/<unique>` fixture is high. The script was added to answer round 1's F6, so round 1 could not have seen it. The tempting fix is a `trap` that restores the file on exit. A trap does not run on SIGKILL, and it still leaves `/tmp` shared between runs.
Consequences: To run in a fixture, the scripts need a tree that contains the spec, the registry (`projects.load`), the skills and `tests/run`, plus its own git repository, because the spec calls `git rev-parse --show-toplevel`. The fixture name must be unique to the run. The scripts must take no path argument that names where to work.
Recommendation: Make both scripts build their own fixture: `.cache/c0457-mutants-$$/`, filled with `git archive HEAD | tar -x`, then `git init` and one commit as `c0457@example.invalid`. Have them `cd` into it before any write, keep every backup inside it, run the spec there, and remove the fixture at the end. Have them refuse to run when the working directory is not inside that fixture. Run both through `./zn run --time 600 -- ...`. Name that command in E4 and in step 4.
Lesson: z-design/prep-experiments-run-in-standalone-clones
Erred: z-design
Upstream: none

### F2 [medium] The two-paragraph section that is the Design's rule for the executor's day was never built or run, though both dependency prototypes exist
Where: c0457.md E2, E4, Rules and mutants ("The `run` rows ran on the prototype on today's `main`"); `experiments/proto.py`; `experiments/mutants.sh` M6 and M7
Evidence: `proto.py` builds only the one-paragraph form: `head.replace("When `ZN_DISPATCH=1` is set you run", "In z-idea, z-design, z-raft and z-code, when ...", 1)`. On `origin/proto-c0252`, z-ticket's Headless section (md5 cfc0d603) differs from the identical z-design, z-raft and z-run sections (ed50064e). So the form the Design prescribes, `In z-idea (a capture, no item to block): ...` plus `In z-design, z-raft and z-code: ...`, was never produced, and AC3's line-by-line paragraph parse (`string.gmatch(h, "[^\n]+")`, the head up to the first `:`) never ran on it. Each section is two lines, one long paragraph. Splitting it into a core and two step paragraphs is a real edit that the prototype did not try. M7's search string `"In z-idea, z-design, z-raft and z-code, when"` does not occur in that form. On the merged tree `t.replace` changes nothing, and the run prints no FAIL line, the same output a surviving mutant prints. The refutation says the dependencies "have not landed", but round 1 asked for the prototypes merged, not landed. `origin/proto-c0250` and `origin/proto-c0252` exist, and the E2 hashes are copied from round 1 ("the review reported these"), not re-run.
Critique: This was round 1's recommendation (F1 and F6), and the answer left it for the executor's Phase 1. A defect it would have found is F3. The tempting fix is to keep deferring it, but an executor who finds AC3 red on the split form cannot edit the sequestered spec.
Consequences: The mutants need search strings for the split form. A mutant whose replace changes nothing must fail loudly, so that a mutant that never applied cannot be read as one that survived.
Recommendation: In the F1 fixture, merge `origin/proto-c0252` (it carries c0250). Extend `proto.py` to write the two-paragraph section from that merged text. Run `boilerplate.spec` and the c0250, c0252, c0117 and f0399 specs green as the overrides describe them. Give M6 and M7 search strings for the split form, M7 dropping the `In z-idea (...)` paragraph. Make `mutants.sh` exit non-zero when a replace is a no-op. Record the md5s and results in E2 and E4, and mark the rows `run` against that tree.
Lesson: z-design/quote-other-preps-before-promising
Erred: z-design
Upstream: none

### F3 [medium] The new self-reference list tells the executor to rewrite "below" in c0250's text, but every "below" in the moved section means the stacked layers, and c0250 and c0252 pin those words
Where: c0457.md Design, zz-rules bullet 3 ("'here' in c0252's `./zn done` sentence and 'below' in c0250's text name the step or the section"); c0252 override bullet
Evidence: On `origin/proto-c0252`, the Headless section's only "below"s are "Under `./zn dispatch`, do not run `./zn done`: the dispatcher lands the layers below (c0252)." (c0250's `HEADLESS` part, docs.spec.luau:74) and "the dispatcher lands the green layers below the Layer, then files the block" (c0252). Both mean layers, not a section. The one section-sense "below" is z-raft:41, "(the Headless paragraph below says how)", which is outside the Headless section, and the Checklist's "Restated rules" bullet already covers it. The section also has a second "here", "`./zn block` here only leaves a request: stop after it" (c0252 AC13 pins it), which the list leaves out.
Critique: An executor that follows the bullet rewrites a pinned rule and then "fixes" c0250's override spec to match, so the override no longer pins c0250's words. The tempting fix is to delete the word "below". The two "here"s still need a ruling: they mean "under the dispatcher", and a step name would be wrong, because both item steps and the capture carry them.
Consequences: The list has to be exact, taken from the merged prototype (F2). The c0252 override has to say whether its two `here` sentences are kept word for word.
Recommendation: Replace the bullet with the exact list: "(zz-rules skill, Dispatch)" becomes "(the Dispatch section above)", and "as this skill says" becomes "as the skill of your step says". Both "here"s stay word for word, so the c0252 override reads them unchanged from the item-steps paragraph. The layer-sense "below"s stay. z-raft:41's "the Headless paragraph below" becomes "the Headless section of zz-rules". Add a sentence to AC3, or an assertion with a mutant row: c0250's `HEADLESS` part "the dispatcher lands the layers below (c0252)" is in zz-rules' section.
Erred: z-design
Upstream: none

### F4 [medium] AC5 no longer checks that a pointer skill keeps no full copy, and the refutation's "now body-scoped" is not what the spec does
Where: `boilerplate.spec.luau` AC5 cases (lines 135-153); c0457.md AC5, Test plan line 151; refutation F6
Evidence: The first AC5 case now asserts only that no other skill has a `## Headless` heading. Nothing checks a body or the rest of the file. Take an implementation that writes the pointer under both headings and pastes the old Headless text under a new `## Dispatch notes` heading in z-design. AC2 and AC4 pass, since they read only the two section bodies, and AC5 passes too, so the Solution's "the only full copy" is unmet. The Test plan still names a case that no longer exists: "AC5: no other skill has Headless text, and no pointer skill keeps the full rules". A whole-file check does not need z-design §5's `questions.md` phrase. "Never decide what you would ask the user, and never guess a ruling.", "give that one command a two-hour timeout" and "A lesson goes to the step that erred" appear outside the two sections in no skill on `origin/main` or `origin/proto-c0252` (checked with grep over every `*/skills/*/SKILL.md`).
Critique: The F6 fix dropped the check instead of re-aiming it. Round 1's recommendation, "narrow AC5's absence check to the Headless section's own text", was ambiguous enough to allow that. The tempting fix is to scope the check to the two sections, which AC2 and AC4 already cover.
Consequences: The phrases must stay absent outside zz-rules on the merged tree. A later skill that legitimately quotes one would need the spec changed, which is the intended friction.
Recommendation: Add to the first AC5 case, keeping its name, or to AC2/AC4: no non-zz-rules skill's whole text contains any of those three phrases. Add a mutant row: the Headless text copied under another heading in z-design. Make the AC5 criterion say so, and fix the Test plan's case names.
Erred: z-design
Upstream: zz-review

### F5 [medium] AC6 still runs five of the nine overridden specs, and the "five"/"six" counts around it were not updated
Where: `check.sh:35`; c0457.md AC6, Test plan ("the five changed promoted specs"), Checklist "Overrides: the five above", Regression guard "At risk: the six docs specs"
Evidence: The Overrides line now names nine promoted specs. check.sh's AC6 runs c0111, c0115, c0117, c0136, f0399 and c0191, and none of `c0291/notes-docs`, `c0394/docs`, `c0250/docs`, `c0252/docs`. The Design itself says the affected selector does not list specs that read the skills by a directory walk. c0394's `skillDocs()` and c0291's AC4 are such walks, so `--affected` can miss them too. An override edit that drops c0394's "No lead opens an issue for a lesson." check, or c0291's note-sentence check, then passes `./zn check c0457`. check.sh is sequestered, so the executor cannot add them.
Critique: This was introduced by the F2 fix. The tempting fix is to change the counts in the prose and leave check.sh alone.
Consequences: Before their items land, those four paths do not exist, so AC6 is red until then. That matches `depends_on`, which already blocks c0457 until they land.
Recommendation: Add the four promoted paths (`tests/acceptance/c0291/notes-docs.spec.luau`, `tests/acceptance/c0394/docs.spec.luau`, `tests/acceptance/c0250/docs.spec.luau`, `tests/acceptance/c0252/docs.spec.luau`) to check.sh's AC6 and to the AC6 criterion and its label. Make every count say nine.
Lesson: z-design/spec-design-correspondence
Erred: z-design
Upstream: none

### F6 [medium] The ordering cost the refutation says is "recorded as guess G2" is not in `guesses.md`
Where: `guesses.md` (G1 only); c0457.md Checklist "Existing work" ("a cost the owner sees at approval, recorded as a guess"); refutation F2
Evidence: `guesses.md` holds only G1, the risk level. `depends_on` now makes c0457 wait for c0291, c0394, c0250 and c0252. Through them it also waits for c0248, c0251, d0331, c0369, c0117, c0256, c0263, and for c0455's c0458. No guess records this choice, the alternative (land c0457 first, and the four dependency designs re-pin against the pointers), or what each costs.
Critique: Design mode: a judgement call with no guess is a finding, and the owner sees guesses at approval. The tempting fix is a one-line G2 that names the chain without the alternative.
Consequences: none
Recommendation: Add G2 in the file's format: what was chosen (land last, after the five dependencies), why, the full chain it waits on, the alternative (land first, plus the edits that alternative forces in c0291, c0394, c0250 and c0252's sequestered specs, which their own preps would have to make), and what each costs.
Erred: z-design
Upstream: none

### F7 [low] Small inaccuracies in the revised lines
Where: c0457.md E4 ("29 skill files"), Design line 69 ("reads the moved text.Each"), Implementation step 1 (reads "c0291, c0250 and c0252's landed text", leaving out c0394), AC1 ("the role bullets ... are not pinned here", while AC1 pins `- **A subagent** (`); `check.sh:12` ("# # boilerplate.spec")
Evidence: `prototype.patch` has 26 `diff --git` entries (zz-rules plus 25 pointer skills), not 29. The other items are quoted above.
Critique: These mislead an executor who reads the documents literally, for example when reading the dependency texts in Phase 1.
Consequences: none
Recommendation: Say 26 files. Add the missing space. Add c0394 to step 1. Say AC1 pins the subagent bullet, which both c0291 and c0394 keep. Drop the stray `#`.
Erred: z-design
Upstream: none

Verdict: changes
