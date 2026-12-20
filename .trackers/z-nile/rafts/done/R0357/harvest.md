# Harvest: R0357

- final-review-001 F1 (erred zz-execute, upstream z-design): one-off: dispatched `!readyRec.Lands` sibling guess check omitted in `approve.CollectLandFact`; unified with `deliveryutil.GuessesWithoutApproval`.
- final-review-001 F2 (erred zz-execute, upstream z-design): one-off: `done --stage` checked detached HEAD only rather than `hereName != topLayer.Name`.
- final-review-001 F3 (erred zz-arch, upstream z-design): one-off: `guardutil.CatBatch` discarded `BatchBlobs` error; now returns `([]string, error)` and callers fail closed.
- final-review-001 F4 (erred zz-test): one-off: missing unit test coverage for open-rework refusal on `--stage`, unpushed local `staged.md`, and multi-raft / failure paths of `approve --apply`.
- final-review-002 F1 (erred zz-execute): zz-execute/final-lessons-ride-a-refinish
