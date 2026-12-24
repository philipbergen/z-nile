# Trace: R0445

Commit: 43d54475ce9f29d9287b4fb44150d2dc326c4f2a

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0754:P1: `PreflightTimeout` in `z-nile/go/internal/cmd/guardutil/modelpreflight.go:20` is hardcoded to `15 * time.Second`, and `ProbeCLI` (`modelpreflight.go:553`) runs each CLI's live model catalog probe (such as `agy models`) with zero caching and no retry. |  |  |  |
| c0754:P2: When `agy models` hovers at 11–18s, `./zn dispatch` and `./zn idea` flap and fail on live model preflight (observed twice in a row dispatching `c0188` on 2026-12-23: `agy models timed out after 15s` and `agy models failed (Fetching available models...)`). |  |  |  |
| c0754:S1: Increase `PreflightTimeout` in `z-nile/go/internal/cmd/guardutil/modelpreflight.go:20` from `15 * time.Second` to `60 * time.Second` (and optionally cache a successful probe result briefly or keep `ProbeCLI`'s zero-cache behavior with a 60s timeout — to be decided in `z-design`), updating its doc comment and unit tests. |  |  |  |
| c0754:AC1: `PreflightTimeout` is `60s`, `PreflightCacheTTL` is `5m`, and `EvaluateCLI` formats timeout as `60s`. |  |  |  |
| c0754:AC2: `ProbeCLI` caches valid probes for `5m` under `ZN_MODEL_PREFLIGHT_CACHE_DIR`, invalidates on TTL expiry or binary change, and skips caching failures or unparseable stdout. |  |  |  |
| c0754:AC3: `ProbeCLI` runs `guard` before cache, honors bypass env vars (`ZN_MODEL_PREFLIGHT_CACHE=off`, `PICKMAN_TEST_JAIL`), and fails closed on corrupt, mismatched, future-dated, oversized, or symlinked cache files. |  |  |  |
| c0754:AC4: `guardutil` and `internal/modtest` pass `gofmt`, `go vet`, `sigguard`, and `go test -count=1`, and `zz-rules` and `c0494` overrides match. |  |  |  |
| c0754:AC5: none |  |  |  |
| c0754:AC6: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/guardutil/guardutil_test.go |  |
| z-nile/go/internal/cmd/guardutil/modelpreflight.go |  |
| z-nile/go/internal/cmd/guardutil/modelpreflight_cache.go |  |
| z-nile/tests/lib/cachepaths.luau |  |
