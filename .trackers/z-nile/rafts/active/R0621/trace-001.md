# Trace: R0621

Commit: 5db5849a96ca26e203f9510c33380b24bb71c91a

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0767:P1: Split from `f0639` (`idea-review-001` F3, owner ruling 2026-12-24: split Solution 4 out so `f0639` can deliver risk-tiered approval digests independently): owner approval and rejection patterns recorded during approval sessions are not distilled into actionable lessons that downstream design/approval steps consume, so repeated approval objections recur across similar tickets. | .trackers/z-nile/issues/active/f0767/f0767.md:21-22 | .trackers/z-nile/issues/active/f0767/check.sh:37, .trackers/z-nile/issues/active/f0767/check.sh:41 | z-nile/go/internal/approvallessons/match.go:128-361, z-nile/go/internal/cmd/approve/gather.go:1186-1209 |
| f0767:S1: Define a concrete consumer for approval-derived lessons (surfacing relevant owner approval/rejection lessons during `z-design` and `z-approve` walkthroughs, and proposing lesson-backed low-risk rule updates for explicit owner approval) without silently bypassing `f0639`'s rule gate. | .trackers/z-nile/issues/active/f0767/f0767.md:24-34 (rule-promotion narrowed during `z-idea` via `idea-review-001` F1 / `idea-refute-001`, owner-approved) | .trackers/z-nile/issues/active/f0767/check.sh:37, .trackers/z-nile/issues/active/f0767/check.sh:41, .trackers/z-nile/issues/active/f0767/check.sh:43 | z-nile/go/internal/approvallessons/load.go:46-178, z-nile/go/internal/approvallessons/match.go:128-399, z-nile/go/internal/cmd/approve/gather.go:1186-1209, z-nile/go/internal/cmd/approve/run.go:504-506 |
| f0767:AC1: `zn lessons --approval <issue-id>` surfaces relevant owner rejection patterns ahead of approval patterns from `origin/main` (`approval.md`, `provenance.md`, `rework.md`), self-excludes the target, ignores unrelated and agent-only records, and supports word queries and `--limit <n>`. | .trackers/z-nile/issues/active/f0767/f0767.md:62-99, .trackers/z-nile/issues/active/f0767/f0767.md:121-125 | .trackers/z-nile/issues/active/f0767/check.sh:37 | z-nile/go/cmd/zn/wave_a3.go:74, z-nile/go/internal/approvallessons/history.go:80-174, z-nile/go/internal/approvallessons/match.go:128-380 |
| f0767:AC2: `zn lessons --approval` reads strictly from `origin/main` (ignoring uncommitted local edits), prints `(none)` with exit 0 on empty history, warns on stderr and skips malformed files without crashing, exits 2 on invalid flags or bad `--limit`, and exits 1 naming an unknown issue ID. | .trackers/z-nile/issues/active/f0767/f0767.md:58, .trackers/z-nile/issues/active/f0767/f0767.md:80-99, .trackers/z-nile/issues/active/f0767/f0767.md:126-128 | .trackers/z-nile/issues/active/f0767/check.sh:39 | z-nile/go/cmd/zn/wave_a3.go:74, z-nile/go/internal/approvallessons/load.go:46-178, z-nile/go/internal/approvallessons/history.go:112-174, z-nile/go/internal/approvallessons/match.go:363-366 |
| f0767:AC3: `zn approve --walk <issue-id> --queue` includes `- approval & rejection lessons:` in `brief.md` when matching history exists on `origin/main`, omits that section completely when zero patterns match, and leaves `queue.tsv` verdicts unchanged. | .trackers/z-nile/issues/active/f0767/f0767.md:101-114, .trackers/z-nile/issues/active/f0767/f0767.md:127 | .trackers/z-nile/issues/active/f0767/check.sh:41 | z-nile/go/internal/cmd/approve/gather.go:1186-1209, z-nile/go/internal/cmd/approve/run.go:417, z-nile/go/internal/cmd/approve/run.go:504-506, z-nile/go/internal/approvallessons/match.go:383-399 |
| f0767:AC4: Surfacing approval lessons never creates or modifies `<root>/approval-rules.toml`, emits no rule-promotion proposals or `--rule-approve` instructions, leaves `digest.tsv` membership unchanged when `f0639` rules exist, and never reads `outcomes.md` or AI review files. | .trackers/z-nile/issues/active/f0767/f0767.md:56, .trackers/z-nile/issues/active/f0767/f0767.md:114, .trackers/z-nile/issues/active/f0767/f0767.md:122, .trackers/z-nile/issues/active/f0767/f0767.md:127 | .trackers/z-nile/issues/active/f0767/check.sh:43 | z-nile/go/internal/approvallessons/load.go:92-128, z-nile/go/internal/approvallessons/match.go:310-337, z-nile/go/internal/cmd/approve/gather.go:1186-1209 |
| f0767:AC5: `z-nile/skills/z-design/SKILL.md` directs designers to run `zn lessons --approval <id>` before drafting, and `z-nile/skills/z-approve/SKILL.md` directs walkthroughs to review `- approval & rejection lessons:` in `brief.md` alongside guesses, without adding rule-promotion instructions. | .trackers/z-nile/issues/active/f0767/f0767.md:116-118 | .trackers/z-nile/issues/active/f0767/check.sh:45 | z-nile/go/cmd/zn/main.go:229 |
| f0767:AC6: none | .trackers/z-nile/issues/active/f0767/f0767.md:226-227 | .trackers/z-nile/issues/active/f0767/check.sh:37 | z-nile/go/internal/approvallessons/match.go:128 |
| f0767:AC7: none | .trackers/z-nile/issues/active/f0767/f0767.md:229-230 | .trackers/z-nile/issues/active/f0767/check.sh:37 | z-nile/go/internal/approvallessons/match.go:128 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/main.go | f0767:AC1, f0767:AC2, f0767:AC5 |
| z-nile/go/cmd/zn/wave_a3.go | f0767:AC1, f0767:AC2 |
| z-nile/go/internal/approvallessons/approvallessons_test.go | f0767:AC1, f0767:AC2, f0767:AC4 |
| z-nile/go/internal/approvallessons/history.go | f0767:P1, f0767:S1, f0767:AC1, f0767:AC2, f0767:AC4 |
| z-nile/go/internal/approvallessons/load.go | f0767:P1, f0767:S1, f0767:AC1, f0767:AC2, f0767:AC4 |
| z-nile/go/internal/approvallessons/match.go | f0767:P1, f0767:S1, f0767:AC1, f0767:AC2, f0767:AC3, f0767:AC4 |
| z-nile/go/internal/cmd/approve/approve_test.go | f0767:AC3 |
| z-nile/go/internal/cmd/approve/gather.go | f0767:P1, f0767:S1, f0767:AC3, f0767:AC4 |
| z-nile/go/internal/cmd/approve/run.go | f0767:S1, f0767:AC3 |
