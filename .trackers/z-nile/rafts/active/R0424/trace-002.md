# Trace: R0424

Commit: 2b581a66c51979a6c252c1e3d8594ee6b2e4c644

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0739:P1: Prevent one worker's stray main-checkout edit from false-tripping innocent concurrent dispatches and catch offenders that restore before exit | .trackers/z-nile/issues/active/d0739/d0739.md:40 | .trackers/z-nile/issues/active/d0739/check.sh:44, .trackers/z-nile/issues/active/d0739/check.sh:45 | z-nile/go/internal/dispatch/writejail.go:121, z-nile/go/internal/cmd/dispatch/gitguard.go:493, z-nile/go/internal/cmd/dispatch/step.go:852 |
| d0739:AC1: concurrent offending step does not falsely trip innocent jailed dispatch while external dirtiness is reported distinctly | .trackers/z-nile/issues/active/d0739/d0739.md:117 | .trackers/z-nile/issues/active/d0739/check.sh:44 | z-nile/go/internal/cmd/dispatch/gitguard.go:493, z-nile/go/internal/cmd/dispatch/step.go:852, z-nile/go/internal/cmd/wrap/wrap.go:188, z-nile/bin/git:107 |
| d0739:AC2: self-reverting offending step recording a forbidden-write violation still trips its own tripwire with clean status | .trackers/z-nile/issues/active/d0739/d0739.md:139 | .trackers/z-nile/issues/active/d0739/check.sh:45 | z-nile/go/internal/dispatch/writejail.go:246, z-nile/go/internal/cmd/hook/postedit.go:210, z-nile/go/internal/cmd/dispatch/gitguard.go:456, z-nile/go/internal/cmd/wrap/wrap.go:291 |
| d0739:AC3: macOS write jail allows own worktree commit and .cache while denying main checkout, sibling worktree, and protected .git files | .trackers/z-nile/issues/active/d0739/d0739.md:71 | .trackers/z-nile/issues/active/d0739/check.sh:46 | z-nile/go/internal/dispatch/writejail.go:121, z-nile/go/internal/modelstep/runner.go:434, z-nile/go/internal/cmd/dispatch/step.go:959 |
| d0739:AC4: touched Go packages pass gofmt, go vet, cmd/sigguard, and go test -count=1 including internal/modtest | .trackers/z-nile/issues/active/d0739/d0739.md:212 | .trackers/z-nile/issues/active/d0739/check.sh:47 | z-nile/go/internal/dispatch/writejail_test.go:10, z-nile/go/internal/modelstep/writejail_test.go:11, z-nile/go/internal/cmd/dispatch/guard_test.go:758, z-nile/go/internal/cmd/wrap/wrap_test.go:681, z-nile/go/internal/cmd/wrap/wrap_test.go:783, z-nile/go/internal/cmd/hook/hook_test.go:837, z-nile/tests/lib/cachepaths.luau:369 |
| d0739:AC5: none | .trackers/z-nile/issues/active/d0739/d0739.md:231 | .trackers/z-nile/issues/active/d0739/check.sh:47 | z-nile/go/internal/dispatch/writejail.go:121 |
| d0739:AC6: none | .trackers/z-nile/issues/active/d0739/d0739.md:234 | .trackers/z-nile/issues/active/d0739/check.sh:47 | z-nile/go/internal/dispatch/writejail.go:121 |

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
