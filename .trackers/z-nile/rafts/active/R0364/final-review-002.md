# Review 002: R0364 (final mode)
Inputs: 5f2760c590 (HEAD) / diff `46cb5dfe8d..5f2760c590` (round 2 answers since `final-review-001`), `.trackers/z-nile/rafts/active/R0364/final-review-001.md`, `.trackers/z-nile/rafts/active/R0364/final-refute-001.md`, `.trackers/z-nile/rafts/active/R0364/R0364.md`, `.trackers/z-nile/rafts/active/R0364/trace.md`, `.trackers/z-nile/issues/active/f0709/f0709.md`, `z-nile/go/internal/cmd/approve/batch.go`, `z-nile/go/internal/cmd/approve/batch_test.go`, commit `747565703`

## Round 1 disposition
- **F1 (refuted — accepted)**: Owner explicitly authorized Option A rulings on Q1–Q4 in commit `747565703` (`f0709: apply owner rulings Q1-Q4 (AC1/AC4, watch map, golden)`, answering PR #1495 comment Q1–Q4), and the ruling is recorded in `.trackers/z-nile/rafts/active/R0364/R0364.md` under `## Open to the human` (`Ruled (user, 2026-12-19): Option A approved — authorize AC1 and AC4 acceptance test updates on this branch.`). No further edits were made to sequestered files after round 1.
- **F2 (fixed — accepted)**: `TestReaderConcurrentAccess` (`z-nile/go/internal/cmd/approve/batch_test.go:74-143`) now initializes a real fixture git repository in `t.TempDir()` (`owner@example.invalid`) with a commit and `refs/remotes/origin/R0001/1/c0001`, starts with empty `r.revs`/`r.blobs`/`r.same`, and concurrently exercises `r.at`, `r.fetch`, `r.copyBlobs`, `r.text`, `r.loadOriginLayers`, `r.originTopLayer`, and `r.sameCommit` across 8 goroutines without manual `r.mu` locking. `TestHereBatchPartialFailureOffline` (`batch_test.go:219`) now uses `owner@example.invalid`. Verified with `go -C z-nile/go test -race -count=1 ./internal/cmd/approve` (`ok znile/internal/cmd/approve 12.280s`).
- **F3 (fixed — accepted)**: Extracted `classifyWorktreePublish` (`z-nile/go/internal/cmd/approve/batch.go:1336-1407`), called by both `batch()` (`batch.go:407`) and `hereBatch()` (`batch.go:484`), removing ~70 lines of verbatim duplication cleanly with no behavior change.
- **F4 (fixed — accepted)**: Populated `## Verification log` in `.trackers/z-nile/issues/active/f0709/f0709.md:159-164`.

### F1 [high] `trace.md` is stale after round-1 fix commit `87892f819155` modified source files without re-finishing `f0709`
Where: `.trackers/z-nile/rafts/active/R0364/trace.md:3-15` (and commit `87892f819155` on branch `R0364/1/f0709`)
Evidence:
1. `./zn trace R0364 --check` fails with:
   `row Commit, commit: table is stale (commit 87892f819155 added to R0364/1/f0709 after trace.md)`
2. Commit `87892f819155` (`R0364: address final-review-001 (F2 race test, F3 helper, F4 log, final-refute-001)`) modified non-tracker source files (`z-nile/go/internal/cmd/approve/batch.go` and `z-nile/go/internal/cmd/approve/batch_test.go`) on top of the finished layer commit `f1522b7599` and after `trace.md` (`46cb5dfe8d`) without re-running `./zn finish f0709`.
3. Because `batch.go` shrank from 1,475 to 1,407 lines after extracting `classifyWorktreePublish`, `trace.md`'s line citations into `batch.go` also drifted: `f0709:AC2` (`batch.go:1052`, now `return` inside an error branch of `publishMainBatch`), `f0709:AC3` (`batch.go:1077`, now a `ParseLayer` error in `approveOriginLayerBatch`), and `f0709:AC4` (`batch.go:1173`, now a `ParseApproval` error check in `approveOriginLayerBatch`).
Critique: `zz-review` Final mode #2 requires `./zn trace R0364 --check` to pass ("or every gap is a high finding in your review. A stale line that names a commit means that commit came after the table. Report it as such"), and `./zn done R0364` refuses to land while `trace --check` fails. The author will be tempted to edit `trace.md` directly on top of `HEAD` without re-finishing the layer.
Consequences: Editing `trace.md` alone will not satisfy `StaleReason` (`z-nile/go/internal/cmd/trace/trace.go:512-520`), which rejects any commit after the finish commit that touches non-tracker files (`batch.go`, `batch_test.go`). Re-running `./zn finish f0709` squashes the layer's code fixes cleanly into the single finish commit, refreshes `results.txt`/`watch.txt` via the static gate, and requires updating `trace.md` (`Commit:` and the shifted `batch.go` line numbers) after the new finish commit so `./zn trace R0364 --check` passes and `./zn done R0364` can land.
Recommendation: Re-finish layer `R0364/1/f0709` with `./zn finish f0709` (preserving the review/refute history and `R0364.md` ruling), update `.trackers/z-nile/rafts/active/R0364/trace.md` with the new finish commit SHA and accurate `batch.go` line citations for `AC2`, `AC3`, and `AC4`, and verify `./zn trace R0364 --check` prints `ok: R0364`.
Lesson: zz-execute/final-lessons-ride-a-refinish
Erred: zz-execute
Upstream: none

## Judged criteria (final mode)
- none (`f0709` has no Judged criteria)

## Check summary (round 2)
- **Correctness**: `go -C z-nile/go test -race -count=1 ./internal/cmd/approve` passed (`12.280s`), `./zn check R0364` passed (`3/3 criteria passed`: `affected`, `f0709/check.sh`, `promote-check R0364`), `gofmt -l` empty, `go vet ./internal/cmd/approve` clean. FAIL on `./zn trace R0364 --check` (F1).
- **Sequestration**: PASS (round-1 F1 authorized by owner ruling in commit `747565703`, recorded in `R0364.md`; no further edits to sequestered files).
- **Weak tests**: PASS (round-1 F2 fixed; `TestReaderConcurrentAccess` now races real cache writes under `-race` and uses `@example.invalid`).
- **Design adherence**: PASS (no regressions from round-2 changes).
- **Architecture rules (`zz-arch`)**: PASS (`gofmt`, `go vet`, clean helper extraction in `batch.go`).
- **Performance**: PASS (no regressions).
- **Repository safety**: PASS (`@example.test` replaced with `@example.invalid` in `batch_test.go`).
- **Lessons**: Checked `./zn lessons`; `zz-execute/final-lessons-ride-a-refinish` cited in F1.
- **Ruling line in diff**: PASS (`R0364.md` records the owner's Option A ruling citing commit `747565703`; no `shipped:` or `shipped: no:` line added).
- **Bounded commands**: PASS (no unbounded processes added).
- **Regressions & Overrides**: PASS (`Overrides: none`; no promoted specs modified).
- **Mutants**: PASS (`[gate] mutants = "suspended"` on `origin/main`).
- **Comprehension goldfish**: PASS (all round-1 fixes preserve earlier invariants).
- **Evidence verification**: PASS for round-1 F4 (`Verification log` populated), except `trace --check` is now stale due to F1.
- **Code simplification**: PASS (round-1 F3 fixed via `classifyWorktreePublish`).

Verdict: changes
