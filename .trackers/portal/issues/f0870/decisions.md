# decisions

## D1 | idea | 2026-12-31 | Re-home live paid play publish onto portal/scripts with approval: both
- Trigger: choice
- Choice: Target portal/scripts/ (one shared Games place, Pickman product IDs mapped, other 3 games set to 0) and escalate approval to both
- Alternatives: Keep f0169 in pickman/scripts/ or configure all four games' live product IDs now
- Pros: Respects c0210/c0557 module boundaries, preserves f0169's approved G1-G3 without inventing uncreated product IDs, and gates live money publishing with both design and code review
- Cons: Follow-up config needed once Snake/Invaders/Asteroids live product IDs exist; requires owner approval before landing
- Ref: none
