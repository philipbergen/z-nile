# Review 001: R0409 (final mode)
Inputs: `409a275366bae0413c5b4fdae6dda191588545ac` (`HEAD` `354e5c95a9`), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0409/R0409.md`, `.trackers/z-nile/rafts/active/R0409/check.sh`, `.trackers/z-nile/issues/active/c0409/c0409.md`, `.trackers/z-nile/issues/active/c0409/check.sh`, `.trackers/z-nile/issues/active/c0409/guesses.md`, `.trackers/z-nile/issues/active/c0409/acceptance/paths_case_test.go`, `z-nile/tests/acceptance/c0246/paths.spec.luau`, `taste.md`, `z-nile/README.md`, `z-nile/settings.toml`.

## Summary of checks

### Code mode checks
- **Correctness**: Verified the diff in `z-nile/tests/acceptance/c0246/paths.spec.luau` (lines 211–234). After planting `pong/src/four/Sub/DEFAULT.PROJECT.JSON`, `fs.isFile('{BASE}/pong/src/four/Sub/default.project.json')` accurately probes the fixture filesystem's case sensitivity; `wantFour` expects `1` on case-insensitive disks and `0` (plus zero `src/four/Sub/` lines) on case-sensitive disks, while the four other nested-project fixtures remain unconditional and `makes Rojo read` stays `1` on both disks (`home.luau` lines 447–454). Ran `./zn check c0409` (pass), `ZN_LUAU_SPECS=run lune run tests/run -- tests/acceptance/c0246/paths.spec.luau` (16 passed, 0 failed), `ZN_LUAU_SPECS=run lune run tests/run -- tests/tooling/repo-fence.spec.luau` (10 passed, 0 failed), `stylua --config-path stylua.toml --check` (pass), `selene --config selene.toml` (0 errors, 0 warnings), and `ZN_GATE_WAIT=2400 z-nile/check.sh --affected` (`GATE PASSED (affected)`).
- **Sequestration**: `git fetch origin main && git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` returned empty (clean).
- **Weak tests**: `acceptance/paths_case_test.go` (`TestC0409AC1_PathsSpecCaseProbe`) checks the `-- c0409 override:` marker, `DEFAULT.PROJECT.JSON` planting, `fs.isFile` probe on `src/four/Sub/default.project.json`, the four unconditional fixtures in the loop without `src/four/Sub/default.project.json`, the 1/0 branch, and the `if not ... src/four/Sub/ ... toBe(0)` negative check. `c0246/paths.spec.luau` runs live against Rojo and `home.problems`.
- **Design adherence**: Diff matches `c0409.md` Design verbatim.
- **Architecture rules**: Spec-only edit in `z-nile/tests/acceptance/c0246/paths.spec.luau`; new acceptance test is Go stdlib only.
- **Performance**: One local `fs.isFile` call in a test; negligible.
- **Repository safety**: Read-only Go test (`os.ReadFile`), `check.sh` isolates `TMPDIR` under `.cache/c0409-gotest.XXXXXX` and runs `go test` under `pickman_signal_jail --`; `paths.spec.luau` writes only under `.cache/c0246-paths`. No guard weakened.
- **Lessons**: Checked `./zn lessons`; no repeated defect. `[gate] lessons_harvest = "suspended"` in `origin/main:z-nile/settings.toml`.
- **Ruling line**: No `shipped:` or `Ruled (user, ...)` lines added.
- **Bounded commands**: Prep experiments used `./zn run --time`; `check.sh` uses `pickman_signal_jail -- go test -timeout 120s` and `lune run tests/run`. No unbounded processes in the diff.
- **Regressions and Overrides**: `Overrides:` in `c0409.md` explicitly names `z-nile/tests/acceptance/c0246/paths.spec.luau` with the exact change. Verified via `./zn affected` and `grep -rlF` that `c0557/overrides-pinned.spec.luau` only runs its whole-file digest check when `IS_SEQUESTERED` (it is promoted) and `c0557/helpers-decoupled.spec.luau` only checks forbidden requires (none added).
- **Mutants**: `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`; `c0409.md` carries `Mutants: mutants.md` and five behavioural rules.
- **Comprehension goldfish**: Single-commit implementation (`409a275366`), full scope preserved end to end.
- **Evidence verification**: All Verification log claims reproduced independently.
- **Code simplification**: Minimal, direct 1-line `fs.isFile` probe with no unnecessary helpers or indirection.
- **Avoid list**: Checked `z-nile/README.md` (`## Avoid / Tried & rejected`); no conflict.
- **Taste**: Checked `taste.md`; Go-only new acceptance test for `z-nile`, no conflict.

### Design mode checks (`c0409`, no `design-review-NNN.md`)
- Risk level `normal` is appropriate (overrides one promoted acceptance spec of another ticket; touches no production code, guards, or gate logic). No `Level:` or `Approval:` raise required.
- Scope fidelity verified against `./zn capture c0409`: Problem, Solution, and Acceptance criteria preserve the captured outcome in full.
- `guesses.md` G1 is well-evidenced and does not shrink scope; no unrecorded judgement calls in the diff.
- Producer / Consumer / Lifecycle Matrix (c0664) and stub-fixture sanity check E4 (c0665) are complete and accurate.

No findings.

## Judged criteria (final mode)
None.

Verdict: approve
