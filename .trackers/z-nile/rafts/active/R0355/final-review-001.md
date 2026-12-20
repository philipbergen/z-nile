# Review 001: R0355 (final mode)
Inputs: fa92c01097 (`git diff origin/main...HEAD`; layer 1 `c0705` at `7ff3b8593b`, trace skeleton at `fa92c01097`; base `origin/main` is `c510f3226`), `R0355.md`, `R0355/check.sh`, `R0355/trace.md` (filled here; `./zn trace R0355 --check` prints `ok: R0355`), `c0705.md`, `c0705/check.sh`, `c0705/acceptance/narrowed.spec.luau`, `c0705/approval.md`, `c0705/results.txt`, `./zn capture c0705` (`6f0a2e6b087e67a2e0cdd11965c58dd040d8b254`).

Run here:
- `./zn sync --fetch`: `synced to c510f3226`.
- `./zn trace R0355 --check`: `ok: R0355` (exit 0).
- `bash z-nile/check.sh --affected`: `GATE PASSED (affected)` (`proof-cache: hit gate-affected (343823bac39e)`, 9.0s).
- `./zn check c0705`: `proof-cache: hit item-check c0705 (c3dcee073ae0)` (exit 0).
- `./zn check f0630`: `12/12 criteria passed` (exit 0).
- `./zn promote-check R0355`: `promote-check OK` (`proof-cache: hit promote-check R0355 (c1965c2eab0e)`).
- `./zn approve c0705 --check`: `c0705 approved 1df9cb2e0cf3fa461b8520d362856662a1dfebd34bca972fcb6d9874833f8694 at 2026-12-20T00:29:27Z by Phil Bergen`.
- `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'`: lists `A .trackers/z-nile/issues/active/c0705/acceptance/watch.txt` and `M .trackers/z-nile/issues/done/f0630/check.sh` (only `G=` digest updated to match the narrowed `godview.test.mjs`, declared in `Overrides:`, following `c0596`/`c0631` precedent).
- Bounded promoted-mode probe (`./zn run --time 30` copying `narrowed.spec.luau` outside `.trackers/` and running `ZN_SPEC_CACHE=off ZN_LUAU_SPECS=run lune run tests/run -- --require-assertions .cache/probe-promoted-c0705.spec.luau`): `1 passed, 1 failed` — fails on the second `it(...)` with `case made no assertion` (F1).

### F1 [high] Sequestered spec `narrowed.spec.luau` fails with `case made no assertion` once promoted out of `.trackers/`
Where: `.trackers/z-nile/issues/active/c0705/acceptance/narrowed.spec.luau:113-116`
Evidence: Lines 113–116 of `narrowed.spec.luau` define a standalone `it("no undeclared promoted acceptance spec, done check.sh, or z-nile/app file is changed", ...)` whose first lines are:
```lua
if not IS_SEQUESTERED then
	return
end
```
where `IS_SEQUESTERED = string.find(SELF, ".trackers/", 1, true) ~= nil` (line 19). Once `./zn done R0355` moves `narrowed.spec.luau` to `z-nile/tests/acceptance/c0705/narrowed.spec.luau`, `IS_SEQUESTERED` becomes `false` and the case returns with zero assertions. Running a copy outside `.trackers/` with `ZN_SPEC_CACHE=off ZN_LUAU_SPECS=run lune run tests/run -- --require-assertions .cache/probe-promoted-c0705.spec.luau` fails with:
`FAIL .cache/probe-promoted-c0705.spec.luau :: no undeclared promoted acceptance spec, done check.sh, or z-nile/app file is changed`
`case made no assertion (call t.expect(...).toX() or t.assert(...))`
(`1 passed, 1 failed, 1 spec files`).
Critique: `./zn done R0355` promotes `narrowed.spec.luau` into `z-nile/tests/acceptance/c0705/` and runs the newly promoted spec (it is added by this branch, so `luau_specs = "suspended"` does not skip it). Because `tests/run` fails any non-exempt, non-`.cache/` case that records zero assertions, `./zn done R0355` will roll back and fail (and `watch-net`'s `ZN_LUAU_SPECS=run z-nile/check.sh --full` would also go red). `c0705` was `risk: normal` with no design review, and prep's E4 only ran `./zn promote-check` (static/meta checks) and `./zn check c0705` (where `IS_SEQUESTERED` is `true`). The tempting fixes are editing `narrowed.spec.luau` on this execution branch (which breaks sequestration and invalidates `approval.md`) or inserting a dummy `t.expect(true).toBe(true)` (which is a vacuous pass).
Consequences: Because `narrowed.spec.luau` is sequestered, the execution branch cannot patch it. Raising `c0705` to `Level: risky` stops `R0355` cleanly so `./zn stop R0355` returns `c0705` to `design: draft` at `risk: risky`. In prep, either (a) fold the `if IS_SEQUESTERED then ... end` undeclared-file diff check into the first `it(...)` (matching `z-nile/tests/acceptance/c0635/narrowed.spec.luau`) and update `c0705.md`'s `## Test plan` to one case, or (b) keep the second `it(...)` and add a real non-vacuous `else` branch when promoted (for example, checking `pin.digest` on `done/f0630/check.sh` against `pin.joined` and `pin.without` mutants removing `pinned "$G" "$A/godview.test.mjs" AC5`). Either fix must be verified in prep's E4 with a bounded `--require-assertions` run on a copy outside `.trackers/` and pass a design review before re-readying.
Recommendation: Do not edit sequestered `narrowed.spec.luau` on this execution branch. Stop `R0355` (`./zn stop R0355` per `Level: risky` below), return `c0705` to `z-design` at `risk: risky`, fix `acceptance/narrowed.spec.luau:113-116` so every `it(...)` case runs real assertions when `IS_SEQUESTERED` is `false` (either fold the `IS_SEQUESTERED` diff guard into the first `it(...)` and update `## Test plan`, or add real `pin.digest`/`pin.joined`/`pin.without` assertions on `done/f0630/check.sh` in an `else` branch), verify promoted-mode execution with a bounded `lune run tests/run -- --require-assertions` probe on a copy outside `.trackers/`, and pass design review before re-readying.
Lesson: zz-test/no-vacuous-pass
Erred: zz-test
Upstream: z-design

## Code checks
- Correctness: the two-line deletion in `z-nile/tests/acceptance/f0630/godview.test.mjs:456-457` and the `G=` update in `.trackers/z-nile/issues/done/f0630/check.sh:22` are exact and pass `./zn check c0705`, `./zn check f0630` (12/12), and `z-nile/check.sh --affected`; however, `c0705`'s sequestered spec `narrowed.spec.luau:113-116` fails once promoted (F1).
- Sequestration: `git diff --find-renames=100% --name-status origin/main...HEAD -- '.trackers/**/check.sh' '.trackers/**/acceptance/**'` lists `A .trackers/z-nile/issues/active/c0705/acceptance/watch.txt` (written by `./zn finish`) and `M .trackers/z-nile/issues/done/f0630/check.sh` (only `G=` updated to match narrowed `godview.test.mjs`, declared on `Overrides:`, verified 12/12 by `./zn check f0630`, matching `c0596`/`c0631` precedent since `G=` hashes `godview.test.mjs` and cannot move on `main` beforehand). `c0705`'s own `check.sh` and `acceptance/narrowed.spec.luau` are untouched.
- Weak tests: F1 (`narrowed.spec.luau:113-116` makes zero assertions when promoted). The first `it(...)` in `narrowed.spec.luau` and both `check.sh` helpers (`run_stacked_ac5`, `run_f0630_godview_and_digest`) have real negative/mutant coverage.
- Design adherence: the diff matches `c0705.md` verbatim with zero deviations.
- Architecture rules: no `z-nile/app/`, `z-nile/go/`, or guard code changed; `narrowed.spec.luau` begins with `--!strict` and uses `@lune/*` and `@tests/lib/*` aliases only.
- Performance: test-only 2-line deletion and 1-line digest update; zero runtime or gate overhead.
- Judged criteria: none (`c0705` has no Judged criteria).
- Repository safety: `c0705/check.sh` writes only to `$PWD/.cache/c0705-stacked-$$` and removes it; `narrowed.spec.luau` is read-only; no repository guard weakened.
- Lessons: `lessons_harvest = "suspended"` in `origin/main:z-nile/settings.toml`; F1 repeats `zz-test/no-vacuous-pass`.
- Ruling line: none added in the diff.
- Bounded commands: no unbounded process added in the diff; prep experiments E1–E3 ran through `./zn run --time`.
- Regressions and Overrides: `grep -rlF "godview.test.mjs" z-nile/tests/acceptance .trackers/z-nile/issues/done/` confirms only `z-nile/tests/acceptance/f0630/godview.test.mjs` and `.trackers/z-nile/issues/done/f0630/check.sh` are affected, and both are declared on `Overrides:`.
- Mutants: `mutants = "suspended"` in `origin/main:z-nile/settings.toml`.
- Comprehension goldfish: capture, design, and diff align end to end on the 2-line AC5 narrowing and `G=` digest update; `trace.md` notes the vacuous `c0705:AC4: none` / `c0705:AC5: none` rows derived from empty `### Judged` / `### Observed` sections.
- Evidence verification: `./zn trace R0355 --check`, `bash z-nile/check.sh --affected`, `./zn check c0705`, `./zn check f0630`, `./zn promote-check R0355`, and `./zn approve c0705 --check` all reproduced here; E4 missed the promoted-mode runtime failure (F1).
- Code simplification: nothing to flag in the diff.
- Unreviewed design (`c0705`, `risk: normal`, no `design-review-NNN.md`): judged against Design mode checks 0–12 — capture fidelity, Overrides, Touched modules, Non-goals, Chore checklist, and `check.sh` are sound, except `acceptance/narrowed.spec.luau:113-116` breaks on promotion (F1), which cannot be repaired in execution and warrants raising `c0705` to `risky` for design review.

## Judged criteria (final mode)
None: `c0705` has no Judged criteria.

Level: risky
Verdict: changes
