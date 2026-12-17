# Trace: R0297

Commit: 4da72a34dea38f830369ff5209655a94b3ff2477

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0559:P1: Promoted portal specs pin per-game place ids and per-game teleport routing that f0550 removes, so they would turn red once f0550 lands. | .trackers/portal/issues/active/c0559/c0559.md:21 | .trackers/portal/issues/active/c0559/check.sh:14 (AC2 runs the narrowed f0208 server.spec, whose destination helper is at portal/tests/acceptance/f0208/server.spec.luau line 39) | none |
| c0559:S1: Change only the assertions in the promoted portal specs (f0205 games and server, f0208 server, and f0207 and f0396 server once promoted) that pin a per-game place id or the per-game teleport or publish shape f0550 removes, so each passes on today's code and on f0550's design. | .trackers/portal/issues/active/c0559/c0559.md:28 (f0205 games and server, f0208 server); f0207 and f0396 moved to c0561 at .trackers/portal/issues/active/c0559/c0559.md:25 (confirmed by Scope decision at line 22) | .trackers/portal/issues/active/c0559/check.sh:14 (AC2 runs the three narrowed specs) | none |
| c0559:AC1: the three narrowed portal specs are exactly the pinned digests and their owners' check.sh still run them | .trackers/portal/issues/active/c0559/c0559.md:79 | .trackers/portal/issues/active/c0559/check.sh:12 (AC1 runs acceptance/narrowed.spec.luau: its four cases) | none |
| c0559:AC2: the narrowed f0205 games.spec, f0205 server.spec and f0208 server.spec pass on today's portal | .trackers/portal/issues/active/c0559/c0559.md:80 | .trackers/portal/issues/active/c0559/check.sh:14 (portal/tests/acceptance/f0205/games.spec.luau, f0205/server.spec.luau, f0208/server.spec.luau) | none |
| c0559:AC3: f0205 and f0208 acceptance checks still pass | .trackers/portal/issues/active/c0559/c0559.md:81 | .trackers/portal/issues/active/c0559/check.sh:16 | none |
| c0559:AC4: none | .trackers/portal/issues/active/c0559/c0559.md:84 (the "none" under Judged; not a criterion, the tool derives a claim from it: c0301) | .trackers/portal/issues/active/c0559/check.sh:16 (the last check command; no line tests a "none", and this cell proves nothing: c0301) | none |
| c0559:AC5: none | .trackers/portal/issues/active/c0559/c0559.md:87 (the "none" under Observed; not a criterion, the tool derives a claim from it: c0301) | .trackers/portal/issues/active/c0559/check.sh:16 (the last check command; no line tests a "none", and this cell proves nothing: c0301) | none |

## Source files

| file | claims |
|---|---|

No source file changed: the stack changed three promoted specs of other items, which the trace checker counts as tests, not sources (zz-review/trace-cells-cite-their-own-proof, R0126 note). portal/tests/acceptance/f0205/games.spec.luau serves c0559:S1 and c0559:AC2 (its place cases checked only where an entry names a place); portal/tests/acceptance/f0205/server.spec.luau serves c0559:S1 and c0559:AC2 (its stub answers GamesPlaceId and GamesHosted); portal/tests/acceptance/f0208/server.spec.luau serves c0559:P1, c0559:S1 and c0559:AC2 (the destination helper and the eight destination assertions that use it). All three serve c0559:AC1 (pinned by digest) and c0559:AC3 (run by their owners' check.sh). The ticket's own narrowed.spec.luau is missing from its results.txt (it reads the specs as text, so its watch names no source it requires), so AC1's cell cites the check line that runs it (R0119 note).
