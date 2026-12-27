# Trace: R0463

Commit: 625673f2a038e0370eec88559e13b055b263106d

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0188:P1: Retire pickman's lobby place once the portal is the start place | .trackers/pickman/issues/active/c0188/c0188.md:35-42 | .trackers/pickman/issues/active/c0188/acceptance/files.spec.luau:7 (removes lobby place files and keeps game place and Best) | pickman/src/shared/Logic/Flow/init.luau:8-9, portal/experience.json:6-13, z-nile/tests/lib/graph.luau:720 |
| c0188:AC1: lobby place files are deleted while game place and Best remain intact | .trackers/pickman/issues/active/c0188/c0188.md:94-100 | .trackers/pickman/issues/active/c0188/acceptance/files.spec.luau:7 (removes lobby place files and keeps game place and Best) | pickman/src/shared/Logic/Flow/init.luau:4-5 (lobby files deleted; Flow decoupled from removed Logic/Lobby) |
| c0188:AC2: Flow owns TravelPhase, REVIVES and revivesText with no Lobby dependency | .trackers/pickman/issues/active/c0188/c0188.md:69-92 | .trackers/pickman/issues/active/c0188/acceptance/flow.spec.luau:21 (exports REVIVES and revivesText with unchanged rules and no Lobby import) | pickman/src/shared/Logic/Flow/init.luau:8-9, pickman/src/shared/Logic/Flow/init.luau:37, pickman/src/shared/Logic/Flow/init.luau:152-169 |
| c0188:AC3: architecture.md drops Lobby and Flow -> Lobby, and pickman meta checks pass | .trackers/pickman/issues/active/c0188/c0188.md:102-104 | .trackers/pickman/issues/active/c0188/acceptance/arch.spec.luau:7 (drops the Lobby feature row and Flow -> Lobby dependency edge), .trackers/pickman/issues/active/c0188/check.sh:12 | pickman/src/shared/Logic/Flow/init.luau:4-5 |
| c0188:AC4: portal/experience.json drops builds.lobby and rollback.spec.luau is removed; portal manifest, layout and f0209 specs pass | .trackers/pickman/issues/active/c0188/c0188.md:116-119 | .trackers/pickman/issues/active/c0188/check.sh:13 | portal/experience.json:6-13 |
| c0188:AC5: z-nile graph fallback and inputs.tsv drop lobby.project.json while Go root guards remain, and c0185/c0557 specs pass | .trackers/pickman/issues/active/c0188/c0188.md:120-123 | .trackers/pickman/issues/active/c0188/check.sh:21 | z-nile/tests/lib/graph.luau:507, z-nile/tests/lib/graph.luau:720, z-nile/tests/inputs.tsv:175 |
| c0188:AC6: pickman helpers, place-watches, inputs.tsv, skills and SETUP.md drop dead lobby references | .trackers/pickman/issues/active/c0188/c0188.md:102-114 | .trackers/pickman/issues/active/c0188/acceptance/hygiene.spec.luau:8 (drops dead lobby references from helpers, meta, inputs and skills), .trackers/pickman/issues/active/c0188/check.sh:28 | pickman/tests/lib/fakeengine.luau:37-82, pickman/tests/inputs.tsv:20-98 |
| c0188:AC7: watch-check passes and affected game-place specs, doc pins and hash-pin specs pass | .trackers/pickman/issues/active/c0188/c0188.md:125-150 | .trackers/pickman/issues/active/c0188/check.sh:36 | pickman/tests/acceptance/c0650/namespaced.luau:25-39, pickman/tests/lib/fakeengine.luau:37-82 |
| c0188:AC8: (none) | .trackers/pickman/issues/active/c0188/c0188.md:353 (vacuous: no Judged criteria; tool derives a row from "(none)") | .trackers/pickman/issues/active/c0188/check.sh:36 (vacuous: no Judged criteria) | pickman/src/shared/Logic/Flow/init.luau:1 (vacuous: no Judged criteria) |
| c0188:AC9: (none) | .trackers/pickman/issues/active/c0188/c0188.md:356 (vacuous: no Observed criteria; tool derives a row from "(none)") | .trackers/pickman/issues/active/c0188/check.sh:36 (vacuous: no Observed criteria) | pickman/src/shared/Logic/Flow/init.luau:1 (vacuous: no Observed criteria) |

## Source files

| file | claims |
|---|---|
| pickman/lobby.project.json | c0188:P1, c0188:AC1 |
| pickman/src/lobby/client/LobbyPad.luau | c0188:P1, c0188:AC1 |
| pickman/src/lobby/client/LobbyPicker.luau | c0188:P1, c0188:AC1 |
| pickman/src/lobby/client/LobbyView.luau | c0188:P1, c0188:AC1 |
| pickman/src/lobby/client/Main.client.luau | c0188:P1, c0188:AC1 |
| pickman/src/lobby/client/PayView.luau | c0188:P1, c0188:AC1 |
| pickman/src/lobby/server/Bests.luau | c0188:P1, c0188:AC1 |
| pickman/src/lobby/server/Boards.luau | c0188:P1, c0188:AC1 |
| pickman/src/lobby/server/Main.server.luau | c0188:P1, c0188:AC1 |
| pickman/src/lobby/server/Paid.luau | c0188:P1, c0188:AC1 |
| pickman/src/lobby/server/Starts.luau | c0188:P1, c0188:AC1 |
| pickman/src/shared/Logic/Flow/init.luau | c0188:P1, c0188:AC1, c0188:AC2, c0188:AC3 |
| pickman/src/shared/Logic/Lobby/init.luau | c0188:P1, c0188:AC1, c0188:AC2, c0188:AC3 |
| pickman/tests/acceptance/c0650/namespaced.luau | c0188:P1, c0188:AC7 |
| pickman/tests/inputs.tsv | c0188:P1, c0188:AC6 |
| pickman/tests/lib/fakeengine.luau | c0188:P1, c0188:AC6, c0188:AC7 |
| pickman/tests/runtime/lobby/structure.luau | c0188:P1, c0188:AC1 |
| portal/experience.json | c0188:P1, c0188:AC4 |
| z-nile/tests/inputs.tsv | c0188:P1, c0188:AC5 |
| z-nile/tests/lib/graph.luau | c0188:P1, c0188:AC5 |
