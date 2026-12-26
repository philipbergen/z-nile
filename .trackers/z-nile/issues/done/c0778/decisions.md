# decisions

## D1 | design | 2026-12-26 | Accept owner-idea-form or data-owner-act=idea-submit on live branch
- Trigger: choice
- Choice: Accept either owner-idea-form or data-owner-act=idea-submit on the live branch while keeping data-owner=f0563 on the mock branch and idea.attach (f0438) verbatim
- Alternatives: Require both owner-idea-form and data-owner-act=idea-submit together
- Pros: f0630 AC9 mounts read-only #/god without an owner token, where f0563 requires zero data-owner-act buttons; using OR lets both live owner and live read-only modals pass
- Cons: Slightly wider live check if a live modal omits the submit button in owner mode, though f0563's own AC3 pins idea-submit in owner mode
- Ref: none

## D2 | design | 2026-12-26 | Use risk: normal with Go acceptance tests
- Trigger: choice
- Choice: Mark c0778 risk: normal (approval: auto, 0 design-review rounds per c0666) with stdlib-only Go acceptance tests in acceptance/narrowed_test.go
- Alternatives: Mark c0778 risk: easy with a Short note and a .spec.luau Test: path
- Pros: Follows z-design's Go acceptance rule for z-nile, satisfies deliveryutil.EasyNote, and directly tests promoted specs plus synthetic live/negative modals
- Cons: Slightly more prep test code (~220 lines of Go) than an easy short note, with zero extra review rounds
- Ref: none

## D3 | design | 2026-12-26 | Recompute done/f0630/check.sh G= to restore digest parity
- Trigger: choice
- Choice: Recompute G= in done/f0630/check.sh from the narrowed godview.test.mjs + page-harness.mjs + facts.mjs (03f84bf3...), clearing the pre-existing stale digest left by c0746
- Alternatives: Leave G= stale at ea4aa11d...
- Pros: Matches c0778's capture and restores ./zn check f0630 digest parity broken by c0746
- Cons: None; G= only changes one line in done/f0630/check.sh
- Ref: none
