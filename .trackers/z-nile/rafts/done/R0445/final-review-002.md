# Review 002: R0445 (final mode)
Inputs: 1dbe24cd30 (top layer code commit 43d54475ce9f29d9287b4fb44150d2dc326c4f2a), `git diff 018eca8fc2c1bf5fa7bcd354cec7d08e82b27bb5..43d54475ce`, `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0445/{R0445.md,final-review-001.md,final-refute-001.md,harvest.md}`, `.trackers/z-nile/issues/active/c0754/{c0754.md,check.sh,acceptance/preflight_cache_test.go}`.

Round 2 checks the round-1 fixes (`final-review-001.md` / `final-refute-001.md`):
- **F1 (accepted / fixed)**: `preflightCacheDir` in `z-nile/go/internal/cmd/guardutil/modelpreflight_cache.go:62-67` now trims trailing slashes before checking `!= "" && filepath.IsAbs(...)` for both `XDG_CACHE_HOME` and `HOME`, preserving `z-nile/tests/lib/cachepaths.luau:412`'s allowlisted `HOME` return line. `TestPreflightCacheDirAndEnvRules` in `z-nile/go/internal/cmd/guardutil/guardutil_test.go:729-752` verifies `XDG_CACHE_HOME="/"` falls through to valid `HOME` and `HOME="/"` disables caching (2 invocations).
- **F2 (accepted / fixed)**: `readPreflightCache` (`modelpreflight_cache.go:165-193`) now checks `preflightDirSafe(cacheDir)` (`p2`, `p1`, `dir` non-symlink directories, skipping `/`, `.`, `/tmp`, `/var`), opens with `os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK`, and verifies `f.Stat()` `Mode().IsRegular()` and `Size() <= preflightCacheMaxBytes`. `writePreflightCache` (`modelpreflight_cache.go:195-217`) now uses `ensureSafePreflightDirs(cacheDir)` (step-by-step `os.Lstat` + `os.Mkdir` over `p3`, `p2`, `p1`, `dir`, mirroring `proofcache.ensureSafeDirs`). `TestPreflightCacheSchemaAndSymlinkDir` (`guardutil_test.go:856-894`) verifies both a symlinked parent directory (`<link>/model-preflight`, confirming nothing is written or created inside the target) and a FIFO at the cache file path (completing promptly with a live fallback).

No new defects found in the round-2 diff.

## Code & design checks
- **Correctness**: `./zn check c0754` passed (proof-cache hit on `43d54475ce`); direct `go test -v -count=1 -run 'TestPreflightCache' ./internal/cmd/guardutil` and `go test -count=1 ./internal/cmd/guardutil ./internal/modtest` passed (`ok znile/internal/cmd/guardutil 0.374s`, `ok znile/internal/modtest 0.534s`). `z-nile/check.sh --affected` passed `stylua`, `selene`, `skills`, `doctor --parity`, `gofmt`, `go vet`, and `znlive`/`zn` builds (its inner `znlive pool-exec` refused under this worker's outer sandbox; unit tests verified directly).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- ...` lists only `A .trackers/z-nile/issues/active/c0754/acceptance/watch.txt`; `c0754/check.sh` and `c0754/acceptance/preflight_cache_test.go` are untouched.
- **Weak tests**: The added tests for slash-only `XDG_CACHE_HOME`/`HOME`, symlinked parent dir, and FIFO are parallel, deterministic, and assert negative/fail-closed behavior.
- **Design adherence, Architecture, Performance, Repository safety, Bounded commands, Overrides, Mutants, Ruling lines, Avoid list, Taste**: Unchanged from round 1 and verified clean on the round-2 hunks.
- **Trace**: `trace.md` filled for `43d54475ce9f29d9287b4fb44150d2dc326c4f2a` and verified with `./zn trace R0445 --check`.

## Judged criteria (final mode)
none

Verdict: approve
