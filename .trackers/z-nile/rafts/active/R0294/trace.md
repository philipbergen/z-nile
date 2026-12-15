# Trace: R0294

Commit: 4c7d37cf2532b110f6fdf8775e7413c43f63af1e

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0545:P1: The machine-wide `z-nile/lib/gatequeue.pl` serialization lock in `z-nile/check.sh` and `z-nile/tests/run.luau` blocks concurrent workers across worktrees for 10+ minutes on every gate and single-spec run without reducing the macOS kernel memory leak. |  |  |  |
| c0545:S1: Remove `z-nile/lib/gatequeue.pl`, `z-nile/lib/gatequeue.sh`, `./zn gate-queue`, and all callers, preflight entries, tests, watch files, and skill references to the machine-wide gate queue, while keeping `z-nile/lib/kzone.sh` (5M warning, 10M refusal) in `z-nile/check.sh` as the panic guard. |  |  |  |
| c0545:AC1: gatequeue.pl, gatequeue.sh, `cmd/gate-queue.luau`, the two gatequeue specs and their watch files are gone; `./zn gate-queue` is an unknown command (usage, exit 1) and `--help` does not name it; `z-nile/check.sh`, `tests/run.luau`, `lib/sh.luau`, `lib/ac.sh`, every `engine/*.luau` and the netfix and restackfix helpers hold no `gatequeue`, `gate-queue`, `ZN_GATE_QUEUE`, `ZN_GATE_WAIT`, `NOT_STARTED` or `exitIfNotStarted`; an item check that exits 75 is a plain failure (finish returns 1); the watch net reads a fast suite that exits 75 as a red suite that named no spec (exit 1, nothing pushed). |  |  |  |
| c0545:AC2: two outermost `tests/run` invocations in separate checkouts run at the same time (each sees the other's marker) and both pass, with no "waiting for another gate" line and no lock file; `z-nile/check.sh`'s outermost block is the kzone guard followed directly by the bounded run; `z-nile/check.sh` still refuses at 10,000,000 elements, saying to reboot, before its bounded run, and `--plan` still skips the guard; the kzone spec passes on any machine. |  |  |  |
| c0545:AC3: zz-test SKILL.md's d0426 paragraph (found by its bold opening) and the kernel-memory lesson describe no part of the queue (gatequeue, gate-queue, `ZN_GATE_QUEUE`, `ZN_GATE_WAIT`, the machine-wide lock, the waiting lines, "enforces itself", queue, did not start, exit 75, starting gates in the background), still name `z-nile/lib/kzone.sh`, 5,000,000, 10,000,000, one gate at a time and never rerun a gate when nothing changed, the scan is shown to flag a half-done rewrite, and `./zn lessons --check` passes. |  |  |  |
| c0545:AC4: the three overridden promoted acceptance specs equal their merge base with origin's main plus exactly the reviewed c0545 hunks, byte for byte. |  |  |  |
| c0545:AC5: the overridden promoted specs and the regression and guard specs named in the Regression guard pass. |  |  |  |
| c0545:AC6: None. |  |  |  |
| c0545:AC7: None. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/check.sh |  |
| z-nile/engine/cmd/check.luau |  |
| z-nile/engine/cmd/done.luau |  |
| z-nile/engine/cmd/finish.luau |  |
| z-nile/engine/cmd/gate-queue.luau |  |
| z-nile/engine/cmd/land.luau |  |
| z-nile/engine/main.luau |  |
| z-nile/engine/preflight.luau |  |
| z-nile/engine/restackcmd.luau |  |
| z-nile/engine/salvagecmd.luau |  |
| z-nile/engine/watchcmd.luau |  |
| z-nile/go/cmd/zn/main.go |  |
| z-nile/go/cmd/zn/wave_a_test.go |  |
| z-nile/go/internal/cmd/check/check.go |  |
| z-nile/go/internal/cmd/check/check_test.go |  |
| z-nile/go/internal/cmd/deliveryutil/checks.go |  |
| z-nile/go/internal/cmd/deliveryutil/exec.go |  |
| z-nile/go/internal/cmd/deliveryutil/guesscheck.go |  |
| z-nile/go/internal/cmd/deliveryutil/promoted.go |  |
| z-nile/go/internal/cmd/done/done.go |  |
| z-nile/go/internal/cmd/done/guards_test.go |  |
| z-nile/go/internal/cmd/finish/finish.go |  |
| z-nile/go/internal/cmd/finish/finish_test.go |  |
| z-nile/go/internal/cmd/gatequeue/gatequeue.go |  |
| z-nile/go/internal/cmd/gatequeue/gatequeue_test.go |  |
| z-nile/go/internal/cmd/restack/restack.go |  |
| z-nile/go/internal/cmd/salvage/salvage.go |  |
| z-nile/go/internal/cmd/stateutil/render.go |  |
| z-nile/go/internal/host/init_answers_test.go |  |
| z-nile/go/internal/host/init_review_test.go |  |
| z-nile/go/internal/proc/bounded.go |  |
| z-nile/go/internal/proc/flock.go |  |
| z-nile/go/internal/proc/timing.go |  |
| z-nile/lib/ac.sh |  |
| z-nile/lib/gatequeue.pl |  |
| z-nile/lib/gatequeue.sh |  |
| z-nile/lib/sh.luau |  |
| z-nile/tests/lib/restackfix.luau |  |
| z-nile/tests/lib/suspend.luau |  |
| z-nile/tests/run.luau |  |
