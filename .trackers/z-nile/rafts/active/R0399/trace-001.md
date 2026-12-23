# Trace: R0399

Commit: 6e9c18a8866aebe0a43d00d828519676856475c8

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0732:P1: Update stale raft-plan row in zz-rules/SKILL.md:112 and wire headless dispatch/chain.go:335 to call raft-plan before z-ready |  |  |  |
| c0732:AC1: zz-rules raft-plan row and Dispatch chain bullet document f0715 concept-coupled packing and raft-plan before z-ready while preserving f0464 anchors |  |  |  |
| c0732:AC2: dispatch.Next routes prepared raftless issues through raft-plan before falling through to z-ready without movedNothing stopping standalone fall-through |  |  |  |
| c0732:AC3: Go hygiene, dispatch/cmd/dispatch suites, and green promoted docs specs (f0715, c0116) pass |  |  |  |
| c0732:AC4: none |  |  |  |
| c0732:AC5: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/dispatch/chain.go |  |
| z-nile/go/internal/dispatch/dispatch_test.go |  |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__chain-design.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__dry-run.txt |  |
