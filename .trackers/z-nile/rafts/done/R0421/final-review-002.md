# Review 002: R0421 (final mode)
Inputs: `dc93ef9960ce28f2920dfc586acf724209573ea5` (tip `261039791a` with updated `trace-001.md`), `git diff 15ffdf955c1e87e4d8c849143299039a43eb39f4..HEAD`, `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0421/final-review-001.md`, `.trackers/z-nile/rafts/active/R0421/final-refute-001.md`, `.trackers/z-nile/rafts/active/R0421/harvest.md`.

## Round 1 verification
- **F1 [high] (`viaTrain` stale `st.mergedOnto` as `landedBase`)**: Verified fixed. `resolveLandedBase(ctx, e, spec, fallback)` in `z-nile/go/internal/cmd/done/done.go:91-98` resolves `out.spec+"^1"` via `guardutil.SHAOf` and falls back to `st.mergedOnto` only when `SHAOf` returns false or empty; called on `case trainLanded:` at `done.go:1163` right after checking out `out.spec`. The parallel regression test `TestResolveLandedBaseUsesReplayedFirstParent` in `z-nile/go/internal/cmd/done/obsolescence_base_test.go` exercises a replayed merge commit onto an advanced `M1` with an unrelated deletion in `M0..M1`, verifies `old_other.go` is excluded and `new_ours.go` is included, and covers the root-commit fallback path. `z-nile/tests/tooling/live-cli.watch.txt` includes the new test file.
- **F2 [low] (`UpdateObsolescencePR` dropping `editErr` on empty `gh pr edit` output)**: Verified fixed. `z-nile/go/internal/cmd/deliveryutil/obsolescence.go:193` now calls `ghErrText(string(editOut), "", editErr)`, matching the `gh pr list` and `gh pr view` error warnings.

## Code checks summary
- **Correctness**: `./zn check f0731` (pass), `z-nile/check.sh --affected` (`GATE PASSED (affected)`), `gofmt -l`, `go vet`, and uncached `go test -count=1 ./internal/cmd/done ./internal/cmd/deliveryutil ./internal/obsolescence ./internal/modtest` all pass.
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- ...` lists only `A .trackers/z-nile/issues/active/f0731/acceptance/watch.txt`; `check.sh` and sequestered `acceptance/*.go` are untouched.
- **Weak tests / Design adherence / Architecture rules / Performance / Repository safety / Lessons / Ruling line / Bounded commands / Overrides / Mutants / Avoid list / Taste**: No regressions introduced by the round 1 fixes; `harvest.md` records both round 1 findings cleanly; `trace.md` verified with `./zn trace R0421 --check`.

## Judged criteria (final mode)
none

Verdict: approve
