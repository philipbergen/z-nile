# Trace: R0442

Commit: 142b6cc17a4bd43e701b677a495f7ad101f7c173

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0752:P1: Skip PullMain in zn land --prep under dispatch so z-design does not trigger wrap-git merge tripwire |  |  |  |
| d0752:AC1: staged land under dispatch lands on origin/main, removes its stage, and skips PullMain without git merge or violations.jsonl |  |  |  |
| d0752:AC2: non-dispatched staged land still fast-forwards the main checkout via PullMain |  |  |  |
| d0752:AC3: touched Go package z-nile/go/internal/cmd/land passes gofmt, go vet, cmd/sigguard, and go test -count=1 including internal/modtest |  |  |  |
| d0752:AC4: none |  |  |  |
| d0752:AC5: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/land/staged.go |  |
| z-nile/go/internal/cmd/land/staged_test.go |  |
