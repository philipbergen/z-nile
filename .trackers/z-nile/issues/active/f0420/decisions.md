# decisions

## D1 | design | 2026-12-25 | Keep f0420 open for unshipped Go delta only
- Trigger: choice
- Choice: Design only the 6 unshipped Go deltas (G16 closure bundling, multi-base stacking, --cli/release/gate_slots/live-holder, work wait, work run, Host trailer)
- Alternatives: Rebuild Luau steps or split into 6 new tickets
- Pros: Honors 2026-12-24 ruling, Go-only taste rule, zero duplicate work
- Cons: Large single design (~1350 lines across 6 cohesive deltas)
- Ref: none

## D2 | design | 2026-12-25 | Align same-model review with 2026-11-24 owner ruling
- Trigger: assumption
- Choice: Prefer non-author reviewer and allow same-model last with same-model=yes
- Alternatives: Keep AC25 hard refusal of same-model review
- Pros: Matches .models.toml and c0458 on origin/main
- Cons: Differs from superseded Nov 20 draft wording
- Ref: none

## D3 | design | 2026-12-25 | Reuse znlive Limit/wait and modelstep for remaining deltas
- Trigger: choice
- Choice: No new daemon protocol ops; wrap znlive wait/claim --limit and modelstep
- Alternatives: Build new daemon endpoints or separate runner
- Pros: Minimal diff, reuses shipped Go znlive
- Cons: Depends on znlive binary being built for live mode
- Ref: none

## D4 | implementation | 2026-12-26 | Adapt synthetic raft check.sh template in acceptance/delta_test.go
- Trigger: guess
- Choice: Adapt acceptance/delta_test.go line 174 to check "RC0: ok" true
- Alternatives: Adapt fixture template; weaken CheckSingleReady; stop on typo
- Pros: Keeps CheckSingleReady fail-closed and matches the real repo template
- Cons: Modifies one line of acceptance/delta_test.go requiring Acceptance audit: in final review
- Ref: G6
