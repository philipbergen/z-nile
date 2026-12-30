# decisions

## D1 | idea | 2026-12-30 | Depend on c0858 before designing c0866
- Trigger: choice
- Choice: Set depends_on: [c0858] so c0866 designs against R0598's merged snapshot/cache baseline
- Alternatives: Design c0866 in parallel against pre-c0858 main
- Pros: Exact baseline matches pprof numbers from R0598 final-review-001 F2; avoids merge conflicts in board/collect.go and gitx
- Cons: Waits for R0598 to land before c0866 prep starts
- Ref: none
