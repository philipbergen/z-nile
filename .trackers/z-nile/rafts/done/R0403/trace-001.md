# Trace: R0403

Commit: 7cf53e06b4ff6013f30739748687f8791d311ef0

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0740:P1: Fix PullMain/sync/done/land failing with 'Cannot fast-forward to multiple branches' by replacing bare git pull with explicit refs/remotes/origin/main ff-only merge under a main-sync lock | .trackers/z-nile/issues/active/d0740/d0740.md:42 | .trackers/z-nile/issues/active/d0740/check.sh:36 | z-nile/go/internal/cmd/stateutil/stophelper.go:202 |
| d0740:AC1: `zn sync` fast-forwards cleanly to `origin/main` and sweeps stale folders under multi-ref `FETCH_HEAD` and concurrent fetches | .trackers/z-nile/issues/active/d0740/d0740.md:68 | .trackers/z-nile/issues/active/d0740/check.sh:36 | z-nile/go/internal/cmd/sync/sync.go:204 |
| d0740:AC2: `zn ready` fast-forwards cleanly to `origin/main` under multi-ref `FETCH_HEAD` and concurrent fetches | .trackers/z-nile/issues/active/d0740/d0740.md:46 | .trackers/z-nile/issues/active/d0740/check.sh:37 | z-nile/go/internal/cmd/stateutil/stophelper.go:202 |
| d0740:AC3: concurrent `zn sync` calls serialize on `.cache/main-sync.lock` and symlinked lock fails closed | .trackers/z-nile/issues/active/d0740/d0740.md:47 | .trackers/z-nile/issues/active/d0740/check.sh:38 | z-nile/go/internal/cmd/stateutil/stophelper.go:166 |
| d0740:AC4: no production command runs bare `git pull`; `PullMain`, `done.afterLanding`, and `sync.bring` use locked explicit refspec merge | .trackers/z-nile/issues/active/d0740/d0740.md:63 | .trackers/z-nile/issues/active/d0740/check.sh:39 | z-nile/go/internal/cmd/done/done.go:1339 |
| d0740:AC5: Go formatting, vet, sigguard, and affected command package tests pass | .trackers/z-nile/issues/active/d0740/d0740.md:72 | .trackers/z-nile/issues/active/d0740/check.sh:40 | z-nile/go/internal/cmd/sync/sync_test.go:137 |
| d0740:AC6: none | .trackers/z-nile/issues/active/d0740/d0740.md:157 | .trackers/z-nile/issues/active/d0740/check.sh:40 | z-nile/go/internal/cmd/stateutil/stophelper.go:202 |
| d0740:AC7: none | .trackers/z-nile/issues/active/d0740/d0740.md:160 | .trackers/z-nile/issues/active/d0740/check.sh:40 | z-nile/go/internal/cmd/stateutil/stophelper.go:202 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/wave_b3_test.go | d0740:AC5 |
| z-nile/go/internal/cmd/done/done.go | d0740:P1, d0740:AC4 |
| z-nile/go/internal/cmd/stateutil/stophelper.go | d0740:P1, d0740:AC1, d0740:AC2, d0740:AC3, d0740:AC4 |
| z-nile/go/internal/cmd/sync/sync.go | d0740:P1, d0740:AC1, d0740:AC3, d0740:AC4 |
| z-nile/go/internal/cmd/sync/sync_test.go | d0740:AC5 |
| z-nile/tests/lib/cachepaths.luau | d0740:AC3, d0740:AC5 |
