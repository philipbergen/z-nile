# Trace: R0297

Commit: 4da72a34dea38f830369ff5209655a94b3ff2477

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0559:P1: Promoted portal specs pin per-game place ids and per-game teleport routing that f0550 removes, so they would turn red once f0550 lands. |  |  |  |
| c0559:S1: Change only the assertions in the promoted portal specs (f0205 games and server, f0208 server, and f0207 and f0396 server once promoted) that pin a per-game place id or the per-game teleport or publish shape f0550 removes, so each passes on today's code and on f0550's design. |  |  |  |
| c0559:AC1: the three narrowed portal specs are exactly the pinned digests and their owners' check.sh still run them |  |  |  |
| c0559:AC2: the narrowed f0205 games.spec, f0205 server.spec and f0208 server.spec pass on today's portal |  |  |  |
| c0559:AC3: f0205 and f0208 acceptance checks still pass |  |  |  |
| c0559:AC4: none |  |  |  |
| c0559:AC5: none |  |  |  |

## Source files

| file | claims |
|---|---|
