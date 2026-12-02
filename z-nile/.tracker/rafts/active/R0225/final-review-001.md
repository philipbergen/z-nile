# Review 001: R0225 (final mode)
Inputs: commit 76b0dbba7 (code commit 325fd72a2), `git diff origin/main...HEAD`, `z-nile/.tracker/rafts/active/R0225/{R0225.md,check.sh,trace.md}`, `z-nile/.tracker/issues/active/d0499/{d0499.md,check.sh,guesses.md,idea-review-001.md,idea-refute-001.md,results.txt}`, `./zn capture d0499`, `z-nile/tests/acceptance/c0049/spec-isolation.spec.luau`, `z-nile/tests/acceptance/f0480/{path-dispatch,refresh-user,shared-cache}.spec.luau`

### F1 [medium] d0499's guesses.md G1 justifies `risk: easy` for an abandoned design instead of the actual spec-isolation override
Where: `z-nile/.tracker/issues/active/d0499/guesses.md:2`
Evidence: `guesses.md:2` records `- G1 (design, 2026-12-02): risk of d0499 Chose: easy Why: Splits the literal .cache/zn string in three f0480 acceptance specs per zz-test/spell-shared-cache-names-apart.` That describes the pre-idea-challenge approach rejected in `idea-review-001.md` F2. The actual design (`d0499.md:31-35`) and diff (`z-nile/tests/acceptance/c0049/spec-isolation.spec.luau:26-29,101-110`) do not touch any `f0480` acceptance spec; instead they override the promoted `c0049/spec-isolation.spec.luau` check by adding `zn = true` to `SHARED_BY_DESIGN`, exempting `.cache/zn` repo-wide.
Critique: `guesses.md` is the record the owner approves (`./zn guesses` / `./zn approve`). A rationale that cites an abandoned edit to three `f0480` specs hides the actual risk (`d0499` widens `SHARED_BY_DESIGN` in a promoted isolation spec) and leaves the `risk: easy` choice without truthful evidence. A tempted shortcut is to delete G1 or leave it unchanged because the code itself works, which either removes the risk record or leaves the owner approving a false premise.
Consequences: Rewriting G1's `Why:` to match the implemented change (exempting `zn` in `SHARED_BY_DESIGN` in `c0049/spec-isolation.spec.luau` following the `dispatch`/`watch-net`/`bin` precedent, trivially revertible, mitigated because `zn`'s cache is under `$HOME/.cache/zn`) makes the approval record accurate without changing `risk: easy` or triggering a re-prep. No code or test changes are required.
Recommendation: Update G1 in `z-nile/.tracker/issues/active/d0499/guesses.md` so its `Why:` accurately states what `d0499` changes and why `risk: easy` still fits (1-line `zn = true` addition to `SHARED_BY_DESIGN` plus unit test in `z-nile/tests/acceptance/c0049/spec-isolation.spec.luau`, matching existing `dispatch`/`watch-net`/`bin` exemptions and trivially revertible).
Lesson: z-design/spec-design-correspondence
Erred: z-design
Upstream: none

## Code mode checks
- **Correctness**: pass. Verified all three `f0480` specs (`path-dispatch.spec.luau:16`, `refresh-user.spec.luau:36`, `shared-cache.spec.luau:60-67`) only reference `.cache/zn` inside their own isolated fake `HOME` directories (`zn.fresh(...)`), and no other spec in the repository references `.cache/zn`. Ran `./zn check d0499` (1/1 criteria passed) and `z-nile/check.sh --affected` (`GATE PASSED (affected)` in 8.7s; 6 passed, 0 failed in `tests/acceptance/c0049/spec-isolation.spec.luau`).
- **Sequestration**: pass. `git fetch origin main && git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**'` returned no changes.
- **Weak tests**: pass. The new unit case (`spec-isolation.spec.luau:101-110`) exercises `sharedDirs` with two files referencing `.cache/zn/payload` and fails without `zn = true` in `SHARED_BY_DESIGN`; the repo-wide scan (`spec-isolation.spec.luau:120-135`) fails on the three `f0480` specs without it; `treats board and board-unit as different directories` guards against prefix over-matching. Deterministic, no wall-clock or randomness dependency.
- **Design adherence & scope fidelity**: pass for code vs `d0499.md` Short note and `./zn capture d0499` (title, Problem, Non-goals, Solution match capture commit `07cb1c1e` verbatim, and the diff implements the Short note exactly). Design-mode audit of `d0499` (unreviewed `risk: easy` short note) found only F1 (`guesses.md` G1 mismatch); the 1-line `SHARED_BY_DESIGN` exemption matches existing `dispatch`/`watch-net`/`bin` overrides and does not warrant raising `Level:`.
- **Architecture rules (`zz-arch`)**: pass. `--!strict` at line 1, alias requires only, pure `sharedDirs` helper over texts, no new scanning loops.
- **Performance**: pass. One boolean entry in `SHARED_BY_DESIGN` (O(1) lookup) and one in-memory unit test.
- **Repository safety**: pass. No changes to fences, hooks, `check.sh`, or scripts; new test is purely in-memory; no "Caught only by review" issues.
- **Everything in the first round**: checked the full diff, `trace.md` (`./zn trace R0225 --check` -> `ok: R0225`), all three `f0480` specs, `d0499.md`, `R0225.md`, `guesses.md`, and `check.sh` files.
- **Lessons**: searched `./zn lessons`; F1 repeats `z-design/spec-design-correspondence` (cited on F1). No new lesson files added in the diff.
- **Ruling line (11a)**: pass. No `shipped:` or `Ruled (user, ...)` lines added in the diff.
- **Bounded commands**: pass. No probes, loops, or commands added in the diff.
- **Overrides**: pass. `d0499.md:38` names `Overrides: z-nile/tests/acceptance/c0049/spec-isolation.spec.luau`, matching the only promoted acceptance spec modified by the diff.
- **Mutants**: not applicable (`d0499` is `risk: easy` with no `Mutants: mutants.md`, and the layer only touches a `.spec.luau` file).

## Judged criteria (final mode)
- None (`d0499.md` has no Judged criteria).

Verdict: changes
