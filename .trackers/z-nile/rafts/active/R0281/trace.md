# Trace: R0281

Commit: cfbec4520ccabb4508bb5e173f9f531c0994432b

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0583:P1: TestALoginThatCannotBeAskedForFailsFast (z-nile/go/cmd/zn/front_round6_test.go, from c0522) fails under load: 2 of 4 concurrent runs of go test ./cmd/zn failed it (46-59 s) on 2026-12-09, while a single run passes in 48 s. It made c0522/cmd-dispatch.spec.luau fail R0273's landing gate twice. Make it independent of machine load. | .trackers/z-nile/issues/active/d0583/d0583.md:31 | .trackers/z-nile/issues/active/d0583/check.sh:13 | z-nile/go/cmd/zn/front_round6_test.go:390 |
| d0583:AC1: `tests/tooling/login-within.spec.luau` | .trackers/z-nile/issues/active/d0583/d0583.md:33 | .trackers/z-nile/issues/active/d0583/check.sh:13 | z-nile/go/cmd/zn/front_round6_test.go:390 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/front_round6_test.go | d0583:P1, d0583:AC1 |
