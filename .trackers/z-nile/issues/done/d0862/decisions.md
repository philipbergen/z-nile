# decisions

## D1 | design | 2026-12-31 | Clip #gp-overlay-svg to .gv-river via SVG clipPath and z-index 2
- Trigger: choice
- Choice: Keep #gp-overlay-svg in viewport coordinates with z-index:2, overflow:hidden, chrome z-index:5+, and an SVG clipPath#gp-river-clip rect matching .gv-river
- Alternatives: Move #gp-overlay-svg inside .gv-river using river-relative coordinates (breaks promoted f0757/actions_drawer_test.go:426 viewport path check)
- Pros: Zero promoted-spec overrides; hard geometric SVG clipping plus CSS stacking below all chrome
- Cons: Requires updating the clipPath rect inside updateActionsOverlay on scroll/resize (already triggered)
- Ref: none

## D2 | design | 2026-12-31 | Omit vertically out-of-bounds target cards by top-left anchor
- Trigger: choice
- Choice: Omit any target tributary card with tr.top < vr.top + 4 or tr.top > vr.bottom - 4 and emit unclamped Math.round(tr.top)
- Alternatives: Check tr.bottom >= vr.top + 4 without clamping (draws a severed line heading off-screen above .gv-river); clamp ty (reproduces the blank-space defect)
- Pros: Eliminates blank-space lines for scrolled-out targets and keeps every drawn line anchored to a visible card corner
- Cons: Omits the line for a tall card whose header has scrolled above .gv-river even if its bottom tail remains visible
- Ref: none
