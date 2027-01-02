# decisions

## D1 | design | 2027-01-02 | Narrow promoted f0727 fanout acceptance test via prerequisite chore c0893
- Trigger: guess
- Choice: File chore c0893 to narrow TestF0727AC2_IndependentRaftFanout to >= 2 concurrent disjoint rafts and depend on c0893
- Alternatives: Relax local=2 under --concurrency (violates captured scope) or delete TestF0727AC2 (loses regression coverage)
- Pros: Keeps main green before f0889 lands, preserves f0889's captured Solution intact, and retains disjoint-raft concurrency coverage
- Cons: Adds a small prerequisite chore before f0889 can be readied
- Ref: G1

## D2 | design | 2027-01-02 | Omit max_concurrency when --concurrency is unset and order semaphores totalSem -> laneSem
- Trigger: choice
- Choice: Use json omitempty on FanoutPlan.MaxConcurrency and acquire optional totalSem before per-lane aiSem/localSem
- Alternatives: Always emit max_concurrency=8 (obscures whether --concurrency was passed) or acquire laneSem before totalSem (risks holding a lane slot while waiting on total ceiling)
- Pros: Clearly distinguishes active --concurrency ceiling from default dual-lane mode in JSON/text and guarantees deadlock-free semaphore acquisition
- Cons: Existing unit tests asserting default MaxConcurrency==4 must be updated to check AIConcurrency==6 and LocalConcurrency==2
- Ref: none
