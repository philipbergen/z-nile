# Trace: R0321

Commit: 32f294f90617728e68e96b1c1d4dac6afc9e395b

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0561:P1: Narrow f0207's and f0396's server specs, once promoted, so they hold on today's code and on f0550's shared game place | .trackers/portal/issues/active/c0561/c0561.md:21 (and Solution at .trackers/portal/issues/active/c0561/c0561.md:27-28; Design at .trackers/portal/issues/active/c0561/c0561.md:50-74) | .trackers/portal/issues/active/c0561/check.sh:14 (AC2 runs the narrowed f0207 server.spec, f0396 server.spec and duplicate f0396 acceptance/server.spec) | none |
| c0561:AC1: the narrowed portal server specs match the pinned whole-file digests and their owners' check.sh still run them | .trackers/portal/issues/active/c0561/c0561.md:124 | .trackers/portal/issues/active/c0561/check.sh:12 (AC1 runs acceptance/narrowed.spec.luau: its four cases) | none |
| c0561:AC2: the narrowed f0207 server.spec, f0396 server.spec and duplicate f0396 acceptance/server.spec pass on today's portal | .trackers/portal/issues/active/c0561/c0561.md:125 | .trackers/portal/issues/active/c0561/check.sh:14 (portal/tests/acceptance/f0207/server.spec.luau, f0396/server.spec.luau, f0396/acceptance/server.spec.luau) | none |
| c0561:AC3: f0207 and f0396 acceptance checks still pass | .trackers/portal/issues/active/c0561/c0561.md:126 | .trackers/portal/issues/active/c0561/check.sh:16 | none |
| c0561:AC4: none | .trackers/portal/issues/active/c0561/c0561.md:129 (vacuous: the "none" under Judged; not a criterion, the tool derives a claim from it) | .trackers/portal/issues/active/c0561/check.sh:16 (vacuous: the last check command; no line tests an empty Judged list, and this cell proves nothing) | none |
| c0561:AC5: none | .trackers/portal/issues/active/c0561/c0561.md:132 (vacuous: the "none" under Observed; not a criterion, the tool derives a claim from it) | .trackers/portal/issues/active/c0561/check.sh:16 (vacuous: the last check command; no line tests an empty Observed list, and this cell proves nothing) | none |

## Source files

| file | claims |
|---|---|

No source file changed: the stack changed three promoted specs of other items, which the trace checker counts as tests rather than sources (`zz-review/trace-cells-cite-their-own-proof`, R0126 note). `portal/tests/acceptance/f0207/server.spec.luau` serves `c0561:P1` and `c0561:AC2` (its `ServerScriptService.GetAttribute` stub also answers `GamesPlaceId` and `GamesHosted` with zero assertions changed); `portal/tests/acceptance/f0396/server.spec.luau` and `portal/tests/acceptance/f0396/acceptance/server.spec.luau` serve `c0561:P1` and `c0561:AC2` (`GamesPlaceId` and `GamesHosted` in `IDS`, in-memory `MemoryStoreService.GetHashMap` stand-in, and `destination(name)` helper via `@shared/Games` for the two Pickman/Snake teleport destination assertions). All three serve `c0561:AC1` (pinned whole by SHA-256 digest in `acceptance/narrowed.spec.luau`) and `c0561:AC3` (run by `f0207`'s and `f0396`'s `check.sh`). The ticket's own `acceptance/narrowed.spec.luau` reads the specs as text (so its watch names `portal/tests/lib/t.luau` and it is absent from `results.txt`), so `c0561:AC1`'s test cell cites `check.sh` line 12 that runs it (`zz-review/trace-cells-cite-their-own-proof`, R0119 note).
