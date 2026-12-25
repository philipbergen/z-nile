# Review 003: f0706 (design mode)
Inputs: main HEAD 0af92014c68ee4d1022713c935805c4d8423f71d, stage base 24eec30637772a6a9946b4d8e34134b608ebea19, `.cache/plumbing/f0706/.trackers/z-nile/issues/f0706/{design-review-002.md,design-refute-002.md,harvest.md,f0706.md,check.sh,acceptance/outcome_cmd_test.go,acceptance/outcomefacts_test.go}`

Round 2 fixes verified and accepted:
- F1: `acceptance/outcome_cmd_test.go:59-68` now commits `z-nile/projects.toml` in an initial `"init"` commit before `"R0101: bind f0101"` (`qualSHA`), giving `qualSHA` a first parent consistent with Design's non-root qualifying commit rule; `T3` in `check.sh` matches (`3ae1fcaffd1e0c6175ea7cc48984af522ac514cdda5741aee510efdbd828deb6`).
- F2: `acceptance/outcome_cmd_test.go:93-95` now asserts `strings.Contains(strings.ToLower(errS), "worktree")` matching `cli.RefuseInMainCheckout` (`z-nile/go/internal/cmd/cli/env.go:273-292`), `f0706.md:151` cites `cli.RefuseInMainCheckout` explicitly under `internal/cmd/outcome/outcome.go`, and `T3` in `check.sh` is updated.
- F3: `f0706.md` (`## Unknowns & experiments` E4) records bounded runtime probes (`./zn run --time 90 --` and `./zn run --time 60 --` in `./zn tmp new` trees) covering `cmd/zn` + `cli.RefuseInMainCheckout` + non-root `qualSHA`, `watchcmd.RunNet` + `trackerstate.VetWatchNetCommit`, and `host.ReadOriginSettings` + `trackerfmt.ResolveApprovalMode`. The probe caught and fixed missing `[tracker] mode = "in-repo"` in `acceptance/outcomefacts_test.go:45` (required by `host.ParseSettings` so `pre_code_approval = "off"` takes effect rather than failing closed), with `T2` updated in `check.sh` (`597f886176684881b70ba63dc10c5074ee01a54c8f76631a9b9ca9ed9f56ba45`).

Independent checks verified: `gofmt -l` on `acceptance/` is clean, all six digests `T1`–`T6` in `check.sh` match their acceptance files, `./zn promote-check f0706` returns `promote-check OK`, `./zn check f0706` fails `0/6` solely on missing unbuilt packages/symbols (`TestF0706AC3_OutcomeCommand` executes in `cmd/zn`), and `harvest.md` records all Round 2 findings with matching `erred`/`upstream` attributions.

No findings remain.

Verdict: approve
