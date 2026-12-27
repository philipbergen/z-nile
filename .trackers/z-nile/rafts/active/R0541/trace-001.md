# Trace: R0541

Commit: 5a0ed1eb510b09f721e303514aec89548dc2d5f7

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0670:P1: Local Go git writes, compressed packfile reader, and critical-path test splits toward 12 s uncached go test ./... | .trackers/z-nile/issues/active/f0670/f0670.md:32 | .trackers/z-nile/issues/active/f0670/check.sh:76 | z-nile/go/cmd/zn/release_test.go:172 |
| f0670:AC1: `gobudget --budget 140s` judges uncached `go test -count=1 ./...` in `z-nile/go` all green within 140 s and writes `.cache/f0670-gobudget.txt`. | .trackers/z-nile/issues/active/f0670/f0670.md:43 | .trackers/z-nile/issues/active/f0670/check.sh:76 | z-nile/go/cmd/zn/release_test.go:172 |
| f0670:AC2: No test function in the five targeted packages is lost or newly gated behind a build tag, and all five packages plus `internal/modtest` pass `go test -count=1`. | .trackers/z-nile/issues/active/f0670/f0670.md:45 | .trackers/z-nile/issues/active/f0670/check.sh:77 | z-nile/go/internal/host/host.go:54 |
| f0670:AC3: No VCS backend interface, fake backend, or packfile reader is added in the diff, `gobudget` defaults to 90s, `go.mod` stays stdlib-only, and `gofmt`, `go vet`, and `sigguard` are clean. | .trackers/z-nile/issues/active/f0670/f0670.md:41 | .trackers/z-nile/issues/active/f0670/check.sh:78 | z-nile/go/internal/proofcache/proofcache.go:914 |
| f0670:AC4: Named serial chains in `done`, `dispatch`, `proofcache`, `cmd/zn`, and `host` are split/parallelized while keeping `d0607`'s `TestInitControlsUnderInheritedGitConfig` cases intact. | .trackers/z-nile/issues/active/f0670/f0670.md:45 | .trackers/z-nile/issues/active/f0670/check.sh:79 | z-nile/go/internal/host/init.go:24 |
| f0670:AC5: none | .trackers/z-nile/issues/active/f0670/f0670.md:185 | .trackers/z-nile/issues/active/f0670/check.sh:81 | z-nile/go/internal/host/host.go:54 |
| f0670:AC6: none | .trackers/z-nile/issues/active/f0670/f0670.md:188 | .trackers/z-nile/issues/active/f0670/check.sh:81 | z-nile/go/internal/host/host.go:54 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/release_test.go | f0670:P1, f0670:AC1, f0670:AC2 |
| z-nile/go/cmd/zn/wave_b2_test.go | f0670:P1, f0670:AC1, f0670:AC2, f0670:AC4 |
| z-nile/go/cmd/zn/wave_b_test.go | f0670:P1, f0670:AC1, f0670:AC2, f0670:AC4 |
| z-nile/go/internal/cmd/dispatch/gate_test.go | f0670:P1, f0670:AC1, f0670:AC2, f0670:AC4 |
| z-nile/go/internal/cmd/dispatch/guard_test.go | f0670:P1, f0670:AC1, f0670:AC2, f0670:AC4 |
| z-nile/go/internal/cmd/dispatch/run_test.go | f0670:P1, f0670:AC1, f0670:AC2, f0670:AC4 |
| z-nile/go/internal/cmd/done/f0714_review_test.go | f0670:P1, f0670:AC1, f0670:AC2, f0670:AC4 |
| z-nile/go/internal/cmd/done/landing_test.go | f0670:P1, f0670:AC1, f0670:AC2, f0670:AC4 |
| z-nile/go/internal/cmd/proofcache/cmd_test.go | f0670:P1, f0670:AC1, f0670:AC2, f0670:AC4 |
| z-nile/go/internal/host/control_env_test.go | f0670:P1, f0670:AC2, f0670:AC4 |
| z-nile/go/internal/host/front_review_test.go | f0670:P1, f0670:AC1, f0670:AC2, f0670:AC4 |
| z-nile/go/internal/host/front_round3_test.go | f0670:P1, f0670:AC2, f0670:AC4 |
| z-nile/go/internal/host/front_round_test.go | f0670:P1, f0670:AC1, f0670:AC2, f0670:AC4 |
| z-nile/go/internal/host/host.go | f0670:P1, f0670:AC2, f0670:AC3, f0670:AC4 |
| z-nile/go/internal/host/init.go | f0670:P1, f0670:AC2, f0670:AC3, f0670:AC4 |
| z-nile/go/internal/host/init_answers_test.go | f0670:P1, f0670:AC1, f0670:AC2, f0670:AC4 |
| z-nile/go/internal/host/init_review_test.go | f0670:P1, f0670:AC1, f0670:AC2, f0670:AC4 |
| z-nile/go/internal/host/init_test.go | f0670:P1, f0670:AC1, f0670:AC2, f0670:AC4 |
| z-nile/go/internal/proofcache/proofcache.go | f0670:P1, f0670:AC2, f0670:AC3, f0670:AC4 |
| z-nile/go/internal/proofcache/proofcache_test.go | f0670:P1, f0670:AC2, f0670:AC3 |
| z-nile/tests/lib/cachepaths.luau | f0670:AC2, f0670:AC3 |
