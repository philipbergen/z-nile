# Trace: R0473

Commit: a220c4ce93898ef97a684e843fbc838c988c66b5

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0666:P1: Design reviews average 4.5 rounds per raft (up from 4.1 before lessons; 222/352 items failed round 1 and 73 took 4–23 rounds), because `normal` tickets still run optional design-review loops and Round 2+ raises new nitpicks on untouched lines instead of verifying previous round answers. | .trackers/z-nile/issues/active/c0666/c0666.md:31 | .trackers/z-nile/issues/active/c0666/check.sh:34 | z-nile/go/internal/reviewrounds/delta_only_test.go:25 |
| c0666:S1: Go only, no Luau: update `z-nile/skills/z-design/SKILL.md`, `z-nile/skills/z-work/SKILL.md`, and `z-nile/skills/zz-review/SKILL.md` to reinforce that `normal` tickets default to 0 design-review rounds (judged once at final review) and that Round 2+ of `zz-review` is strictly delta-only (verifying prior answers and lines changed by fixes, rejecting new nitpicks on untouched lines), scheduled after `c0534` so its eval baseline is unaffected; pinned by a Go unit test. | .trackers/z-nile/issues/active/c0666/c0666.md:38 | .trackers/z-nile/issues/active/c0666/check.sh:34 | z-nile/go/internal/reviewrounds/delta_only_test.go:68 |
| c0666:AC1: `z-nile/go/internal/reviewrounds/delta_only_test.go`: `z-design` and `z-work` reinforce 0 design-review rounds for `normal` tickets (keeping `risk: risky` mandatory), `z-work.md` matches `z-work/SKILL.md`, and `zz-review` enforces strictly delta-only Round 2+ (keeping `high` correctness/security defects). | .trackers/z-nile/issues/active/c0666/c0666.md:55 | .trackers/z-nile/issues/active/c0666/check.sh:34 | z-nile/go/internal/reviewrounds/delta_only_test.go:25 |
| c0666:AC2: none | .trackers/z-nile/issues/active/c0666/c0666.md:124 | .trackers/z-nile/issues/active/c0666/check.sh:34 | z-nile/go/internal/reviewrounds/delta_only_test.go:25 |
| c0666:AC3: none | .trackers/z-nile/issues/active/c0666/c0666.md:127 | .trackers/z-nile/issues/active/c0666/check.sh:34 | z-nile/go/internal/reviewrounds/delta_only_test.go:25 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/reviewrounds/delta_only_test.go | c0666:P1, c0666:S1, c0666:AC1, c0666:AC2, c0666:AC3 |
