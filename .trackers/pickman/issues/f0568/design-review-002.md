# Review 002: f0568 (design mode)
Inputs: 2c5b5b16d8da70810079530cb1b789a301924a51 + working tree (.trackers/pickman/issues/f0568/{f0568.md,guesses.md,harvest.md,check.sh,design-review-001.md,design-refute-001.md,acceptance/{place,server,client,hosted,docs}.spec.luau,experiments/{prototype,z-nile-shared-place}.patch})

Round 1 check: F1, F4, and F6 are fixed and accepted. The round-2 edits for F2, F3, and F5 introduced the four defects below in the lines they changed.

### F1 [high] server.spec.luau and hosted.spec.luau intercept `@game/ServerStorage/Arcade/*` with a nil-returning stand-in before `place.resolveRequire`, crashing `Boards.open("").listen(...)` when c0198 lands
Where: `.trackers/pickman/issues/f0568/acceptance/server.spec.luau:223-242`, `.trackers/pickman/issues/f0568/acceptance/hosted.spec.luau:216-257`, `.trackers/pickman/issues/f0568/design-refute-001.md:5` (F3 answer), and `arcade/src/server/Boards.luau:245, 335`.
Evidence: To answer `design-review-001` F3 (`design-refute-001.md:5`, claiming both harnesses remain *"100% open to `c0198`"*), `server.spec.luau:233-242` and `hosted.spec.luau:248-257` added:
```lua
local function standInModule(): any
	return setmetatable({}, {
		__index = function(): any
			return function() end
		end,
	})
end
...
if spec == "@game/ServerStorage/Arcade/Wallet" then
	return walletStub
elseif spec == "@game/ServerStorage/Arcade/Receipts" then
	return receiptsStub
elseif string.match(spec, "^@game/ServerStorage/Arcade/") then
	return standInModule()
end
local target = place.resolveRequire(fromNode, spec)
```
When planned Phase 2 ticket `c0198` (`f0568.md:28, 239`) migrates Pickman's server hiscore path (`Ranks.luau`, `Submits.luau` / `HiscoreStore.luau`) onto `require("@game/ServerStorage/Arcade/Boards")`, Pickman calls `Boards.open("").listen(...)` (`arcade/src/server/Boards.luau:245, 335`, just as `portal/src/server/BoardRelay.luau:149` calls `Boards.open(hiscores.prefix).serve(...)`) and `Boards.open("").pending()`. Because `string.match(spec, "^@game/ServerStorage/Arcade/")` runs **before** `place.resolveRequire(fromNode, spec)`, it shadows the real `ServerStorage.Arcade.Boards` `ModuleScript` in the built DataModel and returns `standInModule()`. Calling `Boards.open("")` invokes `function() end`, returning `nil`, and `.listen(...)` crashes `Server.start` with `attempt to index nil with 'listen'`.
Critique: Both `server.spec.luau:145-189` and `hosted.spec.luau:174-213` already provide a complete fake `DataStoreService` (`GetDataStore`, `GetOrderedDataStore`, `GetRequestBudgetForRequestType`), `Players`, `Enum`, `os.time`, and `task` environment that `arcade/src/server/Boards.luau` executes against directly. Putting a wildcard `^@game/ServerStorage/Arcade/` stub ahead of `place.resolveRequire` defeats the DataModel loader for every real `ServerStorage.Arcade` module besides `Wallet` and `Receipts`.
Consequences: Once `f0568`'s acceptance specs are promoted, `c0198` turns `pickman/tests/acceptance/f0568/{server,hosted}.spec.luau` red and requires a new narrowing chore before it can ready. Resolving `place.resolveRequire(fromNode, spec)` right after the explicit `Wallet` and `Receipts` stubs loads real `ServerStorage.Arcade.Boards` (and `ReplicatedStorage.Arcade.Logic.Hiscores`) on demand inside `Server.start` (preserving `st.getService == 0` at `init.luau` load time), while keeping a fallback stand-in after `target == nil` handles any unmounted path.
Recommendation: In both `acceptance/server.spec.luau:233-254` and `acceptance/hosted.spec.luau:248-269`, run `local target = place.resolveRequire(fromNode, spec)` immediately after the `Wallet` and `Receipts` stub branches, and fall back to `standInModule()` only when `target == nil` for `@game/ServerStorage/Arcade/*` (making `standInModule()`'s callable methods return a chainable stand-in table rather than `nil`). Also consider adding a `place.resolveRequire(entryNode, spec)` + `luau.load` fallback in `acceptance/client.spec.luau:278-286` before `error(...)` so future non-Logic `@game/ReplicatedStorage/{Pickman,Arcade}/*` shared adapters using `game` or `@game` resolve cleanly too.
Lesson: pickman-test/stub-loaders-fall-back
Erred: pickman-test
Upstream: z-design

### F2 [high] Updated `roblox_types` in `experiments/z-nile-shared-place.patch` and E2's `c0648` contract skips `luau-lsp analyze` when project trees map no `src/` paths (breaking `z-nile/tests/acceptance/c0120/gate-homes.spec.luau`) and skips unmapped files under `<home>/src`
Where: `.trackers/pickman/issues/f0568/experiments/z-nile-shared-place.patch:18-70`, `.trackers/pickman/issues/f0568/f0568.md:25, 48, 227` (`Problem` note, `Overview`, `E2`), and `z-nile/tests/acceptance/c0120/gate-homes.spec.luau:69-70, 88-98, 238-248` (`z-nile/tests/acceptance/c0120/gate-homes.watch.txt` watches `z-nile/check.sh`).
Evidence: Round 2 rewrote `roblox_types()` in `experiments/z-nile-shared-place.patch:20-70` and added to E2 (`f0568.md:227`) that `c0648` replaces the `python3` `$path` walker in `z-nile/check.sh` with a Lune helper. Whenever a home has an extra `*.project.json` (`${#extras[@]} -gt 0`, true for `pickman` with `lobby.project.json` and `portal` with `games.project.json`), `roblox_types()` invokes `luau-lsp analyze` **only** when extracted `$path` directory lists are non-empty (`if [[ ${#dirs[@]} -gt 0 ]]` and `if [[ ${#def_dirs[@]} -gt 0 ]]`):
1. `z-nile/tests/acceptance/c0120/gate-homes.spec.luau:69-70` seeds `pickman/default.project.json` and `pickman/lobby.project.json` with `{ "name": "g", "tree": { "$className": "DataModel" } }` and `{ "name": "l", "tree": { "$className": "DataModel" } }` (zero `$path` entries while `pickman/src/shared` exists on disk), and lines 88-98 stub `{dir}/bin/lune` so any unrecognized `lune run <helper>` prints empty stdout. Because `lobby.project.json` exists (`#extras == 1`) and both `dirs` and `def_dirs` are empty, `roblox_types()` never calls `luau-lsp`, failing `gate-homes.spec.luau:246-247` (`t.expect(has(log, "{here}/pickman|luau-lsp|analyze")).toBe(true)` and `t.expect(has(log, "--sourcemap=sourcemap.json")).toBe(true)`). E2 (`f0568.md:227`) ran `c0120/{docs,layout,graph-homes}` and omitted `c0120/gate-homes.spec.luau`.
2. Unlike the single-place branch (`luau-lsp analyze ... src`), passing only `"${def_dirs[@]}"` and `"${dirs[@]}"` silently skips Roblox type-checking on any `.luau` file or subfolder under `<home>/src/` that is not mapped by a `$path` in `*.project.json`.
Critique: `c0120` AC6 (`gate-homes.spec.luau:7, 188, 246-247`) pins that Roblox type-checking analyzes a home's whole `src/` from that home with `sourcemap.json`. Replacing `src` with an opt-in list of `$path` directories both turns `c0120/gate-homes.spec.luau` red and opens a type-check blind spot for unmapped files under `pickman/src/` and `portal/src/`.
Consequences: `c0648` fails `c0120/gate-homes.spec.luau` under `ZN_LUAU_SPECS=run` (`watch-net`) as prototyped, and any unmapped `.luau` file added under `pickman/src/` or `portal/src/` bypasses `luau-lsp analyze`. If instead `roblox_types()` analyzes each extra `*.project.json`'s exclusive `src/...` directories against its `$TMPDIR` sourcemap `$sm` and then **always** runs `luau-lsp analyze --definitions="${up}$defs" --sourcemap=sourcemap.json --base-luaurc="${up}.luaurc" --ignore='**/_Index/**' "${extra_ignores[@]}" src` (adding `--ignore="$d/**"` only for `src/...` subtrees owned exclusively by extra `*.project.json` files and not by `default.project.json`), then every file in `<home>/src/` is type-checked once, `c0120/gate-homes.spec.luau` passes unchanged with zero override (both under empty `DataModel` trees and under its stubbed `{dir}/bin/lune`), and extending an existing `TOOLING` entry (`z-nile/roots`) or registering any new Lune helper in `z-nile/engine/boundcmd.luau` keeps `boundcmd` and `reach-check` clean.
Recommendation: Update `experiments/z-nile-shared-place.patch:20-70` and `f0568.md:25, 227` (`E2` `c0648` contract) so `roblox_types()` always runs `luau-lsp analyze ... --sourcemap=sourcemap.json ... --ignore='**/_Index/**' "${extra_ignores[@]}" src` on `<home>/src` (ignoring only `src/...` subtrees owned exclusively by extra `*.project.json` files already analyzed against `$sm`), note extending `z-nile/roots` (or registering any new Lune helper in `boundcmd.luau` `TOOLING`), and add `z-nile/tests/acceptance/c0120/gate-homes.spec.luau` to E2's `ZN_LUAU_SPECS=run` verification list.
Erred: z-design
Upstream: zz-test

### F3 [high] `check.sh` AC1's new `git diff --quiet origin/main -- lobby.project.json src/lobby` fails `c0120/finished.spec.luau` and post-promotion re-runs once `c0188` retires `pickman/src/lobby`, and uses two-dot `origin/main` instead of `merge-base`
Where: `.trackers/pickman/issues/f0568/check.sh:10`, `.trackers/pickman/issues/f0568/f0568.md:108` (`R4`), `.trackers/pickman/issues/f0568/design-refute-001.md:5` (F3 answer), `z-nile/tests/acceptance/c0120/finished.spec.luau:1060-1074`, and `z-nile/tests/acceptance/c0120/rewrites.luau:111-223`.
Evidence: Round 2 (`design-refute-001.md:5`) added `git diff --quiet origin/main -- lobby.project.json src/lobby` inside `f0568/check.sh:10`:
```bash
check "AC1: ..." bash -c 'lune run tests/run -- "$1/place.spec.luau" && git diff --quiet origin/main -- lobby.project.json src/lobby' _ "$A"
```
This introduces three failures:
1. **Sequestered `c0120/finished.spec.luau` failure when `c0188` retires `pickman/src/lobby`**: `z-nile/tests/acceptance/c0120/finished.spec.luau:1060-1074` scans every `.trackers/**/done/*/check.sh` via `rewrites.literals(text)` and fails when `not message and not world.now("{from}/{l.path}") and world.before(l.dir .. l.path)`. `c0374`'s single-quote exemption (`finished.spec.luau:1064-1066`) exempts only bare filenames with **no slash** (`not string.find(l.path, "/", 1, true)`), so `src/lobby` has `message == false`. Because `src/lobby` existed at `c0120`'s pre-move commit `d236873c6474` (`world.before("src/lobby") == true`), as soon as downstream ticket `c0188` (`f0568.md:28, 108, 239`) deletes `pickman/src/lobby`, `world.now("pickman/src/lobby")` becomes `false` and `c0120/finished.spec.luau` (run by `watch-net`'s `ZN_LUAU_SPECS=run z-nile/check.sh --slow`) fails with `.trackers/pickman/issues/done/f0568/check.sh: src/lobby (from pickman)` on a sequestered `done/` file `c0188` is forbidden to edit.
2. **Post-promotion re-runnability (`zz-test/SKILL.md:97`)**: running `done/f0568/check.sh` on `c0188`'s branch fails AC1 because the one-time non-goal diff check is not guarded by `[[ -d "$HERE/acceptance" ]]`.
3. **Two-dot `origin/main` diff (`zz-rules/SKILL.md:80`)**: layer 1 sits on its base commit of `main` without restacking when `origin/main` moves ahead; two-dot `git diff --quiet origin/main -- ...` compares the working tree against `origin/main`'s tip rather than `"$(git merge-base origin/main HEAD)"` (contrast `.trackers/pickman/rafts/done/R0034/check.sh:33`).
Critique: Round 1 F3 moved the one-time lobby non-goal check out of `place.spec.luau` specifically so `c0188` retiring `pickman/lobby.project.json` and `pickman/src/lobby` would not hit a sequestered failure, but writing a literal `src/lobby` pathspec unconditionally against two-dot `origin/main` in `check.sh` plants the same sequestered blocker in `done/f0568/check.sh`.
Consequences: Guarding the one-time non-goal diff check on `"$HERE/acceptance"` (`checkpaths.isSequesteredSubpath("acceptance") == true`), diffing against `"$(git merge-base origin/main HEAD)"`, and spelling the two pathspecs through shell variables (`s=src; l=lobby; git diff --quiet "$(git merge-base origin/main HEAD)" -- "$l.project.json" "$s/$l"`, which start with `$` so both `checkpaths.literals` and `rewrites.literals` skip them) enforces R4 during `./zn check`, `./zn finish`, and `./zn done`'s pre-promotion check while keeping `done/f0568/check.sh` re-runnable and `c0120/finished.spec.luau` green after `c0188` deletes the lobby.
Recommendation: Update `.trackers/pickman/issues/f0568/check.sh:10` (and R4's quoted check in `f0568.md:108`) to:
```bash
check "AC1: Pickman builds namespaced in default.project.json and portal/games.project.json with no legacy roots, all requires resolving, lazy shared Mains, and lobby unchanged" bash -c 'lune run tests/run -- "$1/place.spec.luau" && { [[ ! -d "$2" ]] || { s=src; l=lobby; git diff --quiet "$(git merge-base origin/main HEAD)" -- "$l.project.json" "$s/$l"; }; }' _ "$A" "$HERE/acceptance"
```
and verify with `c0120/check-paths.spec.luau`, `lune run z-nile/proof-cache -- check-item`, and `c0120/finished.spec.luau`'s `rewrites.literals` check.
Lesson: zz-test/sentences-in-checks-are-grep-patterns
Erred: zz-test
Upstream: z-design

### F4 [medium] `server.spec.luau`'s new `Receipts.start` positive `granted` check passes vacuously from `Ready`'s earlier `tell(p1)` call, and `closed` is never tested on an offering session
Where: `.trackers/pickman/issues/f0568/acceptance/server.spec.luau:501-546`, `.trackers/pickman/issues/f0568/design-refute-001.md:7` (F5 answer), and `pickman/src/server/Continues.luau:110-120, 243-265`.
Evidence: `design-refute-001.md:7` claims that `server.spec.luau`'s positive `p1` `granted` check *"kills both a missing-guard mutant and an always-ignore mutant"*. In `server.spec.luau:534-545`:
```lua
w.remotes.Ready.OnServerEvent:fire(p1)
w.heartbeat:fire(1 / Session.STEP_RATE)
t.expect(w.stats().walletArrives).toBe(1)
hooks.granted(p1, "pickman", "revive")
t.expect(w.stats().walletReads >= 1).toBe(true)
...
t.expect(p1Pay >= 1).toBe(true)
```
1. Firing `Ready` on line 534 runs `Continues`'s `arrive(p1, s)` (`Continues.luau:110-120`), where `walletStub.arrive` returns `"play", "free"` (`start ~= nil`) and **already calls `tell(p1)`**, incrementing `walletReads` to `1` and `p1Pay` to `1` **before** line 537 (`hooks.granted(p1, "pickman", "revive")`) runs. Under the always-ignore mutant on `granted` (`if admitted ~= nil then return end`, dropping `not`), `hooks.granted(p1, "pickman", "revive")` is a complete no-op and `walletReads >= 1` (`1 >= 1`) and `p1Pay >= 1` (`1 >= 1`) **both still pass**.
2. On line 505, `hooks.closed(p2, "pickman", "revive", false)` is called only for `p2`, who has no session (`session(p2) == nil`). In `Continues.luau:256-257`, `local s = session(player); if s and Session.offering(s, tostring(player.UserId)) then ...` already returns early with zero side effects when `s == nil`, so deleting the `if admitted ~= nil and not admitted(player) then return end` guard from `closed` still passes `server.spec.luau`.
Critique: Asserting `>= 1` on counters already set to `1` before the call under test is a vacuous pass (`zz-test/no-vacuous-pass`), and exercising `closed` only when `session(player) == nil` leaves R9's `closed` admission guard (`f0568.md:137`) unpinned when the executor builds `mutants.md`.
Consequences: At execution time (`f0568.md:249, 277`), the inverted-guard mutant on `granted` and both the deleted-guard and inverted-guard mutants on `closed` survive `acceptance/server.spec.luau`, forcing the executor to add extra adapter unit harnesses because sequestered `acceptance/server.spec.luau` can no longer be edited.
Recommendation: In `acceptance/server.spec.luau:534-546`:
1. Capture `readsBefore = w.stats().walletReads` and `payBefore` immediately before `hooks.granted(p1, "pickman", "revive")` and assert `w.stats().walletReads == readsBefore + 1` and `p1Pay == payBefore + 1` immediately after it.
2. Exercise `hooks.closed` on `p1`'s live session `s = w.loadChild("Sessions").session(p1)` once `s` is in `Session.offering(s, "10")` with `Session.hold(s, "10", true)` (`Session.holding(s, "10") == true`): revoke `w.admittedSet[p1] = nil`, call `hooks.closed(p1, "pickman", "revive", false)`, and assert `Session.holding(s, "10") == true` (unadmitted `closed` ignored); then restore `w.admittedSet[p1] = true`, call `hooks.closed(p1, "pickman", "revive", false)`, and assert `Session.holding(s, "10") == false` (admitted `closed` releases the hold).
Lesson: zz-test/no-vacuous-pass
Erred: z-design
Upstream: zz-test

Verdict: changes
