## 2026-12-23, d0761, step
### Decided and why
- Implemented all 5 touched files exactly as designed in `d0761.md` (tests written first and confirmed red before the fix).
- Did not alter or bypass `pickman_signal_jail` / `_pickman_signal_jail_outer_confined` or `mutants.md` rules, because this Antigravity macOS sandbox denies `/usr/bin/sandbox-exec` (`sandbox_apply: Operation not permitted`, exit 71) and `ps` (`Operation not permitted`), and `_pickman_signal_jail_outer_confined` returns 1.
- Stopped cleanly at the verification boundary so a host/worker where `pickman_signal_jail` works can run `./zn check d0761`, build `mutants.md` inside `pickman_signal_jail --require`, run `./zn finish d0761`, and complete the final review and `./zn done R0447`.

### Done and left
- Done:
  - `./zn sync && ./zn start R0447` opened layer `R0447/1/d0761` (draft PR #1591).
  - Tests-first unit regressions added and verified red before fix, green after fix:
    - `z-nile/go/internal/testpool/pool_review_test.go` (`TestSignalKindKeepsTheCallersTempFolders`)
    - `z-nile/go/internal/cmd/query/query_test.go` (`TestExecQueryQScrubsAmbientBindEnvAndKeepsExplicitOverride`)
  - Scrubbed `ZN_BIND_MEMBERS` and `ZN_BIND_EARLY` in all 4 boundaries:
    - `z-nile/lib/fence.sh` (all 5 paths in `pickman_signal_jail`)
    - `z-nile/go/internal/testpool/types.go` (`sanitizeSignalEnv`)
    - `z-nile/check.sh` (`go_test_guarded`)
    - `z-nile/go/internal/cmd/query/query_test.go` (`scrubbedQueryEnv` / `execQueryQ`)
  - Direct (non-jailed) verification passed: `gofmt -l`, `go vet ./internal/testpool ./internal/cmd/query`, `go run ./cmd/sigguard .`, all 4 sequestered tests in `acceptance/bind_env_test.go` (`1.796s`), and `go test -count=1 ./internal/testpool ./internal/cmd/query ./internal/cmd/check ./internal/cmd/done ./internal/modtest`.
- Left:
  - Run `./zn check d0761` in an environment where `pickman_signal_jail` (macOS `sandbox-exec` or `znlive` pool) can execute (here AC1/AC3/AC4 fail solely on `sandbox_apply: Operation not permitted`, while AC2 passes).
  - Build and verify `.trackers/z-nile/issues/active/d0761/mutants.md` inside `pickman_signal_jail --require`.
  - Append Verification log to `d0761.md`, run `./zn finish d0761`, Phase 3/4/5 (`trace.md`, final review, `./zn done R0447`).

### Key files
- `z-nile/lib/fence.sh`
- `z-nile/go/internal/testpool/types.go`
- `z-nile/go/internal/testpool/pool_review_test.go`
- `z-nile/check.sh`
- `z-nile/go/internal/cmd/query/query_test.go`
- `.trackers/z-nile/rafts/active/R0447/handoff.md`

### Tried and failed
- `./zn check d0761`: exited 1 (1/4 criteria passed; AC2 passed, AC1/AC3/AC4 failed with `signal-jail: signal confinement could not be enforced on macOS (/usr/bin/sandbox-exec unavailable or outer sandbox does not confine signals); refusing to start`).
- Direct probe of `/usr/bin/sandbox-exec -p "(version 1)(allow default)" /usr/bin/true`: failed with `sandbox-exec: sandbox_apply: Operation not permitted` (exit 71), and `_pickman_signal_jail_outer_confined` returned 1.
