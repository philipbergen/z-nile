# Trace: R0207

Commit: ae18d78e5e0840a39afcae1f6ce12058d5dc47c3

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0472:P1: When a multi-ticket raft is stopped after a final review raises one ticket's risk, unraised sibling tickets that do not depend on the raised ticket return to prepared status without reusing their built layer commits, forcing those passing layers to be rebuilt from scratch in a new raft. |  |  |  |
| f0472:S1: Provide a `./zn salvage` command that cherry-picks the built layer commits of unraised sibling tickets that do not depend on the raised ticket into a new raft branch, reusing their passing implementations instead of rebuilding them from scratch. |  |  |  |
| f0472:AC1: pure salvageplan parses raise-stop commits, excludes raised and direct/transitive dependents, orders layers, filters old-raft/sequestered paths, and detects empty-start layers |  |  |  |
| f0472:AC2: ./zn salvage end to end cherry-picks eligible unraised layers into finished layers of a new raft, drops old-raft and post-finish files, opens draft PRs, passes stack and audit, and is idempotent |  |  |  |
| f0472:AC3: ./zn salvage excludes direct and transitive dependents of raised tickets, supports partial salvage and resume, accepts empty started layers, and refuses layers with worker commits |  |  |  |
| f0472:AC4: ./zn salvage refuses main checkout, plain-stopped, active-source, backlog-target and self-salvage, and rolls back a conflicting or red-check layer cleanly while keeping earlier passing layers |  |  |  |
| f0472:AC5: main.luau USAGE/READ_ONLY/main-checkout guard and zz-rules, z-stop, zz-execute skills document ./zn salvage |  |  |  |
| f0472:AC6: none |  |  |  |
| f0472:AC7: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/engine/main.luau |  |
| z-nile/engine/salvagecmd.luau |  |
| z-nile/engine/salvageplan.luau |  |
