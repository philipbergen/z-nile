# Trace: R0444

Commit: 6f4a48ac9ae80a5a8723b74f3bc9e126c4279770

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0751:P1: Pass --no-track on git switch -c in zn start so d0739 write-jail does not fail on .git/config | .trackers/z-nile/issues/active/d0751/d0751.md:51 | .trackers/z-nile/issues/active/d0751/check.sh:64 | z-nile/go/internal/cmd/start/start.go:110 |
| d0751:AC1: startReadiedRaft passes --no-track on git switch -c so switch leaves .git/config unchanged and sets no upstream tracking to origin/main | .trackers/z-nile/issues/active/d0751/d0751.md:52 | .trackers/z-nile/issues/active/d0751/check.sh:64 | z-nile/go/internal/cmd/start/start.go:110 |
| d0751:AC2: startBacklogRaft passes --no-track on git switch -c so switch leaves .git/config unchanged and sets no upstream tracking to origin/main | .trackers/z-nile/issues/active/d0751/d0751.md:52 | .trackers/z-nile/issues/active/d0751/check.sh:65 | z-nile/go/internal/cmd/start/start.go:338 |
| d0751:AC3: touched start Go package passes gofmt, go vet, cmd/sigguard, and go test -count=1 including internal/modtest | .trackers/z-nile/issues/active/d0751/d0751.md:134 | .trackers/z-nile/issues/active/d0751/check.sh:66 | z-nile/go/internal/cmd/start/guards_test.go:240 |
| d0751:AC4: none | .trackers/z-nile/issues/active/d0751/d0751.md:145 | .trackers/z-nile/issues/active/d0751/check.sh:66 | z-nile/go/internal/cmd/start/start.go:110 |
| d0751:AC5: none | .trackers/z-nile/issues/active/d0751/d0751.md:148 | .trackers/z-nile/issues/active/d0751/check.sh:66 | z-nile/go/internal/cmd/start/start.go:110 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/start/guards_test.go | d0751:AC1, d0751:AC2, d0751:AC3 |
| z-nile/go/internal/cmd/start/start.go | d0751:P1, d0751:AC1, d0751:AC2 |
