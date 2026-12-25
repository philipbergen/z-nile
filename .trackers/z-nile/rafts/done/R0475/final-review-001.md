# Review 001: R0475 (final mode)
Inputs: fa4607321f21326e48073e2674a11a0098b40c1b (HEAD f830a0e5c8; `git diff origin/main...HEAD`; `.trackers/z-nile/rafts/active/R0475/R0475.md`; `.trackers/z-nile/issues/active/c0735/c0735.md`; `.trackers/z-nile/issues/active/c0735/check.sh`; `.trackers/z-nile/issues/active/c0735/acceptance/narrow_test.go`; `z-nile/tests/acceptance/f0533/{report_test,evalcases_test,docs_test,fixture_test}.go`)

### F1 [high] Duplicate package-level `stripDreamLogRefs` breaks whole-package compilation of `z-nile/tests/acceptance/f0533`
Where: `z-nile/tests/acceptance/f0533/report_test.go:12` and `z-nile/tests/acceptance/f0533/evalcases_test.go:280`
Evidence: Both files declare `package f0533_acceptance_test` in the same directory and both declare top-level `func stripDreamLogRefs(s string) string`. Running `(cd z-nile/go && go test -c -o /dev/null ../tests/acceptance/f0533/*.go)` fails with:
`../tests/acceptance/f0533/report_test.go:12:6: stripDreamLogRefs redeclared in this block`
`../tests/acceptance/f0533/evalcases_test.go:280:6: other declaration of stripDreamLogRefs`
Compiling all other 9 files of `z-nile/tests/acceptance/f0533/` together (`fixture_test.go` plus `audit`, `docs`, `lessons`, `model`, `schedule`, `taste`, `window`, `report`) exits 0, so the package compiled cleanly as a whole before `c0735`.
Critique: Go has no file-local scope for top-level `func` declarations; unexported package-level identifiers share package scope across all files in the directory. While `f0533/check.sh` currently compiles `report_test.go` (AC1) and `evalcases_test.go` (AC7) in separate `go test` file-list invocations, breaking whole-package compilation is a regression that breaks `go test ../tests/acceptance/f0533/*.go`, `go vet`, `gopls`, and any directory-level test runner. The author will be tempted to move `stripDreamLogRefs` into `fixture_test.go`, which would violate `c0735`'s Non-goal ("Do not edit `z-nile/tests/acceptance/f0533/fixture_test.go`") and its `Overrides:` list.
Consequences: Scoping the helper inside each test function (`stripDreamLogRefs := func(s string) string { ... }`) or giving the two package-level helpers distinct names (`stripReportDreamLogRefs` and `stripEvalDreamLogRefs`) leaves `fixture_test.go`, `check.sh`, `acceptance/narrow_test.go`, and `Overrides:` untouched, preserves per-file `go test` compilation in `f0533/check.sh`, and restores whole-package compilation of `z-nile/tests/acceptance/f0533/*.go`. No new rules, state, or user decisions are introduced; note the minor naming/scoping deviation from `c0735.md` Design in the Verification log.
Recommendation: Replace the duplicate top-level `func stripDreamLogRefs` declarations in `z-nile/tests/acceptance/f0533/report_test.go:12` and `z-nile/tests/acceptance/f0533/evalcases_test.go:280` with either a function-local closure inside `TestF0533DreamWritesOnlyTheDatedReport` and `TestF0533EvalCaseHeadFromTheRound` or distinct file-specific names (`stripReportDreamLogRefs` and `stripEvalDreamLogRefs`). Verify `gofmt -l`, `./zn check c0735`, and `(cd z-nile/go && go test -c -o /dev/null ../tests/acceptance/f0533/*.go)` all exit 0.
Erred: z-design
Upstream: none

## Code mode checks
- **Correctness**: `z-nile/check.sh --project z-nile --affected` passed (gate wall 53.2s) and `ZN_PROOF_CACHE=off ./zn check c0735` passed 4/4 criteria live (47s). Logic of `stripDreamLogRefs`, `HEAD` symbolic-ref + rev-parse check (fails closed on detached/switched/moved `HEAD`), and `docs_test.go` bullet/regexp anchors is sound; fails on whole-package compilation (F1).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- ...` lists only `A .trackers/z-nile/issues/active/c0735/acceptance/watch.txt` (generated automatically by `./zn finish c0735` via `deliveryutil.WatchCapture`). Neither `check.sh` nor `acceptance/narrow_test.go` was modified.
- **Weak tests**: `acceptance/narrow_test.go` exercises the real `f0533` test files end to end with both positive (`dream-log`, current main docs, `f0725`-shaped docs) and negative (`evil-ref`, `dirty-tree`, `move-head`, `eval-ref`, dropped `.cache/dream/`, dropped `f0533` tag) cases.
- **Design adherence**: Implementation matches `c0735.md` Design (including the duplicate `stripDreamLogRefs` name prescribed by Design, flagged in F1).
- **Architecture rules (`zz-arch`)**: Standard library only, `gofmt -l` clean, no new dependencies or non-Go files.
- **Performance**: `O(n)` over ~5–20 `git for-each-ref` lines; negligible.
- **Repository safety**: All test writes stay in `t.TempDir()` under `z-nile/.cache`, commits use `@example.invalid`, runs inside `pickman_signal_jail`, no `PICKMAN_TEST_*`/`PICKMAN_FENCE_*` overrides, no network or real-repo writes, no guard weakened.
- **Everything in the first round**: Whole diff, `c0735.md`, `check.sh`, `narrow_test.go`, and `f0533` fixtures audited in Round 1.
- **Lessons**: `./zn lessons sequestration watch.txt overrides dream-log f0533` returned `(none)`; `lessons_harvest = "suspended"` on `origin/main:z-nile/settings.toml`.
- **Ruling line**: None added in diff.
- **Bounded commands**: No unbounded commands in diff; E1 ran via `./zn run --time 120 -- ...` inside `pickman_signal_jail`.
- **Regressions and Overrides**: `c0735.md` `Overrides:` names all three edited promoted files (`report_test.go`, `evalcases_test.go`, `docs_test.go`) with this chore (`c0735`). Whole-package compilation regression flagged in F1.
- **Mutants**: `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`; `mutants.md` not required.
- **Comprehension goldfish**: Full ask from `./zn capture c0735` matches the delivered changes.
- **Evidence verification**: `Verification log` claims match observed live uncached `./zn check c0735` output.
- **Code simplification**: Minimal surgical edits; no speculative abstractions or bloat.
- **Avoid list**: Checked `z-nile/README.md` (`## Avoid / Tried & rejected`); no entry violated.
- **Taste**: Checked `taste.md`; no rule violated.
- **Unreviewed design check (`c0735`, `risk: normal`, no `design-review-NNN.md`)**: Scope matches `./zn capture c0735`; Producer/Consumer/Lifecycle Matrix has all 4 lines answered concretely; E1 records a stub-fixture sanity check; `pre_code_approval = "off"` resolves a `normal` chore to `approval: auto` (`DefaultApprovalMode`), so no `explainer.html` is required before approval. No `Level:` raise is needed (`risk: normal` fits this 3-file chore).

## Judged criteria (final mode)
- None (`c0735` has `### Judged` = `none`).

Verdict: changes
