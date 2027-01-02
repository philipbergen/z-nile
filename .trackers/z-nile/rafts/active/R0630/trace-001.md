# Trace: R0630

Commit: f0c377d28a836dd5badc9e52326d8f953af722c6

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0887:P1: Canonicalize TMPDIR/GOTMPDIR to physical path so go_test_cache avoids testlog bloat and computeTestInputsID stalls |  |  |  |
| d0887:AC1: Running a 2,000-stat `t.TempDir()` fixture twice through `z-nile/check.sh`'s `go_test_guarded()` with `go_test_cache = "on"` active writes `0` `# test log` files and `0` `# test log` bytes under `GOCACHE`, keeps compiled `.a` cache entries present, executes the test binary on run 1 (passing `-count=1` to `pickman_signal_jail -- go test`), and hits the per-package test-result cache on run 2 without re-executing the test binary. |  |  |  |
| d0887:AC2: `zn gocache test-plan` and `zn gocache test-record` invalidate cached pass results on Go source, test, `testdata`, transitive dependency, `go.mod`, flag, or tracked test-env changes, stay invariant across `TMPDIR` changes, and fail closed (uncached `MISS`, no writes) on `ZN_GO_TEST_CACHE=off`, `PICKMAN_TEST_JAIL` without `ZN_GO_TEST_CACHE_DIR`, symlinked cache directories/receipts, or corrupt/oversized receipts. |  |  |  |
| d0887:AC3: `z-nile/settings.toml` omits `go_test_cache = "on"`, `go_test_flags()` preserves its `c0609`/`d0760` contract, and `go_test_guarded()` strips `ZN_BIND_MEMBERS`/`ZN_BIND_EARLY` and falls back fail-closed to `go test -count=1` when `test-plan` fails. |  |  |  |
| d0887:AC4: Touched Go packages (`./cmd/zn`, `./internal/gocache`, `./internal/cmd/gocache`, `./internal/modtest`) pass `gofmt -l`, `go vet`, `cmd/sigguard`, and `go test -count=1`, and `TestZnGuardsTwin/cache-paths` passes. |  |  |  |
| d0887:AC5: none |  |  |  |
| d0887:AC6: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/check.sh |  |
| z-nile/go/cmd/zn/main.go |  |
| z-nile/go/internal/cmd/gocache/gocache.go |  |
| z-nile/go/internal/cmd/gocache/gocache_test.go |  |
| z-nile/go/internal/gocache/testcache.go |  |
| z-nile/go/internal/gocache/testcache_test.go |  |
| z-nile/tests/lib/cachepaths.luau |  |
