# Trace: R0411

Commit: 5e56144abf53f48ac4f468268e6722a0aad12713

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0328:P1: ./zn spend hands process.cwd to sessionread.span unstripped. Lune's process.cwd ends in '/', so the Claude project folder span looks under (~/.claude/projects/<the cwd with each / as ->) ends in '-' and no session is found; sessionread.running strips the slash, span and its caller do not. So a spend row never carries a Claude session's measured model, tokens or AI time: every row c0250's prep recorded with ./zn spend on 2026-11-14 (design-review-001, design-refute-001, prep) has none and says 'unmeasured tokens,ai'. Found by c0306's prep (2026-11-14); the probe was not run against main. What should happen: the cwd is stripped of its trailing / once, where span builds the folder name, and a spec seeds a session under the real folder name only and pins that spend measures it. Not in scope: re-measuring rows already recorded, and c0306's rule that a typed --model wins over the measured model. | .trackers/z-nile/issues/active/d0328/d0328.md:41 | .trackers/z-nile/issues/active/d0328/check.sh:51 | z-nile/go/internal/cmd/guardutil/sessionread.go:686 |
| d0328:AC1: `./zn spend` run from a `.worktree/prep_d0328` directory measures `model`, `tokens`, and `ai` from the real Claude project folder (`--worktree-`, `_` preserved, no trailing `-`) | .trackers/z-nile/issues/active/d0328/d0328.md:41 | .trackers/z-nile/issues/active/d0328/check.sh:51 | z-nile/go/internal/cmd/guardutil/sessionread.go:773 |
| d0328:AC2: `guardutil.SessionSpan` and `guardutil.SessionRunning` strip trailing `/` and map only `/` and `.` to `-` without matching trailing `-`, unmapped `.`, or mapped `_` decoys | .trackers/z-nile/issues/active/d0328/d0328.md:41 | .trackers/z-nile/issues/active/d0328/check.sh:52 | z-nile/go/internal/cmd/guardutil/sessionread.go:686 |
| d0328:AC3: hygiene: `gofmt`, `go vet`, `sigguard`, zero Luau in `acceptance/`, and `guardutil`/`spendutil`/`spend` tests pass | .trackers/z-nile/issues/active/d0328/d0328.md:323 | .trackers/z-nile/issues/active/d0328/check.sh:53 | z-nile/go/internal/cmd/guardutil/guardutil_test.go:489 |
| d0328:AC4: none | .trackers/z-nile/issues/active/d0328/d0328.md:338 | .trackers/z-nile/issues/active/d0328/check.sh:51 | z-nile/go/internal/cmd/guardutil/sessionread.go:686 |
| d0328:AC5: none | .trackers/z-nile/issues/active/d0328/d0328.md:341 | .trackers/z-nile/issues/active/d0328/check.sh:51 | z-nile/go/internal/cmd/guardutil/sessionread.go:686 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/guardutil/guardutil_test.go | d0328:AC2, d0328:AC3 |
| z-nile/go/internal/cmd/guardutil/sessionread.go | d0328:P1, d0328:AC1, d0328:AC2 |
