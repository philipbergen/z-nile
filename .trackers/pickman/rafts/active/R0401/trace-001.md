# Trace: R0401

Commit: ec08215795d43513099c484603239337dc5471a1

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0737:P1: `f0187` ("Game over returns to portal") renames `LobbyPlaceId` → `PortalPlaceId`, `ToLobby` → `ToPortal`, `LobbyStatus` → `PortalStatus`, and `"lobby"` return/kick wording → `"portal"` (including `Continues.BACK_MESSAGE`), matching Snake (`f0215`), Invaders (`f0219`), and Asteroids (`f0223`). | .trackers/pickman/issues/active/c0737/c0737.md:51 | .trackers/pickman/issues/active/c0737/check.sh:126 | pickman/tests/runtime/structure.luau:26 |
| c0737:P2: At least 15 promoted acceptance specs in `pickman/tests/acceptance/` still pin the old `Lobby*` names and `"lobby"` wording (`f0065/{client,place,results,returns,run,sessions}`, `c0200/adapters`, `c0202/{arrival,status}`, `f0100/place`, `f0145/place`, `f0146/flow`, `f0568/{hosted,server}`). | .trackers/pickman/issues/active/c0737/c0737.md:54 | .trackers/pickman/issues/active/c0737/acceptance/narrowed.spec.luau:106 :: pins the twenty-one narrowed files once each and verifies every file matches its reviewed text | pickman/tests/runtime/structure.luau:26 |
| c0737:P3: This dual-path narrowing chore (matching the `c0649`/`f0568` pattern) widens those specs to accept either `Lobby*`/`Portal*` and old or new `"lobby"`/`"portal"` wording while preserving every behavioral assertion, keeping `main` green before and after `f0187` lands. | .trackers/pickman/issues/active/c0737/c0737.md:88 | .trackers/pickman/issues/active/c0737/check.sh:124 | pickman/tests/runtime/structure.luau:26 |
| c0737:S1: Widen the affected promoted `pickman/tests/acceptance/` specs to accept either the old `Lobby*` names/wording or the new `Portal*` names/wording, and update any chained digest pins accordingly. | .trackers/pickman/issues/active/c0737/c0737.md:51 | .trackers/pickman/issues/active/c0737/acceptance/narrowed.spec.luau:106 :: pins the twenty-one narrowed files once each and verifies every file matches its reviewed text | pickman/tests/runtime/structure.luau:26 |
| c0737:S2: Add `c0737` to `f0187`'s `depends_on:` and `Overrides:` lines once prepared. | .trackers/pickman/issues/active/c0737/c0737.md:98 | .trackers/pickman/issues/active/c0737/check.sh:122 | pickman/tests/runtime/structure.luau:6 |
| c0737:AC1: the 21 narrowed files are exactly the reviewed texts (masked SHA-256), with no assertion, case, or digest pin dropped (R3). | .trackers/pickman/issues/active/c0737/c0737.md:90 | .trackers/pickman/issues/active/c0737/acceptance/narrowed.spec.luau:106 :: pins the twenty-one narrowed files once each and verifies every file matches its reviewed text | pickman/tests/runtime/structure.luau:26 |
| c0737:AC2: all 21 specs (including `c0064/runtime` and all 5 chained digest pins) pass on today's `Lobby*` layout (R1, R2). | .trackers/pickman/issues/active/c0737/c0737.md:88 | .trackers/pickman/issues/active/c0737/check.sh:124 | pickman/tests/runtime/structure.luau:26 |
| c0737:AC3: all 21 specs pass on `f0187`'s `Portal*` rename layout (applied in a throwaway clone while `LobbyPlaceId` remains) (R1, R2). | .trackers/pickman/issues/active/c0737/c0737.md:88 | .trackers/pickman/issues/active/c0737/check.sh:126 | pickman/tests/runtime/structure.luau:26 |
| c0737:AC4: None. | .trackers/pickman/issues/active/c0737/c0737.md:198 | .trackers/pickman/issues/active/c0737/check.sh:122 | pickman/tests/runtime/structure.luau:6 |
| c0737:AC5: None. | .trackers/pickman/issues/active/c0737/c0737.md:201 | .trackers/pickman/issues/active/c0737/check.sh:122 | pickman/tests/runtime/structure.luau:6 |

## Source files

| file | claims |
|---|---|
| pickman/tests/runtime/structure.luau | c0737:P1, c0737:P2, c0737:P3, c0737:S1, c0737:S2, c0737:AC1, c0737:AC2, c0737:AC3, c0737:AC4, c0737:AC5 |
