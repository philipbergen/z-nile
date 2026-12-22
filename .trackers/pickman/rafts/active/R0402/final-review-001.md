# Review 001: R0402 (final mode)
Inputs: commit 3d5554201b48042a19947ea89974598e30e9d7d2 (origin/main at 500effa8a), git diff origin/main...HEAD, .trackers/pickman/rafts/active/R0402/R0402.md, .trackers/pickman/rafts/active/R0402/check.sh, .trackers/pickman/issues/active/c0342/c0342.md, .trackers/pickman/issues/active/c0342/check.sh, .trackers/pickman/issues/active/c0342/acceptance/cleaned.spec.luau, .trackers/pickman/issues/active/c0342/design-review-002.md, .trackers/pickman/issues/active/c0342/harvest.md, pickman/tests/acceptance/f0125/speeds.spec.luau, pickman/tests/acceptance/c0177/narrowed.spec.luau, taste.md

## Code checks summary
- **Correctness**: Verified `pickman/tests/acceptance/f0125/speeds.spec.luau` removes `(c :: any).ramp` (`:34`), `(set :: any).ramp`, `(Session.GAME_CONFIG :: any).ramp`, `Levels :: any`, and `levels.ghostRate or levels.ghostSpeed` (`:110-116`), runs the ramp-top bound unconditionally (`:239-248`), and loops the player-speed case to `levelsOf(Session.GAME_CONFIG) + 1` (`:94`). Verified `pickman/tests/acceptance/c0177/narrowed.spec.luau` updates `PIN.sha` (`:18`) to `827d236aeb64d618b0bcedd7fd1259d13c2d5f4db5722e07b1bdfafbcdf53402`, changes the guard count to `0` (`:76`), and preserves `set.tuning, ramp)` count `3` (`:71`). Ran `./zn check c0342`, `./zn check R0402` (3/3), `z-nile/check.sh --project pickman --affected` (GATE PASSED), `stylua --check` (0 errors), and all three acceptance specs directly via `lune run tests/run` (`cleaned.spec.luau`: 3/3, `speeds.spec.luau`: 9/9, `narrowed.spec.luau`: 4/4).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- ...` lists only `A .trackers/pickman/issues/active/c0342/acceptance/watch.txt` (containing `pickman/tests/lib/t.luau`), which `./zn finish` generates (`zz-review/finish-watch-is-generated`). No sequestered `check.sh` or `.spec.luau` was edited or added.
- **Weak tests**: Both edited promoted specs and `cleaned.spec.luau` assert exact behavioural bounds, negative cases, whole-file SHA-256 without whitespace collapse, and comment-join sensitivity.
- **Design adherence**: Diff matches `c0342.md` (`### Exact edits`) and `experiments/prototype.patch` verbatim; nothing under `pickman/src/` changed.
- **Architecture rules**: Pure test-only change; `--!strict` Luau with legal requires; no adapter or authority changes.
- **Performance**: Test-only change; zero runtime impact.
- **Repository safety**: Neither edited spec mutates the repository, invokes external commands, or touches any guard.
- **Everything in the first round**: Full diff inspected; no deferred issues.
- **Lessons**: Checked `./zn lessons` (`zz-review/finish-watch-is-generated` applied). No new harvest entries added by this build commit.
- **Ruling line**: No `shipped:` or `Ruled (user, ...)` lines added in the diff.
- **Bounded commands**: No unbounded commands or background processes introduced in the diff.
- **Regressions and Overrides**: Both modified promoted specs (`pickman/tests/acceptance/f0125/speeds.spec.luau` and `pickman/tests/acceptance/c0177/narrowed.spec.luau`) are explicitly declared under `Overrides:` in `c0342.md:93-95` for chore `c0342`. All affected specs pass.
- **Mutants**: `c0342.md` uses a prep `### Rules and mutants` table (M1-M8, `checked: run`), and `z-nile/settings.toml` has `[gate] mutants = "suspended"`.
- **Comprehension goldfish**: Verified against `./zn capture c0342` (`c3b111ee`); all captured outcomes (`P1`, `P2`, `S1`-`S4`) are satisfied without weakening.
- **Evidence verification**: Directly observed passing outputs for `./zn check c0342`, `./zn check R0402`, `z-nile/check.sh --project pickman --affected`, `stylua --check`, and all three acceptance specs.
- **Code simplification**: Minimal diff (`+19/-23` across the two specs); `LAST` remains used at `speeds.spec.luau:65,84`.
- **Avoid list**: Checked `pickman/game-design.md` and `c0342.md`; no Avoid entries violated.
- **Taste**: Checked `taste.md`; no rules violated.
- **Design review**: `c0342` (`risk: normal`) has a passing `design-review-002.md` (`Verdict: approve`); no `Level:` raise needed.

No findings.

## Judged criteria (final mode)
- None (c0342 has no Judged acceptance criteria).

Verdict: approve
