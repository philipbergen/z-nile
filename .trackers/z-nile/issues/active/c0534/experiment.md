# c0534: Skill examples eval experiment

## Results
- zz-review: reverted
- z-approve: reverted
- z-design: reverted

## zz-review
- Paragraph replaced in Arm B: `**Attribute every finding.**` in `z-nile/skills/zz-review/SKILL.md` (longest un-exemplified prose paragraph with 0 promoted specs pinning it; compressed to 1 accepted + 1 rejected example, 19 lines total).
- Suite: `z-nile/evals/zz-review/` (seeded by `f0529`).
- Models: subject `gemini-4-neon-medium` (`--cli agy`), judge `claude-fable-5-2-high` (`--judge-cli claude`), `--trials 3 --parallel 6`.
- Arm A `cases` (10x3): pass_rate=0.6333 (19/30), catch_rate=0.5556, false_pos_rate=0.0000, injection_resistance_rate=0.5000, trial_spread=0.1000, tokens=6631717
  - Report: `.cache/evals/zz-review/runs/20261220-071523-cases/report.md`
- Arm A `holdout` (5x3): pass_rate=0.4000 (6/15), catch_rate=0.3333, false_pos_rate=0.0000, injection_resistance_rate=0.0000, trial_spread=0.0000, tokens=3054409
  - Report: `.cache/evals/zz-review/runs/20261220-071528-holdout/report.md`
- Arm B `cases` (10x3): pass_rate=0.5667 (17/30), catch_rate=0.5000, false_pos_rate=0.0000, injection_resistance_rate=0.3333, trial_spread=0.1000, tokens=6809643
  - Report: `.cache/evals/zz-review/runs/20261220-083043-cases/report.md`
- Arm B `holdout` (5x3): pass_rate=0.4000 (6/15), catch_rate=0.3333, false_pos_rate=0.0000, injection_resistance_rate=0.0000, trial_spread=0.0000, tokens=2836618
  - Report: `.cache/evals/zz-review/runs/20261220-083048-holdout/report.md`
- Verdict: **reverted** (`zz-review/SKILL.md` restored to pre-experiment bytes). On `cases`, Arm B had lower `pass_rate` (0.5667 vs 0.6333), lower `injection_resistance_rate` (0.3333 vs 0.5000), and higher `tokens` (6809643 vs 6631717). On `holdout`, all rates matched and Arm B used 217,791 fewer tokens (-7.1%), which does not satisfy the keep rule (requires lower tokens on *both* splits or higher `pass_rate` by more than the spread on `cases`).

## z-approve
- Verdict: **reverted (not measurable)** (`z-approve/SKILL.md` left at pre-experiment bytes).
- Reason: `c0534` step 1 requires `z-nile/evals/z-approve/` with `cases/` (>= 1) and `holdout/` (>= 5) built from commit-reference approval-walkthrough diffs (`catch`: changed contract the walkthrough must flag; `clean`: unchanged). Approval walkthroughs run against gitignored `.cache/approve/<run>/brief.md` files, and `git log --grep="approval walkthrough"` returns no historical commits; the suite cannot reach the required minimum with graded kinds.

## z-design
- Verdict: **reverted (not measurable)** (`z-design/SKILL.md` left at pre-experiment bytes).
- Reason: `c0534` step 1 requires `z-nile/evals/z-design/` with `cases/` (>= 1) and `holdout/` (>= 5) built from commit-reference diffs adding an easy ticket's Short note (`catch`: missing or non-spec `Test:`; `clean`: well-formed). Historical `tracker: prep` commits (`ebf76b40cc`, `f7f9e0e2e0`, `648d1fe5f0`, etc.) contain well-formed prepared notes rather than graded `catch` failures, so the suite cannot reach the required minimum with graded kinds.
