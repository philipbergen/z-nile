# Trace: R0374

Commit: 0601c7e21361d102be4ce0472652c113995d7bba

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0602:P1: A finished raft that is waiting for approval or merge blocks the next raft in its tributary, so the machine stalls on decisions it could have carried forward on the assumption of approval. | .trackers/z-nile/issues/active/f0602/f0602.md:38-91 | .trackers/z-nile/issues/active/f0602/check.sh:30-31 | z-nile/go/internal/cmd/ready/ready.go:658, z-nile/go/internal/cmd/work/workwalk.go:989 |
| f0602:S1: A tributary runs its rafts back to back, each new raft branching from the unmerged branch of the one before it, and the merge queue lands a raft only after it and every raft beneath it are approved and merged, so approving an upper raft never lands unapproved work below it, and when a lower raft is rejected, every raft stacked on it is held in the inbox for a person to decide, while a reworked lower raft restacks and re-checks the stack above it as the retraction cascade describes. | .trackers/z-nile/issues/active/f0602/f0602.md:92-250 | .trackers/z-nile/issues/active/f0602/check.sh:30-36 | z-nile/go/internal/optstack/graph.go:172, z-nile/go/internal/optstack/hold.go:23, z-nile/go/internal/cmd/done/done.go:279, z-nile/go/internal/cmd/restack/restack.go:991 |
| f0602:AC1: `./zn ready <R/issue> --on <base> --optimistic` chains a raft (or single unrafted issue, never marked `light: true`) in the same explicit non-implicit tributary without a `depends_on` edge, recording `Lands: approved`, `On: <base>`, and `Stack: optimistic`, while refusing mismatched/implicit tributaries, unfinished base layers, forks (two tips), held/reworked ancestors, missing `--on`, and unmet external `depends_on` (while accepting `depends_on` inside `base`'s transitive ancestor stack); plain `ready --on` without `--optimistic` still requires `depends_on` and refuses under `ZN_DISPATCH=1`. | .trackers/z-nile/issues/active/f0602/f0602.md:166-173 | .trackers/z-nile/issues/active/f0602/check.sh:30 | z-nile/go/internal/cmd/ready/ready.go:53-70, z-nile/go/internal/cmd/ready/ready.go:658-728, z-nile/go/internal/optstack/graph.go:172-230, z-nile/go/internal/cmd/deliveryutil/readycheck.go:1071-1137 |
| f0602:AC2: `./zn work next <tributary> --optimistic` checks for forks first (returning `wait` before per-raft actions), finishes active actionable rafts first (skipping `stage` for non-tip base rafts that already have an active child stacked `On:` them), offers `./zn ready <next> --on <tip> --optimistic` when `<tip>` is a unique finished unheld unmerged raft in that tributary (waiting on approval/merge), returns `wait` (never falling through to plain `ready`) on a held/reworked/forked chain, returns `wait` naming `stack resolve` for held `ForRaft`, keeps `Collect` and `CollectHot` in parity (verified via live in-process `trackerindex` + `wire.Server`), and leaves default `work next` without `--optimistic` unchanged. | .trackers/z-nile/issues/active/f0602/f0602.md:228-242 | .trackers/z-nile/issues/active/f0602/check.sh:31 | z-nile/go/internal/cmd/work/workwalk.go:989-1174, z-nile/go/internal/cmd/work/work.go:492-494, z-nile/go/internal/cmd/work/hot.go:492-496, z-nile/go/internal/trackerindex/index.go:502-504 |
| f0602:AC3: Approving an upper raft `C` in a stack `A -> B -> C` records `C`'s approval without landing `A`, `B`, or `C`; `stageproof.Decide` and `./zn done` refuse a held raft even after its base lands (checking holds before missing approvals and `ontoPr != "main"`), and `done` accepts each raft only after every raft beneath it is approved, merged to `main`, and unheld. | .trackers/z-nile/issues/active/f0602/f0602.md:214-227 | .trackers/z-nile/issues/active/f0602/check.sh:32 | z-nile/go/internal/stageproof/approveland.go:38-39, z-nile/go/internal/cmd/done/done.go:279-285, z-nile/go/internal/cmd/approve/land.go:146-150, z-nile/go/internal/cmd/approve/apply.go:248-256 |
| f0602:AC4: Rejecting/reworking a lower raft `A` (via `./zn rework` at `code`, `design`, or `idea` stage, or direct `./zn stop A`) holds every transitive upper raft (`B`, `C`) in `refs/zn/state/stack-hold` (`rework` superseding `stopped` on `idea`/`design` rework) and surfaces them in `./zn approve --queue` as `waits` (`held: ...`) naming `A`, cause, detail, and `./zn stack resolve`, and blocks `work next`; even after deleting `refs/zn/state/stack-hold` across origin, remote, and local refs, live derived holds keep `B` and `C` blocked in `done`, `work next`, and `approve --queue`. | .trackers/z-nile/issues/active/f0602/f0602.md:174-182 | .trackers/z-nile/issues/active/f0602/check.sh:33 | z-nile/go/internal/cmd/rework/rework.go:444-455, z-nile/go/internal/cmd/stateutil/stophelper.go:578-587, z-nile/go/internal/cmd/stateutil/stackhold.go:307-373, z-nile/go/internal/optstack/hold.go:23-138, z-nile/go/internal/cmd/approve/gather.go:703-760, z-nile/go/internal/cmd/approve/walk.go:341-348 |
| f0602:AC5: `refs/zn/state/stack-hold` stores validated `rafts/<R-id>.json` records (rejecting bad version, ID mismatch, unknown cause, unknown JSON field, bad SHA, bad timestamp, and path traversal), syncs across two clones via 3-way merge so cleared holds stay cleared, remaps keys/fields in `RemapItemIDs`, and never advances `refs/heads/main`. | .trackers/z-nile/issues/active/f0602/f0602.md:94-118 | .trackers/z-nile/issues/active/f0602/check.sh:34 | z-nile/go/internal/statebus/stackhold.go:55-430, z-nile/go/internal/statebus/sync.go:253-272, z-nile/go/internal/statebus/validate.go:114-131, z-nile/go/internal/statebus/bus.go:986-1010 |
| f0602:AC6: `./zn restack <base> --cascade` restacks `<base>`, clears unstarted upper rafts without false holds, rebuilds `<U>/base`, rebases each started upper raft `U` bottom-up in `.worktree/<U>`, checks layer + raft checks before pushing, clears `U`'s hold when passing with no held/reworked ancestor, and holds `U` and all its descendants (`conflict` exit 3, `check-red` exit 1 on `ErrRedCheck` or failing raft check, `needs-restack` exit 1 on missing/dirty worktree) while skipping descendants. | .trackers/z-nile/issues/active/f0602/f0602.md:183-201 | .trackers/z-nile/issues/active/f0602/check.sh:35 | z-nile/go/internal/cmd/restack/restack.go:527-652, z-nile/go/internal/cmd/restack/restack.go:937-1151, z-nile/go/internal/optstack/cascade.go:15-96 |
| f0602:AC7: `./zn stack status [<tributary>]` reports active `On:` chains and holds read-only; `./zn stack resolve <R> --action continue/restack/drop` runs under `guardutil.Env` (`wave_b.go`), is guarded in `boundcmd.go`, refuses non-TTY/agent/dispatch callers, refuses `continue`/`restack` on a reworked or stopped ancestor, clears healthy holds on `continue`, marks `needs-restack` on `restack`, and stops `<R>` and all transitive upper rafts strictly top-down on `drop` while clearing their hold records. | .trackers/z-nile/issues/active/f0602/f0602.md:202-213 | .trackers/z-nile/issues/active/f0602/check.sh:36 | z-nile/go/internal/cmd/stack/ops.go:19-198, z-nile/go/internal/cmd/stack/stack.go:88-146, z-nile/go/cmd/zn/wave_b.go:30-57, z-nile/go/internal/boundcmd/boundcmd.go:46-236 |
| f0602:AC8: (none) | .trackers/z-nile/issues/active/f0602/f0602.md:374-375 | .trackers/z-nile/issues/active/f0602/check.sh:30 | z-nile/go/internal/optstack/graph.go:1 |
| f0602:AC9: OC1: With real parallel terminals (one per tributary, e.g. `pipeline` and `gate`), run `./zn work next <tributary> --optimistic` across 3 sequential rafts, verify the terminal never pauses for approval of raft 1 before starting raft 2, reject raft 1 with `./zn rework`, and confirm rafts 2 and 3 appear held in `./zn approve` before resolving via `./zn restack --cascade` or `./zn stack resolve`. | .trackers/z-nile/issues/active/f0602/f0602.md:377-378 | .trackers/z-nile/issues/active/f0602/check.sh:31 | z-nile/go/internal/cmd/work/workwalk.go:989, z-nile/go/internal/cmd/restack/restack.go:991, z-nile/go/internal/cmd/stack/ops.go:81 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/main.go | f0602:AC1, f0602:AC2, f0602:AC6, f0602:AC7 |
| z-nile/go/cmd/zn/wave_a3.go | f0602:AC7 |
| z-nile/go/cmd/zn/wave_a3_test.go | f0602:AC7 |
| z-nile/go/cmd/zn/wave_b.go | f0602:AC7 |
| z-nile/go/internal/boundcmd/boundcmd.go | f0602:AC7 |
| z-nile/go/internal/boundcmd/boundcmd_test.go | f0602:AC7 |
| z-nile/go/internal/cmd/approve/apply.go | f0602:AC3, f0602:AC4 |
| z-nile/go/internal/cmd/approve/approve_test.go | f0602:AC3, f0602:AC4 |
| z-nile/go/internal/cmd/approve/gather.go | f0602:AC3, f0602:AC4 |
| z-nile/go/internal/cmd/approve/land.go | f0602:AC3 |
| z-nile/go/internal/cmd/approve/waiting.go | f0602:AC4 |
| z-nile/go/internal/cmd/approve/walk.go | f0602:AC4 |
| z-nile/go/internal/cmd/cli/flags.go | f0602:AC1, f0602:AC2, f0602:AC6 |
| z-nile/go/internal/cmd/deliveryutil/readycheck.go | f0602:AC1 |
| z-nile/go/internal/cmd/done/done.go | f0602:AC3, f0602:AC4 |
| z-nile/go/internal/cmd/guardutil/layergit.go | f0602:AC1, f0602:AC4 |
| z-nile/go/internal/cmd/ready/ready.go | f0602:AC1 |
| z-nile/go/internal/cmd/ready/ready_test.go | f0602:AC1 |
| z-nile/go/internal/cmd/restack/restack.go | f0602:AC6 |
| z-nile/go/internal/cmd/restack/restack_test.go | f0602:AC6 |
| z-nile/go/internal/cmd/rework/rework.go | f0602:AC4 |
| z-nile/go/internal/cmd/stack/ops.go | f0602:AC7 |
| z-nile/go/internal/cmd/stack/stack.go | f0602:AC7 |
| z-nile/go/internal/cmd/stack/stack_test.go | f0602:AC7 |
| z-nile/go/internal/cmd/stateutil/stackhold.go | f0602:AC1, f0602:AC2, f0602:AC3, f0602:AC4, f0602:AC6, f0602:AC7 |
| z-nile/go/internal/cmd/stateutil/stackhold_test.go | f0602:AC3, f0602:AC4 |
| z-nile/go/internal/cmd/stateutil/stophelper.go | f0602:AC4, f0602:AC7 |
| z-nile/go/internal/cmd/work/cmd.go | f0602:AC2 |
| z-nile/go/internal/cmd/work/hot.go | f0602:AC2 |
| z-nile/go/internal/cmd/work/work.go | f0602:AC2 |
| z-nile/go/internal/cmd/work/work_test.go | f0602:AC2 |
| z-nile/go/internal/cmd/work/workread.go | f0602:AC2, f0602:AC4 |
| z-nile/go/internal/cmd/work/workwalk.go | f0602:AC2, f0602:AC4 |
| z-nile/go/internal/livecmd/busindex.go | f0602:AC5 |
| z-nile/go/internal/optstack/cascade.go | f0602:AC6 |
| z-nile/go/internal/optstack/graph.go | f0602:AC1, f0602:AC2, f0602:AC4, f0602:AC6, f0602:AC7 |
| z-nile/go/internal/optstack/hold.go | f0602:AC3, f0602:AC4, f0602:AC7 |
| z-nile/go/internal/optstack/optstack_test.go | f0602:AC1, f0602:AC4, f0602:AC6, f0602:AC7 |
| z-nile/go/internal/stageproof/approveland.go | f0602:AC3 |
| z-nile/go/internal/stageproof/stageproof_test.go | f0602:AC3 |
| z-nile/go/internal/statebus/bus.go | f0602:AC5 |
| z-nile/go/internal/statebus/stackhold.go | f0602:AC5 |
| z-nile/go/internal/statebus/statebus_test.go | f0602:AC5 |
| z-nile/go/internal/statebus/sync.go | f0602:AC5 |
| z-nile/go/internal/statebus/types.go | f0602:AC5 |
| z-nile/go/internal/statebus/validate.go | f0602:AC5 |
| z-nile/go/internal/trackerindex/index.go | f0602:AC2 |
| z-nile/go/internal/trackerindex/types.go | f0602:AC2 |
