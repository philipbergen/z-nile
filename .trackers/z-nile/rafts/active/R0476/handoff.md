## 2026-12-24, d0768, step
### Decided and why
- Implemented both minimal fixes from the design (`done.go` passes `mainSHA` with `preOntoBase` fallback to `CanMergeCleanly` when `preOntoPr == "main"`; `spendutil/bus_test.go` reuses `cleanTestEnv(t)` and `runGit(t, tmp, env, ...)` and passes `env` to `WriteBusSpend`/`RowsForItem`).
- Stopped instead of editing the sequestered `.trackers/z-nile/issues/active/d0768/check.sh` because Hard Rule 3 forbids modifying `check.sh` during execution; escalated via `questions.md` and a `BLOCKED:` PR comment.

### Done and left
- Done: `z-nile/go/internal/cmd/done/done.go`, `z-nile/go/internal/cmd/spendutil/bus_test.go`, and `z-nile/go/internal/cmd/done/done_conflict_test.go` are implemented and committed at `2d499f833`.
- Done: `gofmt -l .`, `go vet ./...`, `go run ./cmd/sigguard .`, and `go test -count=1 ./internal/modtest ./internal/cmd/done ./internal/cmd/spendutil` all passed (`modtest` 0.696s, `done` 6.306s, `spendutil` 1.543s).
- Done: All three Go acceptance tests inside `./zn check d0768` reported `--- PASS:` (`TestD0768AC1_DoneRefusesOriginMainConflictBeforeCheck` 2.90s, `TestD0768AC2_DoneOnBaseKeepsNotLandedRefusal` 2.87s, `TestD0768AC3_BusTestIgnoresWrapperGitShim` 0.47s).
- Left: Fix `.trackers/z-nile/issues/active/d0768/check.sh` line 20 (or re-prep `d0768`), then re-run `./zn check d0768`, append Verification log, `./zn finish d0768`, Phase 3 checks, `decisions.md`, trace skeleton, final review, and harvest.
- Left: Under `ZN_LUAU_SPECS=run`, `c0552/record-spend.spec.luau:157` failed because its `goEnv` runs inside the dispatch git wrapper without forwarding `ZN_REAL_GIT` (separate from `d0768`'s `bus_test.go` fix); `c0488/done-cas-skip.spec.luau` was cancelled before finishing once the `check.sh` blocker was confirmed.

### Key files
- `z-nile/go/internal/cmd/done/done.go` (lines 322-330)
- `z-nile/go/internal/cmd/done/done_conflict_test.go` (new unit tests for AC1 and AC2)
- `z-nile/go/internal/cmd/spendutil/bus_test.go` (reuses `cleanTestEnv` and `runGit`)
- `.trackers/z-nile/issues/active/d0768/check.sh` (line 20: `grep -qE -- "^--- PASS: ${want#^}"` leaves trailing `$` anchor)
- `.cache/dispatch/R0476/questions.md` (escalation with 3 alternatives)

### Tried and failed
- `./zn check d0768`: all 3 acceptance Go tests passed (`--- PASS: <name> (<dur>s)`), but `check.sh` marked AC1, AC2, and AC3 `FAIL` because line 20 strips only the leading `^` from `want` and leaves the trailing `$` anchor, so `grep -qE` cannot match the duration suffix printed by `go test -v`.
- Running `c0552/record-spend.spec.luau` with `ZN_LUAU_SPECS=run` inside this dispatched session: failed at line 157 because `goEnv` did not forward `ZN_REAL_GIT` to the `z-nile wrapper` git shim.
