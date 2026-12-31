# decisions

## D1 | design | 2026-12-31 | Keep risk easy and verify with a tooling .spec.luau
- Trigger: choice
- Choice: Keep risk: easy with a Short note, AC1 running tests/tooling/sidepane-wide-view-label.spec.luau (written red-first during execution via app-page-harness.js in Node), and no acceptance/ folder.
- Alternatives: Promote to risk: normal with a Go acceptance/ test and design review.
- Pros: Matches the single-line string rename, satisfies deliveryutil.EasyNote without extra ceremony, and runs under luau_specs suspension because the spec is newly added.
- Cons: Defers writing the tooling spec until execution (red-first).
- Ref: none

## D2 | design | 2026-12-31 | Screen-reader aria-label wording for wide and normal views
- Trigger: choice
- Choice: Use aria-label='Switch side pane to wide view' when collapsed and aria-label='Switch side pane to normal view' when expanded.
- Alternatives: Use bare aria-label='Wide view' and aria-label='Normal view' matching visible text verbatim.
- Pros: Preserves the side-pane screen-reader context from the existing aria-labels while including 'wide view' and 'normal view' verbatim (WCAG 2.5.3).
- Cons: Slightly longer than repeating the bare button text.
- Ref: none
