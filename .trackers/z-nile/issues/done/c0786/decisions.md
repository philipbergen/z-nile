# decisions

## D1 | design | 2026-12-26 | Fail-closed live check for god.sidepane-talk
- Trigger: choice
- Choice: Accept either owned mock (f0432) or non-empty trimmed slot with zero data-mock-of and zero data-not-live
- Alternatives: Simple innerHTML.trim().length > 0 check (like c0746); drop god.sidepane-talk check completely
- Pros: Matches c0746 pattern while failing closed against unregistered mock removal (data-not-live) and stray mock markers
- Cons: One extra querySelector guard compared to c0746
- Ref: none

## D2 | design | 2026-12-26 | Leave done/f0630/check.sh untouched and keep depends_on empty
- Trigger: choice
- Choice: Do not edit done/f0630/check.sh and keep depends_on empty
- Alternatives: Edit done/f0630/check.sh inside c0786; depend on c0780/R0495
- Pros: Keeps c0786 landable via zn done without waiting on R0495 or violating c0786 capture scope
- Cons: done/f0630/check.sh G= stays stale until resolved separately by a tooling chore or owner decision
- Ref: none
