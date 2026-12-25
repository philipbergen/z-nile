Commit: 62c8543b61befd6591ccc010da4b31146455a1de
Patch: 222d1f127b67158f0a8ba77d527ebd5366764844
# Review 001: d0724 (code mode)
Inputs: 62c8543b61befd6591ccc010da4b31146455a1de / z-nile/check.sh, z-nile/tests/lib/cachepaths.luau, z-nile/go/internal/publish/broker_test.go, z-nile/go/internal/statebus/validate_test.go, .trackers/z-nile/issues/active/d0724/{d0724.md,check.sh,guesses.md,harvest.md,results.txt,acceptance/d0724_test.go,acceptance/broker_validate_test.go,acceptance/watch.txt}

### F1 [medium] `TestBrokerPushRefFailClosed` passes with an unconditional-refusal stub and sleeps 2s on every run
Where: `z-nile/go/internal/publish/broker_test.go:14-56`
Evidence:
1. All six subtests in `TestBrokerPushRefFailClosed` assert only that `publish.BrokerPushRef` returns an error (`broker_test.go:38-43,52-54`), with zero positive/accepted case for any allowed `refs/zn/state/{status,claims,heartbeats,spend}` ref.
2. The `"unreachable broker dir"` subtest (`broker_test.go:47-55`) checks only `if err == nil` without verifying `errors.Is(err, context.DeadlineExceeded)` or that a `.req` file was written to `brokerDir`. Replacing `publish.BrokerPushRef` with a broken stub that checks `isValidHexSHA` and unconditionally returns `errors.New("refused")` for every ref passes all six subtests of `TestBrokerPushRefFailClosed`.
3. `shortCtx, cancel := context.WithTimeout(ctx, 2*time.Second)` (`broker_test.go:49`) forces `go test -count=1 ./internal/publish` to sleep a full 2.00s on every uncached run (`TestBrokerPushRefFailClosed/unreachable_broker_dir (2.00s)`, doubling `internal/publish` wall time from ~0.92s to 2.054s), even though `BrokerPushRequest` (`z-nile/go/internal/publish/publish.go:167-189`) polls every 25ms and returns `ctx.Err()` immediately once `ctx.Done()` closes.
Critique: The sole editable Go unit test covering `publish.BrokerPushRef` cannot distinguish a working broker request path (that accepts valid state refs, writes `.req`, and respects `ok: true` / `ok: false` broker replies) from a broken function that refuses all refs, and it adds 2 seconds of pure sleep to every uncached `go test ./internal/publish` run. The tempting fix is to only shorten the timeout or only check `errors.Is(err, context.DeadlineExceeded)` without adding a fake-broker round-trip subtest; that would still leave `BrokerPushRef`'s `ok: true` acceptance and `ok: false` broker-rejection branches (`publish.go:127-132`) untested.
Consequences: Adding a short-deadline check (`150*time.Millisecond`, well above the 25ms poll tick) asserting `errors.Is(err, context.DeadlineExceeded)` plus at least one `.req` file created in `brokerDir` proves the request cleared both `isAllowedStateRef` and `isValidHexSHA` and reached `BrokerPushRequest` while cutting wall time by ~1.85s. Adding a parallel fake-broker subtest (mirroring `publish_test.go:258-295`, writing `{"ok": true}` and `{"ok": false, "message": "denied"}` to `<stem>.res`, verifying the parsed `Token`, `Ref`, and `SHA`, and covering an allowed state ref) ensures a blanket-refusal stub fails and covers both `publish.go:127-132` outcomes. Use a separate `t.TempDir()` per subtest that writes `.req` files so parallel subtests never inspect each other's request files, and keep `t.Parallel()` on every subtest so `internal/modtest` stays green.
Recommendation: In editable `z-nile/go/internal/publish/broker_test.go` (do not edit sequestered `acceptance/broker_validate_test.go`):
1. Give the `"unreachable broker dir"` subtest its own `t.TempDir()` broker folder, shorten `context.WithTimeout` to `150*time.Millisecond`, assert `errors.Is(err, context.DeadlineExceeded)`, and verify at least one `.req` file was written in that broker dir.
2. Add parallel subtests using a goroutine fake broker (bounded by a short deadline and joined before test exit, matching `zz-arch` goroutine ownership rules) over per-subtest `t.TempDir()` broker folders:
   - valid allowed ref (e.g. `refs/zn/state/spend`) + valid SHA with `{"ok": true}` reply -> `BrokerPushRef` returns `nil` and the `.req` payload carries the expected `token`, `ref`, and `sha`;
   - valid allowed ref + valid SHA with `{"ok": false, "message": "denied"}` reply -> `BrokerPushRef` returns an error containing `"denied"`.
3. Re-run `gofmt -l`, `go vet`, `go run ./cmd/sigguard .`, `go test -count=1 ./internal/publish ./internal/modtest`, `./zn check d0724`, and `z-nile/check.sh --project z-nile --affected`.
Lesson: zz-test/guard-needs-its-own-case
Erred: zz-test
Upstream: z-design

### F2 [low] `d0724.md` Verification log omits the passing affected gate run
Where: `.trackers/z-nile/issues/active/d0724/d0724.md:251`
Evidence: `d0724.md:251` records only the first two runs of `z-nile/check.sh --project z-nile --affected` (noting `cmd/znlive` timing flakes under load 57.8) and never records the subsequent green affected gate run that produced proof-cache receipt `35e3affa29a0` (verified independently: `z-nile/check.sh --affected` passes via `35e3affa29a0`, and `cd z-nile/go && go test -count=1 ./cmd/znlive` passes in `13.657s`).
Critique: Leaving only failed/flaked gate runs in the Verification log makes the written evidence look red even though the committed stack passes.
Consequences: None.
Recommendation: When updating `d0724.md` after fixing F1, record the final green `z-nile/check.sh --project z-nile --affected` and `./zn check d0724` command results in `## Verification log`.
Erred: zz-execute
Upstream: none

## Verification summary (code mode checks)
- **Correctness & Design adherence**: `z-nile/check.sh` (`zn_plan_isolate`, `outer_plan`, inner `zn_plan_isolate "$(pwd -P)"`, `[[ -n $plan ]] || pickman_tmp_sweep`) and `z-nile/tests/lib/cachepaths.luau` match `d0724.md` Design and all Round 3 design-review commitments (`mkdir -p "$plan_tmp/go-build" "$plan_tmp/gotmp"`, `$(pwd -P)` instead of `$_zn_here`, `c0545` `outerBlock` verbatim). Recorded deviations (`env -u ZN_VACUOUS_PARENT ZN_MEASURED=1 "$0" "$@"` for `c0545` `guard < bounded`; omitting `CGO_ENABLED=0` for stdlib build-cache sharing with `cmd/goaffected`) are justified.
- **Checks run directly**:
  - `ZN_PROOF_CACHE=off ./zn check d0724`: `4/4 criteria passed` (AC1, AC2, AC3, AC4 all `PASS`).
  - `z-nile/check.sh --affected`: `GATE PASSED (affected)` (proof-cache hit `35e3affa29a0`), plus direct runs of `go run ./cmd/sigguard .`, `go test -count=1 ./internal/publish ./internal/statebus ./internal/modtest ./internal/proofcache ./cmd/znlive`, and `TestCachePaths|TestRepoFence|TestArchitecture|TestScanningLoops|TestSpecIsolation` in `./internal/znguards/repoguards` (all `PASS`).
  - `cd z-nile && ZN_LUAU_SPECS=run lune run tests/run -- tests/acceptance/c0545/concurrency.spec.luau tests/acceptance/c0194/callers.spec.luau tests/acceptance/c0524/gate-and-hooks.spec.luau`: `c0545` 2/2, `c0194` 10/10, `c0524` 4/4 `PASS`.
  - `z-nile/check.sh --project z-nile --plan` and `--plan --full`: exit 0, working tree clean.
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` on sequestered paths lists only `A .trackers/z-nile/issues/active/d0724/acceptance/watch.txt` (generated by `./zn finish` matching the 4 changed source files; permitted per `zz-review/finish-watch-is-generated`).
- **Repository safety, Overrides, Mutants, Avoid, Taste**: No guard weakened; `validate_test.go` uses `t.TempDir()` + `gittest.Env(t)` (`@example.invalid`, isolated git config); `c0764` (`04cd48bbe8`) already landed the `c0194/callers.spec.luau` override; `mutants = "suspended"` on `origin/main:z-nile/settings.toml`; no Avoid or `taste.md` violations.
- **Judged criteria**: none declared in `d0724.md`.

Verdict: changes
