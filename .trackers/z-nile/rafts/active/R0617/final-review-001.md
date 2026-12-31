# Review 001: R0617 (final mode)
Inputs: commit `c92a20ef1c` (finish commit `8789f9b60b`, diff `origin/main...HEAD`), `.trackers/z-nile/rafts/active/R0617/{R0617.md,check.sh,spend.md,trace-001.md}`, `.trackers/z-nile/issues/active/d0862/{d0862.md,check.sh,decisions.md,explainer.html,mockup/index.html,idea-review-001.md,idea-refute-001.md,acceptance/overlay_line_clip_test.go}`, `z-nile/app/{index.html,live.js}`, `z-nile/tests/tooling/app-live.node.js`, `taste.md`, `z-nile/README.md`, `origin/main:z-nile/settings.toml`.

### F1 [medium] Regression tests leave three behavioural edge cases and immediate sidepane-change redraws unpinned
Where: `z-nile/tests/tooling/app-live.node.js:1005-1098` (and design's sequestered `acceptance/overlay_line_clip_test.go:203-380`)
Evidence:
1. Sidepane-selection suppression is guarded by `mode === "hover"` (`z-nile/app/live.js:6070`), yet neither `app-live.node.js` nor `TestAC3` checks `Lines: Bus` mode while a sidepane item is open; mutating line 6070 to drop `mode === "hover" &&` passes 100% of `d0862` and `f0757` tests while silently suppressing every non-selected card's bus connector whenever an item sidepane is open.
2. Unclamped `ty` (`z-nile/app/live.js:6084`) is tested only near the top edge (`t1Top = 126`, `vr.top + 6`), never near the bottom edge (`vr.bottom - 12 < tr.top <= vr.bottom - 4`, e.g., `t1Top = 754` for `vr.bottom = 760`); a partial-fix mutant retaining `Math.min(vr.bottom - 12, tr.top)` passes every test.
3. At `z-nile/tests/tooling/app-live.node.js:1087-1097`, the comment claims `Opening trib view in sidepane (via paintSidepaneOnly)`, which is inaccurate (`[data-gp-open-trib="ui"]` calls `openTribDetail` -> `paintPlan(true)`), and the test explicitly fires `hOv.fire("scroll", riverTrib)` after clicking `[data-gp-open-trib="ui"]` because `wireRects()` attaches per-element `getBoundingClientRect` stubs that are lost when `paintPlan(true)` replaces `oldActDrawer.outerHTML` and `riverEl.innerHTML`. Likewise `TestAC3` fires `mouseleave`, closes the sidepane, re-stubs rects, and fires `mouseenter`. As a result, AC3's clause "changing sidepane selection updates the overlay" is never asserted without a subsequent `scroll` or `mouseenter`.
Critique: Missing negative/boundary cases let plausible single-line regressions survive the suite (and `d0862` skipped design review, so these gaps were not caught earlier). The author will be tempted to edit sequestered `acceptance/overlay_line_clip_test.go`, which violates sequestration, or to add another test that still calls `hOv.fire("scroll", ...)` after sidepane clicks.
Consequences: Putting prototype-level `getBoundingClientRect` dispatch in `app-live.node.js` keeps sequestered files untouched (`TestAC4` already runs `app-live.node.js`), preserves `getBoundingClientRect` stubs across `paintPlan(true)` DOM replacements so sidepane clicks truly assert immediate `#gp-overlay-svg` updates, and must restore `El.prototype.getBoundingClientRect` in a `try/finally` block so subsequent tests in `app-live.node.js` see the default harness rect.
Recommendation: Do not edit sequestered `acceptance/overlay_line_clip_test.go` or `check.sh`. In editable `z-nile/tests/tooling/app-live.node.js` (section 18):
- Temporarily wrap `Object.getPrototypeOf(hOv.elOf(".gv-river")).getBoundingClientRect` inside `try { ... } finally { ... }` (dispatching by `.gv-river`, `[data-region="actions-drawer"]`, `[data-act-item="f0301"|"f0302"]`, and `[data-col-trib="ui"|"gate"]`) so freshly replaced DOM nodes keep deterministic rects across `paintPlan(true)`.
- Assert that hovering `f0301` draws 1 path, clicking `f0302` immediately clears `#gp-overlay-svg` to 0 paths without firing `mouseleave` or `scroll`, and clicking `[data-gp-open-trib="ui"]` immediately restores 1 path without firing `scroll` or `mouseenter` (and fix the inaccurate `paintSidepaneOnly` comment).
- Add a near-bottom unclamped `ty` check (`t1Top = 754` for `vr.bottom = 760` -> exact `d` `"M240,170 L322,736 L340,754"`).
- Add a `Lines: Bus` + open sidepane check (with `f0302` open in the sidepane and `gp-lines-toggle` clicked to `bus`, both `f0301` and `f0302` connectors render -> 2 paths).
Erred: zz-test
Upstream: z-design

### F2 [low] Redundant `updateActionsOverlay()` inside `paintPlanDrawers()` runs overlay layout measurement twice on every `paintPlan()`
Where: `z-nile/app/live.js:6050`, `z-nile/app/live.js:6292-6295`, `z-nile/app/live.js:6342-6345`
Evidence: `paintPlanDrawers()` now calls `updateActionsOverlay()` at line 6050, while `paintPlan(true)` calls `paintPlanDrawers()` (line 6292) and then `updateActionsOverlay()` again three lines later (line 6295); `paintPlan(false)` likewise calls both at lines 6342 and 6345. Every other caller of `paintPlanDrawers()` (`toggle-stats`, `open-setup`/`close-setup`, `open-coverage`/`close-coverage`, and Escape for those fixed `z-index: 65` drawers) never modifies `GV.sidepaneOpen`, `GV.sidepaneView`, `GV.selectedId`, `.gv-river`, or `.gp-actions-drawer`.
Critique: Every `paintPlan()` invocation (including live poll ticks and clicks) performs duplicate synchronous `getBoundingClientRect()` layout reads and duplicate `svg.innerHTML` writes, with the first pass running before `paintOwnerSlot()` and `paintPlanSidepaneOwner()`.
Consequences: Removing `updateActionsOverlay();` from `paintPlanDrawers()` leaves exactly one post-paint `updateActionsOverlay()` in `paintPlan(true)` (line 6295) and `paintPlan(false)` (line 6345) plus the call in `paintSidepaneOnly()` (line 5407), with zero missed sidepane transitions since every sidepane state change goes through `paintPlan(true)` or `paintSidepaneOnly()`.
Recommendation: Remove the redundant `updateActionsOverlay();` call from `paintPlanDrawers()` (`z-nile/app/live.js:6050`), keep the calls at lines 5407, 6295, and 6345, and note the minor simplification from `d0862.md`'s design text in `d0862.md`'s `## Verification log`.
Erred: z-design
Upstream: none

## Checks
- **Correctness**: Verified CSS stacking context order (`.gv-river` `auto` < `.gp-overlay-svg` `2` < `.gp-actions-drawer`/`.gv-toolbar`/`.gv-trib-strip`/`.gv-outbox` `5` < `.top` `10` < `.gv-sidepane`/drawers `65`; `.ctl-menu` inside `.top` remains above all `z-index <= 5` panels and below `z-index >= 65` drawers with nothing between `10` and `60`), `<clipPath id="gp-river-clip">` rect rounding, vertical bounds check `tr.top >= vr.top + 4 && tr.top <= vr.bottom - 4`, unclamped `ty = Math.round(tr.top)`, and hover suppression `GV.sidepaneOpen && GV.sidepaneView !== "trib" && GV.selectedId`. Ran uncached `ZN_PROOF_CACHE=off zn check d0862` (4/4 PASS), `zn check f0757` (4/4 PASS), `app-live.node.js` (exit 0), `app-surfaces.node.js` (exit 0, `ok`), and `f0588`/`f0630`/`f0703` node acceptance tests (23/23 PASS); `c0822` AC2–AC4 PASS (AC1 fails pre-existing on `main` due to `f0757` already defining `measureSvgOverlayLines`).
- **Sequestration**: Pass. `git diff --find-renames=100% --name-status origin/main...HEAD` on sequestered paths shows only `A .trackers/z-nile/issues/active/d0862/acceptance/watch.txt` (generated by `zn finish`, explicitly exempted in `z-nile/go/internal/trackerfmt/acceptance_audit.go:277`). Neither `check.sh` nor `acceptance/overlay_line_clip_test.go` was modified.
- **Weak tests**: See F1 (`z-nile/tests/tooling/app-live.node.js` misses bus-mode-with-open-sidepane, near-bottom unclamped `ty`, and immediate sidepane-change overlay update without `scroll`).
- **Design adherence**: Matches `d0862.md` across CSS stacking, `#gp-river-clip`, vertical bounds omission, and sidepane hover suppression; see F2 regarding `paintPlanDrawers()`.
- **Architecture rules**: Pass (`measureSvgOverlayLines` remains the single DOM-measurement function in `z-nile/app/live.js`; zero banned measurement APIs; server authority unchanged; Go stdlib acceptance test).
- **Performance**: `O(N_cards)` single pass; see F2 for duplicate `updateActionsOverlay()` invocation per `paintPlan()`.
- **Repository safety**: Pass. Checked `check.sh`, `acceptance/overlay_line_clip_test.go`, and `app-live.node.js` against `zz-test`'s "Caught only by review" list: no writes outside `.cache`/`TMPDIR`, no git/config mutations, no guard edits, no signal/kill calls, no `PICKMAN_TEST_*`/`PICKMAN_FENCE_*` overrides, no model CLI calls, `check.sh` runs under `source "$FENCE"` and `pickman_signal_jail`.
- **Everything in the first round**: Whole diff `origin/main...HEAD` and unreviewed `d0862` design audited in Round 1.
- **Lessons**: Checked `zn lessons --for R0617 --diff --mode final --when build --full`; `[gate] lessons_harvest = "suspended"` on `origin/main:z-nile/settings.toml`; `reworks: f0757` is set properly.
- **Ruling line**: Pass. No `shipped:` or `Ruled (user, ...)` line added in `git diff origin/main...HEAD` (existing idea ruling was already on `origin/main`).
- **Bounded commands**: Pass. E1 and Verification log commands ran via `zn run --time 60 -- ...` or `zn check`/`zn finish`; no unbounded processes in diff.
- **Overrides**: Pass. `Overrides: none`; no promoted specs modified and affected promoted specs pass.
- **Mutants**: Exempt (`origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`). Design specifies `Mutants: mutants.md` and behavioural rules R1–R4.
- **Comprehension goldfish & Evidence verification**: Pass. Verification log outputs match observed runs; `trace.md` verified mechanically with `zn trace R0617 --check`.
- **Code simplification**: See F2.
- **Avoid list**: Pass. Checked `z-nile/README.md` `## Avoid / Tried & rejected` (`f0437 G40`); no conflict.
- **Taste & Mockup**: Pass. Gold-e tokens only, zero literal colors, zero purple, zero `opacity`/`filter` dimming; `mockup/index.html` matches built UI; `explainer.html` passes `zn explain d0862`.
- **Design checks (unreviewed normal ticket)**: Audited `d0862.md` against Design mode items 0–18 (`zn capture d0862` scope fidelity intact, Producer/Consumer/Lifecycle Matrix complete, E1 stub-fixture sanity check recorded, `explainer.html` accurate, `decisions.md` sound, no over-pinning). No `Level:` raise warranted.

## Judged criteria
- none

Verdict: changes
