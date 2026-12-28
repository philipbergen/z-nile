# decisions

## D1 | design | 2026-12-28 | Use risk: easy short-note path
- Trigger: choice
- Choice: Mark c0824 risk: easy with a Short note and one tests/place/offerview.spec.luau AC1 check
- Alternatives: Full normal design with sequestered acceptance specs and mutants.md
- Pros: Matches a small, easily reverted visibility toggle on two buttons with zero logic/remote changes
- Cons: If a reviewer later judges it non-easy, it must take the full path
- Ref: none

## D2 | design | 2026-12-28 | Depend on f0219 for OfferView.luau
- Trigger: choice
- Choice: Set depends_on: [f0219] so c0824 executes after R0550 lands
- Alternatives: Fold into f0219 on R0550 and close c0824
- Pros: Preserves R0550's approved final-review-002.md and avoids restacking/re-reviewing layer 2
- Cons: Adds a small follow-up chore after R0550 merges
- Ref: none
