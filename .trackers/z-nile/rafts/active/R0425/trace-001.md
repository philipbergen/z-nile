# Trace: R0425

Commit: 6e2c380e1be16a6be9b62f7f539fd706aea566fa

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0748:P1: Treat read-only git config lookups (single key, git config get/list) as non-mutating in dispatch wrap-git | .trackers/z-nile/issues/active/d0748/d0748.md:53 | .trackers/z-nile/issues/active/d0748/check.sh:44 | z-nile/go/internal/dispatch/writejail.go:444 |
| d0748:AC1: read-only git config lookups through zn wrap -- git exit cleanly without recording violations | .trackers/z-nile/issues/active/d0748/d0748.md:63 | .trackers/z-nile/issues/active/d0748/check.sh:44 | z-nile/go/internal/dispatch/writejail.go:444 |
| d0748:AC2: mutating, conflicting, dangling, and unknown-flag git config calls through zn wrap -- git refuse with exit 1 and record wrap-git violations | .trackers/z-nile/issues/active/d0748/d0748.md:64 | .trackers/z-nile/issues/active/d0748/check.sh:45 | z-nile/go/internal/dispatch/writejail.go:444 |
| d0748:AC3: touched Go packages pass gofmt, go vet, cmd/sigguard, and go test -count=1 including internal/modtest | .trackers/z-nile/issues/active/d0748/d0748.md:122 | .trackers/z-nile/issues/active/d0748/check.sh:46 | z-nile/go/internal/dispatch/writejail_test.go:244 |
| d0748:AC4: none | .trackers/z-nile/issues/active/d0748/d0748.md:134 | .trackers/z-nile/issues/active/d0748/check.sh:46 | z-nile/go/internal/dispatch/writejail.go:444 |
| d0748:AC5: none | .trackers/z-nile/issues/active/d0748/d0748.md:137 | .trackers/z-nile/issues/active/d0748/check.sh:46 | z-nile/go/internal/dispatch/writejail.go:444 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/dispatch/writejail.go | d0748:P1, d0748:AC1, d0748:AC2 |
| z-nile/go/internal/dispatch/writejail_test.go | d0748:AC3 |
