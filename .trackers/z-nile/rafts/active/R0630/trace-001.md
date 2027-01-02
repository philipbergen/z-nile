# Trace: R0630

Commit: f0c377d28a836dd5badc9e52326d8f953af722c6

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0887:P1: Canonicalize TMPDIR/GOTMPDIR to physical path so go_test_cache avoids testlog bloat and computeTestInputsID stalls | .trackers/z-nile/issues/active/d0887/d0887.md:26 (the capture's idea challenge disproved canonicalizing; the Solution keeps the outcome) | .trackers/z-nile/issues/active/d0887/check.sh:62 TestD0887AC1_GoTestGuardedCachesWithoutTestLog | z-nile/check.sh:872 |
| d0887:AC1: Running a 2,000-stat `t.TempDir()` fixture twice through `z-nile/check.sh`'s `go_test_guarded()` with `go_test_cache = "on"` active writes `0` `# test log` files and `0` `# test log` bytes under `GOCACHE`, keeps compiled `.a` cache entries present, executes the test binary on run 1 (passing `-count=1` to `pickman_signal_jail -- go test`), and hits the per-package test-result cache on run 2 without re-executing the test binary. | .trackers/z-nile/issues/active/d0887/d0887.md:112 | .trackers/z-nile/issues/active/d0887/check.sh:62 TestD0887AC1_GoTestGuardedCachesWithoutTestLog | z-nile/check.sh:890 |
| d0887:AC2: `zn gocache test-plan` and `zn gocache test-record` invalidate cached pass results on Go source, test, `testdata`, transitive dependency, `go.mod`, flag, or tracked test-env changes, stay invariant across `TMPDIR` changes, and fail closed (uncached `MISS`, no writes) on `ZN_GO_TEST_CACHE=off`, `PICKMAN_TEST_JAIL` without `ZN_GO_TEST_CACHE_DIR`, symlinked cache directories/receipts, or corrupt/oversized receipts. | .trackers/z-nile/issues/active/d0887/d0887.md:63 | .trackers/z-nile/issues/active/d0887/check.sh:63 TestD0887AC2_TestCacheInvalidationAndFailClosed | z-nile/go/internal/gocache/testcache.go:705 |
| d0887:AC3: `z-nile/settings.toml` omits `go_test_cache = "on"`, `go_test_flags()` preserves its `c0609`/`d0760` contract, and `go_test_guarded()` strips `ZN_BIND_MEMBERS`/`ZN_BIND_EARLY` and falls back fail-closed to `go test -count=1` when `test-plan` fails. | .trackers/z-nile/issues/active/d0887/d0887.md:113 | .trackers/z-nile/issues/active/d0887/check.sh:64 TestD0887AC3_SettingsAndFallbackContracts | z-nile/check.sh:860 |
| d0887:AC4: Touched Go packages (`./cmd/zn`, `./internal/gocache`, `./internal/cmd/gocache`, `./internal/modtest`) pass `gofmt -l`, `go vet`, `cmd/sigguard`, and `go test -count=1`, and `TestZnGuardsTwin/cache-paths` passes. | .trackers/z-nile/issues/active/d0887/d0887.md:191 | .trackers/z-nile/issues/active/d0887/check.sh:65 | z-nile/tests/lib/cachepaths.luau:440 |
| d0887:AC5: none | .trackers/z-nile/issues/active/d0887/d0887.md:194 (Judged: none) | .trackers/z-nile/issues/active/d0887/check.sh:65 (the last check command; no line tests a "none", and this cell proves nothing) | z-nile/check.sh:860 (not a criterion; the tool derives a claim from it) |
| d0887:AC6: none | .trackers/z-nile/issues/active/d0887/d0887.md:197 (Observed: none) | .trackers/z-nile/issues/active/d0887/check.sh:65 (the last check command; no line tests a "none", and this cell proves nothing) | z-nile/check.sh:860 (not a criterion; the tool derives a claim from it) |

## Source files

| file | claims |
|---|---|
| z-nile/check.sh | d0887:P1, d0887:AC1, d0887:AC3 |
| z-nile/go/cmd/zn/main.go | d0887:AC2, d0887:AC4 |
| z-nile/go/internal/cmd/gocache/gocache.go | d0887:AC1, d0887:AC2 |
| z-nile/go/internal/cmd/gocache/gocache_test.go | d0887:AC2, d0887:AC4 |
| z-nile/go/internal/gocache/testcache.go | d0887:AC1, d0887:AC2 |
| z-nile/go/internal/gocache/testcache_test.go | d0887:AC2, d0887:AC4 |
| z-nile/tests/lib/cachepaths.luau | d0887:AC4 |
