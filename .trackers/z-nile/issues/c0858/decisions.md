# decisions

## D1 | idea | 2026-12-30 | Scope c0858 to full-tracker scan and RSS cost
- Trigger: choice
- Choice: Keep c0858 focused on sync --board-only and approve --dry-run tracker scan/memory cost; split concurrent sync coalescing and approve --wait prerequisite polling into separate tickets
- Alternatives: Bundle all three performance issues into one chore
- Pros: Single-concept ticket with falsifiable wall/RSS targets; matches idea-review-001 F4
- Cons: approve --wait spinning when zn explain is missing stays unfixed until separately ticketed
- Ref: none
