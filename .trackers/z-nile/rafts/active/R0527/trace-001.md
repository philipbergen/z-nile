# Trace: R0527

Commit: 77c43e0c2af0c316b80140bd92fee29f8019fefd

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0792:P1: Two newly landed promoted Go acceptance tests (`z-nile/tests/acceptance/c0189/hooks_test.go:562,576,580,594` and `z-nile/tests/acceptance/f0725/artifact_test.go:315`) assert worktree-relative `./zn` substrings in live skill docs and `AGENTS.md` that `c0485` (`R0501`) sweeps to bare PATH `zn`, blocking `R0501`. |  |  |  |
| c0792:S1: Narrow only those exact `./zn` substring assertions in `z-nile/tests/acceptance/c0189/hooks_test.go` (lines 562, 576, 580, 594) and `z-nile/tests/acceptance/f0725/artifact_test.go` (line 315) so each accepts either `./zn <cmd>` or bare `zn <cmd>`, preserving every behavioral and wording check so both suites pass on `main` today and after `c0485` lands. |  |  |  |
| c0792:AC1: Both `z-nile/tests/acceptance/c0189` and `z-nile/tests/acceptance/f0725` pass with assertions at `hooks_test.go:562,576,580,594` and `artifact_test.go:315` accepting either `./zn <cmd>` or bare `zn <cmd>`. |  |  |  |
| c0792:AC2: none |  |  |  |
| c0792:AC3: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/tests/acceptance/c0189/hooks_test.go |  |
| z-nile/tests/acceptance/f0725/artifact_test.go |  |
