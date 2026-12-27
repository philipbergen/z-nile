# decisions

## D1 | design | 2026-12-27 | Include f0588 L= digest and app-live.node.js:74
- Trigger: choice
- Choice: Refresh L= in done/f0588/check.sh alongside G= in done/f0630/check.sh, and narrow z-nile/tests/tooling/app-live.node.js:74
- Alternatives: Only edit the four files and G= literally named in the capture sentence
- Pros: Keeps done/f0588/check.sh, c0631/overrides-pinned.spec.luau, f0630 AC12, f0703 AC6, and f0755 AC5 green once f0757 adds measureSvgOverlayLines
- Cons: Adds two extra touched paths (one digest line and one editable tooling test)
- Ref: none

## D2 | design | 2026-12-27 | Use stripSvgOverlayHelper brace matcher for measureSvgOverlayLines
- Trigger: choice
- Choice: Isolate getBoundingClientRect strictly to the single body of function measureSvgOverlayLines( placed after function install( via a comment/string-aware brace matcher while banning offsetHeight, offsetTop, clientHeight, and ResizeObserver globally
- Alternatives: Allow getBoundingClientRect with a single-line regex or file-level comment pragma
- Pros: Fails closed against duplicate helpers, pure-layer placement in LiveApp.make, parameter-default leaks, commented-out openers, and other measurement APIs even inside the helper
- Cons: Copies a small ~20-line helper into the 5 checks so f0588 and f0630 page-harness.mjs stay untouched
- Ref: none

## D3 | design | 2026-12-27 | Add c0812 to depends_on alongside f0755
- Trigger: choice
- Choice: Set depends_on: [f0755, c0812] so c0822 runs after both active rafts R0551 and R0557 land
- Alternatives: Depend only on f0755
- Pros: Prevents merge conflicts and stale G= digest races against R0557 (c0812) editing f0630/godview.test.mjs, f0703/tributary-tiers.test.mjs, and done/f0630/check.sh
- Cons: Explicitly waits on c0812 (which already blocks f0755)
- Ref: none
