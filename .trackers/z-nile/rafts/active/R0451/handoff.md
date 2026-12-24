## 2026-12-24, f0597, step

### Decided and why
- Updated `cmd/zn/commands_test.go` and `internal/cmd/gostatus/gostatus_test.go` command counts from `95` to `96` (doc said `92 -> 93`, stale after 3 commands landed since prep).
- Updated `internal/porttest/testdata/port/golden-board__out.txt` with the new `flow.tributaryBands` and `flow.tributaryEligible` fields and `golden-dispatch__refused.txt` with the updated dispatch usage line.
- Added the 4 new Go source files (`internal/cmd/plan/plan.go`, `internal/tributaryplan/{mutate,plan,rank}.go`) to `z-nile/tests/tooling/live-cli.watch.txt` so `internal/modtest` passes.
- Stopped at `questions.md` without editing sequestered `acceptance/plan_acceptance_test.go` or breaking `f0715` / f0597's approved Design on `AC3`.

### Done and left
- Done: `internal/tributaryplan`, `internal/publish/guard.go`, `deliveryutil/treehash.go`, `proofcache/donevalidate.go`, `internal/cmd/plan`, `cmd/zn` wiring, `internal/cmd/audit` (`RunPlans`), `internal/cmd/board` (`readPlans`, `addTributaryFlow`, `board.html`), `internal/cmd/work` (`loadPlans`, `PickTributaryUnit`, `decideOnce`, `decideOptimistic`), `internal/cmd/dispatch` (`pickInTributary`), `zz-rules`/`zz-arch` skills, unit tests for every package.
- Verified: AC1, AC2, AC4, AC5 pass (`./zn check f0597`); AC6's `plan_test.go` failure (`c.Work` vs `c.Main` and missing `fence.sh`) is now fixed and `go test ./internal/cmd/plan` passes. All 100+ Go packages in `z-nile/check.sh --affected` pass (including `cmd/zn`, `dispatch`, `work`, `board`, `modtest`, `porttest`, and `gostatus` after updating `95 -> 96`).
- Left: owner ruling on `questions.md` Q1 (AC3 sequestered fixture `f0010` lacking `solo: true` vs approved `evalClusterCandidate` design / `f0715`), then re-run `./zn check f0597` (expect 6/6), build `mutants.md`, run `./zn finish f0597`, `./zn trace R0451`, final review, and `./zn done R0451`.

### Key files
- `z-nile/go/internal/tributaryplan/{plan,rank,mutate,plan_test}.go`
- `z-nile/go/internal/publish/{guard,plan_test}.go`
- `z-nile/go/internal/cmd/plan/{plan,plan_test}.go`
- `z-nile/go/internal/cmd/audit/{audit,plan_test}.go`
- `z-nile/go/internal/cmd/board/{model,read,collect,plan_test}.go`
- `z-nile/go/internal/cmd/work/{work,workread,hot,cmd,workwalk,plan_test}.go`
- `z-nile/go/internal/cmd/dispatch/{cmd,theme_test}.go`
- `z-nile/go/cmd/zn/{commands,commands_test,wave_d1,main}.go`
- `z-nile/go/internal/cmd/gostatus/gostatus_test.go`
- `z-nile/go/internal/porttest/testdata/port/golden-{board__out,dispatch__refused}.txt`
- `z-nile/tests/tooling/live-cli.watch.txt`
- `.trackers/z-nile/issues/active/f0597/acceptance/plan_acceptance_test.go` (sequestered, untouched)

### Tried and failed
- `TestAC3_WorkAndBoardParity` empty-plan assertion failed: `work next alpha` returned `f0030: draft - For cluster [f0010 f0030 f0040 f0050]: design f0030 first before rafting...` instead of `f0010:` because `f0010` is not `solo: true` and `f0030/f0040/f0050` depend on `f0010` (`f0715` coupled clustering via `evalClusterCandidate`).
- `TestPlanLocalAndPublishModes` initially used `c.Work` (linked worktree) instead of `c.Main` (main checkout) and omitted `z-nile/lib/fence.sh`; fixed.
- `TestDispatchThemeDryRunAndValidation` initially omitted 8 of 9 activities in `dispatchTestModels`; fixed.
- `z-nile/check.sh --affected` initially failed `internal/cmd/gostatus` (`commands.go lists 96 commands, want 95`); fixed to `96`.
