# Trace: R0617

Commit: 191a6a026f279b5a48f69ccaca653f01ecccb736

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0862:P1: Overlay SVG connector lines (#gp-overlay-svg) draw fixed z-index 20 over unrelated UI/text and clamp target Y to vr.top + 12, pointing into empty space when target tributary card is scrolled/clipped out of .gv-river | .trackers/z-nile/issues/active/d0862/d0862.md:60 | .trackers/z-nile/issues/active/d0862/check.sh:42 | z-nile/app/index.html:444 |
| d0862:AC1: `.gp-overlay-svg` uses `z-index` strictly below `.gp-actions-drawer`, `.gv-toolbar`, `.gv-trib-strip`, `.gv-outbox`, `.top`, and `.gv-sidepane` with `overflow: hidden` and gold-e tokens only, and `updateActionsOverlay` wraps emitted `<path class="gp-ov-line">` elements inside `<g clip-path="url(#gp-river-clip)">` whose `<clipPath id="gp-river-clip"><rect>` matches `.gv-river`'s bounding box. | .trackers/z-nile/issues/active/d0862/d0862.md:61 | .trackers/z-nile/issues/active/d0862/check.sh:42 | z-nile/app/index.html:444 |
| d0862:AC2: `measureSvgOverlayLines` omits any connector line whose target tributary card lies vertically outside `.gv-river`'s visible bounds (`tr.top < vr.top + 4` or `tr.top > vr.bottom - 4`) instead of clamping `ty` to `vr.top + 12..vr.bottom - 12`, while emitting unclamped `tr.top` for visible targets in both `hover` and `bus` modes. | .trackers/z-nile/issues/active/d0862/d0862.md:78 | .trackers/z-nile/issues/active/d0862/check.sh:44 | z-nile/app/live.js:6079 |
| d0862:AC3: In `hover` mode, hovering an action card whose `data-act-item` differs from the open sidepane's selected item suppresses the connector line (0 paths), while hovering a matching item or hovering with the sidepane closed or in tributary view renders the connector normally, and changing sidepane selection updates the overlay. | .trackers/z-nile/issues/active/d0862/d0862.md:75 | .trackers/z-nile/issues/active/d0862/check.sh:46 | z-nile/app/live.js:6070 |
| d0862:AC4: Existing `f0757` viewport 18px 45-degree stub geometry, `measureSvgOverlayLines` single-function DOM-measurement boundary, `app-live.node.js`, and `app-surfaces.node.js` remain green. | .trackers/z-nile/issues/active/d0862/d0862.md:70 | .trackers/z-nile/issues/active/d0862/check.sh:48 | z-nile/tests/tooling/app-live.node.js:1005 |
| d0862:AC5: none | .trackers/z-nile/issues/active/d0862/d0862.md:152 | .trackers/z-nile/issues/active/d0862/check.sh:48 | z-nile/app/live.js:6055 |
| d0862:AC6: OC1: Open `./zn app` with Actions Needed open, hover an action card whose tributary card is scrolled out of `.gv-river` and confirm no line crosses the toolbar/TRIBS/queue/outbox or points into blank space; open a different item in the sidepane and confirm hovering another action card draws no connector line. | .trackers/z-nile/issues/active/d0862/d0862.md:155 | .trackers/z-nile/issues/active/d0862/check.sh:42 | z-nile/app/live.js:6121 |

## Source files

| file | claims |
|---|---|
| z-nile/app/index.html | d0862:P1, d0862:AC1, d0862:AC6 |
| z-nile/app/live.js | d0862:P1, d0862:AC1, d0862:AC2, d0862:AC3, d0862:AC4, d0862:AC6 |
| z-nile/tests/tooling/app-live.node.js | d0862:AC1, d0862:AC2, d0862:AC3, d0862:AC4 |
