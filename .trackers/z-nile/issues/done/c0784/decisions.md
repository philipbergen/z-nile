# decisions

## D1 | design | 2026-12-26 | Preserve c0716 anchor in f0464/docs.spec.luau via or-branch
- Trigger: choice
- Choice: Widen f0464/docs.spec.luau:123 with an or-branch accepting either 'making its' or 'making their' so c0716/narrowed.spec.luau:461 stays green without overriding c0716
- Alternatives: Replace 'making its' with 'making their' and add z-nile/tests/acceptance/c0716/narrowed.spec.luau to Overrides
- Pros: Keeps the diff strictly to the 8 drifted specs with zero wrapper-spec churn and matches c0716's own or-branch pattern
- Cons: Leaves the legacy singular string accepted alongside the current plural string
- Ref: none
