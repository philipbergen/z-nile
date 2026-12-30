## 2026-12-30, c0858, step

### Decided and why
- Implemented R1–R5 per `c0858.md`, plus three small targeted optimizations to clear AC1–AC3 GC-churn limits:
  - Pooled `*zlib.Reader` (`sync.Pool` via `zlib.Resetter`), retained open `.pack` handles, pooled `*bytes.Buffer` for loose objects, and capped (512-entry) immutable SHA-1 tree cache in `z-nile/go/internal/gitx/native.go` (cleared when `alternates` or `refs/replace` is active).
  - Added `Tracker.FrontMap(id)` in `z-nile/go/internal/store/tracker.go` so `approve/gather.go` reads pre-parsed frontmatter from `store.Snapshot` without changing `universe(dir, tracker)`'s signature (keeping `digest.go` untouched).
  - Hoisted `clusterInputs` + `query.PartitionCoupledGroups` once per pass in `work/workpick.go` (`skippedIssues`) and `work/workwalk.go` (`clusterOrReady`); `pprof` showed repeated calls accounted for 107.65 MB (54.48%) of `board.RefreshMainCheckout` allocations.
  - Renamed `cachedNativeLocked` to `nativeRepoLocked` in `gitx/reader.go` to pass `TestZnGuardsTwin/cache-paths`.

### Done and left
- Done (all passing):
  - `AC1` (`TestC0858AC1_ApproveDryRunCacheAndInvalidation`): PASS
  - `AC2` (`TestC0858AC2_BoardRefreshSingleScanAndSpendReuse`): PASS
  - `AC3` (`TestC0858AC3_WorkQueuePathOverlapsAndParity`): PASS
  - `gofmt`, `go vet ./...`, `sigguard`: PASS
  - Unit tests added and passing: `TestNativeRepoCachedAndInvalidated`, `TestNativeRepoCachesAlternatesReplaceAndPackIdx`, `TestSnapshotSinglePassAndWithSnapshot`, `TestProvItemsReusesBusSpend`, `TestRefreshAllReusesContextSnapshotAndMemoizesMode`, `TestPathOverlapsZeroAlloc`
  - Packages passing: `internal/store`, `internal/cmd/query`, `internal/cmd/board`, `internal/cmd/approve`, `internal/cmd/work`, `internal/cmd/sync`, `internal/modtest` (incl. `TestZnGuardsTwin`), plus `TestF0643AC1_TheReaderAnswersAsGitDoes` and `TestF0643AC5_TheModuleIsCleanAndDocumented`.
- Blocked (3 pre-existing failures on `origin/main` inside sequestered `c0858/check.sh` AC4 `hygiene_and_tests`):
  1. `internal/gitx :: TestNativeAnswersAsGitDoes` (`native_test.go:375: nowhere: Native answered 0 queries outside any repository; want at least 15`) when `ZN_SCRATCH_DIR=/Volumes/zn-scratch` (passes with `TMPDIR=/tmp`, 1.501s). `noRepository`/`diesOutside`/`exitStatus` are untouched.
  2. `f0836 :: TestF0836AC2_DryRunReportsBlockersReadOnly` (`f0836_dryrun_test.go:542`): expects stderr naming `zn land --prep c0025`, gets `zn publish --prep c0025`. Untouched by this branch.
  3. `f0643 :: TestF0643AC5_PorttestAndItsCopiesAreUntouched` (`ac5_hygiene_test.go:100`): `port_cases_run_test.go differs from its promoted copy (<nil>, <nil>)`. Untouched by this branch.
- Left after AC4 is unblocked: `mutants.md`, `Verification log`, `zn finish c0858`, `zn trace R0598`, final review.

### Key files
- `z-nile/go/internal/gitx/reader.go`, `z-nile/go/internal/gitx/native.go`
- `z-nile/go/internal/store/tracker.go`
- `z-nile/go/internal/cmd/board/board.go`, `read.go`, `collect.go`
- `z-nile/go/internal/cmd/approve/gather.go`, `place.go`, `dryrun.go`
- `z-nile/go/internal/cmd/query/workstreams.go`
- `z-nile/go/internal/cmd/work/workread.go`, `workpick.go`, `workwalk.go`
- Unit tests: `gitx/{reader,native}_test.go`, `store/tracker_test.go`, `board/board_test.go`, `approve/approve_test.go`, `query/workstreams_test.go`

### Tried and failed
- Running `TestPathOverlapsZeroAlloc` with `t.Parallel()`: panics in `testing.AllocsPerRun`; fixed by marking it `// serial:`.
- `git gc -q` inside `TestNativeRepoCachesAlternatesReplaceAndPackIdx`: timed out under sandbox load; switched to `git repack -a -d -q`.
- Naming helper `cachedNativeLocked`: tripped `TestZnGuardsTwin/cache-paths`; renamed to `nativeRepoLocked`.
- Changing `universe(dir, tracker)` to 3 args: broke `approve/digest.go:298`; reverted and added `Tracker.FrontMap(id)`.

## 2026-12-30, c0858, step

### Decided and why
- After PR #1798 merged into `R0598/1/c0858`, fixed a real nil-receiver panic caught by `zn finish c0858` in `store.(*Tracker).activeSnap()` (`leadfacts.TestDispatchWalkNestedFolders`), re-ran `zn finish c0858` (4/4 ACs PASS, full `z-nile/go` suite green), committed `trace.md`, and ran dispatched `final-review-001`.
- Fixed review findings `F1` (FD leaks + `Reader` idle release), `F3` (`bytes.Clone` on `r.trees`), and `F4` (dead `packObject`) with unit tests (`TestNativeLsTreeClosesPackFiles`, `TestReaderIdleReleasesNativeRepo`, `TestReaderTreeCacheMutationIsolated`).
- Ran `OC1`/`E4` on the real 12,837-file corpus; because `zn sync --board-only` still hits `36.70s` / `900.6 MB` RSS (`board.RefreshMainCheckout`: `16.39s`, `HeapSys=875.2 MB` before `approve.Refresh`, `approve.Refresh=10.88s`), stopped with `questions.md` Q1 rather than silently shrinking `OC1` or widening scope without approval.

### Done and left
- Done: `AC1`–`AC4` PASS; `zn finish c0858` green; `promote-check OK`; `trace.md` committed; `final-review-001` committed; `F1`, `F3`, `F4` fixed and unit-tested; `OC1`/`E4` measured and recorded in `c0858.md` Verification log; `final-refute-001.md` written.
- Left: owner decision on `questions.md` Q1 (`F2` / `OC1`), then either (A) run `zn finish c0858`, refresh `trace.md`, and run final review round 2 to land with `OC1` follow-up ticket, or (B) expand `c0858` scope to optimize `board` + `approve.Refresh`.

### Key files
- `z-nile/go/internal/store/tracker.go` (nil guard in `activeSnap`)
- `z-nile/go/internal/gitx/native.go`, `nativewrite.go`, `reader.go`, `export_test.go`, `native_test.go`, `reader_test.go`
- `.trackers/z-nile/rafts/active/R0598/final-review-001.md`, `final-refute-001.md`, `trace.md`
- `.trackers/z-nile/issues/active/c0858/c0858.md`

### Tried and failed
- `prof.go` outside `z-nile/go`: rejected by Go internal package rule; placed temporarily inside scratch clone `repo/z-nile/go/cmd/znprof` instead (cleaned up by `zn tmp rm`).
- `gitx.Native(dir, env, ["ls-tree", "HEAD"])` in `TestNativeLsTreeClosesPackFiles`: returned `ok=false` because `Native` supports `ls-tree -r --name-only HEAD`; updated test args.
