# decisions

## D1 | design | 2026-12-25 | Split OrderProblem from OrderMembers for ready/work
- Trigger: choice
- Choice: Extract trackerfmt.OrderSection and trackerfmt.OrderProblem; status prepared and stagegate run both OrderProblem and OrderMembers (catching unnamed depends_on cycles), while ready and work next run OrderProblem only.
- Alternatives: Run full OrderMembers in readycheck as well (requiring an Override chore for promoted c0067/ready.spec.luau); leave unnamed cycles unchecked in status prepared.
- Pros: Satisfies the full captured scope (status prepared refuses every order start would refuse), gives distinct fix advice for text faults vs. cycles, and keeps Overrides: none.
- Cons: Unnamed depends_on cycles are still refused at status prepared and start rather than ready/work until a separate chore overrides c0067/ready.spec.luau.
- Ref: none

## D2 | design | 2026-12-25 | Port d0295 design and acceptance specs to Go
- Trigger: assumption
- Choice: Redesign against z-nile/go/ with black-box Go acceptance tests (acceptance/order_test.go) and remove obsolete Nov 2026 Luau specs and experiments.
- Alternatives: Keep stale Luau acceptance specs referencing deleted z-nile/engine/*.luau.
- Pros: Follows z-design's Go acceptance rule for z-nile redesigns, passes promote-check and check-design, and matches the live Go codebase.
- Cons: Requires replacing the original Luau fixture setup with Go stdlib tests.
- Ref: none

## D3 | implementation | 2026-12-25 | Run checkRaftOrder before GuessedGap in status.go
- Trigger: choice
- Choice: Call checkRaftOrder(local, tracker, *localItem) when t == id && store.IsRaftID(id) right before stateutil.GuessedGap in status.go.
- Alternatives: Call checkRaftOrder after SectionWritten(Theme, Order) at line 762.
- Pros: Ensures Order refusals carry the '<R> Order & dependencies:' prefix and fix advice instead of GuessedGap's bare error, including when Theme is not yet filled.
- Cons: Differs locally in call placement from the Implementation step summary.
- Ref: none
