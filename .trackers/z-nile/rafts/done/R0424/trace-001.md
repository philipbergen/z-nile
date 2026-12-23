# Trace: R0424

Commit: c3bec67887053ab0a89f2c157a68d6992d483fce

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0739:P1: Prevent one worker's stray main-checkout edit from false-tripping innocent concurrent dispatches and catch offenders that restore before exit | .trackers/z-nile/issues/active/d0739/d0739.md:38 | .trackers/z-nile/issues/active/d0739/check.sh:44, .trackers/z-nile/issues/active/d0739/check.sh:45 | z-nile/go/internal/dispatch/writejail.go:116, z-nile/go/internal/cmd/dispatch/gitguard.go:478, z-nile/go/internal/cmd/dispatch/step.go:851 |
| d0739:AC1: concurrent offending step does not falsely trip innocent jailed dispatch while external dirtiness is reported distinctly | .trackers/z-nile/issues/active/d0739/d0739.md:122 | .trackers/z-nile/issues/active/d0739/check.sh:44 | z-nile/go/internal/cmd/dispatch/gitguard.go:478, z-nile/go/internal/cmd/dispatch/step.go:851, z-nile/go/internal/cmd/wrap/wrap.go:187 |
| d0739:AC2: self-reverting offending step recording a forbidden-write violation still trips its own tripwire with clean status | .trackers/z-nile/issues/active/d0739/d0739.md:139 | .trackers/z-nile/issues/active/d0739/check.sh:45 | z-nile/go/internal/dispatch/writejail.go:230, z-nile/go/internal/cmd/hook/postedit.go:220, z-nile/go/internal/cmd/dispatch/gitguard.go:445 |
| d0739:AC3: macOS write jail allows own worktree commit and .cache while denying main checkout, sibling worktree, and protected .git files | .trackers/z-nile/issues/active/d0739/d0739.md:71 | .trackers/z-nile/issues/active/d0739/check.sh:46 | z-nile/go/internal/dispatch/writejail.go:116, z-nile/go/internal/modelstep/runner.go:431, z-nile/go/internal/cmd/dispatch/step.go:961 |
| d0739:AC4: touched Go packages pass gofmt, go vet, cmd/sigguard, and go test -count=1 including internal/modtest | .trackers/z-nile/issues/active/d0739/d0739.md:212 | .trackers/z-nile/issues/active/d0739/check.sh:47 | z-nile/go/internal/dispatch/writejail_test.go:10, z-nile/go/internal/modelstep/writejail_test.go:11, z-nile/go/internal/cmd/dispatch/guard_test.go:758, z-nile/go/internal/cmd/wrap/wrap_test.go:681, z-nile/go/internal/cmd/hook/hook_test.go:837, z-nile/tests/lib/cachepaths.luau:369 |
| d0739:AC5: none | .trackers/z-nile/issues/active/d0739/d0739.md:231 | .trackers/z-nile/issues/active/d0739/check.sh:47 | z-nile/go/internal/dispatch/writejail.go:116 |
| d0739:AC6: none | .trackers/z-nile/issues/active/d0739/d0739.md:234 | .trackers/z-nile/issues/active/d0739/check.sh:47 | z-nile/go/internal/dispatch/writejail.go:116 |

## Source files

| file | claims |
|---|---|
| z-nile/bin/git | d0739:AC1, d0739:AC2 |
| z-nile/go/internal/cmd/dispatch/gitguard.go | d0739:P1, d0739:AC1, d0739:AC2 |
| z-nile/go/internal/cmd/dispatch/guard_test.go | d0739:AC4 |
| z-nile/go/internal/cmd/dispatch/step.go | d0739:P1, d0739:AC1, d0739:AC3 |
| z-nile/go/internal/cmd/hook/hook_test.go | d0739:AC4 |
| z-nile/go/internal/cmd/hook/postedit.go | d0739:AC2, d0739:AC3 |
| z-nile/go/internal/cmd/wrap/wrap.go | d0739:AC1, d0739:AC2 |
| z-nile/go/internal/cmd/wrap/wrap_test.go | d0739:AC4 |
| z-nile/go/internal/dispatch/writejail.go | d0739:P1, d0739:AC1, d0739:AC2, d0739:AC3 |
| z-nile/go/internal/dispatch/writejail_test.go | d0739:AC4 |
| z-nile/go/internal/modelstep/runner.go | d0739:AC3 |
| z-nile/go/internal/modelstep/writejail_test.go | d0739:AC4 |
| z-nile/tests/lib/cachepaths.luau | d0739:AC4 |
