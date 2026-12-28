# Trace: R0562

Commit: 80d7757b813326f44e5e0c81052c257d0e1b404f

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0222:P1: The user, 2026-10-31: "I want to branch out into multiple games, they will each have their own directory in the project: first person snake, first person asteroids. I also want a new project for a landing portal where you can scroll between the games and see the highscores for each, the same cost model remains but it shoudl show 5 robux for each game witha slash through showing it is currently on sale for 1 robux. highscores shoudl show how many revives were used. I want you to design a full fun playable game for both of those two new game ideas. I also want both snake and asteroids to be a two player game, snakes can even be n-player up to a high number just make the wold bigger. Snakes should have maps that once you have reached a certain length the game ends and we move to a new map, the first is empty, then one wall somewhere in the middle, then two, then three and so on. The walls can be vertical and horizontal but do not connect. for asteroids we could have a two player version where each player is attacking the aliens from opposing sides. You can shoot each other's barriers. the aliens would then come in from the side and and split into two groups that move toward either player". Then: "Add a third game first person asteroids." Decided with the user (2026-10-31): the 2-player aliens game is pure Space Invaders (`invaders`); Asteroids is its own game (`asteroids`); one Roblox experience with the portal as start place, replacing pickman's lobby; every board shows revives used; one free game per hour per game. |  |  |  |
| f0222:P2: The approved design is `asteroids/.tracker/game-design.md`, section **Game design: Asteroids (`asteroids/`)** (c0183). This issue owns these parts of it, as they are said there: **The field and view** (the cockpit camera, the wrap drawn tiled, the rocks' 3-D tumble, the radar, the rear-danger glow and the controls), what the rules show (the respawn flicker), and the game's side of "Pairing"; in `arcade/.tracker/architecture.md`, **Unknowns** E7. The rest of it belongs to other issues (c0190's ownership table), listed under Non-goals. |  |  |  |
| f0222:P3: What should happen: |  |  |  |
| f0222:P4: The cockpit view with the wrap-around drawn tiled at true distance, the radar and the rear-danger glow, with every input: A/D, W, Space, Shift, the arrows to look; gamepad; touch rotate, THRUST, FIRE and HYPER. A Studio prototype settles the tiled-field cost (E7). |  |  |  |
| f0222:P5: Everything the rules show, from their state: the rocks tumbling in 3-D (for looks only) and the flicker of a protected ship. |  |  |  |
| f0222:P6: The Asteroids place: its project file, the server session that runs each solo game and replicates it to the player, and its arrival: a player from the portal's PLAY, or a party from its 2 PLAYERS in a reserved server, which starts and runs one 2-player game (f0221's rules) replicated to both, as E5 (run by f0218) found. |  |  |  |
| f0222:P7: Publishing the Asteroids place: once the place is playable, the user creates it on Roblox and sets `ROBLOX_BETA_ASTEROIDS_PLACE_ID` (a step this issue's Observed criteria name), and c0210's manifest publishes it from then on; until then the portal's card says "coming soon". |  |  |  |
| f0222:AC1: `Tiling` places wrap-around copies at true shortest distance (including cardinal and diagonal corner tiles), culls beyond `drawRadius + radius`, caps output at `maxCopies` with `id`/`tile` tie-breaks, and computes deterministic unwrapped 3-D tumble angles per rock `id`. |  |  |  |
| f0222:AC2: `Radar` projects blips onto a heading-rotated unit disc using shortest wrapped offsets, clamps out-of-range blips, and skips non-finite inputs. |  |  |  |
| f0222:AC3: `RearDanger` computes intensity, side (`left`/`right`/`center`/`none`), kind, and distance for threats closing from behind across the wrap using relative velocity and threat weights. |  |  |  |
| f0222:AC4: `CockpitInput` maps keyboard (A/D, W, Space, Shift, arrows), gamepad (`steer.held` continuously, RT, A, B, right stick), and all 5 bottom-region touch buttons (`rotateLeft`/`rotateRight`, `thrust`/`fire`/`hyper`, `"look"` halves), enforces `ACTION_PRIORITY < 3000`, and gates presses (incl. non-nil pad steer) on `purchaseOpen` while keeping releases active. |  |  |  |
| f0222:AC5: `CockpitSnapshot` encodes JSON-safe solo and pair snapshots (with optional `ship.revives` and 9-field `outcome`), flickers protected ships at `FLICKER_TICKS = 6`, interpolates positions/headings across wrap boundaries, and rejects malformed, sparse, infinite, and NaN snapshots (including invalid `outcome`/`revives`) in `isSafe`. |  |  |  |
| f0222:AC6: `CockpitSession` runs independent solo `Classic` runs (per-seat throttling, `ready` gating, coalescing with accumulated events, up to `cap`), runs one shared `TwoPlayer` match in pair mode (ghost-free timeout retiring unadmitted/unready slots after either slot readies, `leave` pre- and post-start), clears `doneSent`/`pairDoneSent` when `phase ~= "gameover"` so revives resume cleanly, rejects unadmitted input, and latches fire/hyperspace edges. |  |  |  |
| f0222:AC7: `asteroids/default.project.json` is namespaced under `ReplicatedStorage.Asteroids` (+ `Remotes/{Ready,Input,Snapshot}`) and `Games.asteroids` with standalone `Bootstrap` scripts, `src/{server,client}` have zero `Script`/`LocalScript` files, `portal/games.project.json` mounts `Asteroids.Remotes/{Ready,Input,Snapshot}` and builds cleanly with 2 scripts and zero unresolved Asteroids requires, both shared-place `Main` files lazily register `asteroids`, and `asteroids-arch` Layout docs match. |  |  |  |
| f0222:AC8: `asteroids/tests/meta/architecture.spec.luau` passes (strict Luau, zero engine words in Logic, declared acyclic deps including `CockpitSession -> Pilot`, unit specs for all 6 new features). |  |  |  |
| f0222:AC9: `asteroids/tests/place/library.spec.luau` passes (place builds cleanly and resolves all DataModel requires). |  |  |  |
| f0222:AC10: `src/server/init.luau` runs nothing at load, starts idempotently once, rejects unknown modes, ignores unadmitted `Ready`/`Input`, revokes `Heartbeat` `Snapshot` sends when admission is revoked, calls `Wallet.arrive` even in `"closed"` mode (`"back"` outside Studio teleports with delayed fallback kick when `PortalPlaceId > 0` or kicks immediately when `0`; Studio allowed), buffers early `Ready`, prevents disconnect-during-yield seat leaks, frees active solo seats on `PlayerRemoving`, and standalone bootstrap boots `start()` (supporting `task` and `GameTable`). |  |  |  |
| f0222:AC11: `src/client/init.luau` runs nothing at load, starts `TestPurchase`/`Input`/`View` once, fires `Ready` once, sends `Input` only on `turn`/`thrust` change or `fire`/`hyperspace` edge, forwards a `CockpitSnapshot.isSafe`-valid `Snapshot` to `View.render`, and standalone bootstrap boots `start()`. |  |  |  |
| f0222:AC12: `portal/tests/acceptance/f0550/place.spec.luau` and `portal/tests/meta/home.spec.luau` pass with `asteroids` mounted. |  |  |  |
| f0222:AC13: None. |  |  |  |
| f0222:AC14: OC1 (Studio — E7): play wave 3+ in Studio (desktop and phone emulation), cross field edges while turning, verify tiled wrapped rocks render at true distance with no popping, rocks tumble smoothly in 3-D, radar matches threats, rear-danger edge glow lights clearly for rear approaches, local cockpit border and ally ship visibly flicker during 2 s respawn protection, `"hyperspace"`/`"dead"`/`"gameover"` overlays read cleanly, and frame time stays <= 16.6 ms. |  |  |  |
| f0222:AC15: OC2 (Devices): verify keyboard (A/D, W, Space, Shift, arrows), gamepad (left stick, RT, A, B, right stick), and touch (`ROTATE LEFT`/`RIGHT`, `THRUST`, `FIRE`, `HYPER`, open-screen drag look). |  |  |  |
| f0222:AC16: OC3 (Beta — depends on `f0218` E5): once `portal/games.project.json` with `asteroids` is published to Beta, confirm the portal's `GamesHosted` attribute includes `asteroids`, solo PLAY opens a reserved server with an independent Asteroids run, and 2 PLAYERS opens one shared `TwoPlayer` match with both ships visible, independent scores, and ship bounce. (`ROBLOX_BETA_ASTEROIDS_PLACE_ID` is superseded by the shared game place, owner 2026-12-08, `f0550`.) |  |  |  |
| f0223:P1: The user, 2026-10-31: "I want to branch out into multiple games, they will each have their own directory in the project: first person snake, first person asteroids. I also want a new project for a landing portal where you can scroll between the games and see the highscores for each, the same cost model remains but it shoudl show 5 robux for each game witha slash through showing it is currently on sale for 1 robux. highscores shoudl show how many revives were used. I want you to design a full fun playable game for both of those two new game ideas. I also want both snake and asteroids to be a two player game, snakes can even be n-player up to a high number just make the wold bigger. Snakes should have maps that once you have reached a certain length the game ends and we move to a new map, the first is empty, then one wall somewhere in the middle, then two, then three and so on. The walls can be vertical and horizontal but do not connect. for asteroids we could have a two player version where each player is attacking the aliens from opposing sides. You can shoot each other's barriers. the aliens would then come in from the side and and split into two groups that move toward either player". Then: "Add a third game first person asteroids." Decided with the user (2026-10-31): the 2-player aliens game is pure Space Invaders (`invaders`); Asteroids is its own game (`asteroids`); one Roblox experience with the portal as start place, replacing pickman's lobby; every board shows revives used; one free game per hour per game. |  |  |  |
| f0223:P2: The approved design is `asteroids/.tracker/game-design.md`, section **Game design: Asteroids (`asteroids/`)** (c0183). This issue owns these parts of it, as they are said there: **Rules (the classic)** ("Game over": the revive offer) and the boards every game keeps. The rest of it belongs to other issues (c0190's ownership table), listed under Non-goals. |  |  |  |
| f0223:P3: What should happen: |  |  |  |
| f0223:P4: Asteroids' runs go to its boards (score, wave, revives); game over offers the 1 R$ revive; game over returns to the portal. |  |  |  |
| f0223:AC1: `Classic.revive` restores 3 lives on a finished solo run (keeping score, next extra life, wave, and field, respawning protected at the centre once clear) and increments `revives`, leaving `Classic.GameOver` fields unchanged. |  |  |  |
| f0223:AC2: `Outcome` is a pure leaf state machine covering the 10 s revive offer, hold, 30 s receipt wait, decline, immediate leave submission, refuse without submission, `Hiscores.onStep` integration, priority constants (`2400`/`2600`), overlay/price/revives/rank/miss text, and key mappings. |  |  |  |
| f0223:AC3: `Submits` (in `ServerStorage.Games.asteroids`, zero load-time side effects) writes finished Asteroids runs (score, wave, revives) to `Boards.open("Asteroids")` once per run, pushes `Asteroids.Remotes.Rank` notifications, and holds `BindToClose`. |  |  |  |
| f0223:AC4: `Revives` (in `ServerStorage.Games.asteroids`, zero load-time side effects) handles title `"asteroids"` revive consumption via `Asteroids.Remotes`, admission gating (`V7`), additive `Receipts.start` (`c0569`), refund on decline/leave/failed-apply, `Receipts.ask` fallback, close-before-receipt wait, late grants, test-vs-live retry/release, and `PayStatus` updates. |  |  |  |
| f0223:AC5: `Returns` (in `ServerStorage.Games.asteroids`, zero load-time side effects) teleports over runs to `PortalPlaceId` (via `Places.read` and `Travel`) using `Asteroids.Remotes`, admission gating (`admitted`/`onAdmit`), unset-portal handling, cool-downs, and status pushes. |  |  |  |
| f0223:AC6: `OfferView` and `ReturnView` (in `ReplicatedStorage.Games.asteroids`) wait on `Asteroids.Remotes` inside `task.spawn`, render the revive offer (`"1 R$"` live, nothing struck), revives line, rank/miss line, and return-to-portal prompt with `BindActionAtPriority` (`2400 < 2600 < 3000`, above `CockpitInput` at `2000`) and `TestPurchase.isOpen()` gating. |  |  |  |
| f0223:AC7: `asteroids/tests/meta/architecture.spec.luau` and `asteroids/tests/place/library.spec.luau` pass. |  |  |  |
| f0223:AC8: None. |  |  |  |
| f0223:AC9: OC1: On Beta (after `f0222` publishes `asteroids` inside the shared game place `portal/games.project.json` with `PortalPlaceId`, `AsteroidsPlayProductId`, and `AsteroidsReviveProductId`), finish a solo run, confirm the revive offer shows `"1 R$"`, buy a revive (or test-purchase in test mode), verify 3 lives return keeping score and wave, and confirm the finished run appears on the portal's Asteroids board with the right score, wave, and revives count. |  |  |  |
| f0223:AC10: OC2: On game over without reviving, tap/press Return (or ButtonA) and confirm teleport returns to the portal. |  |  |  |
| f0223:AC11: OC3: In a 2-player match, let one player decline/expire their offer or leave and confirm the other plays on alone while the departed player's run reaches the Asteroids board. |  |  |  |

## Source files

| file | claims |
|---|---|
| asteroids/default.project.json |  |
| asteroids/src/bootstrap/client/Main.client.luau |  |
| asteroids/src/bootstrap/server/Main.server.luau |  |
| asteroids/src/client/Input.luau |  |
| asteroids/src/client/Main.client.luau |  |
| asteroids/src/client/OfferView.luau |  |
| asteroids/src/client/ReturnView.luau |  |
| asteroids/src/client/View.luau |  |
| asteroids/src/client/init.luau |  |
| asteroids/src/server/Main.server.luau |  |
| asteroids/src/server/Returns.luau |  |
| asteroids/src/server/Revives.luau |  |
| asteroids/src/server/Submits.luau |  |
| asteroids/src/server/init.luau |  |
| asteroids/src/shared/Config.luau |  |
| asteroids/src/shared/Logic/Classic/init.luau |  |
| asteroids/src/shared/Logic/CockpitInput/init.luau |  |
| asteroids/src/shared/Logic/CockpitSession/init.luau |  |
| asteroids/src/shared/Logic/CockpitSnapshot/init.luau |  |
| asteroids/src/shared/Logic/Outcome/init.luau |  |
| asteroids/src/shared/Logic/Radar/init.luau |  |
| asteroids/src/shared/Logic/RearDanger/init.luau |  |
| asteroids/src/shared/Logic/Tiling/init.luau |  |
| asteroids/src/shared/Remotes.luau |  |
| asteroids/tests/inputs.tsv |  |
| portal/games.project.json |  |
| portal/src/games/client/Main.client.luau |  |
| portal/src/games/server/Main.server.luau |  |
