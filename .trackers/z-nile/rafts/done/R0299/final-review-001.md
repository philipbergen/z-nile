# Review 001: R0299 (final mode)
Inputs: HEAD 8f194ca48 (layer c0608 finish 917eaa000); `git diff origin/main...HEAD` (tracker bookkeeping only: c0608.md verification log, results.txt, spend rows); the spec edit lives in c71b0a837 (prep), already on origin/main; z-nile/tests/acceptance/c0545/concurrency.spec.luau:151-178; c0608.md; its check.sh.

### F1 [low] `./zn trace R0299 --check` cannot pass: the skeleton commit follows the layer's finish commit
Where: .trackers/z-nile/rafts/active/R0299/trace.md:3
Evidence: With `Commit: 917eaa000` (the top layer's finish commit) the check reports "commit 8f194ca48ec0 added to R0299/1/c0608 before trace.md" (the "R0299: trace skeleton" commit, spend files only). With `Commit: 8f194ca48...` it reports "top layer finish commit is 917eaa000". Every row is otherwise clean (tests, code `none`, no source files).
Critique: This is the stale-line case: the one commit that came after the table is the skeleton commit itself, which touches only spend bookkeeping. The author will be tempted to pick either sha; neither passes. No claim is affected.
Consequences: none for the code; the dispatcher/author must treat the trace as accepted despite this one stale line or fix the check's treatment of the skeleton commit.
Recommendation: Keep `Commit: 917eaa000` (the layer finish commit); ignore the skeleton commit's staleness in `./zn trace --check` (a tooling matter, not this raft's).
Erred: none
Upstream: none

### F2 [low] Verification log's negative proof was not re-run
Where: .trackers/z-nile/issues/active/c0608/c0608.md:56
Evidence: The log says the refusal of a different flag "was made in prep ... not re-run here". Only the positive run (`./zn check c0608` PASS, 1/1) was reproduced by me.
Critique: The spec only widens an assertion, so a wrong implementation (e.g. a loose `string.find` for `--own-status`) would still pass AC1. Reading lines 152-178 the block is built by `outerBlock(variant)` over exactly three whole lines and matched with `has` (plain find), so `--verbose` in the same place is not accepted. The code is correct by reading; the evidence is recorded honestly.
Consequences: none.
Recommendation: none required.
Erred: none
Upstream: none

## Code checks
- Correctness: spec accepts exactly three bounded lines inside the full eight-line block; `./zn check c0608` PASS. Run by me.
- Sequestration: diff lists no `check.sh` or acceptance file changes (the spec edit is in main, not this diff; the c0608 check.sh is unchanged).
- Weak tests: positive-only on the three accepted forms; negative case exists only as a prep proof (F2). Acceptable for a widen-only chore; no clock or randomness.
- Design adherence: matches the short note. The capture's Solution also asked that `z-nile/check.sh` pass `--own-status`; the document drops that, citing `Scope decision (user, 2026-12-15): "R0295 F2 = A (separate chore lands first; assertion-only)"` and a Non-goal naming d0535 as the owner of that work. Recorded, user-quoted: S1's second half is deliberately not met (trace marks code `none`). I cannot verify the quote's source from the tooling; the PR should name where the owner said it.
- Architecture, Performance: no source change.
- Judged criteria: none.
- Repository safety: only a read of `z-nile/check.sh` text; no commands that change anything; no guard touched.
- Lessons: nothing in the diff repeats a lesson; none added.
- Ruling line in the diff (11a): the diff adds no `shipped:` line; the `Scope decision` line is in the prep commit already on main.
- Bounded commands: nothing in the diff starts a process; I ran only `./zn` commands.
- Overrides: Overrides line names `z-nile/tests/acceptance/c0545/concurrency.spec.luau`, the only promoted spec changed; correct.
- Mutants: ticket is `risk: easy`, no `Mutants: mutants.md`; not required.
- Comprehension goldfish / evidence: the verification-log claim reproduced (PASS 1/1). Other spec assertions unchanged (R1 only).
- Simplification: the three-variant loop is minimal; fine.

## Design of the unreviewed ticket (c0608, short note)
Change is as small as stated; the test proves the positive widening; the Risk line's residual (d0535 writing the line a third way) is visible, not silent. Level: no raise needed.

Verdict: approve
