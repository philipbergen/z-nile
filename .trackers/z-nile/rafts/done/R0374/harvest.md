# Harvest: R0374

- final-review-001 F1 (erred zz-execute, upstream z-design): one-off: online hold callers passed `fetch=false` and swallowed `ReadEffectiveHolds` errors; fixed via `ReadEffectiveHoldsWithOpts` and fail-closed returns
- final-review-001 F2 (erred zz-execute, upstream z-design): one-off: `boundcmd.go` and `stack.Run` disagreed on `--action` value skipping and `--help` handling; aligned both and added negative tests
- final-review-001 F3 (erred zz-execute, upstream z-design): one-off: `decideOptimistic` omitted `in.Scope`, unclaimable candidate filters, and pre-loop derived-hold checks; fixed and unit-tested
- final-review-001 F4 (erred zz-execute, upstream z-design): one-off: `runCascade` checked base health after `r.start`, swallowed `persistCascadeHolds` errors, and skipped rollback on red raft check; fixed and unit-tested
- final-review-001 F5 (erred zz-execute, upstream z-design): one-off: `ReadStackGraph` ran unscoped `ls-tree` and unconditional `raftAllLayersFinished`, and `applyStackHolds` re-read it instead of using `in.Rafts`; scoped and opt-in
- final-review-001 F6 (erred zz-execute, upstream z-design): one-off: `ValidateResolveAction` discarded `holds` and cleared child records beneath held ancestors; fixed and unit-tested
- final-review-001 F7 (erred zz-execute): one-off: removed dead field `runner.pendingState` and added missing fast unit tests in `stageproof_test.go`, `ready_test.go`, and `restack_test.go`
- final-review-002 F1 (erred zz-execute): one-off: `stack.Run`'s pre-scan + `cli.ParseFlags` disagreed on `"--"` and `--action=` while `boundcmd.terminalForm` recorded flags after `"--"`; unified into single-pass flag parsing and tracked `afterDash` in `boundcmd`
- final-review-002 F2 (erred zz-execute, upstream zz-review): one-off: moving `ReadStackGraph` before `r.start` skipped the `origin` fetch; added `git fetch --quiet origin` at the start of `runCascade` and a two-clone stale-ref test
- final-review-002 F3 (erred zz-review): one-off: `approve/gather.go` fetched `stack-hold` unconditionally, breaking `RefreshAll`'s offline contract; kept `gather.go` offline/fail-closed and moved best-effort fetch into `writeRun`
