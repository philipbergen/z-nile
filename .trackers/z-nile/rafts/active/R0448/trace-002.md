# Trace: R0448

Commit: 53bbc03a6d285af100235db95abb64283e77d01e

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0734:P1: Step 2 of 3 from c0485 (user Scope decision 2026-12-21, Q2 Option A+C; depends_on: [c0733]): switch every printed command line, usage text, refusal, and next-command hint across z-nile/go/ (including boundcmd Context.ZN default and hard-coded ./zn strings, cmd/zn, internal/cmd/*, internal/dispatch/prompt.go) from ./zn to bare zn, leaving comments/tests of the root ./zn launcher shim accurate and keeping c0733's guard matching for both forms intact. Update affected Go unit tests, verdict/decision fixtures (boundcmd/testdata/verdicts.json, cmd/work/testdata/decisions.jsonl), and golden command-output acceptance tests (e.g. c0594/). (tributary: pipeline) | .trackers/z-nile/issues/active/c0734/c0734.md:41 | .trackers/z-nile/issues/active/c0734/check.sh:25 | z-nile/go/cmd/zn/main.go:48 |
| c0734:AC1: `zn` usage, `version`, unknown-command, and `live` outputs emit bare `zn` and zero `./zn`. | .trackers/z-nile/issues/active/c0734/c0734.md:61 | .trackers/z-nile/issues/active/c0734/check.sh:25 | z-nile/go/cmd/zn/main.go:48 |
| c0734:AC2: `boundcmd` defaults `ZN` to bare `zn` when `ZN_CHECKOUT` is unset while honoring explicit `ZN_CHECKOUT`. | .trackers/z-nile/issues/active/c0734/c0734.md:62 | .trackers/z-nile/issues/active/c0734/check.sh:26 | z-nile/go/internal/boundcmd/boundcmd.go:771 |
| c0734:AC3: Non-test Go string literals under `z-nile/go/` emit zero unintended `./zn` outside documented exclusions and keep `z-work.md` synced. | .trackers/z-nile/issues/active/c0734/c0734.md:63 | .trackers/z-nile/issues/active/c0734/check.sh:27 | z-nile/go/internal/cmd/stateutil/render.go:29 |
| c0734:AC4: `c0733` dual-form guards and parsers remain intact for both bare `zn` and `./zn`. | .trackers/z-nile/issues/active/c0734/c0734.md:64 | .trackers/z-nile/issues/active/c0734/check.sh:28 | z-nile/go/internal/cmd/checkdesign/checkdesign.go:63 |
| c0734:AC5: None. | .trackers/z-nile/issues/active/c0734/c0734.md:291 | .trackers/z-nile/issues/active/c0734/check.sh:25 | z-nile/go/cmd/zn/main.go:48 |
| c0734:AC6: OC1: After `c0734` lands, run a spot-check of `zn --help` and a refusal message in a terminal to confirm bare `zn` displays cleanly with no stray `./zn`. | .trackers/z-nile/issues/active/c0734/c0734.md:294 | .trackers/z-nile/issues/active/c0734/check.sh:25 | z-nile/go/cmd/zn/main.go:48 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/front_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/cmd/zn/install.go | c0734:P1, c0734:AC3 |
| z-nile/go/cmd/zn/install_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/cmd/zn/live_launcher.go | c0734:P1, c0734:AC1, c0734:AC3 |
| z-nile/go/cmd/zn/main.go | c0734:P1, c0734:AC1, c0734:AC3 |
| z-nile/go/cmd/zn/main_test.go | c0734:P1, c0734:AC1, c0734:AC3 |
| z-nile/go/cmd/zn/wave_b3_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/cmd/zn/wave_d1_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/cmd/zn/wave_d2_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/boundcmd/boundcmd.go | c0734:P1, c0734:AC2, c0734:AC3, c0734:AC4 |
| z-nile/go/internal/boundcmd/testdata/verdicts.json | c0734:P1, c0734:AC2, c0734:AC3, c0734:AC4 |
| z-nile/go/internal/cmd/approve/apply.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/approve/approve.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/approve/approve_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/approve/batch.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/approve/gather.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/approve/land.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/approve/owner.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/approve/place.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/approve/plumbing.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/approve/run.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/approve/wait.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/approve/walk.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/audit/audit.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/board/board_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/board/liveview.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/budget/budget.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/checkdesign/checkdesign.go | c0734:P1, c0734:AC3, c0734:AC4 |
| z-nile/go/internal/cmd/cli/env.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/closecmd/closecmd.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/commit/commit.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/commit/commit_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/compact/compact.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/decision/decision.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/deliveryutil/guesscheck.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/deliveryutil/layergit_ext.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/deliveryutil/origin.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/deliveryutil/readycheck.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/dispatch/broker.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/dispatch/brokerland.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/dispatch/cmd.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/dispatch/gate.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/dispatch/gate_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/dispatch/gitguard.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/dispatch/land.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/dispatch/run_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/dispatch/spend.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/dispatch/state.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/dispatch/step.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/doctor/doctor.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/doctor/doctor_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/done/done.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/done/done_conflict_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/done/done_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/done/guards_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/done/train.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/eval/eval.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/eval/modes.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/finish/finish.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/finish/guards_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/gostatus/gostatus.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/guardbash/guardbash_test.go | c0734:P1, c0734:AC2, c0734:AC3, c0734:AC4 |
| z-nile/go/internal/cmd/guardutil/layergit.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/guess/guess.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/idea/cmd.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/land/scope.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/land/staged.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/mergeready/mergeready.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/metrics/metrics.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/model/model.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/model/model_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/model/modelguard_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/newcmd/newcmd.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/newcmd/newcmd_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/outcome/outcome.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/pdi/pdi.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/plan/plan.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/query/cluster.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/query/prompt.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/query/query_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/query/rounds.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/ready/ready.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/ready/ready_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/reap/reap.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/renumber/renumber.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/restack/plan.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/restack/restack.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/restack/restack_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/rework/rework.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/run/run.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/run/run_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/salvage/plan.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/salvage/salvage.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/spend/spend.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/spend/spend_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/stack/ops.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/stagegate/stagegate.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/start/guards_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/start/start.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/stateutil/closing.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/stateutil/mergerecords.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/stateutil/origin.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/stateutil/provenance.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/stateutil/render.go | c0734:P1, c0734:AC1, c0734:AC3 |
| z-nile/go/internal/cmd/stateutil/stophelper.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/status/status.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/stop/stop.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/trace/trace.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/unfold/unfold.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/vacuousexempt/vacuousexempt.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/watchcmd/defect.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/work/cmd.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/work/fanout.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/work/fanout_run.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/work/fanout_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/work/testdata/decisions.jsonl | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/work/work.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/work/work_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/work/workerlive.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/work/workpick.go | c0734:P1, c0734:AC3, c0734:AC4 |
| z-nile/go/internal/cmd/work/workread.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/work/workwalk.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/wrap/wrap.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/cmd/wrap/wrap_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/dispatch/chain.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/dispatch/dispatch_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/dispatch/prompt.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/dream/model.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/eval/pairwise.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/eval/runner.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/livecmd/client.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/mergetrain/state.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/mergetrain/train_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/modelstep/modelstep_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/modelstep/runner.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/optstack/hold.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/plumbing/stage.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/plumbing/validate.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/port_golden_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__apply.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__check.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__publish.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__queue.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__records.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__refused.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__walk.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-compact__busy-branch.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-compact__refused.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-compact__renumbers.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__chain-design.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__design-step.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__files-a-review.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__new-in-a-project.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__new.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__other-review-modes.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__questions.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__refused.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__second-run-and-stop.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__tripwire-main.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-go-status__lists.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-guard-bash__verdicts.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-idea__draft-and-challenge.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-migrate__legacy.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-remap__after-compaction.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-remap__nothing-compacted.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-renumber__refused.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-vacuous-exempt__write-and-check.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-watch-kick__starts-nothing.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-work__nothing-ready.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-work__takes-a-ready-raft.txt | c0734:P1, c0734:AC3 |
| z-nile/go/internal/publish/guard.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/store/tracker.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/trackerfmt/acceptance_audit.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/trackerfmt/rounds.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/tributaryplan/plan.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/watchmap/cpulimit.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/web/actions.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/web/actions_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/web/approvals.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/web/approvals_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/web/themes.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/web/themes_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/web/units.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/web/units_test.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/wrapper/wrapper.go | c0734:P1, c0734:AC3 |
| z-nile/go/internal/wrapper/wrapper_test.go | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-approve__apply.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-approve__check.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-approve__publish.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-approve__queue.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-approve__records.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-approve__refused.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-approve__walk.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-compact__busy-branch.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-compact__refused.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-compact__renumbers.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-dispatch__chain-design.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-dispatch__chain-ready.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-dispatch__design-step.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-dispatch__files-a-review.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-dispatch__flushes-a-run-row.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-dispatch__new-in-a-project.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-dispatch__new.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-dispatch__other-review-modes.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-dispatch__questions.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-dispatch__rafting-gate.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-dispatch__refused.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-dispatch__second-run-and-stop.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-dispatch__tripwire-main.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-go-status__lists.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-guard-bash__verdicts.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-idea__draft-and-challenge.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-migrate__legacy.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-remap__after-compaction.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-remap__nothing-compacted.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-renumber__refused.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-vacuous-exempt__write-and-check.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-watch-kick__starts-nothing.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-work__nothing-ready.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/golden-work__takes-a-ready-raft.txt | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/c0594/port_golden_test.go | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/d0591/ac3_network_retry_test.go | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/f0512/approve_autoland_test.go | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/f0512/stage_lifecycle_test.go | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/f0618/ac3_approve_test.go | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/f0618/ac6_dispatch_test.go | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/f0619/ac6_dispatch_test.go | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/f0663/finish_status_test.go | c0734:P1, c0734:AC3 |
| z-nile/tests/acceptance/f0709/batch_test.go | c0734:P1, c0734:AC3 |
| z-nile/tests/lib/cachepaths.luau | c0734:P1, c0734:AC3 |
