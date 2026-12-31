# Trace: R0066

Commit: e71edb722699e4fd9b0f96309bc3e48f4b04ad80

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0149:P1: Touch controls don't work: steer and look with two on-screen circles, tap the right circle to jump, circle-buttons to shoot and pick | .trackers/pickman/issues/active/d0149/d0149.md:68 | .trackers/pickman/issues/active/d0149/acceptance/fold.spec.luau:43 :: the constants are the user's and prep's numbers | pickman/src/shared/Logic/Touch/init.luau:142 |
| d0149:AC1: In Touch's fold, the steer circle's pull turns once a push as the keys, the look circle points the view once a finger is a pull (moved 12 px, or still undecided when its tap timer fires, by its own id) and a short tap only hops, on the lift, FIRE and PICK act on the press, nothing elsewhere, one finger a control; `Touch.buttons` places the 30% circles (96–160 px) and the buttons. | .trackers/pickman/issues/active/d0149/d0149.md:68 | .trackers/pickman/issues/active/d0149/acceptance/fold.spec.luau:175 :: a tap off the look circle's centre only hops: the view never moves (review 001 F2) | pickman/src/shared/Logic/Touch/init.luau:142 |
| d0149:AC2: On every sample screen the circles and buttons are at least 44 px, inside the safe rectangle, and clear of each other, the HUD, the radar, the pick bar, the banner and the danger ring (but PICK on the one screen the user accepted). | .trackers/pickman/issues/active/d0149/d0149.md:81 | .trackers/pickman/issues/active/d0149/acceptance/clear.spec.luau:164 :: every control is at least 44 px on each side and inside the safe rectangle | pickman/src/shared/Logic/Touch/init.luau:327 |
| d0149:AC3: Controls sends the steer turns, the boost on two quick pulls up, the tap's hop, FIRE's shot and PICK's pick, points the camera (a held thumb by its own timer, by finger id; ids never reused), and lets every finger go when the controls move; Camera looks and aims by the point; HudView draws the circles, knobs, FIRE and PICK on touch only, no snap or JUMP; Main wires them. | .trackers/pickman/issues/active/d0149/d0149.md:86 | .trackers/pickman/issues/active/d0149/acceptance/adapters.spec.luau:480 :: a thumb held still off the look circle's centre points the view on the frame TAP_SECONDS after it went down | pickman/src/client/Controls.luau:190 |
| d0149:AC4: The look circle's point rides in View's arrows: the look turns to it at the arrows' rate, level, aims by it, springs back when let go, and held arrows win. | .trackers/pickman/issues/active/d0149/d0149.md:84 | .trackers/pickman/issues/active/d0149/acceptance/look.spec.luau:26 :: a held arrow wins over the point | pickman/src/shared/Logic/View/init.luau:505 |
| d0149:AC5: game-design.md describes the circles, and nowhere offers the swipes, the drag look, the snap button or JUMP; the Look rule, the pick and the boost say how touch does them; architecture.md declares Touch -> Pad without Touch -> Hud or View. | .trackers/pickman/issues/active/d0149/d0149.md:93 | .trackers/pickman/issues/active/d0149/check.sh:16 | pickman/src/shared/Logic/Touch/init.luau:12 |
| d0149:AC6: The replaced touch specs are narrowed (c0182) and the rest of the touch, key, HUD, blaster and hop specs still pass. | .trackers/pickman/issues/active/d0149/d0149.md:134 | .trackers/pickman/issues/active/d0149/check.sh:17 | pickman/src/shared/Logic/Touch/init.luau:142 |
| d0149:AC7: Logic stays engine-free and every dependency is declared. | .trackers/pickman/issues/active/d0149/d0149.md:82 | .trackers/pickman/issues/active/d0149/check.sh:18 | pickman/src/shared/Logic/Touch/init.luau:12 |
| d0149:AC8: The wall picks (f0126), the boost (f0143), the danger ring (f0158) and c0155's narrowed pins still pass their own checks, as c0182 narrowed them. | .trackers/pickman/issues/active/d0149/d0149.md:137 | .trackers/pickman/issues/active/d0149/check.sh:19 | pickman/src/client/Controls.luau:190 |
| d0149:AC9: None. | .trackers/pickman/issues/active/d0149/d0149.md:238 | .trackers/pickman/issues/active/d0149/check.sh:12 | pickman/src/shared/Logic/Touch/init.luau:142 |
| d0149:AC10: OC1: On a real phone (Beta), both circles show, lower left and lower right; a pull on the left circle turns at the next junction as W, A, S, D do, and two quick pulls up boost. | .trackers/pickman/issues/active/d0149/d0149.md:241 | .trackers/pickman/issues/active/d0149/acceptance/adapters.spec.luau:718 :: the knobs hook gets Touch.knobs after each touch | pickman/src/client/Controls.luau:190 |
| d0149:AC11: OC2: A pull on the right circle swings the view that way and the knob follows the thumb; letting go swings it back to ahead; a quick tap jumps; FIRE fires where the view points. | .trackers/pickman/issues/active/d0149/d0149.md:242 | .trackers/pickman/issues/active/d0149/acceptance/adapters.spec.luau:629 :: a tap off the look circle's centre hops and never points the view | pickman/src/client/HudView.luau:210 |
| d0149:AC12: OC3: PICK beside a gold wall starts a pick; a thumb resting elsewhere on the screen does nothing. | .trackers/pickman/issues/active/d0149/d0149.md:243 | .trackers/pickman/issues/active/d0149/acceptance/fold.spec.luau:72 :: a finger that lands on no control does nothing for its whole life | pickman/src/client/Controls.luau:190 |

## Source files

| file | claims |
|---|---|
| pickman/src/client/Camera.luau | d0149:P1, d0149:AC3, d0149:AC11 |
| pickman/src/client/Controls.luau | d0149:P1, d0149:AC3, d0149:AC8, d0149:AC10, d0149:AC11, d0149:AC12 |
| pickman/src/client/HudView.luau | d0149:P1, d0149:AC3, d0149:AC11 |
| pickman/src/client/init.luau | d0149:P1, d0149:AC3 |
| pickman/src/shared/Logic/Touch/init.luau | d0149:P1, d0149:AC1, d0149:AC2, d0149:AC5, d0149:AC6, d0149:AC7, d0149:AC9 |
| pickman/src/shared/Logic/View/init.luau | d0149:P1, d0149:AC4 |
