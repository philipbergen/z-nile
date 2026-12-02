# Review 002: R0210 (final mode)
Inputs: HEAD 7075fc43a (finish commit 1a2ad980d, built on origin/main 24c153995); final-review-001.md, final-refute-001.md, harvest.md, trace.md; `git diff c973f9eb0 HEAD` for c0492.md, mutants.md, check.sh, the acceptance folder and trace.md; the code diff against the previous round's. Round 2: only the answers are checked. Reviewer: claude-opus-5-5.

## The answers to round 1
- 001 F1 (trace check): accepted. `./zn trace R0210 --check` printed `ok: R0210` at the start of this round, with origin/main at 24c153995, the layer's base. The `Commit:` line names the finish commit. I re-read every cell: the cited lines of c0492.md (21, 27, 146 to 148, 149, 151, 154), `.models.toml` (126, 141, 147), the fixture line 789 and the five spec lines hold what they are cited for. Round 1's F3 sentence moved c0492.md lines 41 and later by one, and the cells follow. I changed nothing in trace.md.
- 001 F2 (mutant rows): the three rows and the "not pinned" sentence were added, but two of the three rows do not die where they say. See F1 below.
- 001 F3 (Existing work): accepted. c0492.md:41 names f0421 and the R0143 branch and changes no outcome.

## origin/main moved again (not a finding)
After that passing run other sessions pushed tracker commits (R0214, R0215 and R0216 rafted and released; outside `.tracker/` only `z-nile/next` changed when I compared, and origin/main has moved again since). `./zn trace R0210 --check` now prints `table is stale (R0210/1/c0492 is not stacked on the layer below)` and the two `check.sh:12 did not run green for this stack` lines that follow from it. No line names a commit and no line faults a cell. This is main moving, as the lesson zz-review/not-stacked-is-main-moving says; the check itself passed in this round on the commit under review, so I don't raise it as a gap. The merge of the two tips is clean. `./zn done` still needs the layer stacked, so `./zn restack R0210`, `./zn finish c0492` as `./zn work next` asks, `Commit:` set to the new finish commit and `./zn trace R0210 --check` until `ok: R0210` come last before it.

### F1 [low] Two of the three mutant rows added for 001 F2 record `killed` by a spec that does not kill them
Where: z-nile/.tracker/issues/active/c0492/mutants.md, rows `R3 (activity)` and `R3 (fallback)`
Evidence: I ran the rows in a throwaway clone under `.cache` through `./zn run`, with a green control (55 passed). `R3 (fallback)` says `c0117/models.spec.luau` kills a changed `[fallback.kimi].model`: with `kimi-code-k9` it stays green (17 passed, 0 failed), and so does a changed `[fallback.grok].model`. `models-activities.spec.luau` is what kills them (kimi: `F4: AC24's oracle spelled out: today's roles and fallbacks, literally`; grok: `AC24: a legacy walk resolves each activity at each level ...` and one more). c0117/models kills only a changed `[fallback.agent].max_calls`. `R3 (activity)` says `models-activities.spec.luau` kills a change to "an `[activities.*]` entry", naming neither the entry nor a case: `[activities.design]` with `easy = "light"` and with `max_tokens = 3000001` both leave it green (36 passed), and only `[activities.code]` with `normal = "heavy"` reddens it (`AC27: the repository's own root file loads, ...`). All three activity mutants die in `agy-config` second case, because that case compares the whole `activities` table. The `R3 (non-agy CLI)` row is true.
Critique: the rules are guarded (every mutant tried dies in a spec that c0492's AC1 or AC4 runs, or in the affected gate), so no test is missing and the code is untouched. The record is wrong: `killed` is written for a run that does not give it, so the rows cannot have been run as written. Round 1's Recommendation listed the specs in the order that invited this mapping. The tempting fix is to change only the word in the result column.
Consequences: a tracker-only edit of two rows; no spec, check or trace cell moves.
Recommendation: row `R3 (activity)`: mutant `[activities.design].easy` set to `light`, killed by `acceptance/agy-config.spec.luau :: AC1: no non-agy CLI, activity, role, fallback or dispatch entry changes and root .models.toml stays xhigh-free`. Row `R3 (fallback)`: mutant `[fallback.kimi].model` set to `kimi-code-k9`, killed by `z-nile/tests/tooling/models-activities.spec.luau :: F4: AC24's oracle spelled out: today's roles and fallbacks, literally` (AC4), with `[fallback.agent].max_calls` by `c0117/models.spec.luau :: the root .models.toml resolves every model step, and a fallback carries the role's cap`. Run each once, through `./zn run`, before writing `killed`.
Erred: zz-execute
Upstream: zz-review

## Code mode checks (the lines this round touched)
- **Correctness**: the code diff outside `.tracker/` is byte-identical to round 1's (the two diffs hash the same, index lines aside). `./zn check c0492` passes 4/4 here. I did not rerun the affected gate in this round: no code line changed, and the refute records it green in `./zn finish` (661 passed).
- **Sequestration**: the only line is the generated `A acceptance/watch.txt`; check.sh and the specs are unchanged.
- **Weak tests, Design adherence, Architecture rules, Performance, Regressions and Overrides**: nothing in the round touches them; round 1's records stand.
- **Judged criteria**: none on the ticket.
- **Repository safety**: no guard, fence or hook touched. My clone was under `.cache` and is removed.
- **Everything in the first round**: F1 is about rows written in answer to round 1, which it could not have seen.
- **Lessons**: no lesson file was added; `./zn lessons --check` passes and harvest.md has one entry per round 1 finding, with round 1's step lines.
- **Ruling line**: none is added.
- **Bounded commands**: the round's edits start no process; my mutant runs went through `./zn run`.
- **Mutants**: see F1; the other rows were not changed in this round.
- **Raise check**: nothing is raised.

Verdict: approve
