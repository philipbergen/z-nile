# Review 001: R0241 (final mode)
Inputs: commit `96da15c7812e1c7e081986f65d7ce98950868a3e` (top layer finish `169ee2c6f9ef3546fd90da2c21cfc91648d46abd`), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0241/{R0241.md,check.sh,trace.md}`, `.trackers/z-nile/issues/active/c0510/{c0510.md,check.sh,guesses.md,approval.md}`, `./zn capture c0510`, `z-nile/tests/acceptance/c0072/land.spec.luau`.

## Traceability
- Filled `.trackers/z-nile/rafts/active/R0241/trace.md` and verified mechanically with `./zn trace R0241 --check` (`ok: R0241`).
- Substance check: every claim (`c0510:P1`, `c0510:S1`, `c0510:AC1`..`AC3`) maps to `c0510.md`'s short note / acceptance sections and `.trackers/z-nile/issues/active/c0510/check.sh:12`. The stack changes no production source files (`## Source files` is empty and `code` is `none`), and the only non-tracker change in `git diff origin/main...HEAD` is `z-nile/tests/acceptance/c0072/land.spec.luau`.

## Unreviewed design check (`c0510`, `risk: easy`)
- **Scope fidelity**: compared `./zn capture c0510` (commit `fa8d7f3c99b72545f4232d2487e9c5650fe676e1`) against `c0510.md`. Title, Problem, Non-goals, and Solution match the capture verbatim; the short note and `AC1` cover the full captured outcome without narrowing.
- **Short note & guesses**: `### Short note` (Problem, Change, Files, Test, Risk) matches the diff. `guesses.md` records `G1` (`risk: easy`) with clear rationale and human approval in `approval.md`. No unrecorded judgement calls.
- **Risk level**: `c0510` is genuinely `easy` (a 23-line helper replacing 4 lines in one spec, no production code, guards, gate, or data move touched). No `Level:` raise is warranted.

## Code checks
1. **Correctness**: `expectLandedFiles(before, id)` in `z-nile/tests/acceptance/c0072/land.spec.luau` checks that `.trackers/pickman/issues/{id}/{id}.md` is present (`sawDoc == true`) and that every other line in `git diff --name-only before main` is a direct child `.tsv` file under `.trackers/pickman/issues/{id}/spend.d/` with a non-empty stem (`#rest > 4`) and no nested `/` (`string.find(rest, "/", 1, true) == nil`). Empty diffs, missing `{id}.md`, other issues' `spend.d/*.tsv`, `.tsv` with empty stem, nested paths, and unrelated files all fail. Verified `./zn check c0510` (1/1 criteria passed), `z-nile/check.sh --affected` (`GATE PASSED (affected)`), and inspected the fixture's `origin.git` log confirming `spend.d/*.tsv` was committed alongside `{id}.md` in the run.
2. **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` produced no output; no sequestered files were modified.
3. **Weak tests**: `expectLandedFiles` asserts on git's committed diff in `origin.git`, preserves negative rejection of any unexpected path, and introduces no wall-clock or randomness dependency.
4. **Design adherence**: matches `c0510.md` exactly; both assertions (`land pushes one commit...` and `land merges what others pushed meanwhile...`) are updated, while `cmd.land` and the `land retries a lost race` case remain untouched per Non-goals.
5. **Architecture rules**: strict Luau (`--!strict`), clean local helper avoiding duplication, no new requires or production code changes.
6. **Performance**: O(k) string scan over the 1-2 lines of `diff --name-only` inside an acceptance spec; negligible.
7. **Judged criteria**: none (`### Judged` is `None.`).
8. **Repository safety**: `expectLandedFiles` only invokes `git(origin, { "diff", "--name-only", before, "main" })` on the fixture's bare repo under `.cache/c0780-land`; no writes outside `.cache`, no guard weakened.
9. **Everything in the first round**: full diff (`git diff origin/main...HEAD`), `c0510.md`, `R0241.md`, `check.sh`, and `land.spec.luau` inspected in full; no issues found.
10. **Lessons**: searched `./zn lessons`; no repeated lesson defect, and no new lessons added.
11. **Ruling line**: no `shipped:` or `Ruled (user, ...)` lines added in the diff.
12. **Bounded commands**: no unbounded commands or background processes introduced in the diff, `check.sh`, or design.
13. **Regressions and Overrides**: `c0510.md` declares `Overrides: z-nile/tests/acceptance/c0072/land.spec.luau`, and `c0510` is a `chore`. Verified `lune run z-nile/affected -- z-nile/tests/acceptance/c0072/land.spec.luau` (`c0049/spec-isolation.spec.luau`, `c0072/land.spec.luau`) and `grep -rlF -e land.spec.luau z-nile/tests/acceptance` (`c0239/docs.spec.luau` only declares ownership, unaffected).
14. **Mutants**: exempt (`risk: easy`, and the layer only changed a `*.spec.luau` file and `.trackers/` bookkeeping).

## Judged criteria (final mode)
- None.

Verdict: approve
