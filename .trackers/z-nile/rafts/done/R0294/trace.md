# Trace: R0294

Commit: 9893a08b70bc2713df269cbcce7c66b46194111c

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0545:P1: The machine-wide `z-nile/lib/gatequeue.pl` serialization lock in `z-nile/check.sh` and `z-nile/tests/run.luau` blocks concurrent workers across worktrees for 10+ minutes on every gate and single-spec run without reducing the macOS kernel memory leak. | .trackers/z-nile/issues/active/c0545/c0545.md:21 (Problem), answered by .trackers/z-nile/issues/active/c0545/c0545.md:35-37 (the lock goes from check.sh and tests/run) | .trackers/z-nile/issues/active/c0545/acceptance/concurrency.spec.luau:56 (`two outermost tests/run invocations in separate checkouts overlap without taking a lock`) | z-nile/check.sh:47; z-nile/tests/run.luau:442-475 |
| c0545:S1: Remove `z-nile/lib/gatequeue.pl`, `z-nile/lib/gatequeue.sh`, `./zn gate-queue`, and all callers, preflight entries, tests, watch files, and skill references to the machine-wide gate queue, while keeping `z-nile/lib/kzone.sh` (5M warning, 10M refusal) in `z-nile/check.sh` as the panic guard. | .trackers/z-nile/issues/active/c0545/c0545.md:27 (Solution), detailed in .trackers/z-nile/issues/active/c0545/c0545.md:34-58 (What is removed, What stays) | .trackers/z-nile/issues/active/c0545/acceptance/removal.spec.luau:31 (`deleted gate-queue implementation, command, spec, and watch files are absent`) | z-nile/check.sh:41-47 (kzone guard kept, direct bounded call); z-nile/engine/main.luau:276-279 (no gate-queue entry); z-nile/engine/preflight.luau:24 (repo-fence is the last step) |
| c0545:AC1: gatequeue.pl, gatequeue.sh, `cmd/gate-queue.luau`, the two gatequeue specs and their watch files are gone; `./zn gate-queue` is an unknown command (usage, exit 1) and `--help` does not name it; `z-nile/check.sh`, `tests/run.luau`, `lib/sh.luau`, `lib/ac.sh`, every `engine/*.luau` and the netfix and restackfix helpers hold no `gatequeue`, `gate-queue`, `ZN_GATE_QUEUE`, `ZN_GATE_WAIT`, `NOT_STARTED` or `exitIfNotStarted`; an item check that exits 75 is a plain failure (finish returns 1); the watch net reads a fast suite that exits 75 as a red suite that named no spec (exit 1, nothing pushed). | .trackers/z-nile/issues/active/c0545/c0545.md:167, designed at .trackers/z-nile/issues/active/c0545/c0545.md:35-50 | .trackers/z-nile/issues/active/c0545/check.sh:17 (`check "AC1:`), running .trackers/z-nile/issues/active/c0545/acceptance/removal.spec.luau:46 (`./zn --help omits gate-queue and ./zn gate-queue is refused as unknown (exit 1)`), :60, :92 and .trackers/z-nile/issues/active/c0545/acceptance/watchnet.spec.luau:15 (`a fast suite that exits 75 is a red suite that named no spec, and nothing is pushed`) | z-nile/lib/ac.sh:87 and :103 (75 is a plain FAIL, finish returns 1); z-nile/engine/watchcmd.luau:1188 (the red-suite path); z-nile/lib/sh.luau:8 (no NOT_STARTED) |
| c0545:AC2: two outermost `tests/run` invocations in separate checkouts run at the same time (each sees the other's marker) and both pass, with no "waiting for another gate" line and no lock file; `z-nile/check.sh`'s outermost block is the kzone guard followed directly by the bounded run; `z-nile/check.sh` still refuses at 10,000,000 elements, saying to reboot, before its bounded run, and `--plan` still skips the guard; the kzone spec passes on any machine. | .trackers/z-nile/issues/active/c0545/c0545.md:168, designed at .trackers/z-nile/issues/active/c0545/c0545.md:36-37 and .trackers/z-nile/issues/active/c0545/c0545.md:127 (E6) | .trackers/z-nile/issues/active/c0545/check.sh:20 (`check "AC2:`), running .trackers/z-nile/issues/active/c0545/acceptance/concurrency.spec.luau:56, :112 (`z-nile/check.sh keeps kzone.sh refusal at 10,000,000 before bounded.pl and skips it for --plan`) and z-nile/tests/tooling/kzone.spec.luau:86 (`says nothing and passes where the count cannot be read`) | z-nile/check.sh:41-47; z-nile/tests/run.luau:457-475 |
| c0545:AC3: zz-test SKILL.md's d0426 paragraph (found by its bold opening) and the kernel-memory lesson describe no part of the queue (gatequeue, gate-queue, `ZN_GATE_QUEUE`, `ZN_GATE_WAIT`, the machine-wide lock, the waiting lines, "enforces itself", queue, did not start, exit 75, starting gates in the background), still name `z-nile/lib/kzone.sh`, 5,000,000, 10,000,000, one gate at a time and never rerun a gate when nothing changed, the scan is shown to flag a half-done rewrite, and `./zn lessons --check` passes. | .trackers/z-nile/issues/active/c0545/c0545.md:169, designed at .trackers/z-nile/issues/active/c0545/c0545.md:51 | .trackers/z-nile/issues/active/c0545/check.sh:23 (`check "AC3:`), then ./zn lessons --check; first case .trackers/z-nile/issues/active/c0545/acceptance/docs.spec.luau:77 :: zz-test/SKILL.md and lessons/gate-runs-leak-kernel-memory.md remove gate-queue rules and keep kzone.sh and one gate at a time; its second case (line 101) shows the scan flags a half-done rewrite | z-nile/check.sh:41-44 (documentation claim: no source line serves it; the kzone guard the rewritten paragraph names is here, the text itself is z-nile/skills/zz-test/SKILL.md line 114 and the lesson line 12) |
| c0545:AC4: the three overridden promoted acceptance specs equal their merge base with origin's main plus exactly the reviewed c0545 hunks, byte for byte. | .trackers/z-nile/issues/active/c0545/c0545.md:170, designed at .trackers/z-nile/issues/active/c0545/c0545.md:133-136 (Overrides) | .trackers/z-nile/issues/active/c0545/check.sh:26 (`check "AC4:`), which runs the acceptance narrow.py, each pinned file against its base plus the hunks | z-nile/engine/preflight.luau:24 (the source change the c0466 hunks follow; the hunks themselves are in the three overridden specs, c0466/preflight.spec.luau line 8, c0120/check-paths.spec.luau line 36, c0441/watch-trace.spec.luau line 75) |
| c0545:AC5: the overridden promoted specs and the regression and guard specs named in the Regression guard pass. | .trackers/z-nile/issues/active/c0545/c0545.md:171, designed at .trackers/z-nile/issues/active/c0545/c0545.md:129-143 (Regression guard) | .trackers/z-nile/issues/active/c0545/check.sh:31 (`check "AC5:`), running the twelve named specs; z-nile/tests/tooling/restack-guard.spec.luau:49 :: --abort after a plain restack keeps a commit the worker made on a pushed layer between the runs (code review 001 F1); its line 69 is the sub-case where a check that exits 75 is red | z-nile/engine/preflight.luau:24; z-nile/tests/lib/restackfix.luau:6-7; z-nile/engine/restackcmd.luau:361 |
| c0545:AC6: None. | .trackers/z-nile/issues/active/c0545/c0545.md:173-174 (vacuous: the "None." of Judged, not a claim) | .trackers/z-nile/issues/active/c0545/check.sh:46 (vacuous: no Judged criterion, nothing to run) | z-nile/check.sh:47 (vacuous: no code serves an empty Judged list) |
| c0545:AC7: None. | .trackers/z-nile/issues/active/c0545/c0545.md:176-177 (vacuous: the "None." of Observed, not a claim) | .trackers/z-nile/issues/active/c0545/check.sh:46 (vacuous: no Observed criterion, nothing to run) | z-nile/check.sh:47 (vacuous: no code serves an empty Observed list) |

## Source files

| file | claims |
|---|---|
| z-nile/check.sh | c0545:P1, c0545:S1, c0545:AC2 |
| z-nile/engine/cmd/check.luau | c0545:AC1 |
| z-nile/engine/cmd/done.luau | c0545:AC1 |
| z-nile/engine/cmd/finish.luau | c0545:AC1 |
| z-nile/engine/cmd/gate-queue.luau | c0545:S1, c0545:AC1 |
| z-nile/engine/cmd/land.luau | c0545:AC1 |
| z-nile/engine/main.luau | c0545:S1, c0545:AC1 |
| z-nile/engine/preflight.luau | c0545:S1, c0545:AC5 |
| z-nile/engine/restackcmd.luau | c0545:AC1, c0545:AC5 |
| z-nile/engine/salvagecmd.luau | c0545:AC1 |
| z-nile/engine/watchcmd.luau | c0545:AC1 |
| z-nile/go/cmd/zn/main.go | c0545:S1, c0545:AC1 |
| z-nile/go/cmd/zn/wave_a_test.go | c0545:S1 |
| z-nile/go/internal/cmd/check/check.go | c0545:AC1 |
| z-nile/go/internal/cmd/check/check_test.go | c0545:AC1 |
| z-nile/go/internal/cmd/deliveryutil/checks.go | c0545:AC1 |
| z-nile/go/internal/cmd/deliveryutil/exec.go | c0545:AC1 |
| z-nile/go/internal/cmd/deliveryutil/guesscheck.go | c0545:S1 |
| z-nile/go/internal/cmd/deliveryutil/promoted.go | c0545:AC1 |
| z-nile/go/internal/cmd/done/done.go | c0545:AC1 |
| z-nile/go/internal/cmd/done/guards_test.go | c0545:AC1 |
| z-nile/go/internal/cmd/finish/finish.go | c0545:AC1 |
| z-nile/go/internal/cmd/finish/finish_test.go | c0545:AC1 |
| z-nile/go/internal/cmd/gatequeue/gatequeue.go | c0545:S1 |
| z-nile/go/internal/cmd/gatequeue/gatequeue_test.go | c0545:S1 |
| z-nile/go/internal/cmd/restack/restack.go | c0545:AC1 |
| z-nile/go/internal/cmd/salvage/salvage.go | c0545:AC1 |
| z-nile/go/internal/cmd/stateutil/render.go | c0545:S1, c0545:AC1 |
| z-nile/go/internal/host/init_answers_test.go | c0545:AC5 (guess G9: the static gate finish runs) |
| z-nile/go/internal/host/init_review_test.go | c0545:AC5 (guess G9: the static gate finish runs) |
| z-nile/go/internal/proc/bounded.go | c0545:S1 |
| z-nile/go/internal/proc/flock.go | c0545:S1 (final-review-001 F2: comments only, guess G11) |
| z-nile/go/internal/proc/timing.go | c0545:S1 (final-review-001 F2: comment only, guess G11) |
| z-nile/lib/ac.sh | c0545:AC1 |
| z-nile/lib/gatequeue.pl | c0545:P1, c0545:S1 |
| z-nile/lib/gatequeue.sh | c0545:P1, c0545:S1 |
| z-nile/lib/sh.luau | c0545:AC1 |
| z-nile/tests/lib/restackfix.luau | c0545:AC1, c0545:AC5 |
| z-nile/tests/lib/suspend.luau | c0545:S1 |
| z-nile/tests/run.luau | c0545:P1, c0545:AC2 |
