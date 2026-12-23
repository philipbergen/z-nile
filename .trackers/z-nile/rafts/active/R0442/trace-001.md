# Trace: R0442

Commit: 142b6cc17a4bd43e701b677a495f7ad101f7c173

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0752:P1: Skip PullMain in zn land --prep under dispatch so z-design does not trigger wrap-git merge tripwire | .trackers/z-nile/issues/active/d0752/d0752.md:62 | .trackers/z-nile/issues/active/d0752/check.sh:39 | z-nile/go/internal/cmd/land/staged.go:248 |
| d0752:AC1: staged land under dispatch lands on origin/main, removes its stage, and skips PullMain without git merge or violations.jsonl | .trackers/z-nile/issues/active/d0752/d0752.md:62 | .trackers/z-nile/issues/active/d0752/check.sh:39 | z-nile/go/internal/cmd/land/staged.go:266 |
| d0752:AC2: non-dispatched staged land still fast-forwards the main checkout via PullMain | .trackers/z-nile/issues/active/d0752/d0752.md:72 | .trackers/z-nile/issues/active/d0752/check.sh:40 | z-nile/go/internal/cmd/land/staged.go:266 |
| d0752:AC3: touched Go package z-nile/go/internal/cmd/land passes gofmt, go vet, cmd/sigguard, and go test -count=1 including internal/modtest | .trackers/z-nile/issues/active/d0752/d0752.md:130 | .trackers/z-nile/issues/active/d0752/check.sh:41 | z-nile/go/internal/cmd/land/staged_test.go:24 |
| d0752:AC4: none | .trackers/z-nile/issues/active/d0752/d0752.md:146 | .trackers/z-nile/issues/active/d0752/check.sh:39 | z-nile/go/internal/cmd/land/staged.go:248 |
| d0752:AC5: none | .trackers/z-nile/issues/active/d0752/d0752.md:149 | .trackers/z-nile/issues/active/d0752/check.sh:39 | z-nile/go/internal/cmd/land/staged.go:248 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/land/staged.go | d0752:P1, d0752:AC1, d0752:AC2 |
| z-nile/go/internal/cmd/land/staged_test.go | d0752:AC1, d0752:AC2, d0752:AC3 |
