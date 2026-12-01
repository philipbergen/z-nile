# Review 001: R0217 (final mode)
Inputs: afcbc9bc2 (c0495 change) at HEAD e77bc79a7; `git diff origin/main...HEAD`; trace.md filled, `./zn trace R0217 --check` ok; `./zn check c0495` AC1 PASS.

### F1 [low] The d0331 branch of the assertion is never exercised
Where: z-nile/tests/acceptance/f0399/on.spec.luau:322-327
Evidence: Against today's main only the `R0010 layer ` arm can be true; the `R0010: trace` arm cannot be shown to pass or fail until d0331 lands. A typo in that literal would pass the gate now.
Critique: Inherent to unblocking d0331 first; the design note says so openly. The literal is 12 characters, the same as `R0010 layer `, so the `string.sub(..., 1, 12)` bound is right for both. The tempting fix (a fixture faking d0331 output) would test the fake, not the engine.
Consequences: none; d0331's own gate runs this spec with the new wording and proves the arm.
Recommendation: no change; d0331's raft confirms the arm when it lands.
Erred: none
Upstream: none

## Code checks
- Correctness: stdout CR-stripped, start-of-text compared with `==` on both exact strings; other text (including mere "R0010 stays finished") fails. Stderr warning excluded, as the note explains. `./zn check c0495` passes; spec 5/5.
- Sequestration: the three-dot name-status diff over check.sh and acceptance paths lists nothing.
- Weak tests: only the d0331 arm is unprovable now (F1); the other f0420 assertions are untouched, so the negative case (`is built on R0010...` absent) remains.
- Design adherence: matches the short note exactly; only the one spec file changed. No production code touched.
- Architecture rules, Performance: not applicable (test-only change).
- Judged criteria: none.
- Repository safety: no new command, no fence file touched; the spec runs in its existing fixture.
- Everything in the first round: the rest of the diff is tracker bookkeeping (spend, results, trace); stylua --check clean.
- Lessons: none found that apply; no harvest lesson added.
- Ruling line: the diff adds no `shipped:` or `Ruled (user` line.
- Bounded commands: no process started by the diff; none unbounded.
- Overrides: the diff changes one promoted spec, `f0399/on.spec.luau`, and c0495's `Overrides:` names it with line 322. Matches.
- Mutants: c0495 is `risk: easy` and changed only a `*.spec.luau` plus bookkeeping; no `mutants.md` required.

## Design of the unreviewed ticket (c0495, short note)
The change is as small as the note says, the test (the spec itself via check.sh) proves the pre-d0331 arm, and the Risk line is accurate. It is a one-assertion edit to a test: easy fits. No Level line needed.

## Judged criteria (final mode)
- none

Verdict: approve
