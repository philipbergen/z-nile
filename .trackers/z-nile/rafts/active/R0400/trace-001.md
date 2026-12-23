# Trace: R0400

Commit: bad8738c00f06ac46040a84dc497812eff674f07

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0498:P1: salvagecmd.luau buildTargets reads layergit.raftBase(toRaft.id) instead of layerOneBase, so salvaging into a raft whose finished layer 1 sits behind main misclassifies layer 1 as unfinished |  |  |  |
| d0498:AC1: salvage classifies a finished layer 1 behind origin/main as finished, salvages layer 2 onto it, and treats rerun as already finished |  |  |  |
| d0498:AC2: salvage Go hygiene passes (gofmt, go vet, sigguard, and internal/cmd/salvage + internal/modtest tests) |  |  |  |
| d0498:AC3: none |  |  |  |
| d0498:AC4: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/salvage/layer_one_base_test.go |  |
| z-nile/go/internal/cmd/salvage/salvage.go |  |
