# Review 002: R0638 (final mode)
Inputs: HEAD 9b30d25fd0 (top finish commit 2d7e3f40ae3db86968bcc88bef542b35ef5d58b4, a squash whose `z-nile/go` tree is byte-identical to the round-1 fix commit 15bd0d0f284a4a841157f55a4f3065cc631de52a: `git diff 15bd0d0f28 2d7e3f40ae -- z-nile/go` is empty); `git diff origin/main...HEAD` (origin/main ff5bdeddbd); `final-review-001.md`; `final-refute-001.md`; `harvest.md`; `.trackers/z-nile/issues/active/f0885/f0885.md`, `check.sh`, `acceptance/f0885_test.go`; `trace.md` (this round's, `zn trace R0638 --check --file …` → `ok: R0638`).

Round 2 is delta-only (c0666): it checks the two answers in `final-refute-001.md` and the lines they touched.

## Answers to round 1

- **final-review-001 F1 (high), answered `fixed 15bd0d0f28`: accepted. The fix is real.**
  - `types.go:312-315,357-358` adds `cachedStats{body, etag}`, `statsCached atomic.Pointer[cachedStats]` and `overlaysApplied bool` on `Snapshot`. `statsview.go:296-299` stores `statsCached` only inside `statsOnce.Do`, and only when the body is non-empty.
  - `index.go:2803-2819` sets `out.overlaysApplied = true`. It carries stats forward only when `base.overlaysApplied` is true, `key.MainCommitSHA != ""`, all three key SHAs match, and `base.statsCached.Load() != nil`. It never calls `statsFromSnap(base)` under `idx.mu`, so a rebuild no longer encodes stats eagerly. `out` is not yet published when its `statsOnce.Do` is sealed, so no reader can race it.
  - Checked whether matching on the three SHAs is enough. `encodeStatsView` (`statsview.go:101-200`) reads these fields: `Where`, `Closed`, `DoneAt`, `ProvenanceText`, `Created`, `CommittedSpend`, `BusSpend`, the review and guess counters, and `BuiltAt`. All of them come from the tracker tree or main commit, except `BusSpend`, which follows `idx.busSpend`. `refreshBusCacheLocked` reloads that only when `SpendRefSHA` changes (`index.go:2349-2359`). So no overlay-only state (claims, workers, worktrees) can leave a carried-forward body stale. The `TrackerTreeSHA` comparison is always true here, because `key.TrackerTreeSHA = base.Key.TrackerTreeSHA` (`index.go:2776`). That is harmless: `overlaysApplied` is false on a base fresh from a full or incremental rebuild, so a tree change never carries stats forward.
  - Coverage, observed: `go test -race -covermode=atomic -run 'TestStatsOverlayLazinessAndBusSpendPreservation|TestMultiHeaderAcceptEncodingAndIfNoneMatch|TestStatsJSONFast_DoneCounters' ./internal/trackerindex ./internal/web` passed. The carry-forward block `index.go:2814-2817` ran 3 times (the 3 warm pokes). `statsview.go:160` (`rows = it.BusSpend`) ran 3 times, where round 1 saw 0.
  - The new test `gzip_test.go:223-334` asserts laziness after a cold full rebuild, a never-warmed poke and an incremental rebuild (`statsCached.Load() == nil`). It asserts that the ETag stays the same across warm pokes, with 4 concurrent `StatsJSONFast` readers under `-race`. It asserts that the ETag advances on a new commit. In all three cases it checks for f0010's own `first-pass` 500-token row. Deleting the carry-forward block would fail the warm-poke tag assertion: `BuiltAt` is in milliseconds and sits inside the hashed body. The tightened assertion at `swr_test.go:361` can no longer be met through d0009's causal re-attribution.
  - Nothing broke in the touched lines.
- **final-review-001 F2 (medium), answered `fixed 15bd0d0f28`: accepted. The fix is real.**
  - `headerCSV` (`etag.go:147-158`) returns the `Values` slice element directly when there is one header line, so it does not allocate. It joins two or more lines with `,` (RFC 9110 §5.3).
  - All six header reads in `servePreEncodedGzip`, `serveFacts` and `servePreEncodedWithType` (`etag.go:163,175,191,198,230,237`) use it. `grep -n 'Header.Get("Accept-Encoding")\|Header.Get("If-None-Match")' z-nile/go/internal/web/*.go` finds no non-test reads left.
  - `TestMultiHeaderAcceptEncodingAndIfNoneMatch` (`gzip_test.go:317-390`) drives all three helpers through `Header.Add` with the recommended cases: `[br, gzip]` gives gzip, `[gzip, gzip;q=0]` gives plain, and a match on the second If-None-Match line gives 304. Its coverage hits both the one-line and the joined branch of `headerCSV`.
  - Design rule 3's text still names `r.Header.Get`. The change from it is recorded, with its reason, in the F2 answer in `final-refute-001.md`, so it is not an unrecorded deviation.

No new findings. Nothing in the changed lines is a defect, and no defect appears that round 1 could not have seen.

## Checks summary (round 2, delta)
- **Correctness**: `ZN_PROOF_CACHE=off zn check f0885` passed 4/4 (AC1-AC4, including `gofmt -l`, `go vet` and `go test -race` on `internal/trackerindex`, `internal/web` and `internal/livecmd`), observed this round. The targeted `-race` coverage run above also passed. I did not rerun `z-nile/check.sh --affected`, following the kernel-zone guidance to run targeted tests only, one gate at a time (d0426). Its Go source is byte-identical to the round-1 fix commit, and `results.txt` on HEAD records no failing line.
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` over the sequestered paths lists only `A .trackers/z-nile/issues/active/f0885/acceptance/watch.txt`. That is the watch map `zn finish` writes (zz-test skill, the watch-map capture rules), not an edit to a spec. `check.sh` and `acceptance/f0885_test.go` are unchanged from origin/main.
- **Weak tests**: the F1/F2 tests have positive and negative cases, run in parallel, do not depend on the wall clock for their verdicts (only `BuiltAt` inequality), and were verified by coverage.
- **Design adherence**: matches the Design, with the F2 change recorded in the refute.
- **Architecture rules**: Go standard library only (`sync/atomic`). The fix adds no new exported identifiers. `headerCSV` has a one-line doc comment. The unexported `cachedStats` has none, and the one-line doc rule covers only exported identifiers.
- **Performance**: the stats carry-forward is an O(1) atomic load under `idx.mu`, with no encoding there. `headerCSV` does not allocate on the one-line path.
- **Judged criteria**: none (AC5/AC6 in the trace skeleton are the empty Judged and Observed sections).
- **Repository safety**: the new tests use `setupGzipTestRepo`/`t.TempDir()` fixtures and make no signal or kill calls. No guard files changed.
- **Everything in the first round / Comprehension goldfish**: the fixes keep AC2, since `POST /api/stats/views` still clears `h.statsCached` (`stats.go:424-428`). They keep AC3, since cache hits remain zero-encode. They keep the D2 rule that stats are built lazily.
- **Evidence verification**: both refute lines cite commit 15bd0d0f28, which exists and whose source matches HEAD. The claimed tests exist and pass.
- **Lessons**: `zn lessons etag gzip cache snapshot` returned `(none)`. The harvest entries for F1/F2 are both marked `one-off`, which holds: each is a build slip specific to this code.
- **Ruling line, Bounded commands, Overrides, Avoid list, Taste**: the fix changes none of these: no `shipped:` or ruling line, no unbounded process, `Overrides: none`, and no Avoid or `taste.md` conflict. **Mutants**: suspended (`[gate] mutants = "suspended"` on origin/main).
- **Code simplification**: the `TrackerTreeSHA` comparison at `index.go:2810` is always true and could be dropped. It is a harmless guard in case the key construction changes later, so it is not raised (low, delta-only rule).
- **Risk level**: f0885 is `normal`, and round 1 audited its design. No raise is needed.

Acceptance audit: pass — `acceptance/watch.txt` is a new watch map `zn finish` wrote (one source path per line, no spec content); `acceptance/f0885_test.go` and `check.sh` are unchanged from origin/main.

## Judged criteria (final mode)
none

Verdict: approve
