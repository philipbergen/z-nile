# Trace: R0463

Commit: 625673f2a038e0370eec88559e13b055b263106d

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0188:P1: Retire pickman's lobby place once the portal is the start place |  |  |  |
| c0188:AC1: lobby place files are deleted while game place and Best remain intact |  |  |  |
| c0188:AC2: Flow owns TravelPhase, REVIVES and revivesText with no Lobby dependency |  |  |  |
| c0188:AC3: architecture.md drops Lobby and Flow -> Lobby, and pickman meta checks pass |  |  |  |
| c0188:AC4: portal/experience.json drops builds.lobby and rollback.spec.luau is removed; portal manifest, layout and f0209 specs pass |  |  |  |
| c0188:AC5: z-nile graph fallback and inputs.tsv drop lobby.project.json while Go root guards remain, and c0185/c0557 specs pass |  |  |  |
| c0188:AC6: pickman helpers, place-watches, inputs.tsv, skills and SETUP.md drop dead lobby references |  |  |  |
| c0188:AC7: watch-check passes and affected game-place specs, doc pins and hash-pin specs pass |  |  |  |
| c0188:AC8: (none) |  |  |  |
| c0188:AC9: (none) |  |  |  |

## Source files

| file | claims |
|---|---|
| pickman/lobby.project.json |  |
| pickman/src/lobby/client/LobbyPad.luau |  |
| pickman/src/lobby/client/LobbyPicker.luau |  |
| pickman/src/lobby/client/LobbyView.luau |  |
| pickman/src/lobby/client/Main.client.luau |  |
| pickman/src/lobby/client/PayView.luau |  |
| pickman/src/lobby/server/Bests.luau |  |
| pickman/src/lobby/server/Boards.luau |  |
| pickman/src/lobby/server/Main.server.luau |  |
| pickman/src/lobby/server/Paid.luau |  |
| pickman/src/lobby/server/Starts.luau |  |
| pickman/src/shared/Logic/Flow/init.luau |  |
| pickman/src/shared/Logic/Lobby/init.luau |  |
| pickman/tests/acceptance/c0650/namespaced.luau |  |
| pickman/tests/inputs.tsv |  |
| pickman/tests/lib/fakeengine.luau |  |
| pickman/tests/runtime/lobby/structure.luau |  |
| portal/experience.json |  |
| z-nile/tests/inputs.tsv |  |
| z-nile/tests/lib/graph.luau |  |
