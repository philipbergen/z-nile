# decisions

## D1 | idea | 2026-12-26 | Classify as chore experiment
- Trigger: choice
- Choice: File as chore c0791: an A/B measurement, not a shipped tool-set change
- Alternatives: File as a feature because stripping tools would be a developer-facing capability
- Pros: Matches c0534, the earlier eval experiment chore, and the ask is to measure first
- Cons: A later ship of the stripped set would need its own ticket
- Ref: none

## D2 | idea | 2026-12-26 | Do not pin depends_on to f0742
- Trigger: choice
- Choice: Leave depends_on empty; name f0742, f0529 and f0628 as related
- Alternatives: depends_on: [f0742] until Opus 5.6 is unblocked
- Pros: f0529, f0628 and f0742 are already done; the Opus 5.6 posture is an owner gate, not a missing ticket
- Cons: The experiment cannot honestly run on Opus 5.6 until the owner unblocks it
- Ref: none

## D3 | idea | 2026-12-26 | Propose risk normal
- Trigger: guess
- Choice: risk: normal
- Alternatives: risk: easy as a measurement-only chore; risk: risky because a keep rule could change worker tools
- Pros: Live model spend and a quality keep rule are more than a small revertible edit, and the captured non-goal keeps shipping out of this ticket
- Cons: The owner may raise it if the experiment is allowed to change dispatch tools
- Ref: none
