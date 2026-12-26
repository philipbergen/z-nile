# decisions

## D1 | design | 2026-12-26 | Reuse trackerindex and God View instead of parallel ideas.json and #/ideas
- Trigger: guess
- Choice: Enrich f0712's hot RAM trackerindex (GET /api/units and GET /api/item/<id>) and wire the live + Idea modal, Backlog rung status/worker badges, and Sidepane Edit/Re-challenge controls into God View; file override chore c0778 for f0482/f0630 mock pins
- Alternatives: Build a parallel <liveDir>/ideas.json writer, GET /api/ideas/list route, and standalone #/ideas SPA page
- Pros: Zero duplicate cache or GET routes, preserves GET /api/ideas -> 405, honors 2026-12-15 God View scope decision and f0712 6-rung layout, shrinks executor size from 2100 to 1450
- Cons: Requires prerequisite override chore c0778 before f0563 can be readied
- Ref: G7

## D2 | design | 2026-12-26 | Keep idea.OpenLines pausing on both disputed: and unanswered findings
- Trigger: choice
- Choice: Honor Scope decision (user, 2026-12-09) from answered-1.md Option A: keep existing idea.OpenLines semantics under --mature with no OpenLinesMature
- Alternatives: Close disputed: findings automatically in background maturation via OpenLinesMature
- Pros: Preserves z-nile's idea-challenge safety guard across skills, specs, and downstream f0564 with zero weakened invariants
- Cons: Background ideas with disputed findings pause for owner ruling before z-design
- Ref: G8
