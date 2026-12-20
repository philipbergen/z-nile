# Review 001: R0362 (final mode)
Inputs: `2eafbeaf3d` (trace skeleton over `63bce3eee4`), `git diff origin/main...HEAD` (8 target files + tracker/trace files), `.trackers/z-nile/rafts/active/R0362/{R0362.md,check.sh,trace.md}`, `.trackers/z-nile/issues/active/c0693/{c0693.md,check.sh,guesses.md,approval.md,acceptance/overrides_test.go}`, `./zn capture c0693`, `z-nile/check.sh --affected`, `./zn check c0693`, `./zn trace R0362 --check`

### F1 [low] Sequestered narrowing check uses substring assertions instead of whole-file pins and unhashed Go test
Where: `.trackers/z-nile/issues/active/c0693/acceptance/overrides_test.go:47-261`, `.trackers/z-nile/issues/active/c0693/check.sh:21-46`
Evidence: `TestC0693AC1_TwinsAndGoldens` and `TestC0693AC2_NarrowedSpecs` check the 6 narrowed promoted specs with `strings.Contains` / `strings.Count` rather than pinning each edited file whole against its merge base plus exact hunks; for example, the G3 edits to the wrapper-refusal fixture setup in `d0518/watch-passed-tripwire.spec.luau:136-140` and `f0612/bind-vet.spec.luau:746-750` were not flagged by `overrides_test.go`. Additionally, `c0693/check.sh` runs `acceptance/overrides_test.go` without pinning its sha256 digest in `check.sh` (non-`.spec.luau` files under `acceptance/` are not hashed directly by `approval.md`).
Critique: Because `c0693` is `risk: normal` and had no `design-review-NNN.md`, this slipped past prep. An executor could delete an unrelated assertion or comment out a case in a narrowed promoted spec and still pass `overrides_test.go`. Here, line-by-line review of `git diff origin/main...HEAD` confirms no assertion was deleted or weakened and neither `check.sh` nor `overrides_test.go` was modified.
Consequences: Both `check.sh` and `overrides_test.go` are sequestered and cannot be edited during execution; raising `Level: risky` to re-prep would add churn with no defect in the delivered diff.
Recommendation: No change required for R0362 (sequestered files are untouched and the delivered diff is verified clean). For future narrowing chores, pin narrowed promoted specs whole (`zz-test`, "Pin narrowed promoted specs whole") and pin the sha256 of any non-`.spec.luau` file under `acceptance/` inside `check.sh`.
Lesson: z-design/an-ac-that-runs-the-edited-spec-pins-its-text
Erred: z-design
Upstream: none

### F2 [low] Design G2 misread `luau_specs = "suspended"` on branch-edited specs, forcing build-time deviation G3
Where: `.trackers/z-nile/issues/active/c0693/guesses.md:3-4`, `.trackers/z-nile/issues/active/c0693/c0693.md:107,139`
Evidence: `c0693.md` and G2 stated that `d0518` and `f0612` would be skipped by the everyday gate under `luau_specs = "suspended"` and left their pre-existing `f0618`-era broken wrapper-refusal fixture setup untouched. In fact, `z-nile/tests/lib/suspend.luau` still executes suite specs modified on the branch, so `./zn finish c0693` and `z-nile/check.sh --affected` ran `d0518` and `f0612` and failed until the builder added G3 to run those two spoof commits in scratch clones under `$FAKE_DIR`.
Critique: Designing with an unverified assumption about suspension rules caused a preventable build-time deviation from G2, though the builder's G3 fix is minimal, stays within `$FAKE_DIR`, preserves every assertion verbatim, and is properly documented in `guesses.md` and `Verification log`.
Consequences: None for R0362; both `d0518` (5/5) and `f0612` (8/8) now pass in `z-nile/check.sh --affected`.
Recommendation: No change required for R0362. In future preps that edit Luau specs while `luau_specs = "suspended"`, remember that branch-edited suite specs still run in `--affected` and `finish`.
Erred: z-design
Upstream: none

## Code mode checks
- **Correctness**: Verified. `z-nile/check.sh --affected` passed (`GATE PASSED (affected)`, 153.0s): `stylua --check`, `selene` (0 errors/warnings), `gofmt -l`, `go vet`, `go test ./internal/porttest` (26.0s), and 8 Luau specs (`39 passed, 0 failed`: `d0518/watch-passed-tripwire.spec.luau` 5/5, `d0537/pr-merged-fallback.spec.luau` 4/4, `f0612/bind-vet.spec.luau` 8/8, plus guards). `./zn check c0693` passed (`proof-cache: hit item-check c0693 (95db83288772)`). `./zn trace R0362 --check` passed (`ok: R0362`). Line-by-line review confirms all 8 target files narrow only unverified external `origin/main` pushes to `(5, "tripwire")` or `(6, "paused-main")`, keep `golden-dispatch__tripwire.txt` untouched, keep `golden-dispatch__tripwire-main.txt` on `exit 5` / `"tripwire"` with exact pre/post-`d0591` detail normalization (`gitguard.go:310`), and keep `TestF0618AC6_DispatchOwnTargetTrips` strictly `code == 5`.
- **Sequestration**: Pass. `git diff --find-renames=100% --name-status origin/main...HEAD` on sequestered paths lists only `A .trackers/z-nile/issues/active/c0693/acceptance/watch.txt` (written by `./zn finish`).
- **Weak tests**: Noted in F1 (low, sequestered design-time test; delivered diff verified line-by-line).
- **Design adherence**: Pass. Matches `c0693.md` across all 8 files; the G3 fixture-clone deviation in `d0518` and `f0612` is recorded with its reason in `guesses.md` and `Verification log` and preserves all assertions and captured scope (F2).
- **Architecture rules**: Pass. Go test edits are stdlib-only, `gofmt`/`go vet` clean; Luau specs remain `--!strict`, alias-only requires, `stylua`/`selene` clean.
- **Performance**: Pass. Two package-level compiled regexes run once on ~1 KB of golden output; zero production runtime impact.
- **Judged criteria**: None (`c0693.md` has `### Judged: none`).
- **Repository safety**: Pass. No production code, guard, or fence changes; G3 scratch clones (`$FAKE_DIR/agent-watch`, `$FAKE_DIR/agent-bind`) stay inside fixture `.cache` and commit as `@example.invalid`; `repo-fence.spec.luau` passed 10/10.
- **Everything in the first round**: Full diff of all 15 changed files inspected.
- **Lessons**: Checked (`./zn lessons`); F1 cites `z-design/an-ac-that-runs-the-edited-spec-pins-its-text`; `lessons_harvest = "suspended"` in `origin/main:z-nile/settings.toml`.
- **Ruling line in the diff**: None added.
- **Bounded commands**: Pass. No unbounded processes or bare `lune run` added; prep probes ran via `./zn run --time 60`.
- **Regressions and Overrides**: Pass. All 6 modified promoted specs are listed on `c0693.md`'s `Overrides:` line; no other promoted spec changed or failed.
- **Mutants**: Suspended (`origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`).
- **Comprehension goldfish**: Pass. Re-checked `./zn capture c0693`, `c0693.md`, `guesses.md`, and the full diff end to end; all captured outcomes preserved.
- **Evidence verification**: Pass. Independently verified `z-nile/check.sh --affected`, `./zn check c0693`, and `./zn trace R0362 --check`.
- **Code simplification**: Pass. Concise local helpers (`expectUnverifiedPush`, `expectRejected`) and two regexes; no dead code or bloat.

## Judged criteria (final mode)
none

Verdict: approve
