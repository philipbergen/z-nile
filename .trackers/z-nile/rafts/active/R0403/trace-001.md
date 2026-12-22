# Trace: R0403

Commit: 7cf53e06b4ff6013f30739748687f8791d311ef0

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0740:P1: Fix PullMain/sync/done/land failing with 'Cannot fast-forward to multiple branches' by replacing bare git pull with explicit refs/remotes/origin/main ff-only merge under a main-sync lock |  |  |  |
| d0740:AC1: `zn sync` fast-forwards cleanly to `origin/main` and sweeps stale folders under multi-ref `FETCH_HEAD` and concurrent fetches |  |  |  |
| d0740:AC2: `zn ready` fast-forwards cleanly to `origin/main` under multi-ref `FETCH_HEAD` and concurrent fetches |  |  |  |
| d0740:AC3: concurrent `zn sync` calls serialize on `.cache/main-sync.lock` and symlinked lock fails closed |  |  |  |
| d0740:AC4: no production command runs bare `git pull`; `PullMain`, `done.afterLanding`, and `sync.bring` use locked explicit refspec merge |  |  |  |
| d0740:AC5: Go formatting, vet, sigguard, and affected command package tests pass |  |  |  |
| d0740:AC6: none |  |  |  |
| d0740:AC7: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/wave_b3_test.go |  |
| z-nile/go/internal/cmd/done/done.go |  |
| z-nile/go/internal/cmd/stateutil/stophelper.go |  |
| z-nile/go/internal/cmd/sync/sync.go |  |
| z-nile/go/internal/cmd/sync/sync_test.go |  |
| z-nile/tests/lib/cachepaths.luau |  |
