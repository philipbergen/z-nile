# Trace: R0203

Commit: 7428a26e9df90b9dfe64b09ccddcf14e9f0fe2f1

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0396:P1: Once f0209 makes the portal the start place no player reaches the lobby, and Pickman's card in the portal has no start-level picker, so every Pickman run starts on level 1 and c0188 cannot retire the lobby. |  |  |  |
| f0396:S1: Pickman's card in the portal shows f0148's picker (only when the stored best is 2 or more; it starts on the best and steps one level within 1 to the best, by keyboard, gamepad and touch), the client sends the chosen level to the portal's server, the server keeps it only when it is a whole number from 1 to the stored best and otherwise uses level 1, the server passes that level to Pickman's game place the way the lobby does today so that nothing the client sends (TeleportData included) reaches the game place, the other games' cards stay unchanged, and c0188 depends on this issue. |  |  |  |
| f0396:AC1: `Logic/StartLevel` implements f0148's record decode/validation/choice rules (`PickmanBest`), picker state/stepping, non-conflicting keyboard/gamepad keys, slot layout, and readable text (`>= Card.MIN_TEXT`) across all screens. |  |  |  |
| f0396:AC2: `Server/PickmanBests` reads stored best into `PickmanBest` attribute on join and writes validated choices via `UpdateAsync` with a bounded wait; `Server/Plays` writes the chosen level before Pickman teleports (including after purchase), never for other games, and puts nothing in `TeleportData`. |  |  |  |
| f0396:AC3: `Client/LevelPicker` and `Client/PlayButtons` show `◀ / PLAY LEVEL n / ▶` on Pickman's card only when `PickmanBest >= 2`, step by tap, keyboard, and gamepad within `1..best`, send the chosen level on PLAY, and leave all other games' cards unchanged. |  |  |  |
| f0396:AC4: The built portal place contains `StartLevel` (leaf Logic), `PickmanBests` (server, booted by `Main.server`), `LevelPicker` (client, booted by `Main.client`), no client-to-server requires, and updated `architecture.md` and `tests/inputs.tsv`. |  |  |  |
| f0396:AC5: `portal/tests/meta/architecture.spec.luau` passes. |  |  |  |
| f0396:AC6: None. |  |  |  |
| f0396:AC7: OC1: In Studio (with API services enabled and a player whose `PickmanBest` is `>= 2`), open the portal, verify Pickman's card shows `◀ / PLAY LEVEL <best> / ▶`, step down/up with click/tap, keyboard (`Q`/`E` or `-`/`+`), and gamepad (`DPadLeft`/`DPadRight`), verify Snake/Invaders/Asteroids cards have no picker, press PLAY on a chosen level > 1, and verify Pickman starts on that level. |  |  |  |

## Source files

| file | claims |
|---|---|
| portal/src/client/LevelPicker.luau |  |
| portal/src/client/Main.client.luau |  |
| portal/src/client/PlayButtons.luau |  |
| portal/src/server/Main.server.luau |  |
| portal/src/server/PickmanBests.luau |  |
| portal/src/server/Plays.luau |  |
| portal/src/shared/Logic/StartLevel/init.luau |  |
| portal/tests/inputs.tsv |  |
