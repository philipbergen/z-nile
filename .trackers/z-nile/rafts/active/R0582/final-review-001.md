# Review 001: R0582 (final mode)
Inputs: f46c866b50 (base origin/main 369f352c15); `.trackers/z-nile/rafts/active/R0582/R0582.md`, `.trackers/z-nile/issues/active/f0757/{f0757.md,check.sh,decisions.md,guesses.md,explainer.html,mockup/index.html,acceptance/actions_drawer_test.go}`, `z-nile/app/{index.html,live.js}`, `z-nile/tests/tooling/app-live.node.js`, `taste.md`

### F1 [high] Capture-phase `mouseleave` listener clears hover connector when pointer leaves any child inside `.gp-act-card`
Where: `z-nile/app/live.js:7215-7225`
Evidence: `doc.addEventListener("mouseleave", e => { ... const card = e.target.closest('[data-region="actions-drawer"] .gp-act-card[data-act-id]'); if (!card) return; const aid = card.getAttribute("data-act-id") || ""; if (aid && GV.hoverAction === aid) { GV.hoverAction = null; card.setAttribute("data-active", "false"); updateActionsOverlay(); } }, true);`. In DOM UI Events, `mouseleave` does not bubble, but it fires in the capture phase for every descendant element. When a user hovers a `.gp-act-card` and moves the pointer off `.gp-act-title`, `.gp-act-meta`, `<a>`, or `<button>` into the card's padding or another child, `mouseleave` fires with `e.target` set to that child; `e.target.closest(...)` matches the enclosing `.gp-act-card`, clears `GV.hoverAction = null`, sets `data-active="false"`, and calls `updateActionsOverlay()`, erasing the connector `<path class="gp-ov-line">` while the pointer is still inside the card. `TestAC3` missed this because it only dispatches `h.fire("mouseleave", c1)` directly on `c1` itself, never on a child element.
Critique: This breaks the default `Lines: Hover` interaction in any real browser: moving the mouse across a card toward its Approve button or item link drops the active highlight and connector line mid-card. The author will be tempted to swap `closest` to `matches` on both `mouseenter` and `mouseleave`.
Consequences: Replacing `closest` with `matches` on `mouseenter` would miss synthetic `mouseenter` events dispatched on a child element; keeping `closest` on `mouseenter` (while clearing `data-active="false"` on any previously active card if `GV.hoverAction` switches directly to another card) and gating `mouseleave` with `if (e.target !== card) return;` ensures entering any part of a card activates it while leaving a child element never clears it.
Recommendation: In `z-nile/app/live.js:7215-7225`, guard the capture-phase `mouseleave` handler with `if (e.target !== card) return;` so only leaving the `.gp-act-card` element itself clears `GV.hoverAction`, `data-active`, and `#gp-overlay-svg`; in `mouseenter`, clear `data-active="false"` on any previously active card before setting the new one. Add a regression case to `z-nile/tests/tooling/app-live.node.js` that fires `mouseenter` on `.gp-act-card`, fires `mouseleave` on a descendant (e.g., `.gp-act-title`) and asserts `data-active === "true"` and the overlay `<path>` remains rendered, then fires `mouseleave` on `.gp-act-card` itself and asserts it clears.
Erred: zz-execute
Upstream: none

### F2 [medium] Scrolling `.gp-actions-drawer` does not redraw `#gp-overlay-svg`
Where: `z-nile/app/live.js:7226-7229`, `z-nile/app/index.html:409`
Evidence: `.gp-actions-drawer` is vertically scrollable (`overflow: auto` at `z-nile/app/index.html:409`), but the capture-phase `scroll` listener at `z-nile/app/live.js:7228` only calls `updateActionsOverlay()` when `e.target.classList.contains("gv-river")`. When pending actions overflow the drawer and the user scrolls `.gp-actions-drawer` in `Lines: Bus` mode (or while hovering), `updateActionsOverlay()` is never invoked, leaving `<path class="gp-ov-line">` start points `(sx, sy)` frozen at stale viewport coordinates detached from their cards.
Critique: Connector lines detach from scrolled drawer cards as soon as the list exceeds viewport height. Simply adding `|| e.target.classList.contains("gp-actions-drawer")` updates visible cards, while cards scrolled completely above or below the drawer's clip rect would otherwise still emit lines from off-screen coordinates if not checked.
Consequences: Adding `.gp-actions-drawer` to the `scroll` listener keeps connector origins locked to their cards during scroll; if skipping cards scrolled outside the drawer rect in `measureSvgOverlayLines`, guard that check with `dr.height > 0` so synthetic harness tests that do not stub `drawer.getBoundingClientRect` continue to render all visible cards.
Recommendation: In `z-nile/app/live.js:7228`, trigger `updateActionsOverlay()` when `e.target.classList.contains("gv-river") || e.target.classList.contains("gp-actions-drawer")`, and optionally skip cards outside the drawer's vertical bounds when `drawerEl.getBoundingClientRect().height > 0`. Add a regression case in `z-nile/tests/tooling/app-live.node.js` verifying that scrolling `[data-region="actions-drawer"]` updates `#gp-overlay-svg` path coordinates from updated card rects.
Erred: zz-execute
Upstream: z-design

## Code & design checks
- **Correctness**: Verified `ZN_PROOF_CACHE=off bash .trackers/z-nile/issues/active/f0757/check.sh` (4/4 PASS), `f0755/check.sh` (5/5 PASS), `app-live.node.js`, `app-surfaces.node.js`, `app-links.node.js`, `f0482/app-owner-ui.node.js`, and 24/24 promoted `node:test` suites (`f0588`, `f0630/godview`, `f0630/colours`, `f0703`). Found F1 (high) and F2 (medium) in DOM event handling.
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` shows only `A .trackers/z-nile/issues/active/f0757/acceptance/watch.txt` (generated by `zn finish`, explicitly exempt from sequestration). `check.sh` and `acceptance/actions_drawer_test.go` are unchanged.
- **Weak tests**: `TestAC3` only dispatched `mouseleave` on `.gp-act-card` directly, missing F1; `app-live.node.js` section 17 comment mentions HTTP 401 downgrade while testing pure helpers (HTTP 401 downgrade is verified by `f0482/app-owner-ui.node.js`).
- **Design adherence**: Matches `f0757.md` and `Scope decision (user, 2026-12-27)` (Q1 Option A, Q2 Option A, Q3 Option B). Local deviation D4 (nesting `measureSvgOverlayLines` inside `updateActionsOverlay`) is recorded in `decisions.md` and `f0757.md` and satisfies both `c0822` and `f0757` DOM-measurement guards.
- **Architecture rules**: Pure helpers (`buildActions`, `corner45Path`, `renderActionsDrawer`) stay DOM-free inside `LiveApp.make(env)`; `getBoundingClientRect` is isolated to `updateActionsOverlay`/`measureSvgOverlayLines`; zero backend/endpoint/storage changes.
- **Performance**: Single-pass `buildActions` and bounded overlay redraw on interaction/scroll/resize.
- **Repository safety**: `check.sh` runs Go tests in `$PWD/.cache/f0757-go-$$` under `pickman_signal_jail` and cleans up; zero writes outside `.cache`.
- **Lessons**: Checked `zn lessons --for R0582 --diff --mode final --when build --full`; `lessons_harvest` is suspended in `z-nile/settings.toml`.
- **Ruling line**: None added in diff.
- **Bounded commands**: Design experiments E1-E2 ran through `zn run --time 120 -- ...`; no unbounded background commands in diff.
- **Regressions & Overrides**: `Overrides:` names all 4 `c0822` promoted specs plus `f0630/check.sh`, and `c0822` is in `depends_on` and landed on `origin/main`; zero promoted specs edited by this branch.
- **Mutants**: `mutants = "suspended"` in `origin/main:z-nile/settings.toml`.
- **Avoid list & Taste & Mockup**: Zero conflicts with `## Avoid / Tried & rejected`; `z-nile/app/index.html` `.gp-*` CSS uses gold-e tokens only with zero purple, zero literal colors, zero opacity/filter dimming, matching `taste.md` and `mockup/index.html`.
- **Unreviewed design (`f0757`, `risk: normal`)**: Audited against Design mode checks: scope matches `zn capture f0757` plus `Scope decision (user, 2026-12-27)`, `zn explain f0757` passes, Producer/Consumer/Lifecycle Matrix is complete, stub-fixture check E2 recorded, and `risk: normal` is appropriate (no `Level:` raise).

## Judged criteria (final mode)
- None (no Judged criteria defined on `f0757`).

Verdict: changes
