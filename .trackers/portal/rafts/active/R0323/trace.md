# Trace: R0323

Commit: 8ad5e3a37183ecb702a9fb21d7dd4095214120b2

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0550:P1: Each game has its own place today, so the portal, arcade Places and the c0210 N-place deploy are written per game, and no single editable table says which place holds which game. |  |  |  |
| f0550:S1: The portal teleports each player into a server of one shared game place, and each server runs the one game its server-only record names (never client TeleportData), enforces that game's player limit by refusing arrivals over it, and accepts no players when the record is missing or unreadable, while one editable table maps every game to its place (all in the one shared place now) and the portal, arcade docs, arcade Places and c0210 read that table. |  |  |  |
| f0550:AC1: the game table has one frozen entry per Catalog title in its order, each in a place of Places that is not the portal (all four in Games), no open flag, solo first and each mode once, caps whole and at least 1 (pair 2, arena 24), entry and cap answering nil for anything unknown, every seat with its button in Modes, and requiring nothing. |  |  |  |
| f0550:AC2: Places names Portal and Games (PortalPlaceId, GamesPlaceId), reads those two attributes once each, and Places.game answers the id of the place the table puts a game in, nil for an unknown game or an unpublished place; Places requires only Travel and the game table. |  |  |  |
| f0550:AC3: the host's rules: the record is title, mode and cap in ArcadeServers for 3600 s; the four refusal texts (config in Hosted); it counts only for a hosted game's mode with a cap from 1 to the table's; arrivals wait while reading and while the game starts; a record moves to starting, a returned start admits the waiting in order up to the cap and refuses the rest full, a raised or late start refuses everyone unknown; an unusable record refuses everyone unknown at once; no record is read again each second until 15 s, then everyone is refused unknown for good; while hosting an arrival is admitted below the cap, else refused full; a leave frees its seat; nothing mutated. |  |  |  |
| f0550:AC4: the host adapter on a stub server reads its record by game.PrivateServerId from ArcadeServers and never join data, sets the game attribute, starts the record's game once and admits only after it returned (ArcadeAdmitted on each admitted player), refuses everyone when the start raises or does not return, refuses over the cap, refuses everyone without a usable record within 15 s or on a public or player-owned server, sends a refused player alone to the portal (tried once more after 1 s while still here) and kicks them with the reason's kick text 15 s later or at once with no portal id, and in Studio only hosts the StudioGame attribute's game solo. |  |  |  |
| f0550:AC5: the portal's plays of a hosted game all go to GamesPlaceId into a reserved server: PLAY through the solo pool at the table's cap, ARENA through the arena at its cap, 2 PLAYERS to a fresh id; the record written under that id before every teleport, within the write bound and the player's budget, with both pair players held going during the write and the presser's budget checked before the pair forms; an unwritten record, or a player gone during the write, sends nobody; a game not hosted or a mode with no seat plays nothing; nothing in TeleportData. |  |  |  |
| f0550:AC6: a card is published when the publisher's GamesHosted names its game and the game's place has an id; the cards' config names no place; per-game place ids publish nothing. |  |  |  |
| f0550:AC7: the shared game place builds from portal/games.project.json with the arcade library once, exactly two scripts (the host's server Main starting the arcade's Host once and the dispatcher's client Main), its two Games folders with both Mains starting exactly the games mounted there, PortalPlaceId and GamesPlaceId attributes at 0, the host's rules a Logic leaf, nothing client-side reaching server-only code, and the portal's own place unchanged. |  |  |  |
| f0550:AC8: the client dispatcher starts the game the ArcadeGame attribute names once, only for a player the host admitted and never for a refused one, nothing for a game it does not hold, and shows the refusal reason's message on a ScreenGui named ArcadeRefused in PlayerGui. |  |  |  |
| f0550:AC9: the arcade's architecture names the game table as the one table of every game's place, has a section for the shared game place with the hosted list, lists Places' two names and marks per-game place attributes superseded, keeps the host a leaf, and notes the cross-project exception; the portal's game design records the owner's 2026-12-08 decision with its source; the portal's architecture has the shared place's section and says the cards' config names no place; portal-arch's Layout names the shared place. |  |  |  |
| f0550:AC10: the server pools: Arena.key keeps an arena's title and names other pools '<title>:<mode>', and Arena.open and join take the pool's cap, Arena.CAP when none or not a whole number of at least 1. |  |  |  |
| f0550:AC11: the host's rules have a unit spec file in arcade/tests/unit/Host, the pools' unit spec names Arena.key, and the arcade's and the portal's structural rules hold (Logic engine-free, every dependency declared). |  |  |  |
| f0550:AC12: Hosted reads the GamesHosted list (the game table's names only), writes it in the table's order, and computes it from a shared-place project file's two Games folders; Hosted requires only the game table. |  |  |  |
| f0550:AC13: none |  |  |  |
| f0550:AC14: OC1 (at this ticket's done, Studio): Play of `portal/games.project.json` with `StudioGame` unset shows the "No game is running here" line, and with `StudioGame` set to `pickman` shows it too (the place holds no game yet). |  |  |  |
| f0550:AC15: OC2 (waits for a hosted game: Pickman's namespacing and hosting ticket, to be captured by the lead, then c0210 revised publishing `games.project.json` and `GamesHosted` to Beta): PLAY Pickman from the portal lands in a game server that runs Pickman; a second PLAY lands in the same server; a public join of the game place shows the "No game is running here" line and returns to the portal; the held play is still held there; the other cards say coming soon; in Studio, `StudioGame` = `pickman` plays Pickman. |  |  |  |

## Source files

| file | claims |
|---|---|
| arcade/src/server/Host.luau |  |
| arcade/src/shared/GameTable.luau |  |
| arcade/src/shared/Hosted.luau |  |
| arcade/src/shared/Logic/Host/init.luau |  |
| arcade/src/shared/Places.luau |  |
| portal/games.project.json |  |
| portal/src/games/client/Dispatch.luau |  |
| portal/src/games/client/Main.client.luau |  |
| portal/src/games/server/Main.server.luau |  |
| portal/src/server/Cards.luau |  |
| portal/src/server/Plays.luau |  |
| portal/src/shared/Games.luau |  |
| portal/src/shared/Logic/Arena/init.luau |  |
| portal/src/shared/Logic/Card/init.luau |  |
| portal/tests/inputs.tsv |  |
