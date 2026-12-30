# decisions

## D1 | design | 2026-12-29 | Sequence c0846 after c0372 and match skill lines by anchor
- Trigger: guess
- Choice: Set depends_on: [c0372] and match the 6 skill-prose lines by anchor phrase instead of stale line numbers.
- Alternatives: Run in parallel without depends_on; fold into active R0500.
- Pros: Avoids conflicts on z-raft/SKILL.md and zz-rules/SKILL.md; ensures zn publish exists before zz-rules names it; resilient to line drift from c0372.
- Cons: Waits for active R0500 (c0372) to land before execution starts.
- Ref: G1
