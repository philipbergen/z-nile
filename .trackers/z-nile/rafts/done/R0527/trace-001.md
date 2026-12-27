# Trace: R0527

Commit: 77c43e0c2af0c316b80140bd92fee29f8019fefd

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0792:P1: Two newly landed promoted Go acceptance tests (`z-nile/tests/acceptance/c0189/hooks_test.go:562,576,580,594` and `z-nile/tests/acceptance/f0725/artifact_test.go:315`) assert worktree-relative `./zn` substrings in live skill docs and `AGENTS.md` that `c0485` (`R0501`) sweeps to bare PATH `zn`, blocking `R0501`. | `.trackers/z-nile/issues/active/c0792/c0792.md:40` | `.trackers/z-nile/issues/active/c0792/check.sh:14` | `z-nile/tests/acceptance/c0189/hooks_test.go:556`, `z-nile/tests/acceptance/f0725/artifact_test.go:315` |
| c0792:S1: Narrow only those exact `./zn` substring assertions in `z-nile/tests/acceptance/c0189/hooks_test.go` (lines 562, 576, 580, 594) and `z-nile/tests/acceptance/f0725/artifact_test.go` (line 315) so each accepts either `./zn <cmd>` or bare `zn <cmd>`, preserving every behavioral and wording check so both suites pass on `main` today and after `c0485` lands. | `.trackers/z-nile/issues/active/c0792/c0792.md:41` | `.trackers/z-nile/issues/active/c0792/check.sh:14` | `z-nile/tests/acceptance/c0189/hooks_test.go:556`, `z-nile/tests/acceptance/f0725/artifact_test.go:315` |
| c0792:AC1: Both `z-nile/tests/acceptance/c0189` and `z-nile/tests/acceptance/f0725` pass with assertions at `hooks_test.go:562,576,580,594` and `artifact_test.go:315` accepting either `./zn <cmd>` or bare `zn <cmd>`. | `.trackers/z-nile/issues/active/c0792/c0792.md:41` | `.trackers/z-nile/issues/active/c0792/check.sh:14` (`TestAC4_WiringAndDocs`, `TestF0725AC7DocsNameDreamLog`) | `z-nile/tests/acceptance/c0189/hooks_test.go:556`, `z-nile/tests/acceptance/f0725/artifact_test.go:315` |
| c0792:AC2: none | `.trackers/z-nile/issues/active/c0792/c0792.md:71` | `.trackers/z-nile/issues/active/c0792/check.sh:14` | `z-nile/tests/acceptance/c0189/hooks_test.go:556` |
| c0792:AC3: none | `.trackers/z-nile/issues/active/c0792/c0792.md:74` | `.trackers/z-nile/issues/active/c0792/check.sh:14` | `z-nile/tests/acceptance/f0725/artifact_test.go:315` |

## Source files

| file | claims |
|---|---|
| z-nile/tests/acceptance/c0189/hooks_test.go | c0792:P1, c0792:S1, c0792:AC1 |
| z-nile/tests/acceptance/f0725/artifact_test.go | c0792:P1, c0792:S1, c0792:AC1 |
