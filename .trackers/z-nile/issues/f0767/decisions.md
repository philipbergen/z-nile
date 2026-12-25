# decisions

## D1 | design | 2026-12-25 | Dedicated pure leaf package internal/approvallessons
- Trigger: choice
- Choice: Add pure stdlib-only z-nile/go/internal/approvallessons reading origin/main approval.md/provenance.md/rework.md without importing approvalrules
- Alternatives: Reuse only f0423 ruled lesson files; or extend approvalrules with pattern aggregation
- Pros: Covers real rework.md owner notes and clean approvals absent from f0423; keeps f0639 rule gate strictly isolated; zero literal approve strings for modtest
- Cons: One new small leaf package added to live-cli.watch.txt
- Ref: none

## D2 | design | 2026-12-25 | Flag-scoped boolean parsing for lessons --approval
- Trigger: choice
- Choice: Pass valued map {--approval: false, --limit: true} only for lessons in wave_a3.go
- Alternatives: Add --approval to global cli.defaultBoolFlags
- Pros: Zero blast radius on other commands; keeps --approval from swallowing positional issue IDs or query words
- Cons: None beyond one line in wave_a3.go
- Ref: none

## D3 | design | 2026-12-25 | Omit empty approval & rejection lessons section from brief.md
- Trigger: choice
- Choice: Emit - approval & rejection lessons: only when at least one pattern matches; omit completely when empty
- Alternatives: Always emit - approval & rejection lessons: none
- Pros: Preserves legacy c0594 golden brief.md and f0639 zero-history briefs byte-for-byte; zero noise on tickets with no history
- Cons: Walkthrough readers infer absence means zero matching patterns
- Ref: none
