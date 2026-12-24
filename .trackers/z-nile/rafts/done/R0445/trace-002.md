# Trace: R0445

Commit: 43d54475ce9f29d9287b4fb44150d2dc326c4f2a

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0754:P1: `PreflightTimeout` in `z-nile/go/internal/cmd/guardutil/modelpreflight.go:20` is hardcoded to `15 * time.Second`, and `ProbeCLI` (`modelpreflight.go:553`) runs each CLI's live model catalog probe (such as `agy models`) with zero caching and no retry. | .trackers/z-nile/issues/active/c0754/c0754.md:36-46 | .trackers/z-nile/issues/active/c0754/check.sh:74-75 | z-nile/go/internal/cmd/guardutil/modelpreflight.go:20-23, z-nile/go/internal/cmd/guardutil/modelpreflight.go:554-609 |
| c0754:P2: When `agy models` hovers at 11–18s, `./zn dispatch` and `./zn idea` flap and fail on live model preflight (observed twice in a row dispatching `c0188` on 2026-12-23: `agy models timed out after 15s` and `agy models failed (Fetching available models...)`). | .trackers/z-nile/issues/active/c0754/c0754.md:36-46 | .trackers/z-nile/issues/active/c0754/check.sh:74-75 | z-nile/go/internal/cmd/guardutil/modelpreflight.go:20-23, z-nile/go/internal/cmd/guardutil/modelpreflight.go:565-609, z-nile/go/internal/cmd/guardutil/modelpreflight_cache.go:44-217 |
| c0754:S1: Increase `PreflightTimeout` in `z-nile/go/internal/cmd/guardutil/modelpreflight.go:20` from `15 * time.Second` to `60 * time.Second` (and optionally cache a successful probe result briefly or keep `ProbeCLI`'s zero-cache behavior with a 60s timeout — to be decided in `z-design`), updating its doc comment and unit tests. | .trackers/z-nile/issues/active/c0754/c0754.md:36-93 | .trackers/z-nile/issues/active/c0754/check.sh:74-77 | z-nile/go/internal/cmd/guardutil/modelpreflight.go:20-23, z-nile/go/internal/cmd/guardutil/modelpreflight.go:554-609, z-nile/go/internal/cmd/guardutil/modelpreflight_cache.go:1-217 |
| c0754:AC1: `PreflightTimeout` is `60s`, `PreflightCacheTTL` is `5m`, and `EvaluateCLI` formats timeout as `60s`. | .trackers/z-nile/issues/active/c0754/c0754.md:37-40 | .trackers/z-nile/issues/active/c0754/check.sh:74 | z-nile/go/internal/cmd/guardutil/modelpreflight.go:20-23 |
| c0754:AC2: `ProbeCLI` caches valid probes for `5m` under `ZN_MODEL_PREFLIGHT_CACHE_DIR`, invalidates on TTL expiry or binary change, and skips caching failures or unparseable stdout. | .trackers/z-nile/issues/active/c0754/c0754.md:41-93 | .trackers/z-nile/issues/active/c0754/check.sh:75 | z-nile/go/internal/cmd/guardutil/modelpreflight.go:565-609, z-nile/go/internal/cmd/guardutil/modelpreflight_cache.go:44-217 |
| c0754:AC3: `ProbeCLI` runs `guard` before cache, honors bypass env vars (`ZN_MODEL_PREFLIGHT_CACHE=off`, `PICKMAN_TEST_JAIL`), and fails closed on corrupt, mismatched, future-dated, oversized, or symlinked cache files. | .trackers/z-nile/issues/active/c0754/c0754.md:41-93 | .trackers/z-nile/issues/active/c0754/check.sh:76 | z-nile/go/internal/cmd/guardutil/modelpreflight.go:554-570, z-nile/go/internal/cmd/guardutil/modelpreflight_cache.go:44-217 |
| c0754:AC4: `guardutil` and `internal/modtest` pass `gofmt`, `go vet`, `sigguard`, and `go test -count=1`, and `zz-rules` and `c0494` overrides match. | .trackers/z-nile/issues/active/c0754/c0754.md:95-100 | .trackers/z-nile/issues/active/c0754/check.sh:36-77 | z-nile/go/internal/cmd/guardutil/modelpreflight.go:20-23, z-nile/go/internal/cmd/guardutil/modelpreflight_cache.go:1-217, z-nile/tests/lib/cachepaths.luau:411-413 |
| c0754:AC5: none | .trackers/z-nile/issues/active/c0754/c0754.md:174 | .trackers/z-nile/issues/active/c0754/check.sh:79 | z-nile/go/internal/cmd/guardutil/modelpreflight.go:20 |
| c0754:AC6: none | .trackers/z-nile/issues/active/c0754/c0754.md:177 | .trackers/z-nile/issues/active/c0754/check.sh:79 | z-nile/go/internal/cmd/guardutil/modelpreflight.go:20 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/guardutil/guardutil_test.go | c0754:S1, c0754:AC1, c0754:AC2, c0754:AC3, c0754:AC4 |
| z-nile/go/internal/cmd/guardutil/modelpreflight.go | c0754:P1, c0754:P2, c0754:S1, c0754:AC1, c0754:AC2, c0754:AC3, c0754:AC4 |
| z-nile/go/internal/cmd/guardutil/modelpreflight_cache.go | c0754:P2, c0754:S1, c0754:AC2, c0754:AC3, c0754:AC4 |
| z-nile/tests/lib/cachepaths.luau | c0754:AC4 |
