# decisions

## D1 | idea | 2027-01-01 | Narrow AC2-AC4 refutes with pre-code approval
- Trigger: choice
- Choice: Change fixed-only refutes in TestD0855AC2/AC3/AC4 to non-fixed refutes, keep AC1 untouched, escalate approval: pre-code in z-design
- Alternatives: Leave fixed-only assertions and drop d0882 verification round; weaken epoch pinning
- Pros: Cleanly transfers fixed-only cap-refute ownership to d0882 without weakening epoch pinning or c0161
- Cons: Requires pre-code approval before landing
- Ref: G1

## D2 | design | 2027-01-01 | Use refuted refutes with ruled Open to the human cap bullets
- Trigger: choice
- Choice: Keep [high] severity in legacyReview, emit - F1: refuted: via nonFixedRefute(n), and append a ruled ## Open to the human bullet via issueDocWithRuledCap on cap rounds (AC2 round 3, AC3/AC4 round 6 and AC4 prepared check)
- Alternatives: Downgrade legacyReview findings from [high] to [medium] with deferred refutes; rewrite legacyRefute globally affecting AC1
- Pros: Preserves [high] severity and leaves AC1/seedThreeLegacyReviews completely untouched while passing both d0855 on main and d0882 cap refusal
- Cons: Adds a small issueDocWithRuledCap helper alongside nonFixedRefute in reopen_epoch_test.go
- Ref: none
