# Trace: R0434

Commit: 631dd9d6dee3b87e520dfcb1503e5d2c7280e93d

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0392:P1: f0209 makes the start place (`ROBLOX_BETA_PLACE_ID`) publish the portal instead of pickman's lobby, which turns red exactly these pins in `portal/tests/acceptance/c0210/lobby.spec.luau`: in both deploy cases the lobby's structure at the start place (`ServerScriptService.Lobby` present, no `Server`), its `GamePlaceId`, the absence of `LobbyPlaceId` on it, the `lobby_version` output line and the lobby project file, and in the runtime case that `runtime-test --place Portal` runs `pickman/tests/runtime/lobby`'s scripts. | .trackers/portal/issues/active/c0392/c0392.md:18-20 (Problem and Scope decision (user, 2026-11-16): "a", removing `lobby-start.spec.luau` and c0210 AC11) | .trackers/portal/issues/active/c0392/check.sh:12-13 (AC1 via `narrow.py`); .trackers/portal/issues/active/c0392/check.sh:14-15 (AC2 runs `done/c0210/check.sh`) | none |
| c0392:S1: Remove from `portal/tests/acceptance/c0210/lobby.spec.luau` only the pins the Problem lists, so the file passes on main both before and after f0209. | not met: "The file and c0210's AC11 line are removed as designed, with the pre-ready tracker PR, and the window's residue is as the Guess states it." | .trackers/portal/issues/active/c0392/check.sh:12-13 (AC1 via `narrow.py`); .trackers/portal/issues/active/c0392/check.sh:14-15 (AC2) | none |
| c0392:S2: Every other assertion in the file stays as it is, including the Pickman game case's checks (the game's `Server` child, no `GamePlaceId` on the game, the `version=1333` output line, `LobbyPlaceId` and `PortalPlaceId` equal to the start place's id, the publish order, the key never printed, the game's project file unchanged), the `*PlaceId` attributes on the start place and the runtime case's `--place Pickman` half. | not met: "The captured outcome that the start place keeps its ids and publish order (and that c0210's `check.sh` is unchanged) is not met by this chore, on this ruling." | .trackers/portal/issues/active/c0392/check.sh:12-13 (AC1 via `narrow.py` pins the 11 kept c0210 files byte for byte) | none |
| c0392:S3: The issue overrides `portal/tests/acceptance/c0210/lobby.spec.luau`, can start only once c0210 is done, and is done before f0209's raft starts. | .trackers/portal/issues/active/c0392/c0392.md:7, 31, 37-49, 155 (`depends_on: [c0210, c0202]`, `Overrides: portal/tests/acceptance/c0210/lobby-start.spec.luau`) | .trackers/portal/issues/active/c0392/check.sh:12-13 (AC1 via `narrow.py` verifies c0210 is done and promoted) | none |
| c0392:AC1: c0210's promoted folder and finished `check.sh` are exactly its reviewed files with `lobby-start.spec` and the AC11 check removed, nothing is added (watch files aside), and no file outside the records (trackers and lessons), and no `check.sh`, names the removed file. | .trackers/portal/issues/active/c0392/c0392.md:39, 55-60, 181 | .trackers/portal/issues/active/c0392/check.sh:12-13 (`check "AC1: ..."` via `narrow.py`) | none |
| c0392:AC2: c0210's acceptance checks pass from its finished folder, without `lobby-start.spec`. | .trackers/portal/issues/active/c0392/c0392.md:64, 182 | .trackers/portal/issues/active/c0392/check.sh:14-15 (`check "AC2: ..."` runs `done/c0210/check.sh`) | none |
| c0392:AC3: None. | .trackers/portal/issues/active/c0392/c0392.md:185-186 (vacuous: Judged section is "None.") | .trackers/portal/issues/active/c0392/check.sh:17 (vacuous: no Judged criteria; `check.sh` finishes after AC2) | none |
| c0392:AC4: None. | .trackers/portal/issues/active/c0392/c0392.md:188-189 (vacuous: Observed section is "None.") | .trackers/portal/issues/active/c0392/check.sh:17 (vacuous: no Observed criteria; `check.sh` finishes after AC2) | none |

## Source files

| file | claims |
|---|---|
