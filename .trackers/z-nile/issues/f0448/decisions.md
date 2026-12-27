# decisions

## D1 | design | 2026-12-27 | Defect idea-stage fields live in ## Problem as labelled lines
- Trigger: choice
- Choice: Require unfenced Reproduction: (with backticked test/command) and Root cause: lines inside ## Problem, enforced in trackerfmt.IdeaDesignRefusal and land.CaptureScope
- Alternatives: Add new top-level ## Reproduction and ## Root cause headings; add new frontmatter keys
- Pros: Automatically covered by approval contract hash (Problem is hashed), matches existing labelled-line conventions (Simpler:, Premise:, Overrides:), preserves cleanly in zn idea via preservedLineRe, no frontmatter schema churn
- Cons: Requires preserving Reproduction: and Root cause: in idea.go preservedLineRe and updating AuthorPrompt for defects
- Ref: none

## D2 | design | 2026-12-27 | Three-stage rework escape reuses c0316 escape rework 1 syntax
- Trigger: choice
- Choice: On defects (dNNNN), allow three - escape rework 1 (erred <skill>): ... entries keyed by (rework, 1, StageOfStep(erred)), rejecting duplicate stages, erred none, and upkeep:; emit one Escape row using earliest stage with a lesson (else StageImpl)
- Alternatives: Invent a new - escape rework <stage> syntax; count 3 rows in metrics EscapeCounts; allow erred none to cover a stage
- Pros: Reuses c0316's parser, lesson validation, and gates with zero new grammar; keeps metrics EscapeCounts accurate (1 defect = 1 rework escape); keeps non-defect single rework 1 behavior unchanged
- Cons: Two skills in the same stage (e.g. z-design and z-raft) cannot both appear as separate rework 1 entries on the same defect
- Ref: none

## D3 | design | 2026-12-27 | Enforce Siblings gate inside checkdesign.Problems for all defects
- Trigger: choice
- Choice: Add trackerfmt.DefectSiblingsProblem requiring a concrete unfenced Siblings: line in ## Design for every type: defect regardless of risk:, called from checkdesign.Problems
- Alternatives: Add a separate check in status.go and stagegate.go; exempt risk: easy defects
- Pros: One rule enforced identically by zn check-design, zn status prepared, and stagegate (zn land --prep); matches Non-goal 4 (easy path not built here)
- Cons: Every defect including easy-risk ones must include a Siblings: answer in ## Design
- Ref: none
