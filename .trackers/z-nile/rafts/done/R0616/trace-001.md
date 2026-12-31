# Trace: R0616

Commit: 5886ae2eff602e43787e48d633292dce14883f4d

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0863:P1: .gv-shell reserves 336px right track while .gv-sidepane is position:fixed width min(520px,96vw) z-index 65, overlapping and chopping off the rightmost column of .gp-grid | .trackers/z-nile/issues/active/d0863/d0863.md:49 | .trackers/z-nile/issues/active/d0863/check.sh:41 | z-nile/app/index.html:456 |
| d0863:AC1: In `z-nile/app/index.html`, a desktop `@media (min-width:1025px)` block widens `.gv-shell`'s right grid track to match the open non-expanded `.gv-sidepane` (at least `520px` / `min(520px,42vw)`, never `336px`) for both `data-actions-open="false"` and `data-actions-open="true"`, hides `.gv-outbox` while the in-flow sidepane occupies that slot, and places `.gv-sidepane[data-open="true"]:not([data-expanded="true"])` in flow (`position:static`, `width:auto`, `min-width:0`, `min-height:0`). | .trackers/z-nile/issues/active/d0863/d0863.md:52 | .trackers/z-nile/issues/active/d0863/check.sh:41 | z-nile/app/index.html:456 |
| d0863:AC2: `z-nile/app/index.html` preserves the `336px` right track when `.gv-sidepane` is closed, preserves `.gv-sidepane[data-expanded="true"]{width:60vw}`, preserves `.gv-sidepane` `overflow-x:hidden`/`overflow-y:auto` and `.gv-sidepane .gv-code{max-height:none}`, preserves `@media (max-width:1024px)` single-column `.gv-shell`, and uses only gold-e CSS custom property tokens (zero literal colors, zero purple, zero opacity/filter) in the new desktop sidepane rules. | .trackers/z-nile/issues/active/d0863/d0863.md:64 | .trackers/z-nile/issues/active/d0863/check.sh:43 | z-nile/app/index.html:456 |
| d0863:AC3: Existing `app-surfaces.node.js` (`page`), `app-live.node.js`, and `f0630/colours.test.mjs` remain green on `z-nile/app`. | .trackers/z-nile/issues/active/d0863/d0863.md:46 | .trackers/z-nile/issues/active/d0863/check.sh:45 | z-nile/app/index.html:456 |
| d0863:AC4: none | .trackers/z-nile/issues/active/d0863/d0863.md:125 | .trackers/z-nile/issues/active/d0863/check.sh:41 | z-nile/app/index.html:456 |
| d0863:AC5: OC1: Open `./zn app` at `1440x900`, click a card in the rightmost column of `.gp-grid` (e.g. `c0250`), confirm the sidepane sits in flow beside `.gv-river` with zero overlap or clipping of the 3rd column (both with Actions drawer open and closed), click Expand 60% / Wide view to confirm `60vw` overlay still works, and close the sidepane to confirm `.gv-outbox` returns at `336px`. | .trackers/z-nile/issues/active/d0863/d0863.md:129 | .trackers/z-nile/issues/active/d0863/check.sh:41 | z-nile/app/index.html:456 |

## Source files

| file | claims |
|---|---|
| z-nile/app/index.html | d0863:P1, d0863:AC1, d0863:AC2, d0863:AC3, d0863:AC4, d0863:AC5 |
