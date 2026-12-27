# Review 003: f0213 (design mode)
Inputs: staged `.cache/plumbing/f0213/.trackers/snake/issues/f0213/{design-review-002.md,design-refute-002.md,f0213.md,guesses.md,harvest.md,check.sh,acceptance/{view,input,session,adapters}.spec.luau}`, `arcade/src/shared/Logic/{Look,Pad,Touch}/init.luau`, `pickman/src/client/Controls.luau`, `.trackers/snake/issues/{f0211,f0214}/`

### F1 [high] `adapters.spec.luau`'s `Thumbstick1` assertion passes vacuously on an earlier `A`-key turn and `WindowFocusReleased` never asserts `hooks.arrows` or `hooks.padLook` reset
Where: `.cache/plumbing/f0213/.trackers/snake/issues/f0213/acceptance/adapters.spec.luau:1009-1018,1062-1091`
Evidence:
1. **Vacuous `Thumbstick1` assertion (`adapters.spec.luau:1009-1018,1079-1091`)**: Line 1010 fires `enum.KeyCode.A` (`Begin`), pushing `{ kind = "turn", value = "Left" }` into `fired[1]` (verified on line 1018). Lines 1079-1091 later fire `Thumbstick1` (`Position = { X = -0.9, Y = 0 }`) and check `for _, f in fired do if f.kind == "turn" and f.value == "Left" then sawStickTurn = true end end` without capturing `local preStick = #fired` beforehand. Because `fired[1]` already matches, `sawStickTurn` is always `true` even if `Controls.luau` completely deletes all `Thumbstick1` / `Pad.steer` handling.
2. **Incomplete `WindowFocusReleased` assertions (`adapters.spec.luau:1062-1070`)**: Despite the comment `-- Focus loss clears held boost & arrows` and round 2 F2's requirement to assert `hooks.arrows` and `hooks.padLook(0, 0)` reset on `WindowFocusReleased`, lines 1062-1070 hold only `KeyCode.Space` before firing `focusLost.fire()` and assert only `fired[#fired] == { kind = "boost", value = false }`. Neither a held arrow key nor an active `Thumbstick2` deflection is present when `focusLost.fire()` runs, so a `Controls.luau` that forgets to clear arrows or `padLook` on alt-tab passes AC4 with a permanently stuck look offset/spin.
Critique: Round 2 F1 and F2 fixes left both `Controls` behavioral assertions partially unexercised; simply capturing `preStick` without also holding an arrow key and `Thumbstick2` before `focusLost.fire()` leaves the focus-loss look resets untested.
Consequences: Capturing `local preStick = #fired` before firing `Thumbstick1` and scanning `for i = preStick + 1, #fired do` (matching `preSwitch` and `preResize` below it) guarantees `Thumbstick1` actually emits a turn, and holding an arrow key (`Right`) plus deflecting `Thumbstick2` before `focusLost.fire()` guarantees focus loss clears boost, `hooks.arrows` (all `false`), and `hooks.padLook(0, 0)` together.
Recommendation:
1. In `adapters.spec.luau:1079-1091`, capture `local preStick = #fired` immediately before the `Thumbstick1` `Change` event and iterate `for i = preStick + 1, #fired do` to assert `{ kind = "turn", value = "Left" }` was emitted by the stick event itself.
2. In `adapters.spec.luau:1062-1070`, before `focusLost.fire()`, also press an arrow key (e.g. `enum.KeyCode.Right` `Begin`, asserting `arrowCalls[#arrowCalls].right == true`) and deflect `Thumbstick2` (e.g. `{ X = 0.7, Y = 0 }`, asserting `padLookCalls[#padLookCalls].x > 0`); after `focusLost.fire()`, assert `fired` received `{ kind = "boost", value = false }` after `preFocus`, `arrowCalls[#arrowCalls]` has `up/down/left/right` all `false`, and `padLookCalls[#padLookCalls]` is `{ x = 0, y = 0 }`.
Lesson: zz-test/no-vacuous-pass
Erred: zz-test
Upstream: z-design

### F2 [medium] `BoardView` assertions in `adapters.spec.luau` can pass when Alice's head is drawn under another name or a `"Food"` container folder masks a missing food part
Where: `.cache/plumbing/f0213/.trackers/snake/issues/f0213/acceptance/adapters.spec.luau:1365-1396`
Evidence:
1. **Unanchored head-name absence check (`adapters.spec.luau:1372-1374,1390`)**: The test asserts `foundAliceHead == false` (`d.Name == "Head_1"`) without asserting `Head_2` is present for `Bob` (`headVisible = true`, `state = "dying"`) or `Head_3` is absent for `Carol` (`state = "over"`). An implementation that ignores `headVisible` and names head parts `"Segment"` or `"Body"` passes `foundAliceHead == false` while still drawing Alice's head cube over the first-person camera.
2. **Container-masked food count (`adapters.spec.luau:1378-1388,1395`)**: `wsFolder:GetDescendants()` increments `foundFood` for any descendant (including a `Folder`) whose name is `"Apple"`, `"GoldenApple"`, `"Crumb"`, or matches `"Food"`, and asserts only `foundFood >= 3`. A `BoardView` with a `"Food"` `Folder`, one `"Apple"` `Part`, and one `"Crumb"` `Part` (completely omitting `"GoldenApple"`) reaches `foundFood == 3` and passes AC4, even though `f0213.md:295` explicitly names the three `Part`s `"Apple"`, `"GoldenApple"`, and `"Crumb"`.
Critique: Both checks rely on weak aggregates instead of the exact `"Head_<id>"`, `"Apple"`, `"GoldenApple"`, and `"Crumb"` `Part` names already specified in `f0213.md:295`. Adding only `Head_2` without checking the three food `Part` names individually still allows a `"Food"` folder to hide a missing golden apple or crumb.
Consequences: Checking `d.ClassName == "Part"` for `Head_1` (`false`), `Head_2` (`true`), `Head_3` (`false`), `"Apple"` (`true`), `"GoldenApple"` (`true`), and `"Crumb"` (`true`) binds the exact `f0213.md:295` contract and fails immediately if any food type is omitted or the viewer's own head is rendered.
Recommendation: Update `adapters.spec.luau:1365-1396` to track `Part`s specifically: assert `foundAliceHead` (`Head_1`) is `false`, `foundBobHead` (`Head_2`) is `true`, `foundCarolHead` (`Head_3`) is `false`, and assert `foundApple`, `foundGolden`, and `foundCrumb` (`d.ClassName == "Part"` with `d.Name == "Apple"`, `"GoldenApple"`, `"Crumb"`) are each `true` (removing the `string.find(d.Name, "Food")` wildcard).
Lesson: zz-test/a-test-must-fail-with-the-feature-deleted
Erred: zz-test
Upstream: z-design

Verdict: changes
