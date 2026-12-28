# decisions

## D1 | design | 2026-12-26 | God View Control Center slots and prerequisite chore c0780
- Trigger: guess
- Choice: Wire god.run-controls and god.sidepane-run live, add pause/resume/trail/run-control seams, and depend on active approved chore c0780 (R0495)
- Alternatives: Create a duplicate narrowing chore; leave both mock blocks in index.html
- Pros: Reuses existing approved c0780, keeps main green, deletes both retired mock blocks
- Cons: Waits on R0495 binding before f0566 can be readied
- Ref: G5
