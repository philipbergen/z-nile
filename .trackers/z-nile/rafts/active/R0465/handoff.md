## 2026-12-24, d0760, step
### Decided and why
- Implemented Option 1 exactly per `d0760.md`: removed `go_test_cache = "on"` from `z-nile/settings.toml`, added `z-nile/go/internal/gocache` and `z-nile/go/internal/cmd/gocache`, registered `gocache` in `cmd/zn` (`commands.go`, `commands_test.go`, `front.go`, `main.go`) and `z-nile/tests/tooling/live-cli.watch.txt`.
- Added `z-nile/go/internal/gocache/gocache.go` to `z-nile/tests/lib/cachepaths.luau` because `TestZnGuardsTwin/cache-paths` requires every non-test Go file under `z-nile/go/` naming `.cache` (even `$HOME/.cache/zn/go-build`) to be allowlisted.
- Did NOT edit sequestered `.trackers/z-nile/issues/active/d0760/check.sh` or weaken `host.locateWithoutGit` / `cmd/zn/wave_ported_test.go`; escalated the `ac4()` `TMPDIR` bug via `questions.md` and a `BLOCKED:` PR comment.

### Done and left
- Done: all implementation files, unit tests (`internal/gocache`, `internal/cmd/gocache`), `cachepaths.luau` allowlist entry.
- Verified PASS: `./zn check d0760` AC1, AC2, AC3 all PASS.
- Verified PASS (with default `TMPDIR`): `gofmt -l`, `go vet`, `cmd/sigguard`, and `go test -count=1 ./cmd/zn ./internal/gocache ./internal/cmd/gocache ./internal/modtest` (`cmd/zn` 179.674s, `internal/gocache` 0.881s, `internal/cmd/gocache` 0.606s, `internal/modtest` 12.173s).
- Left: fix sequestered `d0760/check.sh` `ac4()` so it does not set `TMPDIR="$PWD/.cache/d0760-ac4.XXXXXX"` (then re-run `./zn check d0760`, `./zn finish d0760`, `z-nile/check.sh --affected`, trace skeleton, final review, and `./zn done R0465`).

### Key files
- `z-nile/settings.toml`
- `z-nile/go/internal/gocache/gocache.go`, `gocache_test.go`
- `z-nile/go/internal/cmd/gocache/gocache.go`, `gocache_test.go`
- `z-nile/go/cmd/zn/commands.go`, `commands_test.go`, `front.go`, `main.go`
- `z-nile/tests/tooling/live-cli.watch.txt`
- `z-nile/tests/lib/cachepaths.luau`
- `.trackers/z-nile/issues/active/d0760/check.sh` (sequestered, culprit in `ac4()`)

### Tried and failed
- `./zn check d0760` AC4 fails in `cmd/zn` (`TestWaveB3GuardRepoRoot`, `TestWaveB4GuardRepoRoot`, `TestWaveD1GuardRepoRoot`, `TestWaveD2GuardRepoRoot`) with exit 4 (`git cannot say which repository .../.cache/d0760-ac4.XXXXXX/.../bare is in, and .../R0465 holds a .trackers`) because `ac4()` sets `TMPDIR="$PWD/.cache/d0760-ac4.XXXXXX"` inside the worktree containing `.trackers/`.

## 2026-12-24, d0760, step
### Decided and why
- Applied Option 1 follow-through after `answered-1.md` (`d0760/check.sh` `ac4()` fixed on `main`).
- Fixed `gostatus_test.go` (`96` -> `97` for `d0760: gocache`) and `z-nile/tests/tooling/live-cli.watch.txt` sort order (`gobudget` before `gocache`), then finished layer 1 (`673e9815cd`, `GATE PASSED (static)` 111.7s, all 35 Go packages green).
- Ran `final-review-001` (`gemini-4-neon-medium`, `Verdict: changes`: F1 medium `--dir ""` fallback, F2 low `envLookup` first-wins). Fixed both in `98c734c520`, wrote `final-refute-001.md` and `harvest.md` (`38b0428783`), and posted `Review 001 addressed` on PR #1602.
- Escalated rather than touching unrelated `cmd/znlive` / `internal/livecmd` or weakening tests when `preflight static` repeatedly timed out under load average ~49–58.

### Done and left
- Done: `d0760` implementation, F1+F2 review fixes (`98c734c520`), `final-review-001.md`, `final-refute-001.md`, `harvest.md`, `trace-001.md`, `d0760/check.sh` 4/4 PASS (`proof-cache: hit item-check d0760 (4b52a740c5f3)`), `internal/gocache` (0.024s) and `internal/cmd/gocache` (0.015s) PASS.
- Left: re-run `./zn finish d0760` once load drops (or with reduced `go test -p` if owner prefers), then run final review round 2 (`./zn dispatch zz-review R0465 --mode final`), verify `R0465/check.sh` passes, and stage/land `R0465`.

### Key files
- `z-nile/go/internal/cmd/gocache/gocache.go`, `gocache_test.go` (F1 fix)
- `z-nile/go/internal/gocache/gocache.go`, `gocache_test.go` (F2 fix)
- `z-nile/go/internal/cmd/gostatus/gostatus_test.go` (command count 96 -> 97)
- `z-nile/tests/tooling/live-cli.watch.txt` (sorted `gocache` after `gobudget`)
- `.trackers/z-nile/rafts/active/R0465/final-review-001.md`, `final-refute-001.md`, `harvest.md`, `trace-001.md`

### Tried and failed
- `./zn finish d0760` after F1/F2 fixes failed 4 times in `preflight static` under load average ~49–58:
  - run 1: `znile/internal/cmd/done` `TestPRSyncReconcileConcurrentAndFallback` (`maxInFlight=1`)
  - run 2: `znile/cmd/znlive` `TestWriteRightAfterShutdown` (`iter 16: no answer in 2s`)
  - run 3: `znile/cmd/znlive` `TestWriteRightAfterShutdown` (`iter 36: no answer in 2s`)
  - run 4: `znile/cmd/znlive` `TestAppKeepsItsPortAcrossRestart` and `TestWriteRightAfterShutdown` (`iter 9: no answer in 2s`)
- `R0465/check.sh` also hit `znile/internal/livecmd` `exit status 3` (`os.Exit(ExitUnavailable)` at `client.go:128`/`pool.go:237`) twice under load; `internal/livecmd` (3.5s) and `cmd/znlive` (4.3s) pass cleanly standalone inside `pickman_signal_jail`.
- Setting `ZN_LIVE_CALL_BUDGET` does not help because `znlive_test.go:84` strips it.

## 2026-12-24, d0760, step
### Decided and why
- Followed `answered-2.md` Option 1 (`GOFLAGS=-p=4`).
- Finished `d0760` (`1f04b0be94`, `GATE PASSED (static)` 71.9s, all 35 Go packages green).
- Updated `trace-001.md` to `1f04b0be94` (`c446bfca6b`), ran `./zn dispatch zz-review R0465 --mode final` (`gemini-4-neon-medium`), received `Verdict: approve` with 0 findings (`final-review-002.md` + `trace-002.md`, committed `64e206601f`).
- Pushed `R0465/1/d0760` (`64e206601f`) to `origin` after `./zn done R0465 --stage` refused because local and `origin` refs differed.
- Stopped rather than looping retries while host load average spiked to `84.16 59.03 51.75`.

### Done and left
- Done: `d0760` finished (`1f04b0be94`), `final-review-002.md` approved (`64e206601f`), `trace-001.md`/`trace-002.md` verified (`./zn trace R0465 --check` ok), `lessons` skipped (suspended), `./zn promote-check R0465` OK, `R0465/check.sh` 3/3 PASS.
- Left: run `GOFLAGS=-p=4 ./zn done R0465 --stage` (or `./zn done R0465`) once host load drops; no code changes remain.

### Key files
- `.trackers/z-nile/rafts/active/R0465/final-review-002.md`, `trace-002.md`
- `.trackers/z-nile/rafts/active/R0465/handoff.md`

### Tried and failed
- `GOFLAGS=-p=4 ./zn done R0465 --stage` passed `R0465 check.sh` (3/3) and 34/35 Go packages on the done tree, then failed `znile/cmd/znlive` `TestWriteRightAfterShutdown` (`iteration 28: register exited 3: znlive register: no answer in 2s`) under load average `42.61` rising to `84.16 59.03 51.75` (11m31s wall time, rolled back cleanly).
