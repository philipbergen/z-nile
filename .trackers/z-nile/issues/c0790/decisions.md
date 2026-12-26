# decisions

## D1 | idea | 2026-12-26 | Classify as chore, not feature
- Trigger: choice
- Choice: File as chore c0790: AGENTS.md documentation upkeep with no new command behavior
- Alternatives: File as a feature because a command sheet is a developer-facing capability
- Pros: Matches c0476, the earlier AGENTS.md rewrite, and keeps metrics honest
- Cons: A reader looking under features may miss it
- Ref: none

## D2 | idea | 2026-12-26 | Do not depend on c0485
- Trigger: choice
- Choice: Leave depends_on empty and name c0485 as related work
- Alternatives: depends_on: [c0485] so the sheet waits for the PATH zn spelling
- Pros: The sheet can land on today's ./zn spelling; c0485 already sweeps AGENTS.md
- Cons: The sheet may need a follow-up edit when c0485 lands
- Ref: none

## D3 | idea | 2026-12-26 | Propose risk normal
- Trigger: guess
- Choice: risk: normal
- Alternatives: risk: easy as a small AGENTS.md edit; risk: risky because AGENTS.md is pinned by many specs
- Pros: Accuracy against --help, c0485 spelling, and promoted AGENTS.md pins are more than a one-line doc tweak
- Cons: The owner may prefer easy if the sheet is only prose
- Ref: none
