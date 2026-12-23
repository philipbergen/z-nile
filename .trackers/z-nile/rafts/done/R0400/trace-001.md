# Trace: R0400

Commit: bad8738c00f06ac46040a84dc497812eff674f07

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0498:P1: salvagecmd.luau buildTargets reads layergit.raftBase(toRaft.id) instead of layerOneBase, so salvaging into a raft whose finished layer 1 sits behind main misclassifies layer 1 as unfinished | .trackers/z-nile/issues/active/d0498/d0498.md:37 | .trackers/z-nile/issues/active/d0498/check.sh:46 (AC1: TestD0498AC1_SalvageLayerOneBehindMain) | z-nile/go/internal/cmd/salvage/salvage.go:631 |
| d0498:AC1: salvage classifies a finished layer 1 behind origin/main as finished, salvages layer 2 onto it, and treats rerun as already finished | .trackers/z-nile/issues/active/d0498/d0498.md:37 | .trackers/z-nile/issues/active/d0498/check.sh:46 (AC1: TestD0498AC1_SalvageLayerOneBehindMain) | z-nile/go/internal/cmd/salvage/salvage.go:631 |
| d0498:AC2: salvage Go hygiene passes (gofmt, go vet, sigguard, and internal/cmd/salvage + internal/modtest tests) | .trackers/z-nile/issues/active/d0498/d0498.md:151 | .trackers/z-nile/issues/active/d0498/check.sh:47 (AC2: gofmt, go vet, sigguard, go test ./internal/cmd/salvage ./internal/modtest) | z-nile/go/internal/cmd/salvage/layer_one_base_test.go:51 |
| d0498:AC3: none | .trackers/z-nile/issues/active/d0498/d0498.md:154 (vacuous: Judged section is "none") | .trackers/z-nile/issues/active/d0498/check.sh:49 (vacuous: no Judged criteria) | z-nile/go/internal/cmd/salvage/salvage.go:631 (vacuous: no Judged criteria) |
| d0498:AC4: none | .trackers/z-nile/issues/active/d0498/d0498.md:157 (vacuous: Observed section is "none") | .trackers/z-nile/issues/active/d0498/check.sh:49 (vacuous: no Observed criteria) | z-nile/go/internal/cmd/salvage/salvage.go:631 (vacuous: no Observed criteria) |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/salvage/layer_one_base_test.go | d0498:P1, d0498:AC1, d0498:AC2 |
| z-nile/go/internal/cmd/salvage/salvage.go | d0498:P1, d0498:AC1, d0498:AC2 |
