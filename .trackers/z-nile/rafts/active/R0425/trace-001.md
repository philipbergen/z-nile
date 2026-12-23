# Trace: R0425

Commit: 6e2c380e1be16a6be9b62f7f539fd706aea566fa

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0748:P1: Treat read-only git config lookups (single key, git config get/list) as non-mutating in dispatch wrap-git |  |  |  |
| d0748:AC1: read-only git config lookups through zn wrap -- git exit cleanly without recording violations |  |  |  |
| d0748:AC2: mutating, conflicting, dangling, and unknown-flag git config calls through zn wrap -- git refuse with exit 1 and record wrap-git violations |  |  |  |
| d0748:AC3: touched Go packages pass gofmt, go vet, cmd/sigguard, and go test -count=1 including internal/modtest |  |  |  |
| d0748:AC4: none |  |  |  |
| d0748:AC5: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/dispatch/writejail.go |  |
| z-nile/go/internal/dispatch/writejail_test.go |  |
