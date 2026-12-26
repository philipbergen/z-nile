## 2026-12-26, d0775, step

### Decided and why
- Implemented all 8 steps of `d0775` exactly as designed across the 11 Go files in `Touched modules`, plus `git mv` of `R0371`'s acceptance spec (exact `R100`, SHA-256 `046b8dcca37aadb2c5f76f2c5968b9fd8ca047778c54b8342a76aeb2e3b67ff5`) and `z-nile/tests/acceptance/R0371/watch.txt` (1434 sorted, deduplicated existing paths = union of `f0714/watch.txt` and `f0715/watch.txt`, 0 missing).
- In `done.go`'s `rollbackOf`, sorted a copy of `st.movedDirs` by descending `/` depth while keeping `mkdirTracked` appending child before parent deduplicated (`D6`). This prevents shared parent `<home>/tests/acceptance` from staying behind when member and raft promotions share a home.
- Made a minimal fixture-only adaptation in `.trackers/z-nile/issues/active/d0775/acceptance/ac1_promote_test.go` (`G1`, `D7`; no `check.sh`, assertion, invariant, or `Overrides:` change): replaced `exec.Command("git", args...)` with `exec.Command(gittest.RealGit(t), args...)` so the dispatcher's `z-nile/bin/git` wrapper does not intercept fixture pushes to its throwaway bare remote, and called `seedD0775PromoteFixture` per parallel subtest to remove a shared-directory race on `z-nile/tests/acceptance/R0010/rc1.spec.luau`.

### Done and left
- Done (committed on `R0512/1/d0775`, draft PR #1653):
  - Red-first run verified AC1–AC4 failed for the expected reasons (`1/5 passed`).
  - All production and unit test edits implemented and formatted (`gofmt`).
  - `./zn check d0775`: `5/5 criteria passed` (`AC1`–`AC5`).
  - `./zn promote-check R0512`: `promote-check OK`.
  - `./zn watch-check`: exit 0.
  - `./zn audit`: zero `R0371` lines.
  - `d0775/acceptance/watch.txt` committed (11 watched Go paths).
  - `d0775` Verification log, `guesses.md` (`G1`), and `decisions.md` (`D6`, `D7`) recorded.
  - `z-nile/check.sh --static` passed stylua, selene, luau-lsp, skills, agents parity, gofmt, go vet, sigguard, go build (`znlive`, `zn`), and 100/101 Go packages (only `znile/cmd/znlive` timed out under host load 37–69; `go test -count=1 ./cmd/znlive` passed in `10.565s` outside `pool-exec`).
  - Mutants and lessons harvest are suspended in `origin/main:z-nile/settings.toml`.
- Left:
  - Re-run `./zn finish d0775` once host load subsides so `znile/cmd/znlive` passes inside `pickman_signal_jail` / `znlive pool-exec`.
  - Run per-layer review (`d0775` is `risk: risky` on `layers: reviewed`) if `./zn work next R0512` requests it, plus Phase 3 (`R0512/check.sh`, `z-nile/check.sh --affected`), `./zn trace R0512`, final review (must include `Acceptance audit:` for `G1` / `acceptance/ac1_promote_test.go`), and human `zn approve d0775` (required because of `G1`) / `zn done R0512`.

### Key files
- `z-nile/go/internal/cmd/deliveryutil/promoted.go`
- `z-nile/go/internal/cmd/deliveryutil/donetree.go` / `donetree_test.go`
- `z-nile/go/internal/cmd/deliveryutil/recording.go`
- `z-nile/go/internal/cmd/check/promotecheck.go`
- `z-nile/go/internal/cmd/done/done.go`
- `z-nile/go/internal/watchmap/capture.go`
- `z-nile/go/internal/proofcache/donevalidate.go` / `tree_test.go`
- `z-nile/go/internal/trackerstate/bindvet.go` / `bindvet_test.go`
- `z-nile/tests/acceptance/R0371/rc1-cluster-approval.spec.luau` / `watch.txt`
- `.trackers/z-nile/issues/active/d0775/acceptance/ac1_promote_test.go` (adapted, `G1`)

### Tried and failed
- `./zn finish d0775` (4 runs, load avg 37–69 with concurrent `R0490`/`R0503`/`R0507`/`R0508`/`R0511` pool workers): `znile/cmd/znlive` failed with different random subsets of 2s/4s/5s daemon startup/exit timeouts inside `znlive pool-exec` on every run (`TestWriteRightAfterShutdown`, `TestAppKeepsItsPortAcrossRestart`, `TestHTTPOffByDefault`, `TestAutostartPassesIdleExit`, `TestAppPageSwapAndRefusals`, `TestAppServesAndIsIdempotent`, `TestAutostartWriteOnlyAndDetached`, `TestDefaultDirectoryIsDecidedByItsRealPath`); 100/101 other Go packages passed every time.
- `GOFLAGS="-p=4" ./zn finish d0775`: same `znile/cmd/znlive` 2s timeouts at the start of the run while host load was ~40; later packages sped up 3–8x once other workers subsided.
- Single `./zn finish d0775` run failed fast with `signal-jail: signal confinement could not be enforced on macOS` immediately after a canceled `pool-exec`; retrying after the pool restarted got past it.
- `pickman_signal_jail -- go test -count=1 ./cmd/znlive`: failed 4 timeout tests in `39.840s` under load avg 43.75 (`go -C z-nile/go test -count=1 ./cmd/znlive` outside the pool passed in `10.565s`).
