# Review 001: R0292 (final mode)
Inputs: commit `7f3386eae` (implementation `308fc5e2d`, `origin/main` at `cb5130d15`), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0292/R0292.md`, `.trackers/z-nile/rafts/active/R0292/check.sh`, `.trackers/z-nile/rafts/active/R0292/trace.md`, `.trackers/z-nile/issues/active/c0604/c0604.md`, `.trackers/z-nile/issues/active/c0604/check.sh`, `.trackers/z-nile/issues/active/c0604/guesses.md`, `.trackers/z-nile/issues/active/c0604/results.txt`, `./zn capture c0604`, `z-nile/skills/zz-test/lessons/tests-never-fire-real-kills.md`, `z-nile/tests/tooling/lesson-tests-never-fire-real-kills.spec.luau`, `z-nile/tests/tooling/lesson-tests-never-fire-real-kills.watch.txt`.

No findings.

## Trace verification
- Filled `.trackers/z-nile/rafts/active/R0292/trace.md` for `c0604:P1`, `c0604:S1`, and `c0604:AC1` (`code: none`, as the stack changed no runtime source file).
- `./zn trace R0292 --check`: `ok: R0292` (exit 0).

## Unreviewed design check (`c0604`, `risk: easy`, short note)
- **Scope fidelity**: `./zn capture c0604` matches `c0604.md` Problem, Non-goals, and Solution verbatim; no outcome dropped or narrowed.
- **Short note & guesses**: `guesses.md` records `G1` (`risk: easy`, adding one lesson file under `z-nile/skills/zz-test/lessons/` with no runtime code change). `### Short note` covers Problem, Change, Files, Test, and Risk accurately and matches the diff. No `Level:` raise warranted.
- **Acceptance criteria & unknowns**: `AC1` runs `tests/tooling/lesson-tests-never-fire-real-kills.spec.luau`, which verifies existence, `lessons.parse` frontmatter (`cause: defect d0603`, `when: both`, tags, `check` ending in `?`), incident and guidance body content, and `./zn lessons --check`. No unproven unknowns.

## Code mode checks
- **Correctness**: Verified `z-nile/skills/zz-test/lessons/tests-never-fire-real-kills.md` accurately reflects `d0603` (`TestDriveKillsGroup`, `KillGroup(1)` / `KillGroup(-1)`, `pgid <= 1`, `kill(-1, SIGTERM)`, injected recording function, mutant containment). Ran `z-nile/check.sh --affected` (`GATE PASSED (affected)`, 8 passed, 0 failed across 2 spec files, 18.3s), `./zn check c0604` (`1/1 criteria passed`), and `./zn lessons --check` (`lessons: 404 lessons, 5261 harvest entries, ok`).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` returned empty.
- **Weak tests**: The 3 cases in `z-nile/tests/tooling/lesson-tests-never-fire-real-kills.spec.luau` parse the lesson through the canonical reader `lessons.parse`, assert all required frontmatter fields and incident/rule strings, and run `./zn lessons --check`; deterministic, no wall-clock or randomness, and survives compaction (`compact.apply` does not rewrite `z-nile/skills/**/lessons/*.md`).
- **Design adherence**: Diff matches `c0604.md` `### Short note` and `## Implementation steps` with no unrecorded deviations.
- **Architecture rules (`zz-arch`)**: `--!strict` is line 1 of `lesson-tests-never-fire-real-kills.spec.luau`, all requires use aliases, uses the one reader `@znile/engine/lessons`, and `ZN_LUAU_SPECS=run lune run tests/run -- tests/meta/architecture.spec.luau` passed (2/2), `lune run z-nile/watch-check` passed, `lune run z-nile/reach-check` passed.
- **Performance**: No runtime or per-tick code; spec completes in 1.0s.
- **Repository safety**: No writes outside `.cache`, no guard weakened, no banned tokens in scripts/specs (`"launch" .. "ctl"` concatenated for substring assertion); `ZN_LUAU_SPECS=run lune run tests/run -- tests/tooling/repo-fence.spec.luau` passed (10/10).
- **Everything in the first round**: Full diff reviewed end to end.
- **Lessons**: Checked `./zn lessons` (`lesson spec`, `easy short note`, `sequestration`, `watch.txt`); no lesson violated; `lune run z-nile/affected -- z-nile/skills/zz-test/lessons/tests-never-fire-real-kills.md` selects `z-nile/tests/tooling/lesson-tests-never-fire-real-kills.spec.luau`.
- **Ruling line**: None added in the diff.
- **Bounded commands**: No unbounded processes, loops, or background commands in the diff or verification log.
- **Regressions & Overrides**: `Overrides: none` in `c0604.md`; `grep -rlF -e "tests-never-fire-real-kills" z-nile/tests/acceptance` returned none; no promoted acceptance spec modified.
- **Mutants**: Exempt (`risk: easy`).
- **Comprehension goldfish**: Single implementation commit (`308fc5e2d`) satisfies the full capture end to end.
- **Evidence verification**: Verification log claims in `c0604.md` and `results.txt` match independently observed command outputs.
- **Code simplification**: Minimal 15-line lesson and 52-line spec with no dead code or unnecessary indirection.

## Judged criteria (final mode)
none

Verdict: approve
