# Review 001: R0298 (final mode)
Inputs: diff origin/main...HEAD at 044fac77b (c0606 only: one assertion and comment in `z-nile/tests/acceptance/c0488/treehash.spec.luau`, plus tracker bookkeeping); `trace.md` filled, `./zn trace R0298 --check` prints `ok: R0298`; `./zn check c0606` passes (1/1).

### F1 [low] The assertion reads line 2 of the log, so it also depends on the log's line order
Where: z-nile/tests/acceptance/c0488/treehash.spec.luau:250
Evidence: `string.split(gateLogText(), "\n")[2]` is the second gate run only while `runDone` empties the log first (line 129) and the stub appends exactly one `gate: <args>` line per run (line 31). Both hold today. If the stub ever logged another line, the assertion would compare the wrong line and fail loudly (it cannot pass wrongly, because an empty or other line is not equal to either accepted string).
Critique: This is a fail-closed coupling, and the design's Risk line records it. No fix is needed.
Consequences: none
Recommendation: none; leave as is.
Erred: none
Upstream: none

## Checks (Code mode, applied to the whole diff)
- Correctness: the second gate line must equal `gate: --affected` or `gate: --affected --base {fb1}`. A missing second run (`""`), a wrong base or any other command fails. The Solution asks for exactly that. I ran `./zn check c0606` and it passed.
- Sequestration: `git diff --find-renames=100% --name-status origin/main...HEAD -- '.trackers/**/check.sh' '.trackers/**/acceptance/**'` lists nothing. c0606's `check.sh` is unchanged. The edited spec is the promoted spec the ticket exists to change, and it is named on `Overrides:`.
- Weak tests: the check has a negative case, since the design's Risk line records a run with `--base deadbeef` failing. It uses no wall clock and no randomness. It asserts on the gate's argument line, which is the behaviour the ticket pins. I did not re-run the `deadbeef` mutant myself; I relied on the design's record and my reading of the code.
- Design adherence: the code matches the short note word for word (assertion and reworded comment). No other assertion changed.
- Architecture rules, Performance: not applicable (test-only change, one string split).
- Judged criteria: none (AC1 is Checked).
- Repository safety: no guard file changed. The spec runs in its existing `.cache` fixtures, and the diff adds no command that changes the real repository.
- Everything in the first round: the whole diff is one assertion, a comment, the Verification log line and the spend/results bookkeeping. Nothing else is in the diff.
- Lessons: I found no lesson that the change repeats.
- Ruling line in the diff: none added.
- Bounded commands: the diff starts no process. The author's `./zn check c0606` is a check.
- Regressions and Overrides: the only promoted spec changed is `treehash.spec.luau`, named on c0606's `Overrides:` line. `Overrides: none` does not apply. The other pinned assertions are unchanged.
- Mutants: the ticket is `risk: easy` and changed only a `.luau` spec, so no `mutants.md` is required.
- Comprehension goldfish: Problem, Solution and AC1 are all met. Non-goal respected: `done.luau` is untouched.
- Evidence verification: the Verification log's `PASS AC1 ... 1/1` matches my own run. `results.txt` lists the spec cases.
- Code simplification: nothing to simplify. The change adds one local and one boolean expression.

## Design of the short-note ticket (c0606)
It has no design review, being easy. Judged with Design mode's checks. The change is as small as the note says: one assertion and one comment. The test is enough, because the spec runs with exact-match on the command. The Risk line is accurate. The ticket does not need more than its note, so no `Level:` line is raised.

## Judged criteria (final mode)
- None.

Verdict: approve
