# Trace: R0432

Commit: a14ff2a4b28cc1b871964da0415b21bb34b1820a

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0454:P1: `./zn commit` (the shared `push()` in `z-nile/engine/main.luau`) and `./zn approve`'s layer push both push a layer without writing `refs/zn/pushed/<layer>`, so that ref falls behind origin's tip. |  |  |  |
| d0454:P2: When that ref is stale, restack refuses a layer that is rebased or rewritten and not yet pushed, calling it "someone else's work", even though this worktree made and pushed the commit (R0070 layer 2, review-003, 2026-11-25). |  |  |  |
| d0454:P3: Any of these routes leaves a layer in that state and leads to the refusal: a conflict and then `--continue`, a red check and then a plain restack, a check that did not start (exit 75) and then the rerun, a run killed after its rebase and before its push, and a hand amend or rebase after the push. |  |  |  |
| d0454:P4: A restack that runs straight through after such a push, with nothing done to the layer by hand since, does not refuse today, because when the check at `z-nile/engine/restackcmd.luau:262` runs, origin's layer holds no commit the local layer lacks. |  |  |  |
| d0454:S1: Every zn command that pushes a layer branch (start, finish, restack, `./zn commit` and `./zn approve`) writes `refs/zn/pushed/<layer>` to the pushed sha only after the push exits 0, and leaves the ref alone when the push fails. |  |  |  |
| d0454:S2: After a `./zn commit` or `./zn approve` push on a layer, restack does not refuse that layer as "someone else's work" on any route in Problem sentence 3; a conflict still needs its hand resolution before `--continue`, and a red check still stops the restack until the layer is fixed. |  |  |  |
| d0454:S3: Restack's "someone else's work" refusal (`restackcmd.luau:269`) fires only when all three of these hold: the local layer holds a commit origin's lacks, origin's holds a commit the local layer lacks, and origin's tip is not this clone's `refs/zn/pushed/<layer>`; its other refusals (an emptied commit, a strayed layer on `--continue`, a refused push) stay as they are. |  |  |  |
| d0454:S4: When the local layer holds no commit of its own, restack keeps taking origin's tip whoever pushed it (`restackplan.source`, unchanged). |  |  |  |
| d0454:AC1: ./zn commit writes refs/zn/pushed/<layer> after exit 0 and leaves it unchanged on push failure |  |  |  |
| d0454:AC2: ./zn approve writes refs/zn/pushed/<layer> on single and batch layer push paths after exit 0 and leaves it unchanged on failure |  |  |  |
| d0454:AC3: ./zn start, finish, and restack write refs/zn/pushed/<layer> after exit 0 and leave it unchanged on failure |  |  |  |
| d0454:AC4: After a ./zn commit push, restack does not refuse the layer as someone else's work across conflict+--continue, red check, exit 75, kill before push, and hand amend |  |  |  |
| d0454:AC5: After a ./zn approve push, restack does not refuse the layer as someone else's work across hand amend and conflict+--continue |  |  |  |
| d0454:AC6: Restack keeps refusing diverged layers whose origin tip != refs/zn/pushed/<layer> and keeps taking origin's tip when local has no extra commits |  |  |  |
| d0454:AC7: gofmt, go vet, sigguard, and go test pass on touched Go packages and acceptance test |  |  |  |
| d0454:AC8: none |  |  |  |
| d0454:AC9: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/approve/approve.go |  |
| z-nile/go/internal/cmd/approve/batch.go |  |
| z-nile/go/internal/cmd/approve/batch_test.go |  |
| z-nile/go/internal/cmd/deliveryutil/deliveryutil_test.go |  |
| z-nile/go/internal/cmd/deliveryutil/recording.go |  |
