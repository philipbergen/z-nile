# Trace: R0441

Commit: e20103541a5df7b4eddc0c063ba52565bdd40b25

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0187:P1: Game over returns to the portal start place instead of the lobby | .trackers/pickman/issues/active/f0187/f0187.md:43 | .trackers/pickman/issues/active/f0187/acceptance/adapters.spec.luau:28 (wires Returns, FlowView and Continues to Portal* and teleports to PortalPlaceId) | pickman/src/server/Returns.luau:22, pickman/src/client/FlowView.luau:52, pickman/src/shared/Logic/Flow/init.luau:38 |
| f0187:AC1: `Flow.PROMPT` names the portal in place of the lobby and preserves overlay `tap`/`cursor` rules. | .trackers/pickman/issues/active/f0187/f0187.md:55 | .trackers/pickman/issues/active/f0187/acceptance/flow.spec.luau:18 (names the portal in Flow.PROMPT and keeps overlay tap and cursor rules) | pickman/src/shared/Logic/Flow/init.luau:38 |
| f0187:AC2: `pickman/default.project.json` and `portal/games.project.json` define `ToPortal`/`PortalStatus` remotes and `PortalPlaceId = 0` without `Lobby*` or `PlayAgain`. | .trackers/pickman/issues/active/f0187/f0187.md:46 | .trackers/pickman/issues/active/f0187/acceptance/places.spec.luau:42 (defines ToPortal, PortalStatus and PortalPlaceId = 0 in standalone and shared places) | pickman/default.project.json:16, portal/games.project.json:17 |
| f0187:AC3: `Returns`, `FlowView`, and `Continues` use `PortalPlaceId`, `ToPortal`, `PortalStatus`, and portal wording, and `Returns` teleports only to `PortalPlaceId`. | .trackers/pickman/issues/active/f0187/f0187.md:61 | .trackers/pickman/issues/active/f0187/acceptance/adapters.spec.luau:28 (wires Returns, FlowView and Continues to Portal* and teleports to PortalPlaceId) | pickman/src/server/Returns.luau:22, pickman/src/client/FlowView.luau:52, pickman/src/server/Continues.luau:32 |
| f0187:AC4: Pickman and portal return, hosting, and meta checks pass (`c0737`-narrowed `f0065`/`c0202`/`f0568` specs, `f0550/place`, and `architecture`/`home` meta). | .trackers/pickman/issues/active/f0187/f0187.md:113 | .trackers/pickman/issues/active/f0187/check.sh:16 | pickman/default.project.json:16, portal/games.project.json:17, pickman/src/shared/Logic/Flow/init.luau:38, pickman/src/server/Returns.luau:22, pickman/src/client/FlowView.luau:52, pickman/src/server/Continues.luau:32 |
| f0187:AC5: None. | .trackers/pickman/issues/active/f0187/f0187.md:136 | .trackers/pickman/issues/active/f0187/check.sh:16 | pickman/src/shared/Logic/Flow/init.luau:38 |
| f0187:AC6: OC1: After `f0209` publishes the portal as the Beta start place, finish a run in Pickman on Beta: confirm GAME OVER shows `TAP TO RETURN TO THE PORTAL`, and tapping/clicking/pressing Enter returns to the portal start place. | .trackers/pickman/issues/active/f0187/f0187.md:140 | .trackers/pickman/issues/active/f0187/acceptance/adapters.spec.luau:28 (wires Returns, FlowView and Continues to Portal* and teleports to PortalPlaceId) | pickman/src/shared/Logic/Flow/init.luau:38, pickman/src/client/FlowView.luau:52, pickman/src/server/Returns.luau:22 |

## Source files

| file | claims |
|---|---|
| pickman/default.project.json | f0187:P1, f0187:AC2, f0187:AC4 |
| pickman/src/client/FlowView.luau | f0187:P1, f0187:AC3, f0187:AC4, f0187:AC6 |
| pickman/src/server/Continues.luau | f0187:AC3, f0187:AC4 |
| pickman/src/server/Returns.luau | f0187:P1, f0187:AC3, f0187:AC4, f0187:AC6 |
| pickman/src/shared/Logic/Flow/init.luau | f0187:P1, f0187:AC1, f0187:AC4, f0187:AC6 |
| portal/games.project.json | f0187:P1, f0187:AC2, f0187:AC4 |
