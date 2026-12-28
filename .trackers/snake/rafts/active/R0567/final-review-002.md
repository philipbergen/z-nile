# Review 002: R0567 (final mode)
Inputs: commit 1ba4b36c9c2aa3b92e90ca2c1a0abe1311256d48 (branch R0567/2/f0215, trace commit ba3c04b2fa0245b58205f01c5e1421a50a483283); `final-review-001.md`; `final-refute-001.md`; `git diff a95c9301a82ef6589fc050e0b874db2ab6b595d9..HEAD`; `git diff origin/main...HEAD -- '.trackers/**/acceptance/**'`; `snake/tests/contract/arenaRevives.spec.luau`.

Acceptance audit: f0212 pass — acceptance/arena.spec.luau wraps multi-return Arena.join(...) in parentheses at line 163 for strict luau-lsp promote-check without changing assertions (covered by G11).
Acceptance audit: f0215 pass — acceptance/offer.spec.luau annotates mode :: World.OfferMode at line 12 for strict luau-lsp promote-check without changing assertions (covered by G10).

## Round 1 answer check
- **F1 (`ensureRemote`)**: verified fixed in `Submits.luau:22-33`, `Revives.luau:136-147`, `Returns.luau:11-22`, and covered by `snake/tests/contract/arenaRevives.spec.luau:125-225`.
- **F2 (arena snapshot unpacking + `selfId`)**: verified fixed in `ArenaSession.luau:54-60`, `snake/src/client/init.luau:44-160`, and covered by `snake/tests/contract/arenaRevives.spec.luau:407-545`.
- **F3 (`Revives` yield safety)**: core `used == true` fix (`hold(true)` before yield and `player.Parent == nil or entry.offer.phase ~= "offer"` check + refund in `applyUsedRevive`) verified and tested; however, the `used ~= true` branch of `handleAsk` still has a mid-yield race (raised as F2 below).
- **F4 (departed player leak in `Submits`)**: **not fixed in solo mode** (re-raised as F1 below).
- **F5 (`ReturnView` visibility)**: verified fixed in `OfferView.luau:15,46-48,178-186`, `ReturnView.luau:30-37`, and covered by `snake/tests/contract/arenaRevives.spec.luau:314-405`.
- **F6 (`ArenaSession` snapshot caching)**: verified fixed in `ArenaSession.luau:139-162`.
- **F7 (dead code in `server/init.luau`)**: verified fixed in `snake/src/server/init.luau`.

### F1 [high] Solo-mode `flushLeaving()` still leaks departed players in `Submits` when the last player leaves, and drains `N`× too fast with `N` active players
Where: `snake/src/server/init.luau:49-59, 92-126`, `snake/src/server/Sessions.luau:134-158`
Evidence:
1. In solo mode, `snake/src/server/init.luau:93` calls `flushLeaving()` inside `Sessions.start`'s `hooks.onStep`. However, `snake/src/server/Sessions.luau:136-140` only calls `hooks.onStep` inside `for player, entry in sessions do`. When the last (or only) solo player leaves mid-play, `Sessions.luau:155` sets `sessions[player] = nil` (leaving `sessions` empty), so `hooks.onStep` is never called again on subsequent `RunService.Heartbeat` ticks, `flushLeaving()` never runs, `Submits.entries[player]` stays leaked forever, and `Submits.close()` hangs for `Hiscores.CLOSE_WAIT` (25 s) on `BindToClose`.
2. Even when a solo player leaves during an active offer, `Revives.start` connects `Players.PlayerRemoving` (`server/init.luau:49`) before `Sessions.start` (`server/init.luau:67`). When `PlayerRemoving` fires, `Revives.left(player)` runs first and calls `onEvents(player, events)` while `leaving[player]` is still `nil` and `player.Parent` is still non-nil (Roblox fires `PlayerRemoving` before parenting to `nil`), so `here` evaluates to `true` (`server/init.luau:54`) and `Hiscores.onStep` returns `drop = false`. Then `Sessions`'s `onLeave` calls `Submits.step(player, {}, false)` with `saw = false, waited = 1 < 90`, which also returns `drop = false`; with `sessions` now empty, `flushLeaving()` never runs and `Submits.pending()` remains `1` forever.
3. Conversely, when `N > 1` solo players are active, `flushLeaving()` executes `N` times per `Heartbeat` tick (once per active player in `for player, entry in sessions do`), exhausting `LEAVE_WINDOW = 90` `N`× too quickly.
4. No regression test was added for F4 in `snake/tests/contract/arenaRevives.spec.luau`, so none of these paths were verified.
Critique: Calling `flushLeaving()` inside a per-player `onStep` loop couples departed-player cleanup to the count of remaining active players (0 calls when empty, `N` calls when `N` players remain), and relying on `leaving[player]` inside `onEvents` breaks whenever `Revives`'s earlier `PlayerRemoving` listener fires first.
Consequences: Adding an optional `onTick: ((dt: number) -> ())?` field to `Sessions.Hooks` and calling it once per `RunService.Heartbeat` before `for player, entry in sessions do` in `Sessions.luau` keeps zero new `require(...)` calls and stays nil under `f0213`'s promoted spec. Passing an optional `isLeaving: boolean?` 3rd argument from `Revives.left` to `onEventsFn(player, events, true)` (backward-compatible with `f0215/acceptance/adapters.spec.luau`'s 2-arg callback) lets `server/init.luau` pass `here = not isLeaving and not leaving[player] and player.Parent ~= nil`, dropping offer-phase leavers immediately on `GameOver` before `BindToClose` can fire.
Recommendation:
1. Add optional `onTick: ((dt: number) -> ())?` to `Sessions.Hooks` in `snake/src/server/Sessions.luau` and invoke it once per `Heartbeat` before `for player, entry in sessions do`; wire `onTick = flushLeaving` in solo mode in `snake/src/server/init.luau` and remove `flushLeaving()` from solo `onStep`.
2. In `snake/src/server/Revives.luau`, pass `true` as an optional 3rd argument to `onEventsFn(player, evs, true)` from `Revives.left`, and in `snake/src/server/init.luau`'s `Revives.start` callback compute `local here = not isLeaving and not leaving[player] and player.Parent ~= nil`.
3. Add regression tests in `snake/tests/contract/arenaRevives.spec.luau` verifying that (a) when the sole solo player leaves mid-play, `Submits.pending()` drops to `0` after `LEAVE_WINDOW` Heartbeat ticks with `sessions` empty, and (b) when the sole solo player leaves during an active offer, `Submits.pending()` drops to `0` immediately on `PlayerRemoving`.
Erred: zz-execute
Upstream: none

### F2 [medium] `Revives.handleAsk` prompts `Receipts.ask` after yielding `Wallet.useRevive` even if the player declined or left mid-yield
Where: `snake/src/server/Revives.luau:81-101`
Evidence: In `handleAsk` (`Revives.luau:89-99`), `World.Offer.hold(entry.offer, true)` is set before calling the yielding `Wallet.useRevive(player, Revives.TITLE)`. When `used == true`, `applyUsedRevive` re-checks `player.Parent == nil or entry.offer.phase ~= "offer"`. However, when `used` is `false` or `nil` (no held revive), lines 95-99 do not re-check `player.Parent == nil or entry.offer.phase ~= "offer"` before calling `Revives.push(player, entry.offer)` and `Receipts.ask(player, Revives.TITLE, "revive")`. If the player clicked `END GAME` (decline) or disconnected while `Wallet.useRevive` was yielding, `handleAsk` still invokes `Receipts.ask`, popping up a live Robux purchase prompt on the game-over screen or for a departed player.
Critique: Round 1's F3 fix guarded the `used == true` path inside `applyUsedRevive` but left the `used ~= true` continuation in `handleAsk` unguarded across the same yield boundary.
Consequences: Checking `if player.Parent == nil or entry.offer.phase ~= "offer" then World.Offer.hold(entry.offer, false); return end` right after `Wallet.useRevive` returns non-true prevents prompting a purchase for a declined or departed player without affecting the normal prompt path.
Recommendation: After `if used == true then applyUsedRevive(player, entry); return end` in `Revives.luau:handleAsk`, guard `if player.Parent == nil or entry.offer.phase ~= "offer" then World.Offer.hold(entry.offer, false); return end` before calling `Revives.push` and `Receipts.ask`. Extend the F3 yielding test in `snake/tests/contract/arenaRevives.spec.luau` to assert `Receipts.ask` is not called when `useRevive` yields, the player declines mid-yield, and `useRevive` returns `false`.
Erred: zz-execute
Upstream: zz-review

## Code checks (Round 2 delta)
- **Correctness**: `z-nile/check.sh --project snake --affected`, `zn check f0212` (4/4), `zn check f0215` (4/4), and `zn promote-check R0567` all pass. Round 2 delta review found F1 (high, F4 solo-mode leak still present) and F2 (medium, F3 `handleAsk` `used ~= true` mid-yield race).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` shows only `M` on `f0212/acceptance/arena.spec.luau` (G11) and `M` on `f0215/acceptance/offer.spec.luau` (G10) plus `acceptance/watch.txt`; both acceptance diffs re-audited and pass above; `check.sh` files untouched.
- **Weak tests**: `snake/tests/contract/arenaRevives.spec.luau` covers F1, F2, F3 (`used == true`), and F5, but omits any test for F4 (which allowed F1 above to slip through).
- **Repository safety / Bounded commands / Overrides / Avoid list / Taste**: No regressions in the Round 2 delta; no guards, hooks, fence files, promoted specs, or unbounded commands touched.

## Judged criteria (final mode)
- None (neither `f0212` nor `f0215` defines Judged criteria).

Verdict: changes
