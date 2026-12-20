# Trace: R0374

Commit: 0601c7e21361d102be4ce0472652c113995d7bba

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0602:P1: A finished raft that is waiting for approval or merge blocks the next raft in its tributary, so the machine stalls on decisions it could have carried forward on the assumption of approval. |  |  |  |
| f0602:S1: A tributary runs its rafts back to back, each new raft branching from the unmerged branch of the one before it, and the merge queue lands a raft only after it and every raft beneath it are approved and merged, so approving an upper raft never lands unapproved work below it, and when a lower raft is rejected, every raft stacked on it is held in the inbox for a person to decide, while a reworked lower raft restacks and re-checks the stack above it as the retraction cascade describes. |  |  |  |
| f0602:AC1: `./zn ready <R/issue> --on <base> --optimistic` chains a raft (or single unrafted issue, never marked `light: true`) in the same explicit non-implicit tributary without a `depends_on` edge, recording `Lands: approved`, `On: <base>`, and `Stack: optimistic`, while refusing mismatched/implicit tributaries, unfinished base layers, forks (two tips), held/reworked ancestors, missing `--on`, and unmet external `depends_on` (while accepting `depends_on` inside `base`'s transitive ancestor stack); plain `ready --on` without `--optimistic` still requires `depends_on` and refuses under `ZN_DISPATCH=1`. |  |  |  |
| f0602:AC2: `./zn work next <tributary> --optimistic` checks for forks first (returning `wait` before per-raft actions), finishes active actionable rafts first (skipping `stage` for non-tip base rafts that already have an active child stacked `On:` them), offers `./zn ready <next> --on <tip> --optimistic` when `<tip>` is a unique finished unheld unmerged raft in that tributary (waiting on approval/merge), returns `wait` (never falling through to plain `ready`) on a held/reworked/forked chain, returns `wait` naming `stack resolve` for held `ForRaft`, keeps `Collect` and `CollectHot` in parity (verified via live in-process `trackerindex` + `wire.Server`), and leaves default `work next` without `--optimistic` unchanged. |  |  |  |
| f0602:AC3: Approving an upper raft `C` in a stack `A -> B -> C` records `C`'s approval without landing `A`, `B`, or `C`; `stageproof.Decide` and `./zn done` refuse a held raft even after its base lands (checking holds before missing approvals and `ontoPr != "main"`), and `done` accepts each raft only after every raft beneath it is approved, merged to `main`, and unheld. |  |  |  |
| f0602:AC4: Rejecting/reworking a lower raft `A` (via `./zn rework` at `code`, `design`, or `idea` stage, or direct `./zn stop A`) holds every transitive upper raft (`B`, `C`) in `refs/zn/state/stack-hold` (`rework` superseding `stopped` on `idea`/`design` rework) and surfaces them in `./zn approve --queue` as `waits` (`held: ...`) naming `A`, cause, detail, and `./zn stack resolve`, and blocks `work next`; even after deleting `refs/zn/state/stack-hold` across origin, remote, and local refs, live derived holds keep `B` and `C` blocked in `done`, `work next`, and `approve --queue`. |  |  |  |
| f0602:AC5: `refs/zn/state/stack-hold` stores validated `rafts/<R-id>.json` records (rejecting bad version, ID mismatch, unknown cause, unknown JSON field, bad SHA, bad timestamp, and path traversal), syncs across two clones via 3-way merge so cleared holds stay cleared, remaps keys/fields in `RemapItemIDs`, and never advances `refs/heads/main`. |  |  |  |
| f0602:AC6: `./zn restack <base> --cascade` restacks `<base>`, clears unstarted upper rafts without false holds, rebuilds `<U>/base`, rebases each started upper raft `U` bottom-up in `.worktree/<U>`, checks layer + raft checks before pushing, clears `U`'s hold when passing with no held/reworked ancestor, and holds `U` and all its descendants (`conflict` exit 3, `check-red` exit 1 on `ErrRedCheck` or failing raft check, `needs-restack` exit 1 on missing/dirty worktree) while skipping descendants. |  |  |  |
| f0602:AC7: `./zn stack status [<tributary>]` reports active `On:` chains and holds read-only; `./zn stack resolve <R> --action continue/restack/drop` runs under `guardutil.Env` (`wave_b.go`), is guarded in `boundcmd.go`, refuses non-TTY/agent/dispatch callers, refuses `continue`/`restack` on a reworked or stopped ancestor, clears healthy holds on `continue`, marks `needs-restack` on `restack`, and stops `<R>` and all transitive upper rafts strictly top-down on `drop` while clearing their hold records. |  |  |  |
| f0602:AC8: (none) |  |  |  |
| f0602:AC9: OC1: With real parallel terminals (one per tributary, e.g. `pipeline` and `gate`), run `./zn work next <tributary> --optimistic` across 3 sequential rafts, verify the terminal never pauses for approval of raft 1 before starting raft 2, reject raft 1 with `./zn rework`, and confirm rafts 2 and 3 appear held in `./zn approve` before resolving via `./zn restack --cascade` or `./zn stack resolve`. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/main.go |  |
| z-nile/go/cmd/zn/wave_a3.go |  |
| z-nile/go/cmd/zn/wave_a3_test.go |  |
| z-nile/go/cmd/zn/wave_b.go |  |
| z-nile/go/internal/boundcmd/boundcmd.go |  |
| z-nile/go/internal/boundcmd/boundcmd_test.go |  |
| z-nile/go/internal/cmd/approve/apply.go |  |
| z-nile/go/internal/cmd/approve/approve_test.go |  |
| z-nile/go/internal/cmd/approve/gather.go |  |
| z-nile/go/internal/cmd/approve/land.go |  |
| z-nile/go/internal/cmd/approve/waiting.go |  |
| z-nile/go/internal/cmd/approve/walk.go |  |
| z-nile/go/internal/cmd/cli/flags.go |  |
| z-nile/go/internal/cmd/deliveryutil/readycheck.go |  |
| z-nile/go/internal/cmd/done/done.go |  |
| z-nile/go/internal/cmd/guardutil/layergit.go |  |
| z-nile/go/internal/cmd/ready/ready.go |  |
| z-nile/go/internal/cmd/ready/ready_test.go |  |
| z-nile/go/internal/cmd/restack/restack.go |  |
| z-nile/go/internal/cmd/restack/restack_test.go |  |
| z-nile/go/internal/cmd/rework/rework.go |  |
| z-nile/go/internal/cmd/stack/ops.go |  |
| z-nile/go/internal/cmd/stack/stack.go |  |
| z-nile/go/internal/cmd/stack/stack_test.go |  |
| z-nile/go/internal/cmd/stateutil/stackhold.go |  |
| z-nile/go/internal/cmd/stateutil/stackhold_test.go |  |
| z-nile/go/internal/cmd/stateutil/stophelper.go |  |
| z-nile/go/internal/cmd/work/cmd.go |  |
| z-nile/go/internal/cmd/work/hot.go |  |
| z-nile/go/internal/cmd/work/work.go |  |
| z-nile/go/internal/cmd/work/work_test.go |  |
| z-nile/go/internal/cmd/work/workread.go |  |
| z-nile/go/internal/cmd/work/workwalk.go |  |
| z-nile/go/internal/livecmd/busindex.go |  |
| z-nile/go/internal/optstack/cascade.go |  |
| z-nile/go/internal/optstack/graph.go |  |
| z-nile/go/internal/optstack/hold.go |  |
| z-nile/go/internal/optstack/optstack_test.go |  |
| z-nile/go/internal/stageproof/approveland.go |  |
| z-nile/go/internal/stageproof/stageproof_test.go |  |
| z-nile/go/internal/statebus/bus.go |  |
| z-nile/go/internal/statebus/stackhold.go |  |
| z-nile/go/internal/statebus/statebus_test.go |  |
| z-nile/go/internal/statebus/sync.go |  |
| z-nile/go/internal/statebus/types.go |  |
| z-nile/go/internal/statebus/validate.go |  |
| z-nile/go/internal/trackerindex/index.go |  |
| z-nile/go/internal/trackerindex/types.go |  |
