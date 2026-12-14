# Review 002: R0282 (final mode)
Inputs: HEAD d0b85d7d0 (layer commit 197b440d7, then the refute commits) against origin/main fde088e94, merge base 703db080f. The answer's code is `git diff 2f3c2498f 197b440d7 -- z-nile`: `z-nile/app/index.html` +58 -17, `z-nile/tests/tooling/app-live.node.js` +183 (`flowCases`), `z-nile/tests/tooling/app-surfaces.node.js` +3 -1. Also read: `final-refute-001.md`, G16 in `guesses.md`, the Deviations and Verification log entries and `## Open to the human` in `f0579.md`, and the 18 new rows of `mutants.md`. Round 2 of 2 (risk normal), so this is the settling round.

Checks run (round 2):
- `./zn check f0579`: 17/17 criteria passed.
- The app page stage's five node files as `z-nile/check.sh` runs them (`app-surfaces.node.js z-nile/app .` prints `ok`, plus `app-live`, `app-links`, `app-md` and `f0483/setup-ui`): all exit 0.
- The specs that read the page (`app-cli`, `app-copy`, `app-links`, `app-md`, f0480 `payload-cmds`, f0481 `live-page-notify`, f0483 `go-suite`): 19 passed, 0 failed, 7 files.
- `./zn trace R0282 --check`: ok, after the trace was refilled for 197b440d7 (code lines moved, and the gate-run `flowCases` cases added to the code cells of P4, S6, S7, AC7, AC12, AC16 and AC19).
- No gate was started.
- Spot-revert mutants: I made 20 of my own on scratch copies (`node z-nile/tests/tooling/app-live.node.js <copy>`; for F4, a scratch copy of `tests/tooling`). 19 were killed by the gate-run file:
  - F1: the key rule off; native buttons acted on too; no `preventDefault`; composing keys acting; repeated keys acting; Shift not carried; the Fold buttons absent; fold skipping the rule.
  - F2: CH back to 96; no `flex:none`.
  - F3: the old Shift branch.
  - F4: the tool's skip restored.
  - F6: the media rule off.
  - F7: `channel` off.
  - F8: the river height dropped.
  - F9: one Designs cell with no `data-l`.
  - F10: the hover restore off.
  - One survived: a fold that names the wrong reason (F14 below). It also survives the sequestered AC7 and AC8.
- Each fix therefore has a gate-run case that fails on the old behaviour; the writer's 18 rows agree with my reruns.
- Real browser: headless Brave over the DevTools protocol, with a stub http server in the scratch folder. I measured titles, card and river overflow, line paths, shared runs, hover styles, keys and the stacked inspector myself (`r0282-review/look2.mjs`, `behave2.mjs`, `lit.mjs`, `river2.mjs`).
- Titles: all 31 `.ws-title` are whole (scrollHeight within clientHeight). No card or river card overflows, and no river card ends outside its lane. This holds at 1400, 900 and 700 px, in both themes, in all three lenses, and at 50% and 150% zoom.
- Lines: by `getPointAtLength` every 4 px, 0 forward lines pass under a card that is not one of their ends. None crosses a raft header, a layer label, a river card or a band head.
- Contrast: 0 low-contrast texts and no purple.
- No console errors.
- f0580 (`.trackers/z-nile/issues/f0580/f0580.md:237`) adds no token and names only tokens already in both blocks. The exported `checkPage` and the new missing-token rule (`app-surfaces.node.js:50`) therefore have nothing to fail on in a page of f0580's shape, and they pass on this page.

## Rulings on round 1

- **F1 accepted.**
  - The key rule (`index.html:3739-3747`) works in Brave:
    - Space on a focused card picks it without scrolling (scroll positions 0 before and after), and focus stays on the card.
    - Shift+Enter on c0553 and then on c0554 picks both.
    - Enter and Space on the native zoom-in button step once each (110%, then 120%).
    - Typing a space in the New idea dialog's title field types the space.
  - With a dialog open, Tab is trapped in the dialog, so no card can hold focus. Only Flow's three `role="button"` kinds carry the rule. It returns before f0578's `data-enter` rule only for those elements.
  - Fold is reachable by keyboard: 15 Tabs from f0567 reach its first Fold button.
  - The new defect at that button is F16.
- **F2 accepted.** 0 of 31 titles are clipped anywhere I measured (above).
- **F3 accepted.** The Shift branch keeps the picks; mutant killed.
- **F4 accepted.** The missing-token rule fails on missing `--line-ui` and `--surface-2`; mutant killed. There are no false failures on this page or on f0580's shape.
- **F5 accepted in part.**
  - The band, back-line, dashing, pre-wrap and blank-title cases each kill their mutant.
  - The fold-rule cases accept any of the three reasons, so a build that gives the wrong one passes: F14.
- **F6 accepted.** At 900 and 700 px the canvas takes the full width (772 and 616 px), with no horizontal overflow. What the stacking brought is F15.
- **F7 accepted.**
  - Measured as above.
  - The test samples a path's numbers as polyline points (`app-live.node.js:995`), which is approximate for the rounded corners. The browser measurement agrees with it, so the approximation hides nothing here.
  - The backward line c0524>f0432 still passes under d0537. Backward lines were outside F7 and round 1 could have seen it, so it is not raised.
  - Lines of different blockers now share gutter runs: F17.
- **F8 accepted.**
  - Every river card ends inside its lane in each lens.
  - `overflow:hidden` clips nothing: scrollHeight equals clientHeight at 1400 and 700 px, in both themes, in every lens, at 150%.
- **F9 accepted.** Mutant killed.
- **F10 accepted for what it asked:** hover wins over a click's dim. The rule it added overrides more than the dim: F13.
- **F11 refutation accepted.** The heading against the mark's border is f0578's shared `.mock-mark` CSS, which AC17 and the Non-goals keep this ticket from editing. It is escalated in `f0579.md` `## Open to the human` with the three choices.
- **F12 accepted.** The Regression guard lists the 8 red cases and both reasons.

### F13 [medium] The hover restore rule repaints every card and hull in the hovered chain, so landed cards look open, the active raft loses its colour and a click's up and down colours vanish while the pointer rests on the clicked card
Where: z-nile/app/index.html:3251 (`.ws-card[data-in~=f]{border-style:solid;border-top-color/right/bottom:var(--line-ui);background:var(--surface)}`), z-nile/app/index.html:3252 (`.ws-hull[data-in~=f]{border-color:var(--accent);background:var(--surface-2)}`). These are against `.ws-card.done` (830), `.ws-hull.active` (817), `.ws-card.lit-up` and `.ws-card.lit-down` (833-834), and `.ws-card.sel` (831).
Evidence: In Brave at 1400 px, light theme:
- Hovering c0556 turns landed c0522 (in its chain) from `rgb(244,241,232)` (`--surface-2`, the landed look) to `rgb(255,255,255)`. Landed d0573 outside the chain stays beige. See `out7/shots/lit-pointer-on.png`.
- The active hull R0272's border turns from `--tm-active` `rgb(11,107,79)` to the accent `rgb(122,90,24)`.
- After a click on c0556 with the pointer still on it, its upstream c0555 shows `rgb(138,127,112)` (`--line-ui`) instead of `--edge-up` `rgb(156,74,0)`. Its downstream c0557 likewise loses `--edge-down`. Both colours return only once the pointer leaves.
- The round-1 build (2f3c2498f, same probe) keeps `--edge-up` and `--edge-down` with the pointer on the clicked card.
Critique: F10 asked that hover undo a click's dim on the hovered chain. The rule instead sets the border and background of every member of the chain. It drops state that the page shows only through those properties: landed, active, and the click's up and down. It also does this at the moment of every click, because the pointer is on the card just clicked. AC6 and OC1 ask that a click light the upstream and downstream. The gate case (`app-live.node.js:1021`) checks only that the style text contains a restore rule, so it passes.
Consequences: The restore has to undo only the dim: dashed border, `--line-ui` border colour and `--surface-2` background on what the click dimmed. It must leave each member's own class colours alone. A case must cover a landed member, an active hull and a lit-up member under hover.
Recommendation: Scope the restore to the dimmed members (the click dims with `.ws-card.dim` and `.ws-hull.dim`, index.html:835: for example `.ws-card.dim[data-in~=f]` and `.ws-hull.dim[data-in~=f]` with the dim's properties reset to the base card's), or re-assert `.done`, `.active`, `.lit-up`, `.lit-down` and `.sel` after the hover rules. Add a harness case that reads the restore rule's selector and asserts it is limited to dimmed members. Confirm in a browser: hover c0556 at rest and after a click on it.
Erred: zz-execute
Upstream: none

### F14 [low] The fold refusal cases accept any of the three reasons, so a fold that names the wrong rule passes the gate and the sequestered criteria
Where: z-nile/tests/tooling/app-live.node.js:907-926 and 964-994 (both refusals matched by `/Not folded: a raft holds the tickets of one (project|tributary|type)\./`); z-nile/app/index.html:3337-3345 (`fold`, its reason at 3342)
Evidence: A scratch copy whose `fold` always toasts "Not folded: a raft holds the tickets of one type." passes `app-live.node.js` (exit 0) and the sequestered AC7 and AC8 (`ZN_APP_DIR=<copy> node --test --test-name-pattern "^AC(7|8):" flow.test.mjs`: pass 2, fail 0). c0553 into R0281 is refused for its tributary, so the right toast names "tributary".
Critique: F5 asked for a case that kills a wrong reason. The answer's case says "the rule's own reason", but its regular expression accepts every reason. The facts file already pins the reason for each pair (`acceptance/facts.mjs:43`), and the tooling case could do the same.
Consequences: None beyond the case. `wsBundleRule` is already pinned for the bundle path by AC7's facts.
Recommendation: Assert the exact reason for c0553 into R0281 ("one tributary"), or compare the toast to `wsBundleRule(s, members ∪ ids)` read from the page.
Erred: zz-execute
Upstream: none

### F15 [low] Under 1180 px a pick shows nothing in view: the stacked inspector sits below the fold and is not brought into view
Where: z-nile/app/index.html:863 (the stacking rule); z-nile/app/index.html:3351-3359 (`pick` sets `ui.sel` only)
Evidence: In Brave at 900 px, after a click on c0553, the inspector's top is at 896 of a 900 px viewport. At 700 px it is at 883 of 900. Enter on c0554 leaves it at the same place (`out6/shots/r2-900-after-pick.png`, `out6/shots/r2-700-after-pick.png`). The refute says as much ("one scroll away").
Critique: A keyboard or narrow-window user who presses Enter on a card sees only the card's own border change. The Fold, Unfold and Bundle controls the pick offers are out of view. R17 and F1 asked that the controls be usable. Reaching them takes a scroll the page does not hint at.
Consequences: Scrolling the inspector into view on every pick would move the canvas away from the card under a mouse, so the scroll should happen only when the inspector is stacked and off screen.
Recommendation: When the layout is stacked, after a `pick` render bring the inspector's heading into view (`scrollIntoView({block:"nearest"})`, done in the shell after render, so the block stays pure), or float a compact summary of the pick above the canvas. Check at 900 and 700 px.
Erred: zz-execute
Upstream: none

### F16 [low] An open ticket's inspector offers Fold into an active raft, which every press refuses
Where: z-nile/app/index.html:3294 (`s.rafts.map(...)`: every raft, active ones included)
Evidence: For f0567 the first Fold button is "Fold into R0272". Enter on it toasts "Not folded: R0272 is active; stop it first." The same holds for any raft in state active.
Critique: The block already refuses the fold, as AC7 needs. A button whose only outcome is a refusal adds noise, and is the first button a keyboard user reaches in that section.
Consequences: Filtering active rafts out of the list leaves the refusal in `fold` for drops, which AC7 still covers.
Recommendation: List only rafts that are not active (or show the active ones disabled with the reason as a title), and add a case.
Erred: zz-execute
Upstream: none

### F17 [low] Gutter-routed lines of different blockers run on top of each other
Where: z-nile/app/index.html:3197-3205 (`channel` picks a y without regard to lines already routed), z-nile/app/index.html:3206-3247 (the gutter x is fixed per column pair)
Evidence: Sampling each line every 4 px in Brave, c0524>f0563 and f0482>f0565 share about 200 px of path, and c0524>f0562 and f0482>f0565 about 112 px. Lines of one blocker also share trunks of up to about 800 px (c0524>f0564 and c0524>f0567). See `out6/shots/r2-gutters-f0482.png` and `out6/shots/r2-gutters-f0482-hover-c0524.png`.
Critique: At rest, two lines from different blockers that share a segment cannot be told apart, so a reader cannot follow a line from blocker to dependent without hovering. Before F7's answer, lines crossed cards but rarely overlapped each other.
Consequences: Separating the lines means offsetting each line's gutter x and channel y by a few px per line already in that channel, which widens nothing (GAP is 38 px).
Recommendation: Keep a per-gutter and per-channel count and offset each new line by 3 to 4 px, and assert in the harness that no two lines of different blockers share more than about 20 px.
Erred: zz-execute
Upstream: none

## Open to the human
- final-review-001 F11: the new views' headings sit flush against the mock mark's dashed border (f0578's shared `.mock-mark`). The choices are in `f0579.md` `## Open to the human`.
- final-review-002 F13 (medium): the hover restore rule overrides landed, active and click colours while hovering. Fix it before landing, or accept it as is.
- final-review-002 F14, F15, F16, F17 (low): fix them in this raft or leave them, at the owner's choice.

## Judged criteria (final mode)
- none: f0579 has no Judged criterion (f0579.md:216-217).

Verdict: changes
