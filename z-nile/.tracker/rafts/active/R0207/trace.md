# Trace: R0207

Commit: d948e584e8aa341011b6c0c6c2b2b4db30301545

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0472:P1: When a multi-ticket raft is stopped after a final review raises one ticket's risk, unraised sibling tickets that do not depend on the raised ticket return to prepared status without reusing their built layer commits, forcing those passing layers to be rebuilt from scratch in a new raft. | z-nile/.tracker/issues/active/f0472/f0472.md:33 | z-nile/tests/tooling/salvage.spec.luau:130 :: refuses unknown CLI options and supports multi-raise stops and --on stacked target rafts | z-nile/engine/salvagecmd.luau:349-550 |
| f0472:S1: Provide a `./zn salvage` command that cherry-picks the built layer commits of unraised sibling tickets that do not depend on the raised ticket into a new raft branch, reusing their passing implementations instead of rebuilding them from scratch. | z-nile/.tracker/issues/active/f0472/f0472.md:33-52 | z-nile/tests/tooling/salvage.spec.luau:130 :: refuses unknown CLI options and supports multi-raise stops and --on stacked target rafts | z-nile/engine/main.luau:7403-7459, z-nile/engine/salvagecmd.luau:349-550, z-nile/engine/salvageplan.luau:45-355 |
| f0472:AC1: pure salvageplan parses raise-stop commits, excludes raised and direct/transitive dependents, orders layers, filters old-raft/sequestered paths, and detects empty-start layers | z-nile/.tracker/issues/active/f0472/f0472.md:61-90 | z-nile/.tracker/issues/active/f0472/acceptance/plan.spec.luau:83 :: parseStopCommit identifies raised and unraised members and refuses plain or non-stop commits | z-nile/engine/salvageplan.luau:45-355 |
| f0472:AC2: ./zn salvage end to end cherry-picks eligible unraised layers into finished layers of a new raft, drops old-raft and post-finish files, opens draft PRs, passes stack and audit, and is idempotent | z-nile/.tracker/issues/active/f0472/f0472.md:76-93 | z-nile/tests/tooling/salvage.spec.luau:130 :: refuses unknown CLI options and supports multi-raise stops and --on stacked target rafts | z-nile/engine/salvagecmd.luau:349-550 |
| f0472:AC3: ./zn salvage excludes direct and transitive dependents of raised tickets, supports partial salvage and resume, accepts empty started layers, and refuses layers with worker commits | z-nile/.tracker/issues/active/f0472/f0472.md:66-75 | z-nile/.tracker/issues/active/f0472/acceptance/rules.spec.luau:234 :: AC3a: refuses direct and transitive dependents of a raised ticket even after raised ticket lands | z-nile/engine/salvageplan.luau:108-301, z-nile/engine/salvagecmd.luau:205-264 |
| f0472:AC4: ./zn salvage refuses main checkout, plain-stopped, active-source, backlog-target and self-salvage, and rolls back a conflicting or red-check layer cleanly while keeping earlier passing layers | z-nile/.tracker/issues/active/f0472/f0472.md:61-64, z-nile/.tracker/issues/active/f0472/f0472.md:91-93 | z-nile/.tracker/issues/active/f0472/acceptance/guards.spec.luau:281 | z-nile/engine/main.luau:7418, z-nile/engine/salvagecmd.luau:350-493 |
| f0472:AC5: main.luau USAGE/READ_ONLY/main-checkout guard and zz-rules, z-stop, zz-execute skills document ./zn salvage | z-nile/.tracker/issues/active/f0472/f0472.md:95-98 | z-nile/.tracker/issues/active/f0472/acceptance/docs.spec.luau:19 | z-nile/engine/main.luau:110, z-nile/engine/main.luau:7403-7418 |
| f0472:AC6: none | z-nile/.tracker/issues/active/f0472/f0472.md:56, z-nile/.tracker/issues/active/f0472/f0472.md:194-195 | z-nile/.tracker/issues/active/f0472/acceptance/plan.spec.luau:143 | z-nile/engine/salvageplan.luau:45-355 |
| f0472:AC7: none | z-nile/.tracker/issues/active/f0472/f0472.md:56, z-nile/.tracker/issues/active/f0472/f0472.md:197-198 | z-nile/tests/tooling/salvage.spec.luau:130 | z-nile/engine/salvagecmd.luau:349-550 |

## Source files

| file | claims |
|---|---|
| z-nile/engine/main.luau | f0472:S1, f0472:AC4, f0472:AC5 |
| z-nile/engine/salvagecmd.luau | f0472:P1, f0472:S1, f0472:AC2, f0472:AC3, f0472:AC4 |
| z-nile/engine/salvageplan.luau | f0472:S1, f0472:AC1, f0472:AC3 |
