# Harvest

- design-review-001 F1 (erred z-design): one-off: stub-zn probe skipped real fence.sh, projects.toml format, ZN_LAUNCHER_TOP=wt, and CaptureScope checks; fixed fixture and verified via real built zn probe E1b
- design-review-001 F2 (erred z-design): z-design/skill-edits-meet-the-docs-pins
- design-review-001 F3 (erred z-design): one-off: missed Go callers emitting ./zn land (chain.go, status.go, workpick.go, scope.go:325) and unit tests (gostatus_test.go, wave_ported_test.go); added all to Design and Touched modules
- design-review-001 F4 (erred z-design): one-off: AC1 and AC2 checks were too loose to catch stale non-done prose uses of land; tightened both tests to inspect canonical section and banned phrases
- design-review-001 F5 (erred zz-arch, upstream z-design): one-off: RunAlias wrote env.Stderr before env.Normalized() and skipped gitx.StartSession; fixed Design to normalize and delegate to Run
- design-review-001 F6 (erred z-design): one-off: omitted guesses.md entries for ./zn publish name and leaving historical lessons untouched; recorded G1 and G2 via ./zn guess --stage
- design-review-001 F7 (erred zz-test, upstream z-design): one-off: check.sh fell back to /tmp and ran go test five times instead of once lazily (zz-test/check-sh-runs-a-fixture-heavy-spec-once is when: build, not design)
- design-review-002 F1 (erred z-design, upstream zz-review): one-off: run_suite_once ran inside ac.sh command-substitution subshell, causing 5x reruns and leaking WORK dirs; moved to parent shell guarded by AC_LIST and passed TMPDIR="$WORK/tmp"
- design-review-002 F2 (erred z-design): one-off: Design still listed ## Lifecycle as an alternative placement contradicting tightened AC1; removed the alternative so Design names ## Merging a change unconditionally
