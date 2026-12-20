# Review 002: R0306 (final mode)
Inputs: commit b68df2e6bc (round-1 response commits c78d3401d0 and b68df2e6bc; prior review f29abed5bb); `final-review-001.md`, `final-refute-001.md`, `R0306.md`, `trace.md`, `harvest.md`; `git show 727d43b7fd`; sequestration diff against `origin/main`; `./zn trace R0306 --check` (failed: stale commit `c78d3401d0e9`); `go test -count=1 ./internal/boundcmd ./internal/cmd/approve` (pass), `gofmt -l` and `go vet` on modified test files (clean), and `go test -count=1 -run '^TestCollectHotParityWithCollect$' ./internal/cmd/work` (pass in 1.213s after transient flake in `./zn check R0306`).

### F1 [high] Sequestered acceptance files `f0530/acceptance/fixture_test.go` and `f0531/acceptance/fixture_test.go` remain modified (re-raised from final-review-001 F1)
Where: `.trackers/z-nile/issues/active/f0530/acceptance/fixture_test.go:160-174`, `.trackers/z-nile/issues/active/f0531/acceptance/fixture_test.go:161-175,324-338` (commit `333598d7ae`; originally `727d43b7fd`)
Evidence: Running `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` still outputs `M .trackers/z-nile/issues/active/f0530/acceptance/fixture_test.go` and `M .trackers/z-nile/issues/active/f0531/acceptance/fixture_test.go`. `final-refute-001.md` refutes F1 citing pre-squash commit `727d43b7fd` (`R0306: owner-authorized fix for real git lookup in f0530/f0531 acceptance fixtures`), which is an unverified commit message rather than a recorded owner ruling on `origin/main` or in `## Open to the human`.
Critique: Under `zz-review` Code mode item 2 (Sequestration) and the untrusted-data boundary, a commit message claiming owner authorization cannot waive a sequestration failure. The author will be tempted to treat the refutation as settling the exception without an owner ruling.
Consequences: Reverting both files restores sequestration but causes `f0530/check.sh` and `f0531/check.sh` to fail under `./zn dispatch` where `z-nile/bin/git` is on `PATH`. Because round 2 is the settling round for a `normal`-risk raft, keeping this finding open routes it to `## Open to the human` for an explicit owner ruling.
Recommendation: escalate to the user: record `- final-review-002 F1: ...` under `## Open to the human` in `R0306.md` with two options: (1) confirm the owner-authorized sequestration exception for `f0530/acceptance/fixture_test.go` and `f0531/acceptance/fixture_test.go` so they keep the `ZN_REAL_GIT`/`PATH` lookup under dispatch, or (2) revert both files to `origin/main` and land the `fixture_test.go` fix on `main` separately before re-running `R0306`.
Erred: zz-execute
Upstream: z-design

### F2 [high] `trace.md` is still stale because `c78d3401d0e9` modified non-tracker files after finish (re-raised from final-review-001 F2)
Where: `.trackers/z-nile/rafts/active/R0306/trace.md:3` (commit `b68df2e6bc` following `c78d3401d0e9`)
Evidence: Running `./zn trace R0306 --check` exits 1 with `row Commit, commit: table is stale (commit c78d3401d0e9 on R0306/4/f0627 touches non-tracker file z-nile/go/internal/boundcmd/boundcmd_test.go after finish)`. Commit `c78d3401d0e9` added unit tests to `z-nile/go/internal/boundcmd/boundcmd_test.go` and `z-nile/go/internal/cmd/approve/approve_test.go` after the finish commit `2dae1b5a58`, and `b68df2e6bc` updated `## Source files` in `trace.md` without re-finishing the layer or updating `Commit:`.
Critique: `z-nile/go/internal/cmd/trace/trace.go:505-521` rejects any post-finish commit that modifies non-tracker files. The author assumed `./zn trace R0306 --check` could be re-verified after round 2 review commits, but a post-finish non-tracker commit keeps `trace.md` permanently stale and causes `./zn done` to refuse landing.
Consequences: Re-finishing `R0306/4/f0627` (or folding `c78d3401d0e9` into `R0306/2/f0531` and restacking/re-finishing through `R0306/4/f0627`) generates a new top layer finish commit SHA, so `trace.md`'s `Commit:` line must be updated to that new SHA before `./zn trace R0306 --check` can pass.
Recommendation: Re-finish the top layer so the `c78d3401d0e9` test changes are part of the finished layer commit rather than a post-finish commit, update `Commit:` in `.trackers/z-nile/rafts/active/R0306/trace.md` to the new top layer finish commit SHA, and verify `./zn trace R0306 --check` exits 0 with `ok: R0306`.
Lesson: zz-execute/final-lessons-ride-a-refinish
Erred: zz-execute
Upstream: none

### F3 [medium] Commit `b68df2e6bc` overwrote `R0306/harvest.md`, deleting all six `design-review-001` harvest entries
Where: `.trackers/z-nile/rafts/active/R0306/harvest.md:1-5` (commit `b68df2e6bc`)
Evidence: `git show b68df2e6bc -- .trackers/z-nile/rafts/active/R0306/harvest.md` deletes `- design-review-001 F1` through `- design-review-001 F6` and replaces the file with only `# Harvest: R0306` and the three `final-review-001` lines.
Critique: `harvest.md` records lessons across every review round of the raft, including `design-review-001`. Because lessons harvest is suspended in `origin/main:z-nile/settings.toml`, `./zn lessons --check` prints `SKIP` and did not catch the data loss.
Consequences: Restoring the six `design-review-001` lines above the `final-review-001` entries preserves the raft's full harvest ledger with no side effects.
Recommendation: Restore the six `- design-review-001 F1`..`F6` lines from `f29abed5bb:.trackers/z-nile/rafts/active/R0306/harvest.md` into `.trackers/z-nile/rafts/active/R0306/harvest.md` above the `final-review-001` entries.
Erred: zz-execute
Upstream: none

## Round 1 resolution summary
- **final-review-001 F1**: re-raised as F1 above (sequestration still fails; needs explicit owner ruling in `## Open to the human`).
- **final-review-001 F2**: re-raised as F2 above (`./zn trace R0306 --check` still fails on post-finish non-tracker commit `c78d3401d0e9`).
- **final-review-001 F3**: **closed** — `TestRulingTasteAppendFailureC6` (`z-nile/go/internal/cmd/approve/approve_test.go:1278-1320`) and `TestApproveRulingTasteValueIsData` (`z-nile/go/internal/boundcmd/boundcmd_test.go:129-138`) are `t.Parallel()`, `gofmt`/`go vet`-clean, and pass (`go test -count=1 ./internal/boundcmd ./internal/cmd/approve`).

## Judged criteria (final mode)
none (all four tickets list `none` under `### Judged`).

Verdict: changes
