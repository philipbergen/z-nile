# Review 001: R0598 (final mode)
Inputs: 904b69c109 (trace skeleton), 21b4cb3f67 (c0858), git diff origin/main...HEAD, .trackers/z-nile/issues/active/c0858/{c0858.md,check.sh,acceptance/c0858_test.go,explainer.html,decisions.md,results.txt}, .trackers/z-nile/rafts/active/R0598/{R0598.md,check.sh,handoff.md,trace.md}

### F1 [high] Open pack/index file descriptors leak in `gitx.Native` and `writeRepo`, and `PoolReader` never releases `nativeRepo` handles or tree cache on idle
Where: z-nile/go/internal/gitx/native.go:76, z-nile/go/internal/gitx/native.go:952-975, z-nile/go/internal/gitx/nativewrite.go:46, z-nile/go/internal/gitx/reader.go:464-547,662-678
Evidence: `nativeRepo.objectSized` now opens `.idx` (`r.openPackIdx`) and `.pack` (`pf.packFile`) `*os.File` handles and retains them in `r.packFiles` until `r.closeFiles()` is called. Only `Reader.Close()` and `Reader.nativeRepoLocked()` call `closeFiles()`. `gitx.Native` (`native.go:76`, which reads objects for `ls-tree` and peeled `rev-parse` via `r.object`) and `writeRepo` (`nativewrite.go:46`, whose callers `treeOf`/`diffTrees` call `r.object`) call `openNative` and never call `defer r.closeFiles()`. In addition, `Reader.requestLocked` returns early on `r.nativeLocked` (`reader.go:501`) without arming `r.idle`, and `dropLocked()`/`armIdleLocked()` only close `r.proc`, never `r.nativeRepo.closeFiles()`. Thus `PoolReader` (up to 64 persistent readers in `znlive`) retains open `.idx`/`.pack` FDs and up to 512 cached tree slices per reader indefinitely.
Critique: This is a file-descriptor leak regression in `gitx.Native` and `nativewrite.go` (previously `packOffset` and `packObject` closed their `*os.File` via `defer f.Close()` before returning) and violates `c0858.md` Rule R1's invariant that cached pack index `*os.File` descriptors never leak. Adding `defer r.closeFiles()` only to `gitx.Native` would still leave `writeRepo` callers and long-lived `PoolReader` instances leaking FDs and tree buffers in `znlive`.
Consequences: Releasing `r.nativeRepo.closeFiles()` (and resetting `r.nativeRepo = nil; r.nativeTried = false`) on `Reader` idle means `armIdleLocked()` must be armed whenever `r.proc != nil || r.nativeRepo != nil` (including after `r.nativeLocked` succeeds) so native-only pooled readers actually drop handles after `opts.Idle` (300ms) and re-open cleanly on the next request. Every `openNative` caller (`gitx.Native`, `FetchAnswer` at `native.go:3039`, `refAmbiguous` at `reader.go:1049`, and every `writeRepo` caller in `nativewrite.go`) must defer `r.closeFiles()` so no path can leak FDs now or if it later reads packed objects.
Recommendation:
1. Add `defer r.closeFiles()` immediately after `openNative` succeeds in `gitx.Native` (`native.go:76`), `FetchAnswer` (`native.go:3039`), and `refAmbiguous` (`reader.go:1049`), and ensure every `writeRepo` caller in `nativewrite.go` defers `r.closeFiles()`.
2. In `z-nile/go/internal/gitx/reader.go`, close `r.nativeRepo.closeFiles()` (and set `r.nativeRepo = nil; r.nativeTried = false`) in `dropLocked()` and the `armIdleLocked()` callback, allow `armIdleLocked()` to run when `r.proc != nil || r.nativeRepo != nil`, and arm idle after `r.nativeLocked` succeeds.
3. Add unit tests in `z-nile/go/internal/gitx/native_test.go` and `reader_test.go` covering packed `gitx.Native` (`ls-tree`) cleanup and `Reader` idle release of `nativeRepo` handles.
Erred: zz-execute
Upstream: z-design

### F2 [high] Observed criterion `OC1` / Phase 1 experiment `E4` (`<10s` wall time and `<250 MB` peak RSS on the real `.trackers/` corpus) was not run or recorded
Where: .trackers/z-nile/issues/active/c0858/c0858.md:440-441,449-453, .trackers/z-nile/rafts/active/R0598/handoff.md
Evidence: `c0858.md` specifies `OC1` (traced as `c0858:AC6`): "On the real ~12,726-file `.trackers/` corpus, time `zn sync --board-only` and `zn approve --dry-run <id>` with `/usr/bin/time -l` and confirm wall time `<10s` and peak RSS `<250 MB` with unchanged output", and `E4 (Phase 1)` / `Implementation steps` step 5 require running this measurement after R1–R5. Neither `c0858.md`'s `## Verification log` nor `R0598/handoff.md` contains any `/usr/bin/time -l` measurement, wall time, or peak RSS on the real corpus — only `zn check c0858` on the 80-issue synthetic fixture.
Critique: The 80-issue fixture in `c0858_test.go` checks GC churn (`gctrace=1`), not `<10s` wall time or `<250 MB` peak RSS on the real ~12,726-file corpus where unbatched `board.claimedOn` or `readFacts` can still dominate (as `E4` warned). Omitting `E4`/`OC1` leaves an acceptance criterion unproven and violates `zz-review` Evidence verification and Design adherence.
Consequences: Running `zn sync --board-only` directly in the main checkout would mutate the main checkout (forbidden by `zz-rules`). The measurement for `zn sync --board-only` must therefore run against a throwaway clone/copy of the real corpus created under `.cache/.tmp/` via `zn tmp new` (with `ZN_LIVE_DIR` inside that temp dir) and removed via `zn tmp rm`, while `zn approve --dry-run c0858` can run read-only in the worktree; both must run bounded via `zn run --time 60 -- /usr/bin/time -l ...`. If either exceeds `10s` wall or `250 MB` peak RSS, the `E4` fallback (e.g. batching `claimedOn` in `board/read.go`) must be implemented in this raft before finishing.
Recommendation: Run `E4`/`OC1` against the real ~12,726-file `.trackers/` corpus with `zn run --time 60 -- /usr/bin/time -l ...` (using a temporary clone under `.cache/.tmp/` for `zn sync --board-only` so the main checkout is untouched), verify wall time `<10s` and peak RSS `<250 MB` with unchanged output (applying the `E4` fallback if needed), and append the exact commands, wall times, and peak RSS figures to `c0858.md`'s `## Verification log`.
Erred: zz-execute
Upstream: none

### F3 [medium] `nativeRepo.objectSized` returns shared `r.trees[oid]` slice without copying, allowing `Reader.Read` callers to corrupt cached trees
Where: z-nile/go/internal/gitx/native.go:898-913
Evidence: `objectSized` stores the returned `out` slice directly in `r.trees[oid]` (`r.trees[oid] = data`) and on cache hits returns `cached` directly (`return "tree", int64(len(cached)), cached, true`). `Reader.Read` (`reader.go:195`) returns `Object{Data: data}` to external callers. If a caller mutates `obj.Data` in place after either the first read or a cached read, `r.trees[oid]` is silently corrupted for all subsequent `Read`/`Tree`/`Walk` calls on that `Reader`.
Critique: Returning the cached slice directly avoids a copy on hits, but `Object.Data` is an exported mutable `[]byte` with no immutability guarantee, creating a latent cache-aliasing defect.
Consequences: Cloning on store (`bytes.Clone(data)`) and on hit (`bytes.Clone(cached)`) in `objectSized` (or cloning at `Reader.Read` while keeping `r.trees` private to read-only `Tree`/`Walk`) prevents external callers from corrupting cached tree bytes while keeping pack/zlib decompression avoided.
Recommendation: Clone the tree bytes when storing into and returning from `r.trees` (or clone on `Reader.Read` return), and add a test in `z-nile/go/internal/gitx/reader_test.go` that reads a tree OID twice via `r.Read`, mutates `obj1.Data[0]`, and asserts `obj2.Data` is unchanged.
Erred: zz-execute
Upstream: none

### F4 [low] Dead `packObject` helper left in `z-nile/go/internal/gitx/native.go`
Where: z-nile/go/internal/gitx/native.go:1200-1210
Evidence: `packObject(pack string, off int64, body bool)` has zero callers anywhere in the repository; `objectSized` now calls `packObjectFile` directly.
Critique: Unused helper is dead code left behind after refactoring (`zz-review` Code simplification).
Consequences: None; `packObject` is unexported and unreferenced.
Recommendation: Delete `packObject` from `z-nile/go/internal/gitx/native.go`.
Erred: zz-execute
Upstream: none

## Code checks summary
- **Correctness**: `zn check c0858` passed (`proof-cache: hit item-check c0858`) and `z-nile/check.sh --affected` passed (`GATE PASSED (affected)`, 180.8s, all affected Go packages green). Found FD leak regression in `gitx.Native`/`writeRepo`/`PoolReader` (F1), unexecuted `OC1`/`E4` (F2), and shared-slice aliasing in `r.trees` (F3).
- **Sequestration**: Checked `git fetch origin main && git diff --find-renames=100% --name-status origin/main...HEAD -- ...`; only `A .trackers/z-nile/issues/active/c0858/acceptance/watch.txt` (generated by `zn finish`). Neither `check.sh` nor `acceptance/c0858_test.go` was modified.
- **Weak tests**: Unit tests cover config/`core.worktree` invalidation, `refs/replace` invalidation, `store.Snapshot` memory-only reads, `provItems` spend union, `newGatherer` snapshot reuse and `collapsedRaftMode` memoization, and zero-alloc `PathOverlaps`. Missing tests for `gitx.Native` FD cleanup, `Reader` idle release, and `r.trees` mutation isolation (covered in F1 and F3).
- **Design adherence**: R1–R5 implemented and deviations documented in `Verification log`; `OC1`/`E4` omitted (F2).
- **Architecture rules**: Go stdlib only, no CGO, `gofmt`/`go vet`/`sigguard` clean, exported `store` symbols documented in one line, `internal/gitx` keeps new helpers unexported (`f0643` AC5 clean), fail-closed stamp checks.
- **Performance**: Eliminates per-object config/packed-refs/pack-idx churn, redundant `.trackers/` scans, `who.SpendOf` loop, `PathOverlaps` allocs, and repeated `PartitionCoupledGroups`/`CheckSingleReady` scans. `PoolReader` idle release needed to bound daemon FD/memory retention (F1); real-corpus `<10s`/`<250 MB` confirmation still pending (F2).
- **Repository safety**: No spec or `check.sh` touches the real repository; no signal/kill calls added (only `syscall.Stat_t` for inode stamps).
- **Lessons**: Checked `zn lessons --for R0598 --diff --mode final --when build --full`; `lessons_harvest = "suspended"` in `origin/main:z-nile/settings.toml`; no `reworks:` needed.
- **Ruling line / Bounded commands / Overrides / Mutants**: No ruling lines added; no unbounded commands added; `Overrides: none` (zero promoted specs modified); `mutants = "suspended"` in `origin/main:z-nile/settings.toml`.
- **Avoid list / Taste**: Checked `z-nile/README.md` Avoid list and `taste.md`; no violations.
- **Design mode check (unreviewed `risk: normal` ticket `c0858`)**: Capture fidelity, `decisions.md`, `explainer.html` (`zn explain c0858` ok), `Producer / Consumer / Lifecycle Matrix`, `Overrides: none`, and `E1`–`E3` stub/profiling evidence all hold. `risk: normal` is appropriate; no `Level:` raise needed.
- **Trace**: `zn trace R0598 --check --file .../trace.md` passed (`ok: R0598`).

## Judged criteria (final mode)
- none (c0858 has no Judged criteria)

Verdict: changes
