# Trace: R0444

Commit: 6f4a48ac9ae80a5a8723b74f3bc9e126c4279770

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0751:P1: Pass --no-track on git switch -c in zn start so d0739 write-jail does not fail on .git/config |  |  |  |
| d0751:AC1: startReadiedRaft passes --no-track on git switch -c so switch leaves .git/config unchanged and sets no upstream tracking to origin/main |  |  |  |
| d0751:AC2: startBacklogRaft passes --no-track on git switch -c so switch leaves .git/config unchanged and sets no upstream tracking to origin/main |  |  |  |
| d0751:AC3: touched start Go package passes gofmt, go vet, cmd/sigguard, and go test -count=1 including internal/modtest |  |  |  |
| d0751:AC4: none |  |  |  |
| d0751:AC5: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/start/guards_test.go |  |
| z-nile/go/internal/cmd/start/start.go |  |
