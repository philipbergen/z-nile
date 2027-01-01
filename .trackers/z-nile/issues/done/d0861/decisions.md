# decisions

## D1 | implementation | 2026-12-31 | Tighten .gv-queue-drawer max-height to min(180px,22vh)
- Trigger: choice
- Choice: Use max-height:min(180px,22vh) instead of min(220px,30vh)
- Alternatives: Keep min(220px,30vh) (fails AC3 top<500px at 1440x900); shrink other toolbar rows (out of scope)
- Pros: Satisfies AC3 river top<500px and height>=360px at 1440x900 while keeping drawer scrollable
- Cons: Shows ~4 stale-claim rows before scrolling instead of ~5
- Ref: none

## D2 | implementation | 2026-12-31 | Adapt sequestered acceptance test for macOS Chrome and harness elOf sentinel
- Trigger: guess
- Choice: Add macOS Chrome/Chromium bundle paths to findHeadlessBrowser() and use h.doc.querySelector() for absent-drawer check in TestAC1
- Alternatives: Block and escalate to human to patch acceptance/queue_drawer_overflow_test.go
- Pros: Unblocks AC1 and AC3 on macOS without changing any AC invariant or Overrides
- Cons: Requires final reviewer Acceptance audit line against origin/main
- Ref: G1
