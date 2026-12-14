# Review 001: R0282 (final mode)
Inputs: HEAD 79f17844c (trace skeleton; layer finish 2f3c2498f) against origin/main a4a451123, merge base 703db080f (`git diff origin/main...HEAD`: `z-nile/app/index.html` +704, `z-nile/tests/tooling/app-surfaces.node.js` +13, `z-nile/tests/tooling/app-live.node.js` one line, f0579 bookkeeping); f0579.md in full (capture, Design, Rules R1 to R27, guesses G1 to G15, Verification log), its `check.sh`, `acceptance/` and `mutants.md`; `./zn capture f0579`; `trace.md` (filled, `./zn trace R0282 --check`: ok). f0579 has no design review (normal, optional), so its design was judged here with Design mode's checks too.

Checks run (round 1, the whole diff):
- `./zn check f0579`: 17/17 criteria passed (14 s).
- The app page stage's five node files as `z-nile/check.sh` runs them (`app-surfaces.node.js z-nile/app .` prints `ok`; `app-live`, `app-links`, `app-md`, `f0483/setup-ui`): all exit 0.
- The other specs that read the page: `app-cli`, `app-copy`, `app-links`, `app-md` (which runs `app-md-real.node.js`), f0480 `payload-cmds`, f0481 `live-page-notify`, f0483 `go-suite`: 19 passed, 0 failed, 7 files. f0578's promoted node tests, which no gate runs (G14): 8 cases red (surfaces AC1, AC2, AC11; live-table AC3, AC5, AC7; gate-checks AC8, AC13), see F12.
- Not run: `z-nile/check.sh --affected` (the brief allowed one run only if needed; the gate queue was held by another checkout's gate, and the stage's files and the selected Luau specs were run by name instead).
- G15 (`app-live.node.js:595`, "9/22" to "9/" + `SURFACES.length`): not tautological. The case checks a late register redraws the rail; the numerator 9 (8 live plus the new one) is still pinned and fails when the rail is not redrawn, and the denominator is f0578's "out of all" rule read from the registry. Other pinned counts in gate-run files: none found (`grep` for `/22`, `=== 22`, `NAV.length` in `z-nile/tests`); the one hit (`app-live.node.js:413`) is a fixture page.
- The colour rule in the gate tool sits at the end of `checkPage` (app-surfaces.node.js:38-50), reached on every page run. On scratch copies it fails as written for a missing `--edge-down` in dark, a faint `--feat`, a purple `--tm-queue` and a faint `--line-ui`; it passes on a missing `--line-ui` or surface token (F4). No false failure: the real page and every fixture `app-live.node.js` builds pass.
- Mutants: my own 17 on scratch copies of the app (`ZN_APP_DIR` on a copy, the worktree never edited): 9 killed, 8 survived (F5, and two low ones: a drop accepted across marks, the rework river threshold). The builder's 27 rows were read, not rerun.
- A real browser: Brave headless over the DevTools protocol, a stub http server in the scratch folder and `file://`, light and dark, 1400 and 900 px, every new view, the three lenses and 50% zoom; a measuring probe for clipped text, overlaps, lines through cards, contrast of every text node against its painted background, and purple in every computed colour. Contrast: no text pair under 4.5:1 (3:1 for large) in any new view in either theme; non-text marks: hull border 5.67/6.45, the "now" band 5.93/11.78, the queued bar part 5.99/6.25, card borders on the lane fill 3.42/3.06 (light/dark). No purple. No console error but the stub's `/api/*` 404s.
- Behaviour in the browser: hover on c0556 lights 8 upstream lines `--edge-up` and 29 downstream `--edge-down` and dashes 15 of 35 nodes, and clears on leaving; a real drag (Input.setInterceptDrags and dispatchDragEvent, so the browser's own dragstart and dragover) of f0438 onto f0564 made R0290 with the `./zn new raft` toast; Shift-click and Bundle made R0291; Mockup controls' Reset put zoom, lens, picks and rafts back in Flow, Rafts and the reader; Designs row to reader, back and forward; deep links `#/designs/R0281`, `#/raftlist/c0553`, `#/raftlist/R9999`, hostile ids in `#/designs/` and `#/ideas/` escaped; New idea opens with focus inside, Escape closes it and gives focus back to New idea; an Ideas filter keeps its focus; the rail marks Ideas current; typing in Approvals' chat across a tick keeps text and focus. Keyboard: F1.
- Coverage: over http the five rows show with owners f0563 and f0565 and the rail reads 8/27; from `file://` the rail reads 0/27 (f0578's rule).
- Sequestration: one line, `A .trackers/z-nile/issues/active/f0579/acceptance/watch.txt`, which `./zn finish` writes (zz-test skill); not a hand edit. `Overrides: none` holds for the gate: no promoted spec is changed and no gate-run spec turns red.
- Repository safety and bounded commands: the gate tool and the page tests only read the app; AC16 and AC17 write throwaway copies under the system temporary folder and run read-only git (`rev-parse`, `merge-base`, `show`); nothing in the diff starts an unbounded process. No new `.spec.luau`; no other ticket's or sequestered file changed.
- Scope: the document's Problem, Solution and Non-goals equal the capture; every outcome has a design and a Checked criterion.

### F1 [high] Flow's cards, river cards and raft headers are keyboard focusable buttons that Enter and Space do not press, and folding into a raft has no path but a mouse drag
Where: z-nile/app/index.html:3187 (card), z-nile/app/index.html:3242 (river card), z-nile/app/index.html:3283 (raft header): each `role="button" tabindex="0"` with `data-act="pick"`; z-nile/app/index.html:3704 (the shell's keydown acts only on `data-enter`, and returns on Shift); z-nile/app/index.html:3324-3332 (fold exists only as `drop`); z-nile/app/index.html:3249-3272 (the inspector offers no fold)
Evidence: In Brave, focus `[data-node="c0553"]`, press Enter, then Space: the inspector still reads "Inspector" (nothing picked). The same for the omarchy river card and R0281's header; Shift+Enter on c0553 picks nothing. Tab from the zoom-in button lands on the river cards (`ws-trib-omarchy`, ...), so they are in the tab order but inert. A keyboard user therefore cannot open a ticket's, raft's or river's inspector, cannot pick, cannot Bundle, cannot reach Unfold or Unbundle (they live in a raft's inspector), and nobody, mouse or keyboard, can fold a ticket into an existing raft without dragging.
Critique: R17 says every control of every new view does something when used; a `role="button"` that ignores Enter and Space is a control that does not. The capture's controls (S6 selecting, S7 bundling and the inspector's unfold and unbundle) are reachable only by mouse, and fold only by drag. No test presses a key on a card. The tempting fix is `data-enter="pick"` on the cards: the shell's keydown returns on `e.shiftKey`, ignores Space, and passes no `shift`, so a multi-pick from the keyboard would still be impossible, and fold would still be drag-only.
Consequences: The shell needs a general rule (Enter and Space on a `[role=button][data-act]` inside a mark act as a click, carrying `shift: "true"` when Shift is held), which touches f0578's shell and so must keep its typing rule (Enter in a field with `data-enter` and IME composition untouched). Fold needs a non-drag control that obeys the same rules as a drop: the refusal texts for a mixed pick and "Not folded: <R> is active; stop it first.", and the toast naming `./zn fold`. Focus must come back to the card or control after the canvas repaints.
Recommendation: Add the shell's key rule above (Space prevents the page scroll), and in the inspector of an open unrafted ticket a "Fold into <R>" button for each bundled raft (refused with the rule's reason as a drop is), plus "Fold the picked tickets into <R>" in a bundled raft's inspector. Cases in a gate-run file (`app-live.node.js` holds the shell's rules): Enter, Space and Shift+Enter on a card pick and multi-pick; the fold buttons fold, and refuse a chore into R0281 and anything into an active raft; focus stays on the pressed element after the repaint. Record a keyboard-only pass in the browser in the Verification log.
Erred: zz-execute
Upstream: z-design

### F2 [high] 27 of the 31 Flow card titles are cut to about a line and a third, in both themes, at every width, lens and zoom
Where: z-nile/app/index.html:845 (`.ws-title` clamped to 2 lines with `overflow:hidden`), z-nile/app/index.html:826 (`.ws-card` a fixed-height flex column), z-nile/app/index.html:3100 (`CH: 96`)
Evidence: Measured in Brave: each of c0552, c0523, c0553, c0554, c0555, c0556, c0557, c0524, f0465, f0483, f0482, f0339, f0562, f0563, f0564, f0438, f0567, d0537, f0512, f0432, d0451, f0446, f0565, c0496, f0566, f0640, f0642 has a `.ws-title` 23 px tall for 34 px of text (line height 16.9 px, so 1.36 lines): "Go wave B2 spend, who &" with the top of "provenance" sliced off. The same at 1400 and 900 px, light and dark, Time, Cost and Rework, and at 50% zoom. A card needs about 104 px (padding 14, top row, two title lines, the footer and the bar) and is 96, so the flex column shrinks the title. Screenshots: the builder's flow-1400-light.png, and /private/tmp/claude-501/s/657908912521/scratchpad/r0282-review/out3/shots/fl-card-c0552-light.png and fl-card-c0552-dark.png. My mutant clamping the title to one line survived AC5.
Critique: OC1 asks that every text is readable; the owner judges the look daily, and the most common thing on the canvas, a ticket's title, is cut mid-glyph. The harness has no layout, so no test can see it. The tempting fix is a one-line clamp or a smaller font: that hides most of each title, which the capture shows.
Consequences: CH feeds the lane heights, hull heights, layer labels and line anchors, so a taller card moves every computed number; the tests read positions back from the styles, so they follow. A title that wraps to three lines (a longer made-up title, or a fallback font when Geist is not loaded) must end in an ellipsis, not a sliced line.
Recommendation: Size CH for two full title lines plus the footer (about 108 px) and give `.ws-title` `flex:none` so the clamp, not the flex column, decides; check in a browser, both themes, all three lenses, that every `.ws-title` is either whole or exactly two line heights with an ellipsis and that no `.ws-card` has `scrollHeight > clientHeight`; record the run in the Verification log, and add a mutants.md row for the clamp (killed by that browser check, or by a computed case in a gate-run file that CH is at least the sum of the card's CSS sizes).
Erred: zz-execute
Upstream: z-design

### F3 [medium] Shift-clicking a landed, in-flight or rafted ticket throws away the tickets already picked
Where: z-nile/app/index.html:3317-3321 (the `pick` act)
Evidence: In Brave: Shift-click c0553 and c0554, the float bar reads "2 picked"; Shift-click c0522 (landed): the float bar is gone and both picks are dropped. The same after a Shift-click on f0562 (in R0281). The Shift branch's condition fails for such a ticket, so the act falls through to `ui.picked = []; ui.sel = d.id`. The spec's pass-over case (flow.test.mjs:183-185) starts from no picks, so it cannot see this.
Critique: R14 says Shift-click "passes over any other"; dropping the owner's picks is not passing over. Building a raft on a canvas of 31 cards, one stray Shift-click on a neighbour loses the work.
Consequences: Decide what a Shift-click on a raft header or a river does (the same: keep the picks). Selecting the clicked ticket in the inspector is harmless and can stay.
Recommendation: When `d.shift === "true"`, toggle the pick only if the ticket can be picked, and otherwise leave `ui.picked` as it is; in both cases set `ui.sel`. Add a case (in a gate-run file, the sequestered spec cannot change) that picks two, Shift-clicks a landed, an active and a rafted ticket and a raft header, and still reads "2 picked", and a mutants.md row for it.
Erred: zz-execute
Upstream: z-design

### F4 [medium] The gate's new colour rule passes when --line-ui or a surface token is missing
Where: z-nile/tests/tooling/app-surfaces.node.js:45 (`if (T[b] && ...)`), z-nile/tests/tooling/app-surfaces.node.js:48 (`if (T["--line-ui"] && T[b] && ...)`)
Evidence: On scratch copies of the app: deleting `--line-ui` from both theme blocks, the tool prints `ok`; deleting `--surface-2` from `:root`, `ok`. With `--line-ui` gone every Flow line at rest, every dimmed card and hull border and every card border resolves to an invalid `var()`.
Critique: G13 put the rule in the gate so that "a later token edit cannot quietly break the views"; a deletion is such an edit, and the rule reads it as clean. This is the no-vacuous-pass lesson: "not found" must differ from "checked and clean".
Consequences: The rule then requires five more tokens in both blocks; the real page has them, and the fixtures `app-live.node.js` builds for the tool's rules must still pass (they did for the eight view tokens). f0578's own mark rule has the same skip for `--text`/`--text-2`; that line is f0578's and can stay.
Recommendation: In the f0579 rule, fail `FAIL colours <token>: missing from the <block> block` for `--line-ui`, `--bg`, `--surface`, `--surface-2` and `--tint` when absent, and add the two broken copies above to the tool's tests in `app-live.node.js`, each failing with that line.
Lesson: zz-test/no-vacuous-pass
Erred: zz-execute
Upstream: z-design

### F5 [medium] AC5 and AC7 pass on a wrong band computation and on a fold that skips the bundling rule
Where: .trackers/z-nile/issues/active/f0579/acceptance/flow.test.mjs:73-90 (each card is checked against the column its own `data-band` names), .trackers/z-nile/issues/active/f0579/acceptance/flow.test.mjs:186-195 (refusals only for Shift-picks); z-nile/app/index.html:1062, z-nile/app/index.html:3328
Evidence: Mutant `b = Math.max(b, db + 2)` in `wsPlan` (every ticket one band too far, "After 1 step" holding nothing that depends on a workable ticket): AC5 passes. Mutant `const why = null` for a drop on a raft (a chore folds into the feature raft R0281): AC7 passes. Also surviving: the backward line no longer dashed (AC6), `.rd-body` without `pre-wrap` (AC12: the guesses and review lines run together), a title of spaces accepted by New idea (AC4). mutants.md lists none of these.
Critique: R6 and R7 (a band is one more than the latest open blocker's) and E4's "applies the one-project, one-tributary, one-type rule to a fold as to a new raft" have no case that fails when they break; AC5 trusts the page's own claim about each card's band. The specs are sequestered, so the builder could not change them, but the mutants.md audit should have listed these mutants.
Consequences: New cases must live in a file the gate runs; a band case must recompute bands from the cards' `data-deps` and states, as the spec already does for chains, not read `data-band`.
Recommendation: Add mutants.md rows for the five mutants above, each with a case that kills it in a gate-run file (bands recomputed from the plan and compared with each card's column; a chore dropped on R0281 refused with "one type" and nothing changed; a backward line carries `back` and is dashed; the reader's body keeps its line breaks; a whitespace title refused). If the author holds that only the sequestered specs may carry acceptance cases, escalate the gap to the owner at approval rather than leave it unrecorded.
Erred: z-design
Upstream: none

### F6 [medium] At 900 px the inspector keeps 340 px and leaves the canvas 418 px wide
Where: z-nile/app/index.html:787 (`.ws-wrap{grid-template-columns:minmax(0,1fr) 340px}`), no rule for it under the page's 1180 px or 880 px breakpoints (z-nile/app/index.html:520, 539)
Evidence: Measured: the scroll box is 918 px at 1400 and 418 px at 900, beside a 340 px inspector; at 900 the canvas shows the river card and a sliver of the Landed column (/private/tmp/claude-501/s/657908912521/scratchpad/r0282-review/out3/shots/fl-900-light-selected.png). The page's other side panels move below or into a drawer at 1180 px.
Critique: The owner uses the app daily and checks it at narrow widths (f0578's OC1 used 800 px); a canvas of one column and a half makes Flow a sideways scroll at every move.
Consequences: Stacking the inspector below the canvas pushes it under a canvas that is `100vh - 210px` tall, so the inspector needs to be reachable (a drawer like the chat's, or the canvas height reduced when stacked); the float bar must stay visible.
Recommendation: Under `max-width:1180px` give the canvas the full width and show the inspector as the chat does (a drawer that opens on a pick, closed with Escape and focus returned), or stacked below with the canvas height capped; check at 1180, 900 and 800 px in both themes.
Erred: zz-execute
Upstream: z-design

### F7 [low] Dependency lines pass behind unrelated cards, so a line seems to end at a card it does not touch
Where: z-nile/app/index.html:3195-3226 (forward lines are straight cubic curves from blocker to dependent)
Evidence: Ten drawn lines cross cards that are neither end: c0524>f0565 runs under f0339, f0562 and f0563; c0524>f0339, c0524>f0562 and c0524>f0563 under f0482; d0537>c0556 under c0555; c0524>f0432 and f0482>f0432 under d0537. Screenshot /private/tmp/claude-501/s/657908912521/scratchpad/r0282-review/out3/shots/fl-lines-over-f0482-light.png.
Critique: The lines are the dependency picture; one that vanishes into a card and reappears reads as two dependencies of that card. Hover makes the true chain clear, so this is a reading aid, not a wrong result.
Consequences: Routing through the 38 px column gaps changes the line geometry the AC6 anchors check only at their ends.
Recommendation: Route a line that spans more than one column through the gap between columns (vertical run in the gap, then into the dependent's left middle), or draw a light halo under each line; keep the end anchors.
Erred: none
Upstream: none

### F8 [low] In the Rework lens three river cards run past the bottom of their lanes
Where: z-nile/app/index.html:3235-3248 (river), z-nile/app/index.html:3114-3152 (a lane's height ignores its river card)
Evidence: Measured in the Rework lens at 1400 px: delivery-and-landing's river card ends at 1099 px and its lane at 1088; board-and-provenance 1335 against 1324; worker 1571 against 1560. The four rollups wrap to an extra line.
Critique: The card spills into the 22 px gap toward the next lane.
Consequences: none
Recommendation: Make a lane at least as tall as its river card's tallest lens (a fixed river card height in the layout numbers, with the rollups clamped), and check the three lenses in a browser.
Erred: zz-execute
Upstream: none

### F9 [low] Below 1100 px Designs and Rafts become cards with no column labels
Where: z-nile/app/index.html:3347 and z-nile/app/index.html:3360 (the rows' `<td>`s carry no `data-l`), z-nile/app/index.html:742-751 (the page's `.tk` card layout labels each cell with `attr(data-l)`)
Evidence: At 900 px the Rafts list shows "omarchy", "active · running" and a bar with no "Tributary", "State" or "Time" label (/private/tmp/claude-501/s/657908912521/scratchpad/r0282-review/out/shots/rv-900-light-_raftlist.png); Tickets, which sets `data-l`, keeps its labels.
Critique: The tables reuse the `.tk` class and so the narrow layout, but not its contract.
Consequences: none
Recommendation: Give every `<td>` of both tables `data-l="<its column>"`.
Erred: zz-execute
Upstream: none

### F10 [low] With a ticket selected, hovering another ticket leaves the hovered chain dashed
Where: z-nile/app/index.html:3228-3234 (the hover rules only dim; the click's `.dim` classes stay)
Evidence: Click f0640, then rest the pointer on c0522: all 26 nodes of c0522's chain keep the dashed `dim` border from the click, so the hover lights only the lines (/private/tmp/claude-501/s/657908912521/scratchpad/r0282-review/out2/shots/bh-select-then-hover.png).
Critique: R12 says hovering dims what is not in the chain; here it also leaves the chain dimmed whenever anything is selected.
Consequences: none
Recommendation: Add a hover rule per focus that restores the solid border and card background on `[data-node][data-in~="<f>"]`, so hover wins over the click while the pointer rests.
Erred: zz-execute
Upstream: none

### F11 [low] The new views' headings sit flush against the mock mark
Where: z-nile/app/index.html:768 (`.mock-mark` outline 2 px outside the content), f0578's
Evidence: In every new view the `h1` starts 0 px from the mark's box and the "Mock · f0565" label touches the heading (measured); the owner's screenshot shows "Flow" tight against the dashed line. f0578's Tickets and Stats measure the same, so this is the shared mark's style, not a new defect.
Critique: The owner noticed it on the new views; fixing it for all views edits an existing CSS line, which AC17 and the Non-goals forbid this ticket.
Consequences: Padding only the five new marks makes them differ from f0578's views.
Recommendation: escalate to the user: either padding scoped to the five new marks in f0579's own CSS (they then differ from today's views), or a change to the shared mark for every view in a ticket the owner names, or leave it.
Erred: none
Upstream: none

### F12 [low] The record of what f0579 turns red in f0578's promoted suite is short of what happens
Where: .trackers/z-nile/issues/active/f0579/f0579.md:170 (Regression guard, G14), .trackers/z-nile/issues/active/f0579/f0579.md:234 (Verification log)
Evidence: G14 names "22 surfaces, the rail's 8/22, NAV's eight". Run on this page, f0578's tests fail 8 cases: surfaces AC1, AC2, AC11 (exact sets), live-table AC3, AC5, AC7 (8/22, 0/22, the rail's count), gate-checks AC8 and AC13 for a different reason: their fixture tracker has no f0563, so the tool prints `FAIL owner ideas (f0563 names no ticket ...)`.
Critique: The owner rules on G14 (an at-least chore) from this record; the fixture-owner failure is not a count and would not be fixed by at-least pins.
Consequences: none
Recommendation: List the eight cases and the two reasons in the Verification log beside G14 and G15.
Erred: zz-execute
Upstream: z-design

## Judged criteria (final mode)
- none: f0579 has no Judged criterion (f0579.md:216-217).

Verdict: changes
