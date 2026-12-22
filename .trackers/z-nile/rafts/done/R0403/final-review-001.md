# Review 001: R0403 (final mode)
Inputs: commit 7c12dac30c (layer 7cf53e06b4ff6013f30739748687f8791d311ef0), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0403/R0403.md`, `.trackers/z-nile/rafts/active/R0403/check.sh`, `.trackers/z-nile/issues/active/d0740/d0740.md`, `.trackers/z-nile/issues/active/d0740/check.sh`, `.trackers/z-nile/issues/active/d0740/acceptance/fetch_head_race_test.go`, `./zn capture d0740`, `z-nile/go/internal/proc/flock.go`, `taste.md`

## Code mode checks
- **Correctness**: Verified `withMainSyncLock`, `FetchMain`, and `PullMain` in `z-nile/go/internal/cmd/stateutil/stophelper.go`, `afterLanding` in `z-nile/go/internal/cmd/done/done.go`, and `run`/`bring` in `z-nile/go/internal/cmd/sync/sync.go`. `proc.AcquireLock` enforces `checkLockParentDir` (rejecting symlinked `.cache` and wrong UID) and `O_NOFOLLOW` on `main-sync.lock` with a 30s wait deadline and context cancellation. Ran `z-nile/check.sh --affected` (`GATE PASSED (affected)`, 13.5s) and uncached `ZN_PROOF_CACHE=off ./zn check d0740` (`5/5 criteria passed`, 43s).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` listed only `A .trackers/z-nile/issues/active/d0740/acceptance/watch.txt` (written by `./zn finish`). No sequestered `check.sh` or `fetch_head_race_test.go` edits.
- **Weak tests**: `acceptance/fetch_head_race_test.go` exercises real `zn sync --sync-board` and `zn ready R0001` binaries against real git fixtures with multi-ref `branch.main.merge` + `remote.origin.fetch` and concurrent `refs/zn/state/spend` fetches, verifies 4 concurrent `zn sync` workers serialize without `index.lock` leftovers, tests symlinked `.cache/main-sync.lock` failing closed without moving `HEAD` or touching the target, and AST-scans `z-nile/go/internal/cmd` for bare `"pull"` calls.
- **Design adherence**: Matches `d0740.md` Design and Implementation steps. The two minor deviations (updating `TestNoOrigin` in `sync_test.go` and `TestWaveB3` in `wave_b3_test.go` for the explicit refspec fetch error prefix, and adding `stophelper.go`'s `filepath.Join(mainRoot, ".cache")` line to `z-nile/tests/lib/cachepaths.luau`) are accurately documented in `## Verification log`.
- **Architecture rules**: Standard library Go only, `gofmt -l` empty, `go vet ./...` clean, `sigguard` clean, exported `FetchMain` and `PullMain` documented in one line each, bounded 30s lock wait with `ctx`, fail-closed symlink checks, and explicit refusal messages naming the lock path or git command.
- **Performance**: O(1) per call; `git fetch --quiet origin +refs/heads/main:refs/remotes/origin/main` continues to hit `gitx.FetchAnswer` natively when up-to-date.
- **Repository safety**: `fetch_head_race_test.go` builds `zn` into a temp dir cleaned in `TestMain`, runs fixtures in `t.TempDir()` with `tester@example.invalid` and `ZN_LIVE=off`, and `check.sh` runs all Go tests under `pickman_signal_jail`. `cachepaths.luau` documents `stophelper.go`'s `.cache` usage; no guards weakened.
- **Lessons**: `./zn lessons pull sync lock flock symlink fetch cachepaths` returned none; `[gate] lessons_harvest = "suspended"` on `origin/main:z-nile/settings.toml`.
- **Ruling line**: No `shipped:` or `Ruled (user, ...)` lines added in the diff.
- **Bounded commands**: Design experiments E1/E3 ran under `./zn run --time 30` / `60`; no unbounded processes in diff.
- **Regressions and Overrides**: `Overrides: none`. Zero promoted specs modified; grep across `z-nile/tests/` and `z-nile/go/` confirmed no remaining test pins the old `git pull --quiet --ff-only` or `git fetch --quiet origin main` error prefixes.
- **Mutants**: Skipped because `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`.
- **Comprehension goldfish / Evidence verification / Code simplification**: All requirements from `./zn capture d0740` and `d0740.md` are satisfied end to end, verification claims match observed runs, and the implementation centralizes locking cleanly in `withMainSyncLock` with no unnecessary indirection.
- **Avoid list & Taste**: Checked `z-nile/README.md` Avoid list (no applicable entries) and `taste.md` (fully aligned).

## Design check (unreviewed `risk: normal` ticket `d0740`)
- Reviewed `d0740.md` against Design mode checks: scope matches `./zn capture d0740` (`1e9c838ddfc8`) and the user's 2026-12-22 decision; `Mutants: mutants.md` and explicit behavioral rules are present; E1–E3 cover the reproduction, cycle check, and stub-fixture sanity check; all four Producer/Consumer/Lifecycle Matrix lines are concrete; `risk: normal` is appropriate (no `Level:` raise needed).

## Judged criteria (final mode)
none

Verdict: approve
