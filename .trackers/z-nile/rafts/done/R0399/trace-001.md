# Trace: R0399

Commit: 6e9c18a8866aebe0a43d00d828519676856475c8

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0732:P1: Update stale raft-plan row in zz-rules/SKILL.md:112 and wire headless dispatch/chain.go:335 to call raft-plan before z-ready | .trackers/z-nile/issues/active/c0732/c0732.md:36 | .trackers/z-nile/issues/active/c0732/check.sh:39 | z-nile/go/internal/dispatch/chain.go:333 |
| c0732:AC1: zz-rules raft-plan row and Dispatch chain bullet document f0715 concept-coupled packing and raft-plan before z-ready while preserving f0464 anchors | .trackers/z-nile/issues/active/c0732/c0732.md:38 | .trackers/z-nile/issues/active/c0732/check.sh:39 | z-nile/go/internal/dispatch/chain.go:333 |
| c0732:AC2: dispatch.Next routes prepared raftless issues through raft-plan before falling through to z-ready without movedNothing stopping standalone fall-through | .trackers/z-nile/issues/active/c0732/c0732.md:54 | .trackers/z-nile/issues/active/c0732/check.sh:40 | z-nile/go/internal/dispatch/chain.go:333 |
| c0732:AC3: Go hygiene, dispatch/cmd/dispatch suites, and green promoted docs specs (f0715, c0116) pass | .trackers/z-nile/issues/active/c0732/c0732.md:72 | .trackers/z-nile/issues/active/c0732/check.sh:41 | z-nile/go/internal/dispatch/dispatch_test.go:52 |
| c0732:AC4: none | .trackers/z-nile/issues/active/c0732/c0732.md:164 | .trackers/z-nile/issues/active/c0732/check.sh:41 | z-nile/go/internal/dispatch/chain.go:333 |
| c0732:AC5: none | .trackers/z-nile/issues/active/c0732/c0732.md:167 | .trackers/z-nile/issues/active/c0732/check.sh:41 | z-nile/go/internal/dispatch/chain.go:333 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/dispatch/chain.go | c0732:P1, c0732:AC1, c0732:AC2, c0732:AC4, c0732:AC5 |
| z-nile/go/internal/dispatch/dispatch_test.go | c0732:AC2, c0732:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__chain-design.txt | c0732:AC2, c0732:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__dry-run.txt | c0732:AC2, c0732:AC3 |
