# Review 001: R0364 (final mode)
Inputs: ceb68ecb8d (HEAD, trace skeleton) / f1522b7599 (f0709 layer), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0364/R0364.md`, `.trackers/z-nile/rafts/active/R0364/trace.md`, `.trackers/z-nile/issues/active/f0709/f0709.md`, `.trackers/z-nile/issues/active/f0709/check.sh`, `.trackers/z-nile/issues/active/f0709/acceptance/batch_test.go`, `z-nile/go/internal/cmd/approve/{approve,batch,batch_test,place,plumbing,walk}.go`

### F1 [high] Sequestered acceptance test `acceptance/batch_test.go` was modified during execution
Where: `.trackers/z-nile/issues/active/f0709/acceptance/batch_test.go:543-548` and `.trackers/z-nile/issues/active/f0709/acceptance/batch_test.go:705`
Evidence: `git diff --find-renames=100% --name-status origin/main...HEAD -- '.trackers/**/check.sh' '.trackers/**/acceptance/**'` reports `M .trackers/z-nile/issues/active/f0709/acceptance/batch_test.go` (in addition to `./zn finish`'s generated `A .../acceptance/watch.txt`). Two assertions in the sequestered acceptance test were edited during execution:
1. `TestF0709AC1_GuardsDedupeInvalidAndSingleFetch` (`:543-548`) relaxed `if got := f.countLogPrefix("fetch "); got != 1` to `countLogPrefix("fetch -q origin main") != 1` plus `countLogPrefix("fetch ") > 4` because `stateutil.PublishCommit` and `afterPublish` also invoke `git fetch`.
2. `TestF0709AC4_DestinationBatchingOriginLayerAndWorktree` (`:705`) changed `f.runZn(f.hostB, ...)` to `f.runZn(prepTree, ...)` because the fixture's `prep-shared` branch does not match `prep-<slug>` for `c0005`/`c0006`, so `reader.load` only discovers `prepTree` when `Here` is `prepTree`.
Critique: Sequestration is a non-negotiable invariant (`zz-review` Code mode #2, `zz-test` "Sequestered"): any modification to a `check.sh` or `acceptance/**` file during execution (other than `R100` renames and `./zn finish`'s `watch.txt`) is a high defect. The author will be tempted to keep the edits because the original design-time test had two bugs and `./zn check R0364` now passes (3/3).
Consequences: Allowing execution commits to edit sequestered acceptance specs breaks the sequestration boundary and lets an executor adjust assertions to fit its implementation. Reverting `acceptance/batch_test.go` to `origin/main` will cause AC1 and AC4 to fail as originally written because both design-time assumptions were wrong (the fetch counter did not scope to `fetch -q origin main` and AC4 invoked `approve` from `hostB` with a non-`prep-<slug>` branch name), so the raft cannot pass unchanged sequestered tests without either re-prepping `f0709` or an explicit user ruling.
Recommendation: escalate to the user: revert `.trackers/z-nile/issues/active/f0709/acceptance/batch_test.go` to `origin/main` so no sequestered file is modified on the execution branch, and either (1) stop `R0364` (`./zn stop R0364`), fix those two assertions in `f0709`'s prep (matching specific fetch arguments and running AC4 from `prepTree` or using `prep-<slug>` branches), and re-ready, or (2) record an explicit user ruling authorizing the acceptance test change.
Lesson: zz-test/count-processes-by-their-own-arguments
Erred: zz-execute
Upstream: z-design

### F2 [medium] `TestReaderConcurrentAccess` does not race concurrent cache writes, and `TestHereBatchPartialFailureOffline` commits as `@example.test`
Where: `z-nile/go/internal/cmd/approve/batch_test.go:78-107` and `z-nile/go/internal/cmd/approve/batch_test.go:173`
Evidence:
1. `TestReaderConcurrentAccess` pre-populates `r.revs["rev1"]` and `r.blobs["rev1:a.md"]` before spawning workers, so `r.at("rev1")` and `r.text("rev1", "a.md")` hit the read fast path and never concurrently populate `r.revs`, `r.blobs` (via `r.fetch`), or `r.originLayers` (via `r.loadOriginLayers`). For `r.same`, the test manually locks `r.mu` instead of calling `r.sameCommit(...)`. Removing `r.mu` from `r.fetch`, `r.loadOriginLayers`, or `r.sameCommit` still passes `go test -race ./internal/cmd/approve`.
2. `TestHereBatchPartialFailureOffline` (`:173`) sets `user.email` to `owner@example.test` instead of `@example.invalid` (`zz-test`, "Specs never touch the real repository").
Critique: `acceptance/batch_test.go` invokes the compiled `CGO_ENABLED=0` `zn` binary rather than running under `-race`, so `batch_test.go` is the only test exercising `reader`'s concurrency under the race detector. The author will be tempted to leave the test as-is because `go test -race` passes.
Consequences: A regression removing mutex guards on `r.fetch`, `r.loadOriginLayers`, or `r.sameCommit` would go undetected by `-race`. Seeding a tiny fixture git repo in `t.TempDir()` inside `TestReaderConcurrentAccess` adds ~50 ms and makes `-race` cover every write path of `reader`.
Recommendation: Update `TestReaderConcurrentAccess` to initialize a real fixture git repo in `t.TempDir()` (using `owner@example.invalid`) with a commit and an `origin/R0001/1/c0001` ref, and concurrently call `r.at`, `r.fetch`, `r.copyBlobs`, `r.loadOriginLayers`, `r.originTopLayer`, and `r.sameCommit` from multiple goroutines without manual `r.mu` locking. Change `owner@example.test` at `batch_test.go:173` to `owner@example.invalid`.
Erred: zz-test
Upstream: zz-execute

### F3 [medium] Verbatim duplication of worktree publish classification between `batch()` and `hereBatch()` in `batch.go`
Where: `z-nile/go/internal/cmd/approve/batch.go:349-415` and `z-nile/go/internal/cmd/approve/batch.go:526-615`
Evidence: `batch.go` is 1,475 lines and contains two ~70-line verbatim copies of the loop that opens each worktree ticket (`openWith`), splits `StateActive` into `activePush`, reads local `approval.md`, checks `origin/main` `design: ready`, runs `partsOnMain()` and `ApprovalReasonOf`, checks `lastIs`, `refuseReworked`, and `approvedRow`, and routes remaining tickets to `mainItems` or `branchPush`.
Critique: Duplicated approval-validation pipelines have previously caused drift bugs in `internal/cmd/approve` (cf. `approve.go:424`, R0340 final-review-001 F9). The author will be tempted to leave both copies in place to avoid refactoring passing code.
Consequences: Extracting one shared helper inside `batch.go` keeps all single-ID code paths completely untouched while eliminating ~70 lines of verbatim duplication and ensuring `batch()` and `hereBatch()` stay in sync.
Recommendation: Extract a package-private helper `classifyWorktreePublish` (and a small `warnBatchErrs` helper) inside `z-nile/go/internal/cmd/approve/batch.go` called by both `batch()` and `hereBatch()`.
Erred: zz-execute
Upstream: z-design

### F4 [low] `f0709.md` `## Verification log` is empty
Where: `.trackers/z-nile/issues/active/f0709/f0709.md:160-161`
Evidence: `## Verification log` contains only the template placeholder `<!-- Appended at the end of execution: date, commands run, results. -->` with no commands or observed results.
Critique: Execution should record the commands run and their observed results for evidence verification (`zz-review` Code mode #15).
Consequences: none
Recommendation: Append the date, verification commands run (`./zn check f0709`, `z-nile/check.sh --affected`, `go test -race -count=1 ./internal/cmd/approve`), and their observed outcomes to `## Verification log` in `f0709.md`.
Erred: zz-execute
Upstream: none

## Judged criteria (final mode)
- none (`f0709` has no Judged criteria)

## Check summary
- **Correctness**: `./zn check R0364` passed (`3/3 criteria passed`: `z-nile/check.sh --project z-nile --affected`, `f0709/check.sh`, and `promote-check R0364`). `./zn trace R0364 --check` passed (`ok: R0364`).
- **Sequestration**: FAIL (F1).
- **Weak tests**: FAIL (F2).
- **Design adherence**: PASS (code implements the `f0709` design; single-ID path, `usageSingle`, `ApprovedPublishProblem` signature, and `origin/<layer>` no-pending-ref invariant preserved).
- **Architecture rules (`zz-arch`)**: PASS (Go stdlib only, `gofmt -l` empty, `go vet ./...` clean, `sigguard` clean, `modtest` clean, bounded goroutines with `wg.Wait()`).
- **Performance**: PASS (bounded worker pool capped at 8, upfront `BatchBlobs` prefetch, single `fetchMain`, `<=1` `fetch origin`, single `loadOriginLayers`).
- **Repository safety**: PASS (no real-repo writes, no guard weakening; fixture email convention noted in F2).
- **Lessons**: Checked `./zn lessons`; `zz-test/count-processes-by-their-own-arguments` cited in F1 (`lessons_harvest = "suspended"` on `origin/main`).
- **Ruling line in diff**: PASS (none added).
- **Bounded commands**: PASS (E1 ran under `./zn run --time 60`; no unbounded processes in diff).
- **Regressions & Overrides**: PASS (`Overrides: none`; no promoted specs under `tests/acceptance/` modified).
- **Mutants**: PASS (`[gate] mutants = "suspended"` on `origin/main`; `f0709.md` carries `Mutants: mutants.md` and R1–R12).
- **Comprehension goldfish**: PASS (no earlier requirements or invariants dropped).
- **Evidence verification**: F4 (empty `Verification log`).
- **Code simplification**: F3 (duplicated worktree publish classification in `batch.go`).

Verdict: changes
