## 2026-12-31, c0868, step
### Decided and why
- Followed R1–R3 from `c0868.md` verbatim with no design deviations: `ParseHistoryReader` uses `bufio.NewReaderSize(r, 64*1024)` + `ReadSlice('\n')` + reusable `scratch` for `ErrBufferFull` + `bytes.HasPrefix` guards before `[]byte` regexes; `ParseHistory` delegates via `strings.NewReader`; `limitedWriter` caps stderr at 64 KiB while returning `len(p), nil`; `streamHistory` handles deadline/cancel/LookGitInEnv/`cmd.Args[0]="git"`/`StdoutPipe`/`cmd.Wait()` after stdout EOF or cancel+drain; both `HistoryRead` and `HistoryDoneDays` call `streamHistory` while preserving the three `cachepaths.luau`-guarded lines verbatim and keeping `mapReader` on `cli.GitRun`.
- Placed new unit tests in `z-nile/go/internal/cmd/spendutil/history_firstat_test.go` (matching `c0868.md` `Touched modules`) and used space-separated `"f0099 f0002\n"` so `guardutil.ParseMap` exercises the valid compaction-map path as well as the unreadable-map warning path.
- Did not bypass or modify `pickman_signal_jail` / `z-nile/lib/fence.sh` / `c0868/check.sh` when `zn check c0868` refused inside the dispatched macOS outer sandbox; escalated cleanly with `questions.md` instead.

### Done and left
- Done (committed on `R0604/1/c0868`, draft PR #1807):
  - Implemented R1, R2, R3 in `z-nile/go/internal/cmd/spendutil/history.go`.
  - Added unit tests in `z-nile/go/internal/cmd/spendutil/history_firstat_test.go` (verified red first on missing symbols, then green).
  - Direct unjailed verification passed: `gofmt -l`, `go vet ./...`, `go run ./cmd/sigguard .`, all 6 Go packages (`spendutil` 0.694s, `board` 2.203s, `metrics` 1.936s, `stats` 0.105s, `sync` 2.932s, `modtest` 1.028s), and `acceptance/c0868_test.go` (`AC1` cold `gcPeak=10MB` / `605ms` vs `35MB` limit, warm `gcPeak=10MB` / `317ms`; `AC2` `0.54s`).
  - `OC1` real-corpus scratch clone passed (removed via `zn tmp rm`): cold `9.85s real / 253,345,792 max RSS (241.6 MiB)`, warm `7.82s real / 250,347,520 max RSS (238.7 MiB)`, byte-identical `tracker-history.json` (`307K`), `board.html` (`23M`), and live facts (`approvals.json`, `queue.json`, `themes.json`, `units.json`).
  - Recorded full results in `.trackers/z-nile/issues/active/c0868/c0868.md` `## Verification log`.
- Left (requires a non-nested-sandbox host or environment where `pickman_signal_jail` succeeds):
  - Run `zn check c0868` (3/3 PASS), then `zn finish c0868`.
  - Run Phase 3 (`R0604/check.sh`, `z-nile/check.sh --affected`, `zn promote-check R0604`, sequestration check), Phase 4/5 (`zn trace R0604`, `zn dispatch zz-review R0604 --mode final`, `zn trace R0604 --check`, harvest check, `zn done R0604`), and end cleanly with `Ready to merge`.

### Key files
- `z-nile/go/internal/cmd/spendutil/history.go`
- `z-nile/go/internal/cmd/spendutil/history_firstat_test.go`
- `.trackers/z-nile/issues/active/c0868/c0868.md`
- `.trackers/z-nile/issues/active/c0868/acceptance/c0868_test.go` (read-only; note it writes `"f0010 -> f0002\n"` instead of space-separated `"f0010 f0002\n"`, harmless because the unreadable-map warning also excludes `FirstAt[f0002]`)
- `z-nile/lib/fence.sh` (read-only; `pickman_signal_jail` lines 465–684)

### Tried and failed
- `zn check c0868` (exit 1, 0/3 criteria passed): all three criteria failed at `pickman_signal_jail` inside the dispatched macOS outer sandbox with `signal-jail: signal confinement could not be enforced on macOS (/usr/bin/sandbox-exec unavailable or outer sandbox does not confine signals); refusing to start`. `zn live pool-status` also reports `"can_sandbox":false`, and `z-nile/lib/ac.sh` exports `ZN_LIVE=off`.
- First run of `TestParseHistoryReader/matches_ParseHistory_including_compaction_map_and_raft_paths` used `"f0099 -> f0002\n"`, producing 2 warnings instead of 1 because `guardutil.ParseMap` requires space-separated `"f0099 f0002\n"`; fixed in the test fixture and re-ran green.
