## 2026-12-28, c0830, step

### Decided and why
- Adapted `.trackers/z-nile/issues/active/c0830/acceptance/cli_bare_zn.spec.luau` to replace the nonexistent `@tests/lib/runner` import with `@tests/lib/t` (`t.spec` / `t.expect`), keeping the acceptance criterion invariant unchanged. Recorded as `G1` via `zn guess c0830 --step build`.
- Updated user-facing `./zn` strings in all 18 target Go files (plus 2 inline trailing comments in `readycheck.go:62` and `boundcmd.go:19` flagged by the spec's non-comment scanner) to bare `zn`.
- Updated 4 stale Go unit test assertions (`readycheck_order_test.go`, `hooks_test.go`, `added_work_test.go`, `stagegate_test.go`) that still expected `./zn`.
- Did not touch `z-nile/go/internal/cmd/check/staged.go` (unrelated to `c0830`; belongs to a red `main` fix).

### Done and left
- Done: `c0830` implementation committed on `R0585/1/c0830` (PR #1765). `zn check c0830` passes (1/1 criteria). All 14 touched Go packages plus `stagegate` pass unit tests.
- Left: `zn finish c0830` is blocked by pre-existing red `main` in `znile/internal/modtest` (`TestZnGuardsTwin/cache-paths`). Once `main` fixes `z-nile/go/internal/cmd/check/staged.go`, sync, run `zn finish c0830`, trace, final review, and `zn done R0585`.

### Key files
- `.trackers/z-nile/issues/active/c0830/acceptance/cli_bare_zn.spec.luau`
- `.trackers/z-nile/issues/active/c0830/c0830.md`
- `z-nile/go/internal/stageproof/status.go`, `z-nile/go/internal/cmd/guardutil/modelconsent.go`, `z-nile/go/internal/cmd/trace/trace.go`, `z-nile/go/internal/cmd/deliveryutil/readycheck.go`, `z-nile/go/internal/cmd/deliveryutil/layergit_ext.go`, `z-nile/go/internal/cmd/rebalance/rebalance.go`, `z-nile/go/internal/cmd/approve/owner.go`, `z-nile/go/internal/cmd/approve/walk.go`, `z-nile/go/internal/cmd/done/done.go`, `z-nile/go/internal/cmd/hooks/hooks.go`, `z-nile/go/internal/cmd/hooks/plan.go`, `z-nile/go/internal/cmd/tributarydesc/tributarydesc.go`, `z-nile/go/internal/cmd/work/work.go`, `z-nile/go/internal/cmd/lessons/lessons.go`, `z-nile/go/internal/cmd/restack/restack.go`, `z-nile/go/internal/boundcmd/boundcmd.go`, `z-nile/go/internal/trackerfmt/designrecord.go`, `z-nile/go/internal/livecmd/engine.go`
- `z-nile/go/internal/cmd/deliveryutil/readycheck_order_test.go`, `z-nile/go/internal/cmd/hooks/hooks_test.go`, `z-nile/go/internal/cmd/work/added_work_test.go`, `z-nile/go/internal/cmd/stagegate/stagegate_test.go`

### Tried and failed
- `zn finish c0830` failed at `preflight static` due to `go test` failing in `znile/internal/modtest` (`TestZnGuardsTwin/cache-paths`: `z-nile/go/internal/cmd/check/staged.go: parent := filepath.Join(st.Main, ".cache", ".tmp")`), confirmed standalone as pre-existing on `main`.
- `znile/cmd/znlive` (`TestAppRefusals`, `TestAppPageSwapAndRefusals`) flaked once during the full `go test ./...` run under load; passed standalone in 1.42s.

## 2026-12-28, c0830, step

### Decided and why
- Fetched `origin/main` and found `d0844` (`26a5c2106a` / `19fe0dd522`) already fixed the red `main` in `z-nile/go/internal/cmd/check/staged.go` and `z-nile/tests/lib/cachepaths.luau`.
- Ran `zn restack R0585`; the branch rebased cleanly onto `origin/main` (`685173ac3e`, unpushed), and `go test ./internal/modtest -run TestZnGuardsTwin/cache-paths -v` now passes (0.064s).
- Stopped instead of bypassing the macOS nested-sandbox refusal from `tests/run`.

### Done and left
- Done: Restacked `R0585/1/c0830` cleanly onto `origin/main` (including the `d0844` fix). Verified `TestZnGuardsTwin/cache-paths` passes.
- Left: Run `zn finish c0830` (and then `zn restack R0585` / trace / final review / `zn done R0585`) from an environment outside the nested macOS sandbox where `lune run tests/run` can jail specs.

### Key files
- `.trackers/z-nile/rafts/active/R0585/handoff.md`
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0585/questions.md`

### Tried and failed
- `zn restack R0585` failed when running `c0830 check.sh`: `cannot jail this run (already inside a sandbox, and macOS can't nest them), and it could write the repository or reach past the jail (...)`.

## 2026-12-30, c0830, step

### Decided and why
- Ran `zn finish c0830` twice after the host answer reported `can_sandbox: true`. Both times `item-check c0830` hit proof-cache and passed, and all static checks (`stylua`, `selene`, `skills`, `hooks`, `doctor --parity`, `gofmt`, `go vet`) passed.
- Both times `go test (z-nile/go)` failed under heavy parallel load (`5m0s` timeouts in `znile/cmd/zn`, `znile/internal/cmd/done`, and `signal: killed` / `context deadline exceeded` flakes in `work`, `restack`, `salvage`, `publish`, `livecmd`). Verified `znile/internal/livecmd` passes standalone in 3.4s.
- Stopped instead of looping retries or skipping `preflight static`.

### Done and left
- Done: Confirmed `c0830` item check and all non-`go test` static checks pass. Confirmed `znile/internal/livecmd` passes standalone (3.4s).
- Left: Run `zn finish c0830` when machine load is lower (and after reboot if needed — kernel zone `data.kalloc.1024` is at 5.98M elements, above the 5M warning level), then restack `R0585`, refresh trace, run final review, and land with `zn done R0585`.

### Key files
- `.trackers/z-nile/rafts/active/R0585/handoff.md`
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0585/questions.md`

### Tried and failed
- `zn finish c0830` (run 1, 10m13s): failed in `go test (z-nile/go)` with 5m0s timeout in `znile/cmd/zn` and `znile/internal/cmd/done`, plus flakes in `work`, `livecmd`, `publish`.
- `zn finish c0830` (run 2, 13m12s): failed in `go test (z-nile/go)` with 5m0s timeout in `znile/cmd/zn`, plus `signal: killed` / timeout flakes in `restack`, `salvage`, `work`, `livecmd`, `publish`.
