# Trace: R0541

Commit: 5a0ed1eb510b09f721e303514aec89548dc2d5f7

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0670:P1: Local Go git writes, compressed packfile reader, and critical-path test splits toward 12 s uncached go test ./... |  |  |  |
| f0670:AC1: `gobudget --budget 140s` judges uncached `go test -count=1 ./...` in `z-nile/go` all green within 140 s and writes `.cache/f0670-gobudget.txt`. |  |  |  |
| f0670:AC2: No test function in the five targeted packages is lost or newly gated behind a build tag, and all five packages plus `internal/modtest` pass `go test -count=1`. |  |  |  |
| f0670:AC3: No VCS backend interface, fake backend, or packfile reader is added in the diff, `gobudget` defaults to 90s, `go.mod` stays stdlib-only, and `gofmt`, `go vet`, and `sigguard` are clean. |  |  |  |
| f0670:AC4: Named serial chains in `done`, `dispatch`, `proofcache`, `cmd/zn`, and `host` are split/parallelized while keeping `d0607`'s `TestInitControlsUnderInheritedGitConfig` cases intact. |  |  |  |
| f0670:AC5: none |  |  |  |
| f0670:AC6: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/release_test.go |  |
| z-nile/go/cmd/zn/wave_b2_test.go |  |
| z-nile/go/cmd/zn/wave_b_test.go |  |
| z-nile/go/internal/cmd/dispatch/gate_test.go |  |
| z-nile/go/internal/cmd/dispatch/guard_test.go |  |
| z-nile/go/internal/cmd/dispatch/run_test.go |  |
| z-nile/go/internal/cmd/done/f0714_review_test.go |  |
| z-nile/go/internal/cmd/done/landing_test.go |  |
| z-nile/go/internal/cmd/proofcache/cmd_test.go |  |
| z-nile/go/internal/host/control_env_test.go |  |
| z-nile/go/internal/host/front_review_test.go |  |
| z-nile/go/internal/host/front_round3_test.go |  |
| z-nile/go/internal/host/front_round_test.go |  |
| z-nile/go/internal/host/host.go |  |
| z-nile/go/internal/host/init.go |  |
| z-nile/go/internal/host/init_answers_test.go |  |
| z-nile/go/internal/host/init_review_test.go |  |
| z-nile/go/internal/host/init_test.go |  |
| z-nile/go/internal/proofcache/proofcache.go |  |
| z-nile/go/internal/proofcache/proofcache_test.go |  |
| z-nile/tests/lib/cachepaths.luau |  |
