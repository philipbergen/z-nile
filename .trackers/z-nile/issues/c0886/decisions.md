# decisions

## D1 | idea | 2027-01-01 | Narrow AC2-AC4 refutes with pre-code approval
- Trigger: choice
- Choice: Change fixed-only refutes in TestD0855AC2/AC3/AC4 to non-fixed refutes, keep AC1 untouched, escalate approval: pre-code in z-design
- Alternatives: Leave fixed-only assertions and drop d0882 verification round; weaken epoch pinning
- Pros: Cleanly transfers fixed-only cap-refute ownership to d0882 without weakening epoch pinning or c0161
- Cons: Requires pre-code approval before landing
- Ref: G1
