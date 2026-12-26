## 2026-12-25, d0535, step
### Decided and why
- Stopped immediately on red `main` before editing production files. During the red-first `./zn check d0535` run on `origin/main` (`78e808ebee`), AC5 failed in promoted acceptance spec `z-nile/tests/acceptance/c0191/docs.spec.luau` (`AC6: ./zn sync runs the reaper, through the same --auto path, before it fetches`, line 152).
- Root cause is pre-existing on `origin/main`: commit `7cf53e06b4` (`d0740: Pull main fetch head race`) moved the `"fetch"` call out of `z-nile/go/internal/cmd/sync/sync.go` into `stateutil.FetchMain` (`z-nile/go/internal/cmd/stateutil/stophelper.go:190-193`), while `c0191/docs.spec.luau:151` still greps `sync.go` for the literal string `"fetch"`.
- Did not touch `c0191/docs.spec.luau` or `sync.go`: both are outside `d0535`'s `Touched modules`, and red `main` is an immediate stop condition.

### Done and left
- Done: started layer `R0295/1/d0535` (draft PR https://github.com/philipbergen/z-nile/pull/1629), focused `d0535`, and ran red-first `./zn check d0535` (exit 1, 1/5 passed: AC1, AC3, AC4 failed as expected; AC2 passed via `f0647`; AC5 Go tests and `d0331/docs.spec.luau` passed, `c0191/docs.spec.luau` AC6 failed).
- Left: once `c0191/docs.spec.luau` is green on `main`, apply the three edits in `d0535.md` (`DoneGateArgs` in `layergit_ext.go`/`done.go`/`deliveryutil_test.go`, `printFailed` in `z-nile/tests/run.luau`, and doc sentences in `zz-execute/SKILL.md` and `zz-test/SKILL.md`), verify `./zn check d0535` and `z-nile/check.sh --affected`, record `mutants.md`, finish layer, trace, final review, and done.

### Key files
- `z-nile/tests/acceptance/c0191/docs.spec.luau:149-152` (red on `origin/main`)
- `z-nile/go/internal/cmd/sync/sync.go:71-72` (calls `opts.ReapAuto(ctx, env)` then `stateutil.FetchMain(ctx, env)`)
- `z-nile/go/internal/cmd/stateutil/stophelper.go:190-193` (contains the `"fetch"` git call)
- `z-nile/go/internal/cmd/deliveryutil/layergit_ext.go:500-518`
- `z-nile/go/internal/cmd/done/done.go:883`
- `z-nile/go/internal/cmd/deliveryutil/deliveryutil_test.go:189-210`
- `z-nile/tests/run.luau:732,972,1284-1300,1446,1576`
- `z-nile/skills/zz-execute/SKILL.md:94`
- `z-nile/skills/zz-test/SKILL.md:198`

### Tried and failed
- Red-first `./zn check d0535` exited 1 with AC5 failing on `tests/acceptance/c0191/docs.spec.luau :: AC6: ./zn sync runs the reaper, through the same --auto path, before it fetches` (`/Users/philipbergen/code/pickman/.worktree/R0295/z-nile/tests/acceptance/c0191/docs.spec:152: expected true, got false`).
