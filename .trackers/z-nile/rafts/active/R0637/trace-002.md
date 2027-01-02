# Trace: R0637

Commit: 600d21315ed0cd520aa64285e553dce43403edbd

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0884:P1: Persist a versioned atomic warm disk snapshot of trackerindex under the znlive state directory across daemon restarts (split from f0871 per owner Option A, depends on f0871) so cold daemon boots serve the last published snapshot immediately as stale instead of absent while the first git rebuild runs, failing closed on corruption or symlinks. | .trackers/z-nile/issues/active/f0884/f0884.md:35-66 | .trackers/z-nile/issues/active/f0884/check.sh:99-101 | z-nile/go/internal/trackerindex/disksnap.go:19-265, z-nile/go/internal/trackerindex/index.go:97-107, z-nile/go/internal/trackerindex/index.go:122-141, z-nile/go/internal/trackerindex/index.go:296-375, z-nile/go/internal/livecmd/serve.go:218-226 |
| f0884:AC1: A warm `trackerindex.Index` with `SnapshotPath` inside `<liveDir>` persists a versioned snapshot file atomically (temp file, fsync, rename, no temp leftovers, zero repo writes or commits), and a cold-restarted `Index` hydrates `snapPtr` immediately (`DiskHydrations == 1`) to serve all six HTTP GET endpoints (`/api/units`, `/api/themes`, `/api/approvals`, `/api/item/<id>`, `/explainer/<id>`, `/api/stats`) in under 100 ms with `X-Zn-Index-State: stale` (and 304 on `If-None-Match`) and zero git subprocesses while coalescing into one background refresh that converges to `X-Zn-Index-State: fresh`. | .trackers/z-nile/issues/active/f0884/f0884.md:41-46, .trackers/z-nile/issues/active/f0884/f0884.md:49-66 | .trackers/z-nile/issues/active/f0884/check.sh:99 (TestF0884AC1_AtomicPersistAndColdRestartHydratesStale) | z-nile/go/internal/trackerindex/disksnap.go:47-75, z-nile/go/internal/trackerindex/disksnap.go:202-265, z-nile/go/internal/trackerindex/index.go:97-107, z-nile/go/internal/trackerindex/index.go:296-375, z-nile/go/internal/trackerindex/index.go:1952-1954, z-nile/go/internal/trackerindex/types.go:368-371, z-nile/go/internal/trackerindex/types.go:395, z-nile/go/internal/trackerindex/types.go:580-586 |
| f0884:AC2: Corrupt (bit-flipped), truncated, schema-mismatched, and symlinked snapshot files at `SnapshotPath` fail closed on startup (`DiskHydrations == 0`, `DiskDiscards == 1`), are discarded without touching any symlink target, fall back immediately to `X-Zn-Index-State: absent` in under 100 ms across HTTP GET routes while triggering a background rebuild, and recover to `X-Zn-Index-State: fresh` with a new valid snapshot on disk. | .trackers/z-nile/issues/active/f0884/f0884.md:42-45 | .trackers/z-nile/issues/active/f0884/check.sh:100 (TestF0884AC2_FailClosedDiscardsCorruptTruncatedMismatchedAndSymlinked) | z-nile/go/internal/trackerindex/disksnap.go:77-199, z-nile/go/internal/trackerindex/index.go:97-107 |
| f0884:AC3: `znlive serve` persists the warm snapshot inside `<liveDir>`, hydrates immediately on a cold restart so the first HTTP GET serves hydrated data in under 100 ms (never `absent`), and reports `disk_hydrations`, `disk_writes`, `disk_discards`, and `disk_write_errors` in `znlive status`. | .trackers/z-nile/issues/active/f0884/f0884.md:47, .trackers/z-nile/issues/active/f0884/f0884.md:83-86 | .trackers/z-nile/issues/active/f0884/check.sh:101 (TestF0884AC3_ZnliveServeColdRestartPersistsAndHydrates) | z-nile/go/internal/livecmd/serve.go:218-226, z-nile/go/internal/livecmd/busindex.go:614-617, z-nile/go/internal/trackerindex/index.go:163-166 |
| f0884:AC4: `gofmt -l` is empty and `go vet` + `go test -race` pass on `internal/trackerindex` and `internal/livecmd`. | .trackers/z-nile/issues/active/f0884/f0884.md:135-142, .trackers/z-nile/issues/active/f0884/f0884.md:150 | .trackers/z-nile/issues/active/f0884/check.sh:102 (check_go_hygiene) | z-nile/go/internal/trackerindex/disksnap_test.go:50-603, z-nile/go/internal/livecmd/busindex_test.go:408 |
| f0884:AC5: none | .trackers/z-nile/issues/active/f0884/f0884.md:152-153 (vacuous: Judged section is "none", no judged criteria) | .trackers/z-nile/issues/active/f0884/check.sh:104 (vacuous: no check tests a "none" Judged section) | z-nile/go/internal/trackerindex/disksnap.go:19 (vacuous: no code implements a "none" Judged section) |
| f0884:AC6: none | .trackers/z-nile/issues/active/f0884/f0884.md:155-156 (vacuous: Observed section is "none", no observed criteria) | .trackers/z-nile/issues/active/f0884/check.sh:104 (vacuous: no check tests a "none" Observed section) | z-nile/go/internal/trackerindex/disksnap.go:19 (vacuous: no code implements a "none" Observed section) |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/livecmd/busindex.go | f0884:P1, f0884:AC3 |
| z-nile/go/internal/livecmd/busindex_test.go | f0884:AC3, f0884:AC4 |
| z-nile/go/internal/livecmd/serve.go | f0884:P1, f0884:AC3 |
| z-nile/go/internal/trackerindex/disksnap.go | f0884:P1, f0884:AC1, f0884:AC2, f0884:AC5, f0884:AC6 |
| z-nile/go/internal/trackerindex/disksnap_test.go | f0884:AC1, f0884:AC2, f0884:AC4 |
| z-nile/go/internal/trackerindex/index.go | f0884:P1, f0884:AC1, f0884:AC2, f0884:AC3 |
| z-nile/go/internal/trackerindex/types.go | f0884:P1, f0884:AC1, f0884:AC3 |
