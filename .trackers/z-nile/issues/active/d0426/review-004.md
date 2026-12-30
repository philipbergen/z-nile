Commit: 12be4c255f24e9d6f986a1682844b2136309c4e5
Patch: 0f3b4e2a5bb212e3e9ddd2f530194231c8cd1f09
# Review 004: d0426 (code mode)
Inputs: 768b3c03aeefc192f8977bc9e48ba1b5b0b9dddf

## Round 3 delta verification (`88438da6c8` → `768b3c03ae`)
- **F1 (closed — fix verified):** `z-nile/go/cmd/zn/conflicts_test.go:101` adds `"kzone": true` to `preRunLocal`, matching `z-nile/go/cmd/zn/main.go:446-451` where `case "kzone":` dispatches before `wantsFrontDoor` and `runLocal`. `refute-003.md` records the fix and consequences. `.trackers/z-nile/issues/active/d0426/acceptance/watch.txt` adds `z-nile/go/cmd/zn/conflicts_test.go`, and `.trackers/z-nile/rafts/active/R0492/trace-002.md` updates `Commit:` to `12be4c255f24e9d6f986a1682844b2136309c4e5` and maps `z-nile/go/cmd/zn/conflicts_test.go` to `d0426:AC2, d0426:AC7`.
- **Correctness**: Verified live on `768b3c03ae`:
  - `go test -count=1 -v ./cmd/zn`: PASS (`18.741s`), including `TestEveryNativeCommandClassified` (`0.00s`), `TestNativeGoCommands` (`6.14s`), `TestOnlyWhatIsBuiltRunsInAHost` (`4.96s`), and `TestConflictOkAllowlist` (`0.00s`).
  - `go test -count=1` across all other `AC7` Go packages plus `internal/goaffected` (`internal/kzone` `2.393s`, `internal/cmd/kzone` `0.048s`, `internal/host` `17.273s`, `internal/cmd/work` `4.489s`, `internal/cmd/board` `2.827s`, `internal/web` `0.793s`, `internal/livecmd` `4.940s`, `internal/modtest` `1.240s`, `internal/goaffected` `0.098s`): all PASS.
  - `TestD0426AC1`–`AC7` (`acceptance/d0426_acceptance_test.go`): PASS 7/7 (`2.596s`).
  - `gofmt -l`, `go vet` across all 10 packages (plus `acceptance/d0426_acceptance_test.go`), and `go run ./cmd/sigguard .`: clean (exit `0`).
  - `./zn explain d0426` (`contract 1621f6420ed0b1ce4df160d8735fda4afa1208bdd6a04a7a4a49255607f412d8`, `ok`), `./zn check-design d0426`, `./zn promote-check R0492` (`promote-check OK`), `./zn watch-check`, `./zn reach-check`, `./zn lessons --check`, and `./zn trace R0492 --check --file .trackers/z-nile/rafts/active/R0492/trace-002.md` (`ok: R0492`) all PASS.
  - `git merge-tree --write-tree origin/main HEAD` against fetched `origin/main` (`48ef45c9ed`) is clean; the two files touched on `origin/main` since `cfbc1ead65` (`z-nile/go/internal/cmd/board/collect.go` and `z-nile/go/internal/livecmd/appd.go`) are orthogonal to `d0426`'s changes.
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` on sequestered paths lists only `M .trackers/z-nile/issues/active/d0426/acceptance/d0426_acceptance_test.go` (4-line fixture setup covered by `--step build` guess `G8`) and `A .trackers/z-nile/issues/active/d0426/acceptance/watch.txt` (`./zn finish`). `d0426/check.sh` and `Overrides:` in `d0426.md` match `origin/main` verbatim.
- **Repository safety & bounded commands**: `sigguard` and `internal/modtest` pass; zero guard weakenings and zero unbounded processes introduced in the delta.

No findings remain.

## Acceptance audit
Acceptance audit: d0426 pass — acceptance/d0426_acceptance_test.go: minimal fixture setup adding z-nile/lib/fence.sh copy and fx/zn symlink in TestD0426AC3_SpecRunnerGuard so tests/run.luau passes fenceLib.homes() and reaches zn kzone --guard; all AC3 assertions, invariants, check.sh, and Overrides: remain intact.

Verdict: approve
